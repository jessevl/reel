// @file views.go
// @description What the app shows about the library: cards for lists (with counts and one state each), the full title page (seasons, episodes with their state, files, active downloads, the person's progress), and the states themselves.
// Used by: routes.go, internal/discover (the state chip on posters of titles in the library), internal/play (Tonight).
//
// One state per episode or film, in this order of precedence: available (a file), importing, downloading, queued
// (an active grab), wanted (followed, aired or released, no file), airs (followed, not aired yet), skipped (not
// followed, no file). The same function decides it everywhere so lists and pages never disagree.
package library

import (
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"reel/internal/probe"
	"reel/internal/store"
)

// States an episode or film can be in.
const (
	StateAvailable   = "available"
	StateImporting   = "importing"
	StateDownloading = "downloading"
	StateQueued      = "queued"
	StateWanted      = "wanted"
	StateAirs        = "airs"
	StateSkipped     = "skipped"
)

// ActiveGrab is a download in flight as views need it.
type ActiveGrab struct {
	ID          string        `db:"id" json:"id"`
	TitleID     string        `db:"title_id" json:"title_id"`
	EpisodeIDs  types.JSONRaw `db:"episode_ids" json:"episode_ids"`
	ReleaseName string        `db:"release_name" json:"release_name"`
	State       string        `db:"state" json:"state"`
	Progress    float64       `db:"progress" json:"progress"`
	Size        int64         `db:"size" json:"size"`
	ETA         int           `db:"eta_seconds" json:"eta_seconds"`
	Quality     string        `db:"quality" json:"quality"`
	Indexer     string        `db:"indexer_name" json:"indexer_name"`
	GrabbedAt   string        `db:"grabbed_at" json:"grabbed_at"`
	Error       string        `db:"error" json:"error"`
}

func (g ActiveGrab) episodeIDs() []string {
	var ids []string
	store.Decode(g.EpisodeIDs, &ids)
	return ids
}

// activeGrabs lists grabs in flight, for one title or all ("").
func activeGrabs(db dbx.Builder, titleID string) []ActiveGrab {
	q := db.Select("id", "title_id", "episode_ids", "release_name", "state", "progress", "size", "eta_seconds", "quality", "indexer_name", "grabbed_at", "error").
		From("grabs").Where(dbx.In("state", "queued", "downloading", "importing"))
	if titleID != "" {
		q = q.AndWhere(dbx.HashExp{"title_id": titleID})
	}
	var out []ActiveGrab
	_ = q.OrderBy("grabbed_at").All(&out)
	return out
}

func episodeState(e store.Episode, following bool, grab *ActiveGrab, today string) string {
	switch {
	case e.FileID != "":
		return StateAvailable
	case grab != nil:
		return grab.State
	case !following || !e.Following:
		return StateSkipped
	case e.Aired(today):
		return StateWanted
	default:
		return StateAirs
	}
}

// filmState is a film's state. A film is wanted once it is out digitally (or, without a digital date, 90 days after
// its release); before that it "airs".
func filmState(t store.Title, hasFile bool, grab *ActiveGrab, today string) string {
	switch {
	case hasFile:
		return StateAvailable
	case grab != nil:
		return grab.State
	case !t.Following:
		return StateSkipped
	case FilmReleased(t, today):
		return StateWanted
	default:
		return StateAirs
	}
}

// FilmReleased reports whether a film can be expected on Usenet: its digital release has passed, or 90 days after
// its release date when there is no digital date.
func FilmReleased(t store.Title, today string) bool {
	if t.DigitalRelease != "" {
		return t.DigitalRelease <= today
	}
	if len(t.ReleaseDate) == 10 {
		return addDays(t.ReleaseDate, 90) <= today
	}
	return t.Status == "Released"
}

// Card is a title in a list or grid.
type Card struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	TMDBID        int      `json:"tmdb_id"`
	Title         string   `json:"title"`
	Year          int      `json:"year"`
	Poster        string   `json:"poster"`
	Backdrop      string   `json:"backdrop"`
	Rating        float64  `json:"rating"`
	Status        string   `json:"status"`
	Following     bool     `json:"following"`
	Match         string   `json:"match"`
	State         string   `json:"state"`
	Have          int      `json:"have"`
	Aired         int      `json:"aired"`
	Missing       int      `json:"missing"`
	Active        int      `json:"active"`
	Progress      float64  `json:"progress"` // the furthest active download, 0..100
	NextAir       string   `json:"next_air"`
	AddedAt       string   `json:"added_at"`
	Genres        []string `json:"genres"`
	Certification string   `json:"certification"`
	Runtime       int      `json:"runtime"`
}

// ListOptions filter and order Cards.
type ListOptions struct {
	Kind   string // series, film or ""
	Query  string
	Filter string // "", following, missing, active, needs_match, available, unfollowed
	Sort   string // title (default), added, year, rating, next
	Limit  int
	Offset int
}

// Cards lists titles as cards; the second value is the total before limit and offset.
func (s *Service) Cards(o ListOptions) ([]Card, int, error) {
	db := s.App.DB()
	where := []string{"1 = 1"}
	p := dbx.Params{"today": store.Today()}
	if o.Kind != "" {
		where = append(where, "t.kind = {:kind}")
		p["kind"] = o.Kind
	}
	if q := strings.TrimSpace(o.Query); q != "" {
		where = append(where, "(t.title LIKE {:q} OR t.original_title LIKE {:q} OR t.aliases LIKE {:q})")
		p["q"] = "%" + strings.ReplaceAll(strings.ReplaceAll(q, "%", ""), "_", "") + "%"
	}
	counts := `LEFT JOIN (SELECT title_id,
			SUM(CASE WHEN file_id != '' THEN 1 ELSE 0 END) AS have,
			SUM(CASE WHEN season > 0 AND air_date != '' AND air_date <= {:today} THEN 1 ELSE 0 END) AS aired,
			SUM(CASE WHEN file_id = '' AND following = 1 AND season > 0 AND air_date != '' AND air_date <= {:today} THEN 1 ELSE 0 END) AS missing
		FROM episodes GROUP BY title_id) c ON c.title_id = t.id
		LEFT JOIN (SELECT title_id, COUNT(*) AS n FROM files GROUP BY title_id) f ON f.title_id = t.id
		LEFT JOIN (SELECT title_id, COUNT(*) AS n, MAX(progress) AS progress FROM grabs WHERE state IN ('queued','downloading','importing') GROUP BY title_id) g ON g.title_id = t.id`
	switch o.Filter {
	case "following":
		where = append(where, "t.following = 1")
	case "unfollowed":
		where = append(where, "t.following = 0 AND t.match = 'matched'")
	case "missing":
		where = append(where, "t.following = 1 AND ((t.kind = 'series' AND IFNULL(c.missing, 0) > 0) OR (t.kind = 'film' AND IFNULL(f.n, 0) = 0))")
	case "active":
		where = append(where, "IFNULL(g.n, 0) > 0")
	case "needs_match":
		where = append(where, "t.match = 'needs_match'")
	case "available":
		where = append(where, "(IFNULL(f.n, 0) > 0)")
	}
	order := "t.sort_title"
	switch o.Sort {
	case "added":
		order = "t.added_at DESC"
	case "year":
		order = "t.year DESC, t.sort_title"
	case "rating":
		order = "t.rating DESC"
	case "next":
		order = "CASE WHEN t.next_air = '' THEN 1 ELSE 0 END, t.next_air, t.sort_title"
	}
	base := ` FROM titles t ` + counts + ` WHERE ` + strings.Join(where, " AND ")
	var total int
	if err := db.NewQuery(`SELECT COUNT(*)` + base).Bind(p).Row(&total); err != nil {
		return nil, 0, fmt.Errorf("count titles: %w", err)
	}
	limit := o.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	p["limit"], p["offset"] = limit, o.Offset
	var rows []struct {
		store.Title
		Have     int     `db:"have"`
		Aired    int     `db:"aired"`
		Missing  int     `db:"missing"`
		Files    int     `db:"files"`
		Active   int     `db:"active"`
		Progress float64 `db:"gprogress"`
	}
	err := db.NewQuery(`SELECT t.*, IFNULL(c.have, 0) AS have, IFNULL(c.aired, 0) AS aired, IFNULL(c.missing, 0) AS missing,
		IFNULL(f.n, 0) AS files, IFNULL(g.n, 0) AS active, IFNULL(g.progress, 0) AS gprogress` + base +
		` ORDER BY ` + order + ` LIMIT {:limit} OFFSET {:offset}`).Bind(p).All(&rows)
	if err != nil {
		return nil, 0, fmt.Errorf("list titles: %w", err)
	}
	today := store.Today()
	out := make([]Card, 0, len(rows))
	for _, r := range rows {
		c := cardOf(r.Title)
		c.Have, c.Aired, c.Missing, c.Active, c.Progress = r.Have, r.Aired, r.Missing, r.Active, r.Progress
		if r.Kind == "film" {
			c.Have = r.Files
			var g *ActiveGrab
			if r.Active > 0 {
				g = &ActiveGrab{State: StateDownloading}
			}
			c.State = filmState(r.Title, r.Files > 0, g, today)
		} else {
			switch {
			case r.Active > 0:
				c.State = StateDownloading
			case r.Missing > 0:
				c.State = StateWanted
			case r.Have > 0:
				c.State = StateAvailable
			case r.Following:
				c.State = StateAirs
			default:
				c.State = StateSkipped
			}
		}
		out = append(out, c)
	}
	return out, total, nil
}

func cardOf(t store.Title) Card {
	return Card{
		ID: t.ID, Kind: t.Kind, TMDBID: t.TMDBID, Title: t.Title, Year: t.Year, Poster: t.Poster, Backdrop: t.Backdrop,
		Rating: t.Rating, Status: t.Status, Following: t.Following, Match: t.Match, NextAir: t.NextAir,
		AddedAt: t.AddedAt, Genres: t.GenreNames(), Certification: t.Certification, Runtime: t.Runtime,
	}
}

// LibraryState maps TMDB numbers of one kind to the state of the title in the library, for Discover's posters.
type LibraryState struct {
	ID       string  `json:"id"`
	State    string  `json:"state"`
	Progress float64 `json:"progress"`
}

// StatesFor returns the library state of the given TMDB numbers (missing ones are not in the library).
func (s *Service) StatesFor(kind string, tmdbIDs []int) map[int]LibraryState {
	out := map[int]LibraryState{}
	if len(tmdbIDs) == 0 {
		return out
	}
	vals := make([]any, len(tmdbIDs))
	for i, id := range tmdbIDs {
		vals[i] = id
	}
	var titles []store.Title
	_ = s.App.DB().Select("*").From("titles").Where(dbx.HashExp{"kind": kind}).AndWhere(dbx.In("tmdb_id", vals...)).All(&titles)
	if len(titles) == 0 {
		return out
	}
	byID := map[string]int{}
	for _, t := range titles {
		byID[t.ID] = t.TMDBID
	}
	cards, _, _ := s.cardsByIDs(titles)
	for _, c := range cards {
		out[byID[c.ID]] = LibraryState{ID: c.ID, State: c.State, Progress: c.Progress}
	}
	return out
}

func (s *Service) cardsByIDs(titles []store.Title) ([]Card, int, error) {
	// Small sets: reuse Cards with an id filter through the query parameter would be awkward; compute directly.
	today := store.Today()
	var out []Card
	for _, t := range titles {
		c := cardOf(t)
		grabs := activeGrabs(s.App.DB(), t.ID)
		if t.Kind == "film" {
			var n int
			_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM files WHERE title_id = {:t}`).Bind(dbx.Params{"t": t.ID}).Row(&n)
			var g *ActiveGrab
			if len(grabs) > 0 {
				g = &grabs[0]
				c.Progress = g.Progress
			}
			c.State = filmState(t, n > 0, g, today)
		} else {
			var have, missing int
			_ = s.App.DB().NewQuery(`SELECT IFNULL(SUM(CASE WHEN file_id != '' THEN 1 ELSE 0 END), 0),
				IFNULL(SUM(CASE WHEN file_id = '' AND following = 1 AND season > 0 AND air_date != '' AND air_date <= {:today} THEN 1 ELSE 0 END), 0)
				FROM episodes WHERE title_id = {:t}`).Bind(dbx.Params{"t": t.ID, "today": today}).Row(&have, &missing)
			c.Have, c.Missing = have, missing
			switch {
			case len(grabs) > 0:
				c.State = StateDownloading
				c.Progress = grabs[0].Progress
			case missing > 0 && t.Following:
				c.State = StateWanted
			case have > 0:
				c.State = StateAvailable
			case t.Following:
				c.State = StateAirs
			default:
				c.State = StateSkipped
			}
		}
		out = append(out, c)
	}
	return out, len(out), nil
}

// FileBrief is a file as the title page shows it.
type FileBrief struct {
	ID        string          `json:"id"`
	Path      string          `json:"path"`
	Size      int64           `json:"size"`
	Quality   string          `json:"quality"`
	Release   string          `json:"release"`
	Summary   string          `json:"summary"`
	Duration  float64         `json:"duration"`
	Subtitles []store.Sidecar `json:"subtitles"`
	Embedded  []string        `json:"embedded_subtitles"`
	Audio     []string        `json:"audio"`
	AddedAt   string          `json:"added_at"`
}

// Brief turns a file row into a FileBrief.
func Brief(f store.File) FileBrief {
	b := FileBrief{ID: f.ID, Path: f.Path, Size: f.Size, Quality: f.Quality, Release: f.ReleaseName, Subtitles: f.SidecarList(), AddedAt: f.AddedAt}
	var info probe.Info
	store.Decode(f.MediaInfo, &info)
	if info.Video != nil || len(info.Audio) > 0 {
		b.Summary = info.Summary()
		b.Duration = info.Duration.Seconds()
		for _, a := range info.Audio {
			l := a.Language
			if l == "" {
				l = "und"
			}
			b.Audio = append(b.Audio, fmt.Sprintf("%s · %s %s", l, strings.ToUpper(a.Codec), channels(a.Channels)))
		}
		for _, sub := range info.Subtitles {
			if sub.Language != "" {
				b.Embedded = append(b.Embedded, sub.Language)
			}
		}
	}
	if b.Subtitles == nil {
		b.Subtitles = []store.Sidecar{}
	}
	return b
}

// EpisodeView is an episode on the title page.
type EpisodeView struct {
	store.Episode
	State    string      `json:"state"`
	File     *FileBrief  `json:"file"`
	Grab     *ActiveGrab `json:"grab"`
	Position float64     `json:"position"`
	Duration float64     `json:"duration"`
	Watched  bool        `json:"watched"`
}

// SeasonView is a season with its episodes.
type SeasonView struct {
	store.Season
	Episodes []EpisodeView `json:"episodes"`
	Have     int           `json:"have"`
	Aired    int           `json:"aired"`
	Watched  int           `json:"watched"`
}

// Page is the title page.
type Page struct {
	Title   store.Title  `json:"title"`
	Extra   Extra        `json:"extra"`
	State   string       `json:"state"`
	Seasons []SeasonView `json:"seasons"`
	Files   []FileBrief  `json:"files"`
	Grabs   []ActiveGrab `json:"grabs"`
	// Films: the person's progress.
	Position float64 `json:"position"`
	Duration float64 `json:"duration"`
	Watched  bool    `json:"watched"`
	Profile  string  `json:"profile"`
}

type progressRow struct {
	EpisodeID string  `db:"episode_id"`
	Position  float64 `db:"position"`
	Duration  float64 `db:"duration"`
	Finished  bool    `db:"finished"`
}

// TitlePage builds the title page for a person.
func (s *Service) TitlePage(titleID, userID string) (Page, error) {
	db := s.App.DB()
	t, err := store.GetTitle(db, titleID)
	if err != nil {
		return Page{}, err
	}
	p := Page{Title: t, Grabs: activeGrabs(db, titleID)}
	store.Decode(t.Extra, &p.Extra)
	s.annotateSuggestions(p.Extra.Recommendations)
	_ = db.NewQuery(`SELECT name FROM profiles WHERE id = {:id}`).Bind(dbx.Params{"id": t.ProfileID}).Row(&p.Profile)
	files, err := store.Files(db, titleID)
	if err != nil {
		return p, err
	}
	briefs := map[string]*FileBrief{}
	for _, f := range files {
		b := Brief(f)
		p.Files = append(p.Files, b)
		briefs[f.ID] = &p.Files[len(p.Files)-1]
	}
	if p.Files == nil {
		p.Files = []FileBrief{}
	}
	var prog []progressRow
	_ = db.NewQuery(`SELECT episode_id, position, duration, finished FROM progress WHERE user_id = {:u} AND title_id = {:t}`).
		Bind(dbx.Params{"u": userID, "t": titleID}).All(&prog)
	progress := map[string]progressRow{}
	for _, r := range prog {
		progress[r.EpisodeID] = r
	}
	today := store.Today()
	if t.Kind == "film" {
		var g *ActiveGrab
		if len(p.Grabs) > 0 {
			g = &p.Grabs[0]
		}
		p.State = filmState(t, len(files) > 0, g, today)
		if r, ok := progress[""]; ok {
			p.Position, p.Duration, p.Watched = r.Position, r.Duration, r.Finished
		}
		p.Seasons = []SeasonView{}
		return p, nil
	}
	grabOf := map[string]*ActiveGrab{}
	for i := range p.Grabs {
		for _, id := range p.Grabs[i].episodeIDs() {
			grabOf[id] = &p.Grabs[i]
		}
	}
	seasons, err := store.Seasons(db, titleID)
	if err != nil {
		return p, err
	}
	sortSeasons(seasons)
	eps, err := store.Episodes(db, titleID)
	if err != nil {
		return p, err
	}
	bySeason := map[int][]EpisodeView{}
	for _, e := range eps {
		v := EpisodeView{Episode: e, Grab: grabOf[e.ID]}
		v.State = episodeState(e, t.Following, v.Grab, today)
		if e.FileID != "" {
			v.File = briefs[e.FileID]
		}
		if r, ok := progress[e.ID]; ok {
			v.Position, v.Duration, v.Watched = r.Position, r.Duration, r.Finished
		}
		bySeason[e.Season] = append(bySeason[e.Season], v)
	}
	missing, active := 0, len(p.Grabs)
	for _, se := range seasons {
		sv := SeasonView{Season: se, Episodes: bySeason[se.Number]}
		if sv.Episodes == nil {
			sv.Episodes = []EpisodeView{}
		}
		for _, e := range sv.Episodes {
			if e.FileID != "" {
				sv.Have++
			}
			if e.Aired(today) {
				sv.Aired++
			}
			if e.Watched {
				sv.Watched++
			}
			if e.State == StateWanted && se.Number > 0 {
				missing++
			}
		}
		p.Seasons = append(p.Seasons, sv)
	}
	switch {
	case active > 0:
		p.State = StateDownloading
	case missing > 0:
		p.State = StateWanted
	case len(files) > 0:
		p.State = StateAvailable
	case t.Following:
		p.State = StateAirs
	default:
		p.State = StateSkipped
	}
	return p, nil
}

func addDays(date string, days int) string {
	t, err := parseDate(date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, days).Format(store.DateLayout)
}

func channels(n int) string {
	switch n {
	case 0:
		return ""
	case 1:
		return "mono"
	case 2:
		return "stereo"
	case 6:
		return "5.1"
	case 8:
		return "7.1"
	}
	return fmt.Sprintf("%d ch", n)
}

func parseDate(s string) (time.Time, error) { return time.Parse(store.DateLayout, s) }

// annotateSuggestions adds the library state to recommended titles.
func (s *Service) annotateSuggestions(list []Suggestion) {
	ids := map[string][]int{}
	for _, r := range list {
		ids[r.Kind] = append(ids[r.Kind], r.TMDBID)
	}
	states := map[string]map[int]LibraryState{}
	for k, v := range ids {
		states[k] = s.StatesFor(k, v)
	}
	for i := range list {
		if st, ok := states[list[i].Kind][list[i].TMDBID]; ok {
			st := st
			list[i].Library = &st
		}
	}
}
