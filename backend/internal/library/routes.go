// @file routes.go
// @description The /v1 routes of the library: lists of series and films, the title page, adding, following, profiles per title, matching, removing, files, the scan, the calendar and the history shown in Activity; Import files' routes hang on it too (handimport_routes.go).
// Used by: internal/server (registers them on the /v1 group).
//
// Everyone in the household may add, follow and remove titles (there are no children's accounts); settings stay with
// admins. Errors are {error_message} (internal/apierr).
package library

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
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/outside"
	"reel/internal/store"
)

// Register adds the library routes to the /v1 group.
func (s *Service) Register(g *router.RouterGroup[*core.RequestEvent]) {
	g.GET("/titles", s.listTitles)
	g.POST("/titles", s.addTitle)
	g.GET("/titles/{id}", s.getTitle)
	g.GET("/titles/tmdb/{kind}/{tmdbId}", s.getTitleByTMDB)
	g.PATCH("/titles/{id}", s.patchTitle)
	g.DELETE("/titles/{id}", s.deleteTitle)
	g.POST("/titles/{id}/refresh", s.refreshTitle)
	g.POST("/titles/{id}/match", s.matchTitle)
	g.PUT("/titles/{id}/following", s.putFollowing)
	g.POST("/titles/{id}/rescan", s.rescanTitle)
	g.DELETE("/files/{id}", s.deleteFile)
	g.GET("/library/scan", s.scanStatus)
	g.POST("/library/scan", s.startScan)
	g.GET("/library/stats", s.stats)
	g.GET("/calendar", s.calendar)
	g.GET("/history", s.history)
	s.registerHandImport(g)
	g.GET("/never-add", s.listNeverAdd)
	g.DELETE("/never-add/{id}", s.deleteNeverAdd)
}

func readJSON(e *core.RequestEvent, v any) error {
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 1<<20)).Decode(v); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	return nil
}

// Fail turns a library error into a response.
func Fail(e *core.RequestEvent, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return apierr.NotFound(e, "Not found")
	case errors.Is(err, ErrInvalid):
		return apierr.BadRequest(e, strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
	case outside.IsNotSetUp(err):
		return apierr.Write(e, http.StatusConflict, err.Error())
	}
	return apierr.Internal(e, err)
}

func intParam(e *core.RequestEvent, name string, def int) int {
	if v, err := strconv.Atoi(e.Request.URL.Query().Get(name)); err == nil {
		return v
	}
	return def
}

func (s *Service) listTitles(e *core.RequestEvent) error {
	q := e.Request.URL.Query()
	cards, total, err := s.Cards(ListOptions{
		Kind: q.Get("kind"), Query: q.Get("q"), Filter: q.Get("filter"), Sort: q.Get("sort"),
		Limit: intParam(e, "limit", 200), Offset: intParam(e, "offset", 0),
	})
	if err != nil {
		return Fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"total": total, "titles": cards})
}

func (s *Service) addTitle(e *core.RequestEvent) error {
	var body struct {
		Kind      string `json:"kind"`
		TMDBID    int    `json:"tmdb_id"`
		Following *bool  `json:"following"`
		ProfileID string `json:"profile_id"`
		Seasons   string `json:"seasons"`
	}
	if err := readJSON(e, &body); err != nil {
		return err
	}
	following := true
	if body.Following != nil {
		following = *body.Following
	}
	if body.Seasons == "" {
		body.Seasons = "all"
	}
	t, err := s.Add(e.Request.Context(), body.Kind, body.TMDBID, AddOptions{Following: following, ProfileID: body.ProfileID, Seasons: body.Seasons, By: e.Auth.Id})
	if err != nil {
		return Fail(e, err)
	}
	page, err := s.TitlePage(t.ID, e.Auth.Id)
	if err != nil {
		return Fail(e, err)
	}
	return e.JSON(http.StatusCreated, page)
}

// getTitleByTMDB answers the title page of the library title with this kind and TMDB number, or 404 when it is not in
// the library (the app then shows TMDB's details with Add). One address per title: /title/{kind}/{tmdbId}.
func (s *Service) getTitleByTMDB(e *core.RequestEvent) error {
	kind := e.Request.PathValue("kind")
	id, err := strconv.Atoi(e.Request.PathValue("tmdbId"))
	if (kind != "series" && kind != "film") || err != nil || id <= 0 {
		return apierr.NotFound(e, "Not found")
	}
	t, err := store.TitleByTMDB(s.App.DB(), kind, id)
	if err != nil {
		return Fail(e, err)
	}
	page, err := s.TitlePage(t.ID, e.Auth.Id)
	if err != nil {
		return Fail(e, err)
	}
	return e.JSON(http.StatusOK, page)
}

func (s *Service) getTitle(e *core.RequestEvent) error {
	page, err := s.TitlePage(e.Request.PathValue("id"), e.Auth.Id)
	if err != nil {
		return Fail(e, err)
	}
	return e.JSON(http.StatusOK, page)
}

func (s *Service) patchTitle(e *core.RequestEvent) error {
	id := e.Request.PathValue("id")
	var body struct {
		Following *bool   `json:"following"`
		Seasons   string  `json:"seasons"`
		ProfileID *string `json:"profile_id"`
	}
	if err := readJSON(e, &body); err != nil {
		return err
	}
	if _, err := store.GetTitle(s.App.DB(), id); err != nil {
		return Fail(e, err)
	}
	if body.ProfileID != nil {
		if err := s.SetProfile(id, *body.ProfileID); err != nil {
			return Fail(e, err)
		}
	}
	if body.Following != nil {
		if err := s.SetFollowing(id, *body.Following, body.Seasons); err != nil {
			return Fail(e, err)
		}
		if *body.Following && s.OnAdded != nil {
			s.OnAdded(id)
		}
	}
	return s.getTitle(e)
}

func (s *Service) deleteTitle(e *core.RequestEvent) error {
	files := e.Request.URL.Query().Get("files") == "true"
	if err := s.Remove(e.Request.PathValue("id"), files); err != nil {
		return Fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) refreshTitle(e *core.RequestEvent) error {
	if err := s.Refresh(e.Request.Context(), e.Request.PathValue("id")); err != nil {
		return Fail(e, err)
	}
	return s.getTitle(e)
}

func (s *Service) matchTitle(e *core.RequestEvent) error {
	var body struct {
		TMDBID int `json:"tmdb_id"`
	}
	if err := readJSON(e, &body); err != nil {
		return err
	}
	if body.TMDBID <= 0 {
		return apierr.BadRequest(e, "tmdb_id is required")
	}
	if _, err := s.Match(e.Request.Context(), e.Request.PathValue("id"), body.TMDBID); err != nil {
		return Fail(e, err)
	}
	return s.getTitle(e)
}

func (s *Service) putFollowing(e *core.RequestEvent) error {
	var body struct {
		Seasons  map[string]bool `json:"seasons"`
		Episodes map[string]bool `json:"episodes"`
	}
	if err := readJSON(e, &body); err != nil {
		return err
	}
	seasons := map[int]bool{}
	for k, v := range body.Seasons {
		n, err := strconv.Atoi(k)
		if err != nil {
			return apierr.BadRequest(e, "season keys must be numbers")
		}
		seasons[n] = v
	}
	id := e.Request.PathValue("id")
	if _, err := store.GetTitle(s.App.DB(), id); err != nil {
		return Fail(e, err)
	}
	if err := s.SetEpisodesFollowing(id, seasons, body.Episodes); err != nil {
		return Fail(e, err)
	}
	if s.OnAdded != nil {
		s.OnAdded(id)
	}
	return s.getTitle(e)
}

func (s *Service) rescanTitle(e *core.RequestEvent) error {
	t, err := store.GetTitle(s.App.DB(), e.Request.PathValue("id"))
	if err != nil {
		return Fail(e, err)
	}
	added, gone, err := s.ScanFiles(t)
	if err != nil {
		return Fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"added": added, "gone": gone})
}

func (s *Service) deleteFile(e *core.RequestEvent) error {
	if err := s.DeleteFile(e.Request.PathValue("id")); err != nil {
		return Fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) scanStatus(e *core.RequestEvent) error { return e.JSON(http.StatusOK, s.Status()) }

func (s *Service) startScan(e *core.RequestEvent) error {
	if _, err := s.Clients.TMDB(); err != nil {
		return Fail(e, err)
	}
	started := s.StartScan()
	return e.JSON(http.StatusAccepted, map[string]any{"started": started, "status": s.Status()})
}

func (s *Service) stats(e *core.RequestEvent) error {
	db := s.App.DB()
	var series, films, episodes, files, needsMatch int
	var bytes int64
	_ = db.NewQuery(`SELECT COUNT(*) FROM titles WHERE kind = 'series' AND match = 'matched'`).Row(&series)
	_ = db.NewQuery(`SELECT COUNT(*) FROM titles WHERE kind = 'film' AND match = 'matched'`).Row(&films)
	_ = db.NewQuery(`SELECT COUNT(*) FROM episodes WHERE file_id != ''`).Row(&episodes)
	_ = db.NewQuery(`SELECT COUNT(*), IFNULL(SUM(size), 0) FROM files`).Row(&files, &bytes)
	_ = db.NewQuery(`SELECT COUNT(*) FROM titles WHERE match = 'needs_match'`).Row(&needsMatch)
	free := map[string]uint64{}
	for _, kind := range []string{"series", "film"} {
		if n, ok := freeBytes(s.Root(kind)); ok {
			free[kind] = n
		}
	}
	return e.JSON(http.StatusOK, map[string]any{
		"series": series, "films": films, "episodes_on_disk": episodes, "files": files, "bytes": bytes,
		"needs_match": needsMatch, "free_bytes": free, "roots": map[string]string{"series": s.Root("series"), "film": s.Root("film")},
	})
}

// CalendarItem is an episode airing or a film coming out.
type CalendarItem struct {
	Date      string `json:"date"`
	Kind      string `json:"kind"` // episode, film
	TitleID   string `json:"title_id"`
	TMDBID    int    `json:"tmdb_id"` // the title's, for its address (/title/{series|film}/{tmdb_id})
	Title     string `json:"title"`
	Poster    string `json:"poster"`
	Backdrop  string `json:"backdrop"`
	EpisodeID string `json:"episode_id,omitempty"`
	Code      string `json:"code,omitempty"`
	Name      string `json:"name,omitempty"`
	State     string `json:"state"`
	Release   string `json:"release,omitempty"` // films: digital, theatrical
}

func (s *Service) calendar(e *core.RequestEvent) error {
	q := e.Request.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if from == "" {
		from = time.Now().UTC().AddDate(0, 0, -7).Format(store.DateLayout)
	}
	if to == "" {
		to = time.Now().UTC().AddDate(0, 0, 35).Format(store.DateLayout)
	}
	all := q.Get("all") == "true"
	items, err := s.Calendar(from, to, all)
	if err != nil {
		return Fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"from": from, "to": to, "items": items})
}

// Calendar lists episodes and films between two dates; without all, only followed titles.
func (s *Service) Calendar(from, to string, all bool) ([]CalendarItem, error) {
	db := s.App.DB()
	followed := "AND t.following = 1"
	if all {
		followed = ""
	}
	var eps []struct {
		store.Episode
		Title     string `db:"ttitle"`
		Poster    string `db:"tposter"`
		Backdrop  string `db:"tbackdrop"`
		Following bool   `db:"tfollowing"`
		TMDBID    int    `db:"ttmdb"`
	}
	err := db.NewQuery(`SELECT e.*, t.title AS ttitle, t.poster AS tposter, t.backdrop AS tbackdrop, t.following AS tfollowing, t.tmdb_id AS ttmdb
		FROM episodes e JOIN titles t ON t.id = e.title_id
		WHERE e.air_date >= {:from} AND e.air_date <= {:to} AND e.season > 0 ` + followed + `
		ORDER BY e.air_date, t.sort_title, e.season, e.number`).Bind(dbx.Params{"from": from, "to": to}).All(&eps)
	if err != nil {
		return nil, err
	}
	grabOf := map[string]*ActiveGrab{}
	grabs := activeGrabs(db, "")
	for i := range grabs {
		for _, id := range grabs[i].episodeIDs() {
			grabOf[id] = &grabs[i]
		}
	}
	today := store.Today()
	items := []CalendarItem{}
	for _, e := range eps {
		items = append(items, CalendarItem{
			Date: e.AirDate, Kind: "episode", TitleID: e.TitleID, TMDBID: e.TMDBID, Title: e.Title, Poster: e.Poster, Backdrop: e.Backdrop,
			EpisodeID: e.ID, Code: e.Code(), Name: e.Name, State: episodeState(e.Episode, e.Following, grabOf[e.ID], today),
		})
	}
	var films []store.Title
	err = db.NewQuery(`SELECT * FROM titles t WHERE kind = 'film' ` + followed + ` AND (
		(digital_release >= {:from} AND digital_release <= {:to}) OR (release_date >= {:from} AND release_date <= {:to}))`).
		Bind(dbx.Params{"from": from, "to": to}).All(&films)
	if err != nil {
		return nil, err
	}
	for _, f := range films {
		var n int
		_ = db.NewQuery(`SELECT COUNT(*) FROM files WHERE title_id = {:t}`).Bind(dbx.Params{"t": f.ID}).Row(&n)
		state := filmState(f, n > 0, nil, today)
		if f.DigitalRelease >= from && f.DigitalRelease <= to {
			items = append(items, CalendarItem{Date: f.DigitalRelease, Kind: "film", TitleID: f.ID, TMDBID: f.TMDBID, Title: f.Title, Poster: f.Poster, Backdrop: f.Backdrop, State: state, Release: "digital"})
		}
		if f.ReleaseDate >= from && f.ReleaseDate <= to {
			items = append(items, CalendarItem{Date: f.ReleaseDate, Kind: "film", TitleID: f.ID, TMDBID: f.TMDBID, Title: f.Title, Poster: f.Poster, Backdrop: f.Backdrop, State: state, Release: "cinema"})
		}
	}
	sortCalendar(items)
	return items, nil
}

func (s *Service) history(e *core.RequestEvent) error {
	limit := intParam(e, "limit", 100)
	if limit > 500 {
		limit = 500
	}
	var events []struct {
		store.Event
		Title  string `db:"ttitle" json:"title"`
		Poster string `db:"tposter" json:"poster"`
	}
	where := "1 = 1"
	p := dbx.Params{"limit": limit}
	if t := e.Request.URL.Query().Get("title_id"); t != "" {
		where = "h.title_id = {:t}"
		p["t"] = t
	}
	// The cursor is the oldest event shown: its time and id, so events in the same second are not skipped.
	if before := e.Request.URL.Query().Get("before"); before != "" {
		if id := e.Request.URL.Query().Get("before_id"); id != "" {
			where += " AND (h.at < {:before} OR (h.at = {:before} AND h.id < {:bid}))"
			p["bid"] = id
		} else {
			where += " AND h.at < {:before}"
		}
		p["before"] = before
	}
	err := s.App.DB().NewQuery(`SELECT h.*, IFNULL(t.title, '') AS ttitle, IFNULL(t.poster, '') AS tposter FROM history h
		LEFT JOIN titles t ON t.id = h.title_id WHERE ` + where + ` ORDER BY h.at DESC, h.id DESC LIMIT {:limit}`).Bind(p).All(&events)
	if err != nil {
		return Fail(e, err)
	}
	if events == nil {
		return e.JSON(http.StatusOK, map[string]any{"events": []any{}})
	}
	return e.JSON(http.StatusOK, map[string]any{"events": events})
}
