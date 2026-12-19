// @file problems.go
// @description Problems: someone in the household reports that a file in the library is broken (picture, sound,
// subtitles, won't play, other), from the player or a title page, and the household follows it to a fix. "Turn this
// release down and find another" blocklists the file's release and searches for another while the file stays on
// disk; the importer replacing that file closes the problem by itself.
// Used by: routes.go, internal/server (wiring; the library's OnReplaced hook calls FileReplaced).
// Adapted from HolyArrs (AGPL-3.0), app/backend/internal/requests/reports.go: the kinds, the note limit, one open
// report per file and kind; without its roles (anyone may report, fix and reopen).
//
// States: open → replacing (Replace) → fixed (the replacement is imported, or Mark fixed); open → fixed (Mark
// fixed); fixed → open (Reopen). A file being replaced counts as wanted in internal/acquire until it is replaced.
package problems

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"reel/internal/decide"
	"reel/internal/store"
)

// Finder is what a replacement needs from acquire: the blocklist and a search in the background.
type Finder interface {
	Blocklist(titleID, guid, name, indexer, reason string)
	BlocklistFingerprint(titleID, name, reason string, f decide.Fingerprint)
	SearchInBackground(titleID string, episodeIDs []string, trigger string) bool
}

// Service holds the problems.
type Service struct {
	App    core.App
	Finder Finder
	Log    *slog.Logger
	Now    func() time.Time
}

// New returns the problems service.
func New(app core.App, finder Finder) *Service {
	return &Service{App: app, Finder: finder, Log: app.Logger(), Now: time.Now}
}

func (s *Service) stamp() string { return store.Stamp(s.Now().UTC()) }

// Errors the routes turn into answers; their text is safe to show.
var (
	ErrInvalid = errors.New("invalid")
	// ErrAlready means the same problem with the same file is open; the household sees it in Activity › Problems.
	ErrAlready = errors.New("this problem with this file is already reported; it is in Activity › Problems")
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Kind is a kind of problem with the details a person can pick.
type Kind struct {
	ID      string
	Label   string
	Details map[string]string // detail id → its words in a label ("wrong language")
	// Action is what "Then" defaults to.
	Action string
}

// Kinds are the problems a person can report; the app's form (components/problems/kinds.ts) shows the same.
var Kinds = map[string]Kind{
	"picture":   {ID: "picture", Label: "Picture", Action: "replace", Details: map[string]string{"blocky": "blocky", "wrong_shape": "wrong shape"}},
	"sound":     {ID: "sound", Label: "Sound", Action: "replace", Details: map[string]string{"wrong_language": "wrong language", "out_of_sync": "out of sync", "no_sound": "no sound", "too_quiet": "too quiet"}},
	"subtitles": {ID: "subtitles", Label: "Subtitles", Action: "subtitles", Details: map[string]string{"missing": "missing", "wrong": "wrong ones", "off": "out of sync"}},
	"playback":  {ID: "playback", Label: "Won't play", Action: "replace", Details: map[string]string{"stops": "stops partway", "wont_start": "never starts"}},
	"other":     {ID: "other", Label: "Other", Action: "tell", Details: map[string]string{}},
}

// Label is a problem's chip: "Sound: wrong language", or the kind alone.
func Label(kind, detail string) string {
	k, ok := Kinds[kind]
	if !ok {
		return kind
	}
	if d := k.Details[detail]; d != "" {
		return k.Label + ": " + d
	}
	return k.Label
}

const (
	maxNote    = 500
	maxContext = 16 << 10
)

// Input is a report as the app sends it. TitleID and Kind are needed; the file is the episode's or the film's when
// FileID is empty.
type Input struct {
	TitleID   string          `json:"title_id"`
	EpisodeID string          `json:"episode_id"`
	FileID    string          `json:"file_id"`
	Kind      string          `json:"kind"`
	Detail    string          `json:"detail"`
	Note      string          `json:"note"`
	Source    string          `json:"source"`
	Action    string          `json:"action"`
	Context   json.RawMessage `json:"context"`
}

// Row is a problems row.
type Row struct {
	ID          string        `db:"id"`
	TitleID     string        `db:"title_id"`
	EpisodeID   string        `db:"episode_id"`
	FileID      string        `db:"file_id"`
	Kind        string        `db:"kind"`
	Detail      string        `db:"detail"`
	Note        string        `db:"note"`
	Reporter    string        `db:"reporter"`
	Source      string        `db:"source"`
	Context     types.JSONRaw `db:"context"`
	Action      string        `db:"action"`
	State       string        `db:"state"`
	Resolution  string        `db:"resolution"`
	ReleaseName string        `db:"release_name"`
	ReplaceAt   string        `db:"replace_at"`
	FixedBy     string        `db:"fixed_by"`
	CreatedAt   string        `db:"created_at"`
	UpdatedAt   string        `db:"updated_at"`
	FixedAt     string        `db:"fixed_at"`
}

func (s *Service) get(id string) (Row, error) {
	var r Row
	if err := s.App.DB().Select("*").From("problems").Where(dbx.HashExp{"id": id}).One(&r); err != nil {
		return r, store.ErrNotFound
	}
	return r, nil
}

// fileFor finds the file a report is about and checks that it belongs to the title (and episode).
func (s *Service) fileFor(t store.Title, in *Input) (store.File, error) {
	db := s.App.DB()
	if t.Kind == "series" {
		if in.EpisodeID == "" {
			return store.File{}, invalid("choose the episode the problem is in")
		}
		e, err := store.GetEpisode(db, in.EpisodeID)
		if err != nil || e.TitleID != t.ID {
			return store.File{}, invalid("that episode is not part of %s", t.Title)
		}
		if in.FileID == "" {
			in.FileID = e.FileID
		}
	} else {
		in.EpisodeID = ""
		if in.FileID == "" {
			if f, err := store.FilmFile(db, t.ID); err == nil {
				in.FileID = f.ID
			}
		}
	}
	if in.FileID == "" {
		return store.File{}, invalid("there is no file to report a problem with yet")
	}
	f, err := store.GetFile(db, in.FileID)
	if err != nil || f.TitleID != t.ID {
		return store.File{}, invalid("that file is not in the library any more")
	}
	return f, nil
}

// Report records a problem by a person (their user id) and, when they chose so, turns the release down at once.
func (s *Service) Report(in Input, by string) (Row, error) {
	in.Kind = strings.TrimSpace(in.Kind)
	k, ok := Kinds[in.Kind]
	if !ok {
		return Row{}, invalid("kind must be picture, sound, subtitles, playback or other")
	}
	in.Detail = strings.TrimSpace(in.Detail)
	if _, ok := k.Details[in.Detail]; in.Detail != "" && !ok {
		return Row{}, invalid("%q is not a detail of %s", in.Detail, strings.ToLower(k.Label))
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > maxNote {
		return Row{}, invalid("the note can be at most %d characters", maxNote)
	}
	switch in.Source {
	case "":
		in.Source = "title"
	case "player", "title":
	default:
		return Row{}, invalid("source must be player or title")
	}
	switch in.Action {
	case "":
		in.Action = k.Action
	case "replace", "tell", "subtitles":
	default:
		return Row{}, invalid("then must be replace, tell or subtitles")
	}
	if in.Action == "subtitles" && in.Kind != "subtitles" {
		in.Action = "tell"
	}
	ctx := map[string]any{}
	if len(in.Context) > 0 && string(in.Context) != "null" {
		if len(in.Context) > maxContext {
			return Row{}, invalid("what the player knew is too long to keep")
		}
		if err := json.Unmarshal(in.Context, &ctx); err != nil {
			return Row{}, invalid("context must be a JSON object")
		}
	}
	db := s.App.DB()
	t, err := store.GetTitle(db, in.TitleID)
	if err != nil {
		return Row{}, store.ErrNotFound
	}
	f, err := s.fileFor(t, &in)
	if err != nil {
		return Row{}, err
	}
	var dup int
	_ = db.NewQuery(`SELECT COUNT(*) FROM problems WHERE file_id = {:f} AND kind = {:k} AND state != 'fixed'`).
		Bind(dbx.Params{"f": f.ID, "k": in.Kind}).Row(&dup)
	if dup > 0 {
		return Row{}, ErrAlready
	}
	facts := FactsOf(f, t)
	ctx["server"] = facts
	now := s.stamp()
	id, err := store.Insert(db, "problems", dbx.Params{
		"title_id": t.ID, "episode_id": in.EpisodeID, "file_id": f.ID, "kind": in.Kind, "detail": in.Detail,
		"note": in.Note, "reporter": by, "source": in.Source, "context": store.JSON(ctx), "action": in.Action,
		"state": "open", "release_name": facts.Release, "created_at": now, "updated_at": now,
	})
	if err != nil {
		return Row{}, err
	}
	_ = store.Record(db, t.ID, nonEmpty(in.EpisodeID), "reported",
		fmt.Sprintf("%s reported a problem with %s: %s", s.personName(by), s.what(t, in.EpisodeID), strings.ToLower(Label(in.Kind, in.Detail))),
		map[string]any{"problem": id, "kind": in.Kind, "detail": in.Detail, "release": facts.Release})
	if in.Action == "replace" {
		return s.Replace(id)
	}
	return s.get(id)
}

func nonEmpty(id string) []string {
	if id == "" {
		return nil
	}
	return []string{id}
}

// what names the title or episode: "Severance S02E07".
func (s *Service) what(t store.Title, episodeID string) string {
	if episodeID == "" {
		return t.Title
	}
	if e, err := store.GetEpisode(s.App.DB(), episodeID); err == nil {
		return t.Title + " " + e.Code()
	}
	return t.Title
}

// personName is how the household knows someone: their name, else the part of the address before the @.
func (s *Service) personName(id string) string {
	if id == "" {
		return "Someone"
	}
	var u struct {
		Name  string `db:"name"`
		Email string `db:"email"`
	}
	if err := s.App.DB().NewQuery(`SELECT name, email FROM users WHERE id = {:id}`).Bind(dbx.Params{"id": id}).One(&u); err != nil {
		return "Someone"
	}
	if u.Name != "" {
		return u.Name
	}
	if at := strings.IndexByte(u.Email, '@'); at > 0 {
		return u.Email[:at]
	}
	return "Someone"
}

// reason is the blocklist's sentence for a turned-down release.
func reason(r Row, facts Facts) string {
	switch {
	case facts.Short != "" && (r.Kind == "sound" || r.Kind == "other"):
		return "Reported: " + facts.Short
	case r.Note != "":
		n := r.Note
		if utf8.RuneCountInString(n) > 120 {
			n = string([]rune(n)[:120]) + "…"
		}
		return "Reported: " + strings.TrimRight(n, ".") + "."
	}
	return "Reported: " + strings.ToLower(strings.Replace(Label(r.Kind, r.Detail), ": ", ", ", 1)) + "."
}

// Replace turns the problem's release down (the blocklist) and searches for another; the file stays until the new
// one is imported, which closes the problem (FileReplaced). Asking again while it is replacing searches again.
func (s *Service) Replace(id string) (Row, error) {
	r, err := s.get(id)
	if err != nil {
		return r, err
	}
	if r.State == "fixed" {
		return r, invalid("this problem is fixed; reopen it first")
	}
	db := s.App.DB()
	f, err := store.GetFile(db, r.FileID)
	if err != nil {
		return r, invalid("the file is not in the library any more, so there is nothing to replace")
	}
	t, err := store.GetTitle(db, r.TitleID)
	if err != nil {
		return r, store.ErrNotFound
	}
	facts := FactsOf(f, t)
	release := facts.Release
	var blocked int
	_ = db.NewQuery(`SELECT COUNT(*) FROM blocklist WHERE release_name = {:n} AND (title_id = {:t} OR title_id = '')`).
		Bind(dbx.Params{"n": release, "t": r.TitleID}).Row(&blocked)
	if blocked == 0 && s.Finder != nil {
		// The grab that brought the file names its indexer and GUID, so the same upload elsewhere is caught too.
		var g struct {
			GUID    string `db:"guid"`
			Indexer string `db:"indexer_name"`
		}
		_ = db.NewQuery(`SELECT guid, indexer_name FROM grabs WHERE title_id = {:t} AND release_name = {:n} ORDER BY grabbed_at DESC LIMIT 1`).
			Bind(dbx.Params{"t": r.TitleID, "n": release}).One(&g)
		s.Finder.Blocklist(r.TitleID, g.GUID, release, g.Indexer, reason(r, facts))
	}
	if s.Finder != nil {
		// The name may not be one the indexers use (a file the scan found), so the
		// release is also turned down by what it is: episodes or year, quality, codec, group and size.
		var rows []struct {
			Season int `db:"season"`
			Number int `db:"number"`
		}
		if t.Kind == "series" {
			_ = db.NewQuery(`SELECT season, number FROM episodes WHERE file_id = {:f} ORDER BY season, number`).Bind(dbx.Params{"f": f.ID}).All(&rows)
		}
		season, numbers := -1, []int(nil)
		for _, e := range rows {
			season = e.Season
			numbers = append(numbers, e.Number)
		}
		s.Finder.BlocklistFingerprint(r.TitleID, release, reason(r, facts), IdentityOf(f, release, season, numbers))
	}
	now := s.stamp()
	cols := dbx.Params{"state": "replacing", "action": "replace", "updated_at": now}
	if r.State != "replacing" || r.ReplaceAt == "" {
		cols["replace_at"] = now
	}
	if err := store.Update(db, "problems", r.ID, cols); err != nil {
		return r, err
	}
	if s.Finder != nil {
		var eps []string
		if t.Kind == "series" {
			_ = db.NewQuery(`SELECT id FROM episodes WHERE file_id = {:f} ORDER BY season, number`).Bind(dbx.Params{"f": f.ID}).Column(&eps)
		}
		s.Finder.SearchInBackground(r.TitleID, eps, "problem")
	}
	return s.get(id)
}

// SetState marks a problem fixed by a person, or reopens a fixed one. A reopened problem whose file was replaced
// since is about the file there now.
func (s *Service) SetState(id, state, by string) (Row, error) {
	r, err := s.get(id)
	if err != nil {
		return r, err
	}
	db := s.App.DB()
	now := s.stamp()
	switch state {
	case "fixed":
		if r.State == "fixed" {
			return r, nil
		}
		err = store.Update(db, "problems", r.ID, dbx.Params{
			"state": "fixed", "fixed_at": now, "fixed_by": by, "updated_at": now,
			"resolution": "Marked fixed by " + s.personName(by) + ".",
		})
	case "open":
		if r.State != "fixed" {
			return r, invalid("only a fixed problem can be reopened")
		}
		cols := dbx.Params{"state": "open", "fixed_at": "", "fixed_by": "", "resolution": "", "replace_at": "", "updated_at": now}
		if _, ferr := store.GetFile(db, r.FileID); ferr != nil {
			if t, terr := store.GetTitle(db, r.TitleID); terr == nil {
				in := Input{EpisodeID: r.EpisodeID}
				if f, ferr := s.fileFor(t, &in); ferr == nil {
					cols["file_id"], cols["release_name"] = f.ID, releaseOf(f)
				}
			}
		}
		if r.Action == "replace" {
			cols["action"] = Kinds[r.Kind].Action
			if cols["action"] == "replace" {
				cols["action"] = "tell"
			}
		}
		err = store.Update(db, "problems", r.ID, cols)
	default:
		return r, invalid("state must be fixed or open")
	}
	if err != nil {
		return r, err
	}
	return s.get(id)
}

// FileReplaced closes every open problem with one of the old files: the importer put file in their place.
func (s *Service) FileReplaced(oldFileIDs []string, file store.File) {
	if len(oldFileIDs) == 0 {
		return
	}
	ids := make([]any, len(oldFileIDs))
	for i, id := range oldFileIDs {
		ids[i] = id
	}
	now := s.stamp()
	_, err := s.App.DB().Update("problems", dbx.Params{
		"state": "fixed", "fixed_at": now, "fixed_by": "", "updated_at": now,
		"resolution": "Replaced by " + releaseOf(file) + ".",
	}, dbx.And(dbx.In("file_id", ids...), dbx.In("state", "open", "replacing"))).Execute()
	if err != nil {
		s.Log.Warn("closing problems of a replaced file", "error", err)
	}
}

// SubtitlesFixed closes the open subtitle problems of a file with a sentence ("Dutch subtitle from Podnapisi."):
// the subtitle tools call it when a person saves a fix.
func (s *Service) SubtitlesFixed(fileID, resolution, by string) {
	if resolution == "" {
		resolution = "The subtitles were fixed."
	}
	now := s.stamp()
	_, err := s.App.DB().Update("problems", dbx.Params{
		"state": "fixed", "fixed_at": now, "fixed_by": by, "updated_at": now, "resolution": resolution,
	}, dbx.And(dbx.HashExp{"file_id": fileID, "kind": "subtitles"}, dbx.In("state", "open", "replacing"))).Execute()
	if err != nil {
		s.Log.Warn("closing subtitle problems", "error", err)
	}
}

// OpenCount is the number of problems nobody has fixed yet.
func (s *Service) OpenCount() int {
	var n int
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM problems WHERE state IN ('open','replacing')`).Row(&n)
	return n
}

// OpenSubtitleProblems answers each file with an open subtitle problem and a one-line summary ("Subtitles: out of
// sync, reported by Sam"), for Activity › Subtitles' Problems filter.
func (s *Service) OpenSubtitleProblems() map[string]string {
	var rows []struct {
		FileID   string `db:"file_id"`
		Detail   string `db:"detail"`
		Reporter string `db:"reporter"`
	}
	_ = s.App.DB().NewQuery(`SELECT file_id, detail, reporter FROM problems WHERE kind = 'subtitles' AND state IN ('open','replacing') ORDER BY created_at`).All(&rows)
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.FileID] = fmt.Sprintf("%s, reported by %s", Label("subtitles", r.Detail), s.personName(r.Reporter))
	}
	return out
}
