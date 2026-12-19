// @file service.go
// @description Acquire: finding releases on the Newznab indexers, deciding which one to take (internal/decide), sending it to SABnzbd, following the download and importing it (internal/library). Indexers and quality profiles are kept here too.
// Used by: internal/server (wiring and routes), internal/jobs (RSS sync, download watch, missing search).
//
// Rules it holds:
//   - Indexer keys are sealed with SECRET_KEY and never leave the server; the API shows whether one is set.
//   - Each indexer's daily API and grab limits are counted here, per UTC day, and respected before every call.
//   - A failed release is blocklisted and the next best is tried, at most acquire.max_tries times in a week for the
//     same episodes or film; after that the title shows "Needs you" in Activity.
//   - Only one grab is in flight for an episode or film at a time.
package acquire

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"reel/internal/config"
	"reel/internal/decide"
	"reel/internal/library"
	"reel/internal/logbook"
	"reel/internal/newznab"
	"reel/internal/outside"
	"reel/internal/settings"
	"reel/internal/store"
)

// Service is acquire.
type Service struct {
	App       core.App
	Settings  *settings.Service
	Clients   *outside.Clients
	Library   *library.Service
	SecretKey string
	Log       *slog.Logger
	Now       func() time.Time

	releases releaseCache

	mu        sync.Mutex
	searching map[string]bool // title ids with a search running
	syncMu    sync.Mutex      // one download sync at a time
	rssMu     sync.Mutex
}

// New returns the acquire service.
func New(app core.App, svc *settings.Service, clients *outside.Clients, lib *library.Service, secretKey string) *Service {
	return &Service{
		App: app, Settings: svc, Clients: clients, Library: lib, SecretKey: secretKey, Log: app.Logger(),
		Now: time.Now, searching: map[string]bool{}, releases: releaseCache{items: map[string]cachedRelease{}},
	}
}

// ErrInvalid marks a request acquire refuses; the message is safe to show.
var ErrInvalid = errors.New("invalid")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

func (s *Service) now() time.Time { return s.Now().UTC() }

func (s *Service) today() string { return s.now().Format(store.DateLayout) }

// IndexerRow is an indexers row.
type IndexerRow struct {
	ID             string        `db:"id" json:"id"`
	Name           string        `db:"name" json:"name"`
	URL            string        `db:"url" json:"url"`
	APIPath        string        `db:"api_path" json:"api_path"`
	APIKey         string        `db:"api_key" json:"-"`
	SeriesCats     types.JSONRaw `db:"series_cats" json:"series_cats"`
	FilmCats       types.JSONRaw `db:"film_cats" json:"film_cats"`
	Caps           types.JSONRaw `db:"caps" json:"caps"`
	Priority       int           `db:"priority" json:"priority"`
	Enabled        bool          `db:"enabled" json:"enabled"`
	DailyAPILimit  int           `db:"daily_api_limit" json:"daily_api_limit"`
	DailyGrabLimit int           `db:"daily_grab_limit" json:"daily_grab_limit"`
	FailingSince   string        `db:"failing_since" json:"failing_since"`
	LastError      string        `db:"last_error" json:"last_error"`
	DisabledUntil  string        `db:"disabled_until" json:"disabled_until"`
	RSSSeenAt      string        `db:"rss_seen_at" json:"rss_seen_at"`
}

// client turns a row into the newznab value, opening the key.
func (s *Service) client(r IndexerRow) newznab.Indexer {
	key := ""
	if r.APIKey != "" {
		if plain, err := config.Secrets.Open(r.APIKey, s.SecretKey); err == nil {
			key = plain
		} else {
			s.Log.Warn("an indexer key cannot be opened (SECRET_KEY changed?)", "indexer", r.Name)
		}
	}
	ix := newznab.Indexer{ID: r.ID, Name: r.Name, URL: r.URL, APIPath: r.APIPath, APIKey: key}
	store.Decode(r.SeriesCats, &ix.SeriesCats)
	store.Decode(r.FilmCats, &ix.FilmCats)
	if len(ix.SeriesCats) == 0 {
		ix.SeriesCats = []int{5000}
	}
	if len(ix.FilmCats) == 0 {
		ix.FilmCats = []int{2000}
	}
	return ix
}

func (s *Service) caps(r IndexerRow) newznab.Caps {
	var c newznab.Caps
	store.Decode(r.Caps, &c)
	return c
}

// indexers lists indexers; usable leaves out disabled ones, ones backing off and ones at their daily API limit.
func (s *Service) indexers(usable bool) ([]IndexerRow, error) {
	var rows []IndexerRow
	if err := s.App.DB().Select("*").From("indexers").OrderBy("priority", "name").All(&rows); err != nil {
		return nil, fmt.Errorf("list indexers: %w", err)
	}
	if !usable {
		return rows, nil
	}
	now := store.Stamp(s.now())
	out := rows[:0]
	for _, r := range rows {
		if !r.Enabled || (r.DisabledUntil != "" && r.DisabledUntil > now) {
			continue
		}
		if r.DailyAPILimit > 0 && s.usage(r.ID).API >= r.DailyAPILimit {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// Usage is an indexer's use today.
type Usage struct {
	API   int `db:"api" json:"api"`
	Grabs int `db:"grabs" json:"grabs"`
}

func (s *Service) usage(indexerID string) Usage {
	var u Usage
	_ = s.App.DB().NewQuery(`SELECT api, grabs FROM indexer_usage WHERE indexer_id = {:i} AND day = {:d}`).
		Bind(dbx.Params{"i": indexerID, "d": s.today()}).One(&u)
	return u
}

func (s *Service) count(indexerID, column string) {
	day := s.today()
	db := s.App.DB()
	res, err := db.NewQuery(`UPDATE indexer_usage SET ` + column + ` = ` + column + ` + 1 WHERE indexer_id = {:i} AND day = {:d}`).
		Bind(dbx.Params{"i": indexerID, "d": day}).Execute()
	if err == nil {
		if n, _ := res.RowsAffected(); n > 0 {
			return
		}
	}
	cols := dbx.Params{"indexer_id": indexerID, "day": day, "api": 0, "grabs": 0}
	cols[column] = 1
	_, _ = store.Insert(db, "indexer_usage", cols)
}

// noteResult records an indexer call's outcome: errors back the indexer off (15 min, then 1, 3, 12 and 24 hours),
// a success clears it.
func (s *Service) noteResult(r IndexerRow, err error) {
	db := s.App.DB()
	if err == nil {
		if r.FailingSince != "" || r.LastError != "" {
			_ = store.Update(db, "indexers", r.ID, dbx.Params{"failing_since": "", "last_error": "", "disabled_until": ""})
		}
		return
	}
	now := s.now()
	since := store.ParseStamp(r.FailingSince)
	if since.IsZero() {
		since = now
	}
	backoff := 15 * time.Minute
	switch age := now.Sub(since); {
	case age > 24*time.Hour:
		backoff = 24 * time.Hour
	case age > 6*time.Hour:
		backoff = 12 * time.Hour
	case age > time.Hour:
		backoff = 3 * time.Hour
	case age > 15*time.Minute:
		backoff = time.Hour
	}
	if newznab.IsLimit(err) {
		// Limits reset at the indexer's day boundary; try again in a few hours.
		backoff = 3 * time.Hour
	}
	_ = store.Update(db, "indexers", r.ID, dbx.Params{
		"failing_since": store.Stamp(since), "last_error": indexerMessage(err), "disabled_until": store.Stamp(now.Add(backoff)),
	})
	logbook.Warn(logbook.Indexers, fmt.Sprintf("%s: %s. Resting until %s.", r.Name, strings.TrimSuffix(indexerMessage(err), "."), now.Add(backoff).Local().Format("15:04")),
		"error", newznab.Redact(err.Error()), "resting", backoff)
}

// indexerMessage is a plain sentence for an indexer error.
func indexerMessage(err error) string {
	switch {
	case newznab.IsAuth(err):
		return "The API key was refused. Check it in the indexer's settings."
	case newznab.IsLimit(err):
		return "The indexer's daily limit is reached."
	case newznab.IsDisabled(err):
		return "The indexer has turned its API off for this account."
	}
	return newznab.Redact(err.Error())
}

// ProfileRow is a profiles row.
type ProfileRow struct {
	ID            string        `db:"id" json:"id"`
	Name          string        `db:"name" json:"name"`
	Slug          string        `db:"slug" json:"slug"`
	Qualities     types.JSONRaw `db:"qualities" json:"qualities"`
	Cutoff        string        `db:"cutoff" json:"cutoff"`
	Sizes         types.JSONRaw `db:"sizes" json:"sizes"`
	Required      types.JSONRaw `db:"required" json:"required"`
	Blocked       types.JSONRaw `db:"blocked" json:"blocked"`
	Languages     types.JSONRaw `db:"languages" json:"languages"`
	Preferred     types.JSONRaw `db:"preferred" json:"preferred"`
	Upgrades      bool          `db:"upgrades" json:"upgrades"`
	MinAgeMinutes int           `db:"min_age_minutes" json:"min_age_minutes"`
	IsDefault     bool          `db:"is_default" json:"is_default"`
	Codec         string        `db:"codec" json:"codec"`
}

// Profile turns a row into a decide.Profile.
func (r ProfileRow) Profile() decide.Profile {
	p := decide.Profile{ID: r.ID, Name: r.Name, Cutoff: r.Cutoff, Upgrades: r.Upgrades, MinAge: time.Duration(r.MinAgeMinutes) * time.Minute, Codec: decide.NormalCodec(r.Codec)}
	store.Decode(r.Qualities, &p.Qualities)
	store.Decode(r.Sizes, &p.Sizes)
	store.Decode(r.Required, &p.Required)
	store.Decode(r.Blocked, &p.Blocked)
	store.Decode(r.Languages, &p.Languages)
	store.Decode(r.Preferred, &p.Preferred)
	return p
}

func profileColumns(p decide.Profile) dbx.Params {
	if p.Sizes == nil {
		p.Sizes = map[string]decide.SizeLimit{}
	}
	nn := func(s []string) []string {
		if s == nil {
			return []string{}
		}
		return s
	}
	pref := p.Preferred
	if pref == nil {
		pref = []decide.Pref{}
	}
	return dbx.Params{
		"name": p.Name, "qualities": store.JSON(nn(p.Qualities)), "cutoff": p.Cutoff, "sizes": store.JSON(p.Sizes),
		"required": store.JSON(nn(p.Required)), "blocked": store.JSON(nn(p.Blocked)), "languages": store.JSON(nn(p.Languages)),
		"preferred": store.JSON(pref), "upgrades": p.Upgrades, "min_age_minutes": int(p.MinAge / time.Minute),
		"codec": decide.NormalCodec(p.Codec),
	}
}

// SeedProfiles adds the default profiles when there are none.
func (s *Service) SeedProfiles() error {
	var n int
	if err := s.App.DB().NewQuery(`SELECT COUNT(*) FROM profiles`).Row(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	for i, p := range decide.DefaultProfiles() {
		cols := profileColumns(p)
		cols["slug"] = p.ID
		cols["is_default"] = i == 0
		if _, err := store.Insert(s.App.DB(), "profiles", cols); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) profileFor(t store.Title) decide.Profile {
	var r ProfileRow
	err := s.App.DB().Select("*").From("profiles").Where(dbx.HashExp{"id": t.ProfileID}).One(&r)
	if err != nil {
		_ = s.App.DB().NewQuery(`SELECT * FROM profiles ORDER BY is_default DESC, name LIMIT 1`).One(&r)
	}
	return r.Profile()
}

func (s *Service) blocklisted(titleID string) func(guid, name string) bool {
	type row struct {
		GUID string `db:"guid"`
		Name string `db:"release_name"`
	}
	var rows []row
	_ = s.App.DB().NewQuery(`SELECT guid, release_name FROM blocklist WHERE title_id = {:t} OR title_id = ''`).Bind(dbx.Params{"t": titleID}).All(&rows)
	guids, names := map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		if r.GUID != "" {
			guids[r.GUID] = true
		}
		names[r.Name] = true
	}
	return func(guid, name string) bool { return (guid != "" && guids[guid]) || names[name] }
}

// turnedDown are the fingerprints of the releases turned down for a title, for decide's same-release check.
func (s *Service) turnedDown(titleID string) []decide.Fingerprint {
	var raws []string
	_ = s.App.DB().NewQuery(`SELECT fingerprint FROM blocklist WHERE (title_id = {:t} OR title_id = '') AND fingerprint != '' AND fingerprint != 'null'`).
		Bind(dbx.Params{"t": titleID}).Column(&raws)
	var out []decide.Fingerprint
	for _, raw := range raws {
		var f decide.Fingerprint
		store.Decode([]byte(raw), &f)
		if f.Usable() {
			out = append(out, f)
		}
	}
	return out
}

// BlocklistFingerprint blocklists a release by what it is, so the same release under another name is skipped too.
// The same fingerprint is not stored twice.
func (s *Service) BlocklistFingerprint(titleID, name, reason string, f decide.Fingerprint) {
	if !f.Usable() {
		return
	}
	js := store.JSON(f)
	var n int
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM blocklist WHERE title_id = {:t} AND fingerprint = {:f}`).
		Bind(dbx.Params{"t": titleID, "f": js}).Row(&n)
	if n > 0 {
		return
	}
	_, _ = store.Insert(s.App.DB(), "blocklist", dbx.Params{
		"title_id": titleID, "release_name": name, "reason": reason, "at": store.Now(), "fingerprint": js,
	})
}

// Blocklist adds a release to the blocklist.
func (s *Service) Blocklist(titleID, guid, name, indexer, reason string) {
	_, _ = store.Insert(s.App.DB(), "blocklist", dbx.Params{
		"title_id": titleID, "guid": guid, "release_name": name, "indexer_name": indexer, "reason": reason, "at": store.Now(),
	})
}

// Start runs work that must happen when the server starts.
func (s *Service) Start() error { return s.SeedProfiles() }

// startSearch runs fn for a title unless a search for it is running.
func (s *Service) startSearch(titleID string, fn func(ctx context.Context)) bool {
	s.mu.Lock()
	if s.searching[titleID] {
		s.mu.Unlock()
		return false
	}
	s.searching[titleID] = true
	s.mu.Unlock()
	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.searching, titleID)
			s.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		fn(ctx)
	}()
	return true
}

// Searching reports whether a search runs for a title.
func (s *Service) Searching(titleID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.searching[titleID]
}
