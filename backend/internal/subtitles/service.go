// @file service.go
// @description The subtitle service: which languages each file wants (subtitles.languages, minus the language people
// hear), what it has for each (in the file, beside it, fetched, chosen by a person) kept in subtitle_wants, the sites
// Reel asks (OpenSubtitles with its key; Podnapisi and Gestdown without one) and how each is doing, and the hooks
// other areas wire.
// Used by: internal/server (wiring, OnImported), internal/play (the job pass, previews), routes.go.
//
// One row per file and wanted language. A row is ok (a subtitle is there), below (sites have one, but it scores
// under the pass mark) or missing. Rows are made the first time a file is looked at (a search, the job, or the
// Activity list) and kept current on every search.
package subtitles

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"reel/internal/library"
	"reel/internal/naming"
	"reel/internal/outside"
	"reel/internal/parse"
	"reel/internal/probe"
	"reel/internal/settings"
	"reel/internal/store"
)

// How often Reel looks again.
const (
	BetterWindow = 7 * 24 * time.Hour // after a file arrives, or after a subtitle under 100 was taken
	RetryEvery   = 12 * time.Hour     // inside that window
	RetryLater   = 7 * 24 * time.Hour // a language still missing after it
	clearlyBy    = 10                 // a better subtitle replaces the one there when it scores this much more
)

// Service fetches, chooses and fixes subtitles.
type Service struct {
	App      core.App
	Settings *settings.Service
	Clients  *outside.Clients
	Library  *library.Service
	Log      *slog.Logger
	Now      func() time.Time

	// OnFixed runs after a person chose a subtitle or saved a timing fix for a file, so an open subtitle problem
	// on it can close. The coordinator wires it to the problems area (stream C). May be nil.
	OnFixed func(fileID string)
	// OpenProblems answers the files with an open subtitle problem and its one-line summary, for the Problems
	// filter of the missing list. Wired with the problems area; nil means none.
	OpenProblems func() map[string]string

	mu      sync.Mutex
	status  map[string]siteStatus // the last outcome per site
	cache   map[string]cached     // the last candidates per file and language, for Use and Preview
	running bool                  // a "Search all now" is under way
}

type siteStatus struct {
	kind string // "", "refused", "down", "limit", "unreadable"
	at   time.Time
}

type cached struct {
	at   time.Time
	list []Scored
}

// New returns the service.
func New(app core.App, svc *settings.Service, clients *outside.Clients, lib *library.Service) *Service {
	return &Service{App: app, Settings: svc, Clients: clients, Library: lib, Log: app.Logger(), Now: time.Now,
		status: map[string]siteStatus{}, cache: map[string]cached{}}
}

func (s *Service) now() time.Time { return s.Now().UTC() }

// fixed calls the OnFixed hook: the one place a fix by a person is announced.
func (s *Service) fixed(fileID string) {
	if s.OnFixed != nil {
		s.OnFixed(fileID)
	}
}

// Row is one file's state for one wanted language (a subtitle_wants row).
type Row struct {
	ID          string `db:"id" json:"id"`
	FileID      string `db:"file_id" json:"file_id"`
	TitleID     string `db:"title_id" json:"title_id"`
	Lang        string `db:"lang" json:"lang"`
	State       string `db:"state" json:"state"` // missing, below, ok
	Have        string `db:"have" json:"have"`   // embedded, disk, fetched, chosen, ""
	Score       int    `db:"score" json:"score"`
	Best        int    `db:"best" json:"best"`
	Site        string `db:"site" json:"site"`
	SiteID      string `db:"site_id" json:"site_id"`
	Path        string `db:"path" json:"-"`
	Reason      string `db:"reason" json:"reason"`
	Sites       int    `db:"sites" json:"sites"`
	SearchedAt  string `db:"searched_at" json:"searched_at"`
	NextAt      string `db:"next_at" json:"next_at"`
	BetterUntil string `db:"better_until" json:"better_until"`
	TakenAt     string `db:"taken_at" json:"taken_at"`
}

// fileCtx is a file with what scoring and naming need.
type fileCtx struct {
	file    store.File
	title   store.Title
	episode *store.Episode
	info    probe.Info
	video   Video
}

func (s *Service) load(fileID string) (*fileCtx, error) {
	f, err := store.GetFile(s.App.DB(), fileID)
	if err != nil {
		return nil, err
	}
	t, err := store.GetTitle(s.App.DB(), f.TitleID)
	if err != nil {
		return nil, err
	}
	// Read the subtitles beside the video again: someone may have put one there by hand.
	if _, err := s.Library.RefreshSidecars(f.ID); err == nil {
		if nf, err := store.GetFile(s.App.DB(), f.ID); err == nil {
			f = nf
		}
	}
	fc := &fileCtx{file: f, title: t}
	store.Decode(f.MediaInfo, &fc.info)
	if t.Kind == "series" {
		var ep store.Episode
		err := s.App.DB().Select("*").From("episodes").Where(dbx.HashExp{"file_id": f.ID}).OrderBy("season", "number").Limit(1).One(&ep)
		if err == nil {
			fc.episode = &ep
		}
	}
	release := f.ReleaseName
	if release == "" {
		release = baseName(f.Path)
	}
	v := Video{Kind: "film", Year: t.Year, ReleaseName: release}
	if fc.episode != nil {
		v.Kind, v.Season, v.Episode = "episode", fc.episode.Season, fc.episode.Number
	}
	if fc.info.Video != nil {
		v.FPS = fc.info.Video.FPS
	}
	v.Titles = append(v.Titles, t.Title, t.OriginalTitle)
	v.Titles = append(v.Titles, t.AliasList()...)
	if rt := parse.Parse(stripExt(baseName(release))).Title; rt != "" {
		v.Titles = append(v.Titles, rt)
	}
	fc.video = v
	return fc, nil
}

// kind is "film" or "episode" (a series file without an episode is scored as a film).
func (fc *fileCtx) kind() string { return fc.video.Kind }

// label names the file for people: "Severance S2 E7", or the film's title.
func (fc *fileCtx) label() string {
	if fc.episode != nil {
		return fmt.Sprintf("%s S%d E%d", fc.title.Title, fc.episode.Season, fc.episode.Number)
	}
	return fc.title.Title
}

// searchTitle is the name sites know the title by: the one in the release name when there is one (scene names are
// mostly English), else the original title when it is in Latin letters, else Reel's title.
func (fc *fileCtx) searchTitle() string {
	if rt := parse.Parse(stripExt(baseName(fc.video.ReleaseName))).Title; rt != "" {
		return rt
	}
	if o := fc.title.OriginalTitle; o != "" && latin(o) {
		return o
	}
	return fc.title.Title
}

func (s *Service) passMark(kind string) int {
	return PassMark(kind, s.Settings.Int("subtitles.pass_mark_film", PassFilm), s.Settings.Int("subtitles.pass_mark_episode", PassEpisode))
}

// wanted is the languages the household wants subtitles in for a title, in order: not the language people hear.
func (s *Service) wanted(t store.Title) []string {
	var out []string
	for _, l := range s.Settings.Strings("subtitles.languages", []string{"en"}) {
		if l != "" && l != t.OriginalLanguage {
			out = append(out, l)
		}
	}
	return out
}

// present says, per language, where a full (not forced) subtitle already is: "embedded" (a text track in the file),
// or the sidecar's source ("disk", "download", a site's name, "chosen"). Picture tracks (PGS) do not count.
func present(fc *fileCtx) (map[string]string, map[string]bool) {
	have := map[string]string{}
	pictures := map[string]bool{}
	for _, sc := range fc.file.SidecarList() {
		if !sc.Forced && sc.Language != "" {
			have[sc.Language] = sc.Source
		}
	}
	for _, sub := range fc.info.Subtitles {
		if sub.Forced || sub.Language == "" {
			continue
		}
		if !sub.TextBased {
			pictures[sub.Language] = true
			continue
		}
		if _, ok := have[sub.Language]; !ok {
			have[sub.Language] = "embedded"
		}
	}
	return have, pictures
}

func haveKind(source string) string {
	switch source {
	case "embedded", "chosen":
		return source
	case "opensubtitles", "podnapisi", "gestdown":
		return "fetched"
	}
	return "disk"
}

func (s *Service) rows(fileID string) ([]Row, error) {
	var out []Row
	err := s.App.DB().Select("*").From("subtitle_wants").Where(dbx.HashExp{"file_id": fileID}).All(&out)
	return out, err
}

// sync brings a file's rows in line with the wanted languages and what is on disk, and answers them in the order
// of the wanted languages. New rows for a missing language are due for a search at once.
func (s *Service) sync(fc *fileCtx) ([]Row, error) {
	existing, err := s.rows(fc.file.ID)
	if err != nil {
		return nil, err
	}
	byLang := map[string]Row{}
	for _, r := range existing {
		byLang[r.Lang] = r
	}
	have, pictures := present(fc)
	now := s.now()
	wanted := s.wanted(fc.title)
	keep := map[string]bool{}
	var out []Row
	for _, lang := range wanted {
		keep[lang] = true
		r, ok := byLang[lang]
		src, there := have[lang]
		switch {
		case !ok:
			r = Row{FileID: fc.file.ID, TitleID: fc.title.ID, Lang: lang, State: "missing"}
			if there {
				r.State, r.Have = "ok", haveKind(src)
				r.Reason = haveReason(r.Have, lang)
			} else {
				r.NextAt = store.Stamp(now)
				if pictures[lang] {
					r.Reason = langName(lang) + " is in the file only as pictures, which players cannot show."
				}
			}
			id, err := store.Insert(s.App.DB(), "subtitle_wants", rowParams(r))
			if err != nil {
				return nil, err
			}
			r.ID = id
		case r.State != "ok" && there:
			// Someone put a subtitle beside the file (or a rescan found one).
			r.State, r.Have, r.NextAt, r.Reason = "ok", haveKind(src), "", haveReason(haveKind(src), lang)
			if err := s.saveRow(r); err != nil {
				return nil, err
			}
		case r.State == "ok" && !there:
			// The subtitle is gone from disk.
			r.State, r.Have, r.Score, r.Path, r.NextAt, r.Reason = "missing", "", 0, "", store.Stamp(now), ""
			if err := s.saveRow(r); err != nil {
				return nil, err
			}
		}
		out = append(out, r)
	}
	for _, r := range existing {
		if !keep[r.Lang] {
			_ = store.Exec(s.App.DB(), `DELETE FROM subtitle_wants WHERE id = {:id}`, dbx.Params{"id": r.ID})
		}
	}
	return out, nil
}

func haveReason(have, lang string) string {
	switch have {
	case "embedded":
		return langName(lang) + " is in the file."
	case "disk":
		return langName(lang) + " is beside the file."
	}
	return ""
}

func rowParams(r Row) dbx.Params {
	return dbx.Params{
		"file_id": r.FileID, "title_id": r.TitleID, "lang": r.Lang, "state": r.State, "have": r.Have, "score": r.Score,
		"best": r.Best, "site": r.Site, "site_id": r.SiteID, "path": r.Path, "reason": r.Reason, "sites": r.Sites,
		"searched_at": r.SearchedAt, "next_at": r.NextAt, "better_until": r.BetterUntil, "taken_at": r.TakenAt,
	}
}

func (s *Service) saveRow(r Row) error {
	p := rowParams(r)
	delete(p, "file_id")
	delete(p, "lang")
	return store.Update(s.App.DB(), "subtitle_wants", r.ID, p)
}

// next is when a row is searched again ("" for never): every 12 hours inside the window (7 days after the file
// arrived, or after a subtitle under 100 was taken), weekly for a language still missing after it, never for a
// subtitle that is there unless Reel took it and it may still improve.
func next(r Row, arrived, now time.Time) string {
	window := arrived.Add(BetterWindow)
	if bu := store.ParseStamp(r.BetterUntil); bu.After(window) {
		window = bu
	}
	if r.State == "ok" {
		if r.Have == "fetched" && r.Score < 100 && now.Before(store.ParseStamp(r.BetterUntil)) {
			return store.Stamp(now.Add(RetryEvery))
		}
		return ""
	}
	if now.Before(window) {
		return store.Stamp(now.Add(RetryEvery))
	}
	return store.Stamp(now.Add(RetryLater))
}

// Sites ---------------------------------------------------------------------------------------------------------

// Site is one subtitle site as Settings and Activity show it.
type Site struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Films    bool   `json:"films"`
	Series   bool   `json:"series"`
	NeedsKey bool   `json:"needs_key"`
	Enabled  bool   `json:"enabled"`
	// State: off, no_key (needs one, has none), key_set, key_refused, no_key_needed, not_answering, limit.
	State string `json:"state"`
	Note  string `json:"note"`
}

var siteList = []Site{
	{ID: "opensubtitles", Name: "OpenSubtitles", Films: true, Series: true, NeedsKey: true,
		Note: "Films and series, matched by the file's hash. Needs an API key and an account; a free account has a daily download limit."},
	{ID: "podnapisi", Name: "Podnapisi", Films: true, Series: true,
		Note: "Films and series, many in Dutch. No key needed."},
	{ID: "gestdown", Name: "Gestdown", Series: true,
		Note: "Series only: Addic7ed's subtitles. No key needed."},
}

func siteName(id string) string {
	for _, x := range siteList {
		if x.ID == id {
			return x.Name
		}
	}
	return id
}

func (s *Service) enabled(id string) bool {
	return s.Settings.Bool("subtitles.sites."+id, true)
}

// Sites lists the sites with their state.
func (s *Service) Sites() []Site {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Site, 0, len(siteList))
	for _, x := range siteList {
		x.Enabled = s.enabled(x.ID)
		st := s.status[x.ID]
		recent := !st.at.IsZero() && s.now().Sub(st.at) < 24*time.Hour
		switch {
		case !x.Enabled:
			x.State = "off"
		case x.NeedsKey && !s.openSubsSetUp():
			x.State = "no_key"
		case recent && st.kind == "refused" && x.NeedsKey:
			x.State = "key_refused"
		case recent && st.kind == "limit":
			x.State = "limit"
		case recent && (st.kind == "down" || st.kind == "refused" || st.kind == "unreadable"):
			x.State = "not_answering"
		case x.NeedsKey:
			x.State = "key_set"
		default:
			x.State = "no_key_needed"
		}
		out = append(out, x)
	}
	return out
}

func (s *Service) openSubsSetUp() bool {
	_, err := s.Clients.OpenSubtitles()
	return err == nil
}

// note records how a call to a site went.
func (s *Service) note(site, kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if kind == "" {
		// A success clears a failure, but a download limit lasts until it resets.
		if st := s.status[site]; st.kind == "limit" && s.now().Sub(st.at) < 24*time.Hour && s.now().YearDay() == st.at.YearDay() {
			return
		}
		delete(s.status, site)
		return
	}
	s.status[site] = siteStatus{kind: kind, at: s.now()}
}

func (s *Service) limited(site string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status[site]
	return st.kind == "limit" && s.now().YearDay() == st.at.YearDay() && s.now().Sub(st.at) < 24*time.Hour
}

// Helpers -------------------------------------------------------------------------------------------------------

// ErrNoSite means no subtitle site is on (or set up) for this file.
var ErrNoSite = errors.New("No subtitle site is on for this. Turn one on in Settings › Subtitles.")

func (s *Service) inLibrary(path string) bool {
	return naming.Within(s.Library.Root("series"), path) || naming.Within(s.Library.Root("film"), path)
}

func baseName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

func latin(s string) bool {
	for _, r := range s {
		if r > 0x24F {
			return false
		}
	}
	return true
}

var langNames = map[string]string{"nl": "Dutch", "en": "English", "de": "German", "fr": "French", "es": "Spanish", "it": "Italian",
	"ja": "Japanese", "ko": "Korean", "sv": "Swedish", "da": "Danish", "no": "Norwegian", "fi": "Finnish", "pt": "Portuguese",
	"pl": "Polish", "ru": "Russian", "zh": "Chinese", "tr": "Turkish", "ar": "Arabic"}

func langName(code string) string {
	if n, ok := langNames[code]; ok {
		return n
	}
	return strings.ToUpper(code)
}
