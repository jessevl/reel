// @file routes.go
// @description The /v1 routes of problems: report one, list the open ones and the ones fixed in the last 30 days (with
// the title, the episode, who reported it and the replacement download's progress), mark one fixed or reopen it,
// turn its release down and find another, and the facts the report form shows before anything is sent.
// Used by: internal/server.
package problems

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/store"
)

// Register adds the routes to the /v1 group.
func (s *Service) Register(g *router.RouterGroup[*core.RequestEvent]) {
	g.GET("/problems", s.list)
	g.POST("/problems", s.create)
	g.GET("/problems/facts/{fileId}", s.facts)
	g.PATCH("/problems/{id}", s.patch)
	g.POST("/problems/{id}/replace", s.replace)
}

func fail(e *core.RequestEvent, err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return apierr.NotFound(e, "Not found")
	case errors.Is(err, ErrAlready):
		return apierr.Write(e, http.StatusConflict, "This problem with this file is already reported. It is in Activity › Problems.")
	case errors.Is(err, ErrInvalid):
		msg := strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": ")
		if msg != "" {
			msg = strings.ToUpper(msg[:1]) + msg[1:] + "."
		}
		return apierr.BadRequest(e, msg)
	}
	return apierr.Internal(e, err)
}

// Person names who did something.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Replacement is the download that should replace a turned-down file.
type Replacement struct {
	GrabID      string  `json:"grab_id"`
	ReleaseName string  `json:"release_name"`
	State       string  `json:"state"`
	Progress    float64 `json:"progress"`
	ETASeconds  int     `json:"eta_seconds"`
	Size        int64   `json:"size"`
	Error       string  `json:"error"`
}

// View is a problem as Activity shows it.
type View struct {
	ID          string          `json:"id"`
	TitleID     string          `json:"title_id"`
	Title       string          `json:"title"`
	TitleKind   string          `json:"title_kind"`
	Poster      string          `json:"poster"`
	EpisodeID   string          `json:"episode_id"`
	Season      int             `json:"season"`
	Number      int             `json:"number"`
	EpisodeName string          `json:"episode_name"`
	FileID      string          `json:"file_id"`
	FileGone    bool            `json:"file_gone"`
	Kind        string          `json:"kind"`
	Detail      string          `json:"detail"`
	Label       string          `json:"label"`
	Note        string          `json:"note"`
	Facts       string          `json:"facts"`
	Reporter    Person          `json:"reporter"`
	Source      string          `json:"source"`
	Action      string          `json:"action"`
	State       string          `json:"state"`
	Resolution  string          `json:"resolution"`
	ReleaseName string          `json:"release_name"`
	Context     json.RawMessage `json:"context"`
	Replacement *Replacement    `json:"replacement"`
	// Looked is set once a search ran after the release was turned down (no replacement then means none was found).
	Looked    bool    `json:"looked"`
	FixedBy   *Person `json:"fixed_by"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
	FixedAt   string  `json:"fixed_at"`
	ReplaceAt string  `json:"replace_at"`
}

// view fills in what a row only points at. people caches names across a list.
func (s *Service) view(r Row, people map[string]string) View {
	db := s.App.DB()
	v := View{
		ID: r.ID, TitleID: r.TitleID, EpisodeID: r.EpisodeID, FileID: r.FileID, Kind: r.Kind, Detail: r.Detail,
		Label: Label(r.Kind, r.Detail), Note: r.Note, Source: r.Source, Action: r.Action, State: r.State,
		Resolution: r.Resolution, ReleaseName: r.ReleaseName, Context: json.RawMessage(r.Context), CreatedAt: r.CreatedAt,
		UpdatedAt: r.UpdatedAt, FixedAt: r.FixedAt, ReplaceAt: r.ReplaceAt,
	}
	if len(v.Context) == 0 {
		v.Context = json.RawMessage("{}")
	}
	var ctx struct {
		Server Facts `json:"server"`
	}
	_ = json.Unmarshal(r.Context, &ctx)
	v.Facts = ctx.Server.Short
	name := func(id string) string {
		if n, ok := people[id]; ok {
			return n
		}
		n := s.personName(id)
		people[id] = n
		return n
	}
	v.Reporter = Person{ID: r.Reporter, Name: name(r.Reporter)}
	if r.FixedBy != "" {
		v.FixedBy = &Person{ID: r.FixedBy, Name: name(r.FixedBy)}
	}
	t, err := store.GetTitle(db, r.TitleID)
	if err == nil {
		v.Title, v.TitleKind, v.Poster = t.Title, t.Kind, t.Poster
	}
	if r.EpisodeID != "" {
		if e, err := store.GetEpisode(db, r.EpisodeID); err == nil {
			v.Season, v.Number, v.EpisodeName = e.Season, e.Number, e.Name
		}
	}
	if _, err := store.GetFile(db, r.FileID); err != nil {
		v.FileGone = true
	}
	if r.State == "replacing" && r.ReplaceAt != "" {
		v.Replacement = s.replacement(r)
		v.Looked = err == nil && t.SearchedAt >= r.ReplaceAt
	}
	return v
}

// replacement is the newest grab for the problem's episode (or film) since its release was turned down (not that
// release itself, which may have been grabbed the same second).
func (s *Service) replacement(r Row) *Replacement {
	var g struct {
		ID          string  `db:"id"`
		ReleaseName string  `db:"release_name"`
		State       string  `db:"state"`
		Progress    float64 `db:"progress"`
		ETA         int     `db:"eta_seconds"`
		Size        int64   `db:"size"`
		Error       string  `db:"error"`
	}
	q := `SELECT id, release_name, state, progress, eta_seconds, size, error FROM grabs
		WHERE title_id = {:t} AND grabbed_at >= {:since} AND state != 'removed' AND release_name != {:old}`
	p := dbx.Params{"t": r.TitleID, "since": r.ReplaceAt, "old": r.ReleaseName}
	if r.EpisodeID != "" {
		q += ` AND IFNULL(episode_ids, '[]') LIKE {:ep}`
		p["ep"] = `%"` + r.EpisodeID + `"%`
	}
	if err := s.App.DB().NewQuery(q + ` ORDER BY grabbed_at DESC LIMIT 1`).Bind(p).One(&g); err != nil {
		return nil
	}
	return &Replacement{GrabID: g.ID, ReleaseName: g.ReleaseName, State: g.State, Progress: g.Progress, ETASeconds: g.ETA, Size: g.Size, Error: g.Error}
}

// List is the problems in a state: "open" (open and replacing, newest first) or "fixed" (fixed in the last 30 days,
// latest first). titleID narrows it to one title.
func (s *Service) List(state, titleID string) ([]View, error) {
	q := `SELECT * FROM problems WHERE state IN ('open','replacing')`
	p := dbx.Params{}
	order := ` ORDER BY created_at DESC`
	if state == "fixed" {
		q = `SELECT * FROM problems WHERE state = 'fixed' AND fixed_at >= {:since}`
		p["since"] = store.Stamp(s.Now().UTC().Add(-30 * 24 * time.Hour))
		order = ` ORDER BY fixed_at DESC`
	}
	if titleID != "" {
		q += ` AND title_id = {:t}`
		p["t"] = titleID
	}
	var rows []Row
	if err := s.App.DB().NewQuery(q + order + ` LIMIT 200`).Bind(p).All(&rows); err != nil {
		return nil, err
	}
	people := map[string]string{}
	out := make([]View, 0, len(rows))
	for _, r := range rows {
		out = append(out, s.view(r, people))
	}
	return out, nil
}

func (s *Service) list(e *core.RequestEvent) error {
	q := e.Request.URL.Query()
	state := q.Get("state")
	if state != "fixed" {
		state = "open"
	}
	views, err := s.List(state, q.Get("title_id"))
	if err != nil {
		return fail(e, err)
	}
	var fixed int
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM problems WHERE state = 'fixed' AND fixed_at >= {:since}`).
		Bind(dbx.Params{"since": store.Stamp(s.Now().UTC().Add(-30 * 24 * time.Hour))}).Row(&fixed)
	return e.JSON(http.StatusOK, map[string]any{"problems": views, "open": s.OpenCount(), "fixed": fixed})
}

func (s *Service) one(e *core.RequestEvent, r Row, status int) error {
	return e.JSON(status, s.view(r, map[string]string{}))
}

func (s *Service) create(e *core.RequestEvent) error {
	var in Input
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 64<<10)).Decode(&in); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	r, err := s.Report(in, e.Auth.Id)
	if err != nil {
		return fail(e, err)
	}
	return s.one(e, r, http.StatusCreated)
}

func (s *Service) patch(e *core.RequestEvent) error {
	var body struct {
		State string `json:"state"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 4<<10)).Decode(&body); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	r, err := s.SetState(e.Request.PathValue("id"), body.State, e.Auth.Id)
	if err != nil {
		return fail(e, err)
	}
	return s.one(e, r, http.StatusOK)
}

func (s *Service) replace(e *core.RequestEvent) error {
	r, err := s.Replace(e.Request.PathValue("id"))
	if err != nil {
		return fail(e, err)
	}
	return s.one(e, r, http.StatusOK)
}

func (s *Service) facts(e *core.RequestEvent) error {
	db := s.App.DB()
	f, err := store.GetFile(db, e.Request.PathValue("fileId"))
	if err != nil {
		return apierr.NotFound(e, "Not found")
	}
	t, err := store.GetTitle(db, f.TitleID)
	if err != nil {
		return apierr.NotFound(e, "Not found")
	}
	return e.JSON(http.StatusOK, FactsOf(f, t))
}
