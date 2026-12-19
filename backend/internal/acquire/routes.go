// @file routes.go
// @description The /v1 routes of acquire: indexers (admins), quality profiles (admins write, everyone reads), search and the interactive release panel, Activity (downloads in flight with their stall state, what needs a person, SABnzbd's state), the download and indexer statistics, removing, retrying and keeping grabs, and the blocklist.
// Used by: internal/server.
package acquire

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/config"
	"reel/internal/decide"
	"reel/internal/library"
	"reel/internal/newznab"
	"reel/internal/outside"
	"reel/internal/parse"
	"reel/internal/store"
)

// Register adds the acquire routes to the /v1 group.
func (s *Service) Register(g *router.RouterGroup[*core.RequestEvent]) {
	g.GET("/indexers", s.listIndexers)
	g.POST("/indexers", s.adminOnly(s.createIndexer))
	g.POST("/indexers/test", s.adminOnly(s.testNewIndexer))
	g.PATCH("/indexers/{id}", s.adminOnly(s.patchIndexer))
	g.DELETE("/indexers/{id}", s.adminOnly(s.deleteIndexer))
	g.POST("/indexers/{id}/test", s.adminOnly(s.testIndexer))
	g.GET("/profiles", s.listProfiles)
	g.GET("/qualities", s.listQualities)
	g.POST("/profiles", s.adminOnly(s.createProfile))
	g.PATCH("/profiles/{id}", s.adminOnly(s.patchProfile))
	g.DELETE("/profiles/{id}", s.adminOnly(s.deleteProfile))
	g.POST("/search", s.searchRoute)
	g.GET("/releases", s.releasesRoute)
	g.POST("/releases/grab", s.grabRoute)
	g.GET("/activity", s.activity)
	g.DELETE("/grabs/{id}", s.removeGrab)
	g.POST("/grabs/{id}/retry", s.retryGrab)
	g.POST("/grabs/{id}/dismiss", s.dismissGrab)
	g.POST("/grabs/{id}/keep-waiting", s.keepWaiting)
	g.GET("/downloads/leftovers", s.adminOnly(s.leftoversRoute))
	g.GET("/downloads/stats", s.adminOnly(s.statsRoute))
	g.POST("/downloads/leftovers/delete", s.adminOnly(s.deleteLeftoverRoute))
	g.GET("/blocklist", s.listBlocklist)
	g.DELETE("/blocklist/{id}", s.deleteBlocklist)
	g.POST("/services/sabnzbd/test", s.adminOnly(s.testSAB))
}

func (s *Service) adminOnly(h func(*core.RequestEvent) error) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		if !e.Auth.GetBool("admin") {
			return apierr.Forbidden(e, "Only an admin can change this.")
		}
		return h(e)
	}
}

func readJSON(e *core.RequestEvent, v any) error {
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 1<<20)).Decode(v); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	return nil
}

func fail(e *core.RequestEvent, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return apierr.NotFound(e, "Not found")
	case errors.Is(err, ErrInvalid):
		return apierr.BadRequest(e, strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
	case outside.IsNotSetUp(err):
		return apierr.Write(e, http.StatusConflict, err.Error())
	}
	return library.Fail(e, err)
}

// IndexerView is an indexer as the API shows it.
type IndexerView struct {
	IndexerRow
	HasKey bool   `json:"has_key"`
	Usage  Usage  `json:"usage"`
	Health string `json:"health"` // ok, failing, disabled
}

func (s *Service) view(r IndexerRow) IndexerView {
	v := IndexerView{IndexerRow: r, HasKey: r.APIKey != "", Usage: s.usage(r.ID), Health: "ok"}
	if !r.Enabled {
		v.Health = "disabled"
	} else if r.LastError != "" {
		v.Health = "failing"
	}
	return v
}

func (s *Service) listIndexers(e *core.RequestEvent) error {
	rows, err := s.indexers(false)
	if err != nil {
		return fail(e, err)
	}
	out := make([]IndexerView, 0, len(rows))
	for _, r := range rows {
		out = append(out, s.view(r))
	}
	return e.JSON(http.StatusOK, map[string]any{"indexers": out})
}

type indexerBody struct {
	Name           *string `json:"name"`
	URL            *string `json:"url"`
	APIPath        *string `json:"api_path"`
	APIKey         *string `json:"api_key"`
	SeriesCats     []int   `json:"series_cats"`
	FilmCats       []int   `json:"film_cats"`
	Priority       *int    `json:"priority"`
	Enabled        *bool   `json:"enabled"`
	DailyAPILimit  *int    `json:"daily_api_limit"`
	DailyGrabLimit *int    `json:"daily_grab_limit"`
}

func (b indexerBody) str(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// test reads an indexer's capabilities; it is how a new or changed indexer is checked before it is saved.
func (s *Service) probeIndexer(e *core.RequestEvent, ix newznab.Indexer) (newznab.Caps, error) {
	return s.Clients.Newznab().Caps(e.Request.Context(), ix)
}

func (s *Service) testNewIndexer(e *core.RequestEvent) error {
	var b indexerBody
	if err := readJSON(e, &b); err != nil {
		return err
	}
	caps, err := s.probeIndexer(e, newznab.Indexer{URL: b.str(b.URL), APIPath: b.str(b.APIPath), APIKey: b.str(b.APIKey)})
	if err != nil {
		return apierr.BadRequest(e, indexerMessage(err))
	}
	return e.JSON(http.StatusOK, map[string]any{"ok": true, "caps": caps})
}

func (s *Service) createIndexer(e *core.RequestEvent) error {
	var b indexerBody
	if err := readJSON(e, &b); err != nil {
		return err
	}
	name, url, key := b.str(b.Name), b.str(b.URL), b.str(b.APIKey)
	if name == "" || url == "" || key == "" {
		return apierr.BadRequest(e, "Name, address and API key are required.")
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return apierr.BadRequest(e, "The address must start with http:// or https://.")
	}
	caps, err := s.probeIndexer(e, newznab.Indexer{URL: url, APIPath: b.str(b.APIPath), APIKey: key})
	if err != nil {
		return apierr.BadRequest(e, "The indexer did not answer: "+indexerMessage(err))
	}
	sealed, err := config.Secrets.Seal(key, s.SecretKey)
	if err != nil {
		return fail(e, err)
	}
	cols := dbx.Params{
		"name": name, "url": url, "api_path": b.str(b.APIPath), "api_key": sealed, "caps": store.JSON(caps),
		"series_cats": store.JSON(orDefault(b.SeriesCats, []int{5000})), "film_cats": store.JSON(orDefault(b.FilmCats, []int{2000})),
		"priority": 25, "enabled": true,
	}
	if b.Priority != nil {
		cols["priority"] = *b.Priority
	}
	if b.DailyAPILimit != nil {
		cols["daily_api_limit"] = *b.DailyAPILimit
	}
	if b.DailyGrabLimit != nil {
		cols["daily_grab_limit"] = *b.DailyGrabLimit
	}
	id, err := store.Insert(s.App.DB(), "indexers", cols)
	if err != nil {
		return fail(e, err)
	}
	var r IndexerRow
	_ = s.App.DB().Select("*").From("indexers").Where(dbx.HashExp{"id": id}).One(&r)
	return e.JSON(http.StatusCreated, s.view(r))
}

func orDefault(v, def []int) []int {
	if len(v) == 0 {
		return def
	}
	return v
}

func (s *Service) indexerByID(id string) (IndexerRow, error) {
	var r IndexerRow
	if err := s.App.DB().Select("*").From("indexers").Where(dbx.HashExp{"id": id}).One(&r); err != nil {
		return r, store.ErrNotFound
	}
	return r, nil
}

func (s *Service) patchIndexer(e *core.RequestEvent) error {
	r, err := s.indexerByID(e.Request.PathValue("id"))
	if err != nil {
		return fail(e, err)
	}
	var b indexerBody
	if err := readJSON(e, &b); err != nil {
		return err
	}
	cols := dbx.Params{}
	if b.Name != nil {
		cols["name"] = b.str(b.Name)
	}
	if b.URL != nil {
		cols["url"] = b.str(b.URL)
	}
	if b.APIPath != nil {
		cols["api_path"] = b.str(b.APIPath)
	}
	if b.APIKey != nil && b.str(b.APIKey) != "" {
		sealed, err := config.Secrets.Seal(b.str(b.APIKey), s.SecretKey)
		if err != nil {
			return fail(e, err)
		}
		cols["api_key"] = sealed
	}
	if b.SeriesCats != nil {
		cols["series_cats"] = store.JSON(b.SeriesCats)
	}
	if b.FilmCats != nil {
		cols["film_cats"] = store.JSON(b.FilmCats)
	}
	if b.Priority != nil {
		cols["priority"] = *b.Priority
	}
	if b.Enabled != nil {
		cols["enabled"] = *b.Enabled
		cols["disabled_until"], cols["failing_since"], cols["last_error"] = "", "", ""
	}
	if b.DailyAPILimit != nil {
		cols["daily_api_limit"] = *b.DailyAPILimit
	}
	if b.DailyGrabLimit != nil {
		cols["daily_grab_limit"] = *b.DailyGrabLimit
	}
	if len(cols) > 0 {
		if err := store.Update(s.App.DB(), "indexers", r.ID, cols); err != nil {
			return fail(e, err)
		}
	}
	r, _ = s.indexerByID(r.ID)
	return e.JSON(http.StatusOK, s.view(r))
}

func (s *Service) deleteIndexer(e *core.RequestEvent) error {
	rec, err := s.App.FindRecordById("indexers", e.Request.PathValue("id"))
	if err != nil {
		return apierr.NotFound(e, "Not found")
	}
	if err := s.App.Delete(rec); err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) testIndexer(e *core.RequestEvent) error {
	r, err := s.indexerByID(e.Request.PathValue("id"))
	if err != nil {
		return fail(e, err)
	}
	caps, err := s.probeIndexer(e, s.client(r))
	s.noteResult(r, err)
	if err != nil {
		return apierr.BadRequest(e, indexerMessage(err))
	}
	_ = store.Update(s.App.DB(), "indexers", r.ID, dbx.Params{"caps": store.JSON(caps), "disabled_until": ""})
	r, _ = s.indexerByID(r.ID)
	return e.JSON(http.StatusOK, s.view(r))
}

func (s *Service) listProfiles(e *core.RequestEvent) error {
	var rows []ProfileRow
	if err := s.App.DB().Select("*").From("profiles").OrderBy("is_default DESC", "name").All(&rows); err != nil {
		return fail(e, err)
	}
	type view struct {
		ProfileRow
		Titles int `json:"titles"`
	}
	out := make([]view, 0, len(rows))
	for _, r := range rows {
		v := view{ProfileRow: r}
		_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM titles WHERE profile_id = {:p}`).Bind(dbx.Params{"p": r.ID}).Row(&v.Titles)
		out = append(out, v)
	}
	return e.JSON(http.StatusOK, map[string]any{"profiles": out})
}

func (s *Service) listQualities(e *core.RequestEvent) error {
	type q struct {
		Name string           `json:"name"`
		Rank int              `json:"rank"`
		Size decide.SizeLimit `json:"default_size"`
	}
	out := []q{}
	for _, x := range parse.Qualities {
		if x.Name == "Unknown" {
			continue
		}
		out = append(out, q{Name: x.Name, Rank: x.Rank, Size: decide.DefaultSizes[x.Name]})
	}
	return e.JSON(http.StatusOK, map[string]any{"qualities": out})
}

type profileBody struct {
	Name          *string                     `json:"name"`
	Qualities     []string                    `json:"qualities"`
	Cutoff        *string                     `json:"cutoff"`
	Sizes         map[string]decide.SizeLimit `json:"sizes"`
	Required      []string                    `json:"required"`
	Blocked       []string                    `json:"blocked"`
	Languages     []string                    `json:"languages"`
	Preferred     []decide.Pref               `json:"preferred"`
	Upgrades      *bool                       `json:"upgrades"`
	MinAgeMinutes *int                        `json:"min_age_minutes"`
	IsDefault     *bool                       `json:"is_default"`
	Codec         *string                     `json:"codec"`
}

func (b profileBody) apply(p *decide.Profile) {
	if b.Name != nil {
		p.Name = strings.TrimSpace(*b.Name)
	}
	if b.Qualities != nil {
		p.Qualities = b.Qualities
	}
	if b.Cutoff != nil {
		p.Cutoff = *b.Cutoff
	}
	if b.Sizes != nil {
		p.Sizes = b.Sizes
	}
	if b.Required != nil {
		p.Required = b.Required
	}
	if b.Blocked != nil {
		p.Blocked = b.Blocked
	}
	if b.Languages != nil {
		p.Languages = b.Languages
	}
	if b.Preferred != nil {
		p.Preferred = b.Preferred
	}
	if b.Upgrades != nil {
		p.Upgrades = *b.Upgrades
	}
	if b.MinAgeMinutes != nil {
		p.MinAge = time.Duration(*b.MinAgeMinutes) * time.Minute
	}
	if b.Codec != nil {
		p.Codec = *b.Codec
	}
}

func validProfile(p decide.Profile) string {
	if p.Name == "" {
		return "A profile needs a name."
	}
	if len(p.Qualities) == 0 {
		return "Choose at least one quality."
	}
	for _, q := range p.Qualities {
		if _, ok := parse.QualityByName(q); !ok {
			return "Unknown quality: " + q
		}
	}
	if p.Codec != decide.CodecAny && p.Codec != decide.CodecEfficient {
		return "The video codec preference must be \"any\" or \"efficient\"."
	}
	if p.Cutoff != "" {
		found := false
		for _, q := range p.Qualities {
			found = found || q == p.Cutoff
		}
		if !found {
			return "The quality to stop upgrading at must be one of the chosen qualities."
		}
	}
	return ""
}

func (s *Service) createProfile(e *core.RequestEvent) error {
	var b profileBody
	if err := readJSON(e, &b); err != nil {
		return err
	}
	p := decide.Profile{Upgrades: true, Codec: decide.CodecEfficient}
	b.apply(&p)
	if msg := validProfile(p); msg != "" {
		return apierr.BadRequest(e, msg)
	}
	id, err := store.Insert(s.App.DB(), "profiles", profileColumns(p))
	if err != nil {
		return fail(e, err)
	}
	if b.IsDefault != nil && *b.IsDefault {
		s.setDefault(id)
	}
	return s.profileResponse(e, id, http.StatusCreated)
}

func (s *Service) setDefault(id string) {
	_ = store.Exec(s.App.DB(), `UPDATE profiles SET is_default = (id = {:id})`, dbx.Params{"id": id})
}

func (s *Service) profileResponse(e *core.RequestEvent, id string, status int) error {
	var r ProfileRow
	if err := s.App.DB().Select("*").From("profiles").Where(dbx.HashExp{"id": id}).One(&r); err != nil {
		return apierr.NotFound(e, "Not found")
	}
	return e.JSON(status, r)
}

func (s *Service) patchProfile(e *core.RequestEvent) error {
	id := e.Request.PathValue("id")
	var r ProfileRow
	if err := s.App.DB().Select("*").From("profiles").Where(dbx.HashExp{"id": id}).One(&r); err != nil {
		return apierr.NotFound(e, "Not found")
	}
	var b profileBody
	if err := readJSON(e, &b); err != nil {
		return err
	}
	p := r.Profile()
	b.apply(&p)
	if msg := validProfile(p); msg != "" {
		return apierr.BadRequest(e, msg)
	}
	if err := store.Update(s.App.DB(), "profiles", id, profileColumns(p)); err != nil {
		return fail(e, err)
	}
	if b.IsDefault != nil && *b.IsDefault {
		s.setDefault(id)
	}
	return s.profileResponse(e, id, http.StatusOK)
}

func (s *Service) deleteProfile(e *core.RequestEvent) error {
	id := e.Request.PathValue("id")
	var n int
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM titles WHERE profile_id = {:p}`).Bind(dbx.Params{"p": id}).Row(&n)
	if n > 0 {
		return apierr.BadRequest(e, "Titles still use this profile. Give them another one first.")
	}
	var total int
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM profiles`).Row(&total)
	if total <= 1 {
		return apierr.BadRequest(e, "Reel needs at least one profile.")
	}
	if err := store.Exec(s.App.DB(), `DELETE FROM profiles WHERE id = {:id}`, dbx.Params{"id": id}); err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) searchRoute(e *core.RequestEvent) error {
	var b struct {
		TitleID    string   `json:"title_id"`
		EpisodeIDs []string `json:"episode_ids"`
		Season     *int     `json:"season"`
	}
	if err := readJSON(e, &b); err != nil {
		return err
	}
	t, err := store.GetTitle(s.App.DB(), b.TitleID)
	if err != nil {
		return fail(e, err)
	}
	if _, err := s.Clients.SAB(); err != nil {
		return fail(e, err)
	}
	if rows, _ := s.indexers(true); len(rows) == 0 {
		return apierr.Write(e, http.StatusConflict, "No indexer is ready. Add one in Settings › Indexers.")
	}
	ids := b.EpisodeIDs
	if b.Season != nil && len(ids) == 0 {
		eps, _ := store.Episodes(s.App.DB(), t.ID)
		for _, ep := range eps {
			if ep.Season == *b.Season {
				ids = append(ids, ep.ID)
			}
		}
	}
	started := s.SearchInBackground(t.ID, ids, "search")
	return e.JSON(http.StatusAccepted, map[string]any{"started": started})
}

func (s *Service) releasesRoute(e *core.RequestEvent) error {
	q := e.Request.URL.Query()
	season := -1
	if v := q.Get("season"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return apierr.BadRequest(e, "season must be a number")
		}
		season = n
	}
	var eps []string
	if v := q.Get("episode_ids"); v != "" {
		eps = strings.Split(v, ",")
	}
	if rows, _ := s.indexers(true); len(rows) == 0 {
		return apierr.Write(e, http.StatusConflict, "No indexer is ready. Add one in Settings › Indexers.")
	}
	list, problems, err := s.Releases(e.Request.Context(), q.Get("title_id"), eps, season)
	if err != nil {
		return fail(e, err)
	}
	if problems == nil {
		problems = []string{}
	}
	return e.JSON(http.StatusOK, map[string]any{"releases": list, "problems": problems})
}

func (s *Service) grabRoute(e *core.RequestEvent) error {
	var b struct {
		Key string `json:"key"`
	}
	if err := readJSON(e, &b); err != nil {
		return err
	}
	id, err := s.GrabKey(e.Request.Context(), b.Key)
	if err != nil {
		if errors.Is(err, ErrInvalid) || outside.IsNotSetUp(err) {
			return fail(e, err)
		}
		return apierr.BadRequest(e, err.Error())
	}
	return e.JSON(http.StatusCreated, map[string]any{"grab_id": id})
}

// GrabView is a download as Activity shows it.
type GrabView struct {
	ID          string        `db:"id" json:"id"`
	TitleID     string        `db:"title_id" json:"title_id"`
	Title       string        `db:"ttitle" json:"title"`
	Kind        string        `db:"tkind" json:"kind"`
	Poster      string        `db:"tposter" json:"poster"`
	Backdrop    string        `db:"tbackdrop" json:"backdrop"`
	EpisodeIDs  types.JSONRaw `db:"episode_ids" json:"episode_ids"`
	Episodes    []string      `db:"-" json:"episodes"`
	ReleaseName string        `db:"release_name" json:"release_name"`
	Indexer     string        `db:"indexer_name" json:"indexer"`
	State       string        `db:"state" json:"state"`
	Progress    float64       `db:"progress" json:"progress"`
	Size        int64         `db:"size" json:"size"`
	ETA         int           `db:"eta_seconds" json:"eta_seconds"`
	Error       string        `db:"error" json:"error"`
	Quality     string        `db:"quality" json:"quality"`
	Trigger     string        `db:"trigger" json:"trigger"`
	GrabbedAt   string        `db:"grabbed_at" json:"grabbed_at"`
	FinishedAt  string        `db:"finished_at" json:"finished_at"`
	ProgressAt  string        `db:"progress_at" json:"-"`
	// StalledSince is when the progress last rose, set once that is StallAfter (6 hours) ago; "" otherwise.
	StalledSince string `db:"-" json:"stalled_since"`
	// NeedsSpace: the download finished but the library's disk has too little free space (Error says how much).
	NeedsSpace bool   `db:"needs_space" json:"needs_space"`
	Storage    string `db:"storage" json:"-"`
}

func (s *Service) grabViews(where string, p dbx.Params, limit int) []GrabView {
	var out []GrabView
	p["limit"] = limit
	_ = s.App.DB().NewQuery(`SELECT g.id, g.title_id, IFNULL(t.title, '') AS ttitle, IFNULL(t.kind, '') AS tkind, IFNULL(t.poster, '') AS tposter,
		IFNULL(t.backdrop, '') AS tbackdrop, IFNULL(g.episode_ids, '[]') AS episode_ids, g.release_name, g.indexer_name, g.state, g.progress, g.size,
		g.eta_seconds, g.error, g.quality, g.trigger, g.grabbed_at, g.finished_at, g.progress_at, g.needs_space, g.storage
		FROM grabs g LEFT JOIN titles t ON t.id = g.title_id WHERE ` + where + ` LIMIT {:limit}`).Bind(p).All(&out)
	now := s.now()
	for i := range out {
		out[i].StalledSince = stalledSince(out[i].State, out[i].Progress, out[i].ProgressAt, now)
		var ids []string
		store.Decode(out[i].EpisodeIDs, &ids)
		out[i].Episodes = []string{}
		for _, id := range ids {
			if ep, err := store.GetEpisode(s.App.DB(), id); err == nil {
				out[i].Episodes = append(out[i].Episodes, ep.Code())
			}
		}
	}
	if out == nil {
		out = []GrabView{}
	}
	return out
}

func (s *Service) activity(e *core.RequestEvent) error {
	active := s.grabViews(`g.state IN ('queued','downloading','importing') AND g.needs_space = 0 ORDER BY g.grabbed_at`, dbx.Params{}, 200)
	week := store.Stamp(s.now().Add(-7 * 24 * time.Hour))
	// Needs you: downloads waiting for free space, and failures this week whose episodes or film still have no file
	// and no newer grab.
	failed := s.grabViews(`(g.state = 'importing' AND g.needs_space = 1) OR g.state = 'failed' AND g.grabbed_at >= {:week} AND NOT EXISTS (
		SELECT 1 FROM grabs n WHERE n.title_id = g.title_id AND n.grabbed_at > g.grabbed_at AND n.state IN ('queued','downloading','importing','imported') AND IFNULL(n.episode_ids, '[]') = IFNULL(g.episode_ids, '[]'))
		ORDER BY g.grabbed_at DESC`, dbx.Params{"week": week}, 50)
	recent := s.grabViews(`g.state IN ('imported','failed','removed') ORDER BY g.finished_at DESC`, dbx.Params{}, 30)
	sab := map[string]any{"configured": false}
	if c, err := s.Clients.SAB(); err == nil {
		sab["configured"] = true
		if q, err := c.Queue(e.Request.Context()); err == nil {
			sab["paused"], sab["speed_bytes"], sab["left_bytes"], sab["time_left_seconds"] = q.Paused, q.SpeedBytes, q.SizeLeftBytes, int(q.TimeLeft.Seconds())
			sab["ok"] = true
		} else {
			sab["ok"] = false
			sab["error"] = "SABnzbd did not answer: " + newznab.Redact(err.Error())
		}
	}
	rows, _ := s.indexers(false)
	var failing []IndexerView
	for _, r := range rows {
		if r.Enabled && r.LastError != "" {
			failing = append(failing, s.view(r))
		}
	}
	if failing == nil {
		failing = []IndexerView{}
	}
	// Problems reported from the player or a title page that nobody has fixed yet (internal/problems).
	var problemsOpen int
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM problems WHERE state IN ('open','replacing')`).Row(&problemsOpen)
	return e.JSON(http.StatusOK, map[string]any{
		"active": active, "needs_you": failed, "recent": recent, "sabnzbd": sab, "failing_indexers": failing,
		"indexers": len(rows), "problems_open": problemsOpen,
	})
}

func (s *Service) removeGrab(e *core.RequestEvent) error {
	if err := s.RemoveGrab(e.Request.Context(), e.Request.PathValue("id"), e.Request.URL.Query().Get("blocklist") == "true"); err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) retryGrab(e *core.RequestEvent) error {
	var g grabRow
	if err := s.App.DB().Select("*").From("grabs").Where(dbx.HashExp{"id": e.Request.PathValue("id")}).One(&g); err != nil {
		return apierr.NotFound(e, "Not found")
	}
	if g.State == "failed" && g.Storage == "" {
		// A failed download: search for another release, past the weekly try limit.
		_ = store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"state": "removed"})
		s.SearchInBackground(g.TitleID, g.episodeIDs(), "retry")
		return e.JSON(http.StatusAccepted, map[string]any{"searching": true})
	}
	if err := s.RetryImport(e.Request.Context(), g.ID); err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"retried": true})
}

func (s *Service) dismissGrab(e *core.RequestEvent) error {
	// A download waiting for space is dismissed too; its files stay in SABnzbd's folder for a person to deal with.
	if err := store.Exec(s.App.DB(), `UPDATE grabs SET state = 'removed', needs_space = 0 WHERE id = {:id} AND (state = 'failed' OR (state = 'importing' AND needs_space = 1))`, dbx.Params{"id": e.Request.PathValue("id")}); err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

// keepWaiting restarts a stalled download's clock (Activity's "Keep waiting").
func (s *Service) keepWaiting(e *core.RequestEvent) error {
	if err := s.KeepWaiting(e.Request.PathValue("id")); err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) listBlocklist(e *core.RequestEvent) error {
	var rows []struct {
		ID          string `db:"id" json:"id"`
		TitleID     string `db:"title_id" json:"title_id"`
		Title       string `db:"ttitle" json:"title"`
		ReleaseName string `db:"release_name" json:"release_name"`
		Indexer     string `db:"indexer_name" json:"indexer"`
		Reason      string `db:"reason" json:"reason"`
		At          string `db:"at" json:"at"`
	}
	_ = s.App.DB().NewQuery(`SELECT b.id, b.title_id, IFNULL(t.title, '') AS ttitle, b.release_name, b.indexer_name, b.reason, b.at
		FROM blocklist b LEFT JOIN titles t ON t.id = b.title_id ORDER BY b.at DESC LIMIT 500`).All(&rows)
	if rows == nil {
		return e.JSON(http.StatusOK, map[string]any{"blocklist": []any{}})
	}
	return e.JSON(http.StatusOK, map[string]any{"blocklist": rows})
}

func (s *Service) deleteBlocklist(e *core.RequestEvent) error {
	if err := store.Exec(s.App.DB(), `DELETE FROM blocklist WHERE id = {:id}`, dbx.Params{"id": e.Request.PathValue("id")}); err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) testSAB(e *core.RequestEvent) error {
	sab, err := s.Clients.SAB()
	if err != nil {
		return fail(e, err)
	}
	ctx := e.Request.Context()
	if err := sab.Check(ctx); err != nil {
		return apierr.BadRequest(e, "SABnzbd did not accept the address or key: "+newznab.Redact(err.Error()))
	}
	version, _ := sab.Version(ctx)
	cats, _ := sab.Categories(ctx)
	dir, _ := sab.CompleteDir(ctx)
	for _, c := range []string{s.Settings.String("sabnzbd.category_series"), s.Settings.String("sabnzbd.category_films")} {
		_ = sab.EnsureCategory(ctx, c)
	}
	return e.JSON(http.StatusOK, map[string]any{"ok": true, "version": version, "categories": cats, "complete_dir": dir})
}
