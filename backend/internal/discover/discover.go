// @file discover.go
// @description Discover: titles the household does not have yet. For you (TMDB recommendations of what each person watched, minus what is in the library or dismissed, each row saying why), Returning soon, Finish the collection, Popular in your household, Hidden gems and By decade (shelves.go), trending, popular in the region, coming soon, genres, search, TMDB's details of any title (the title page's outside half, with its videos and full cast), person pages (person.go), the watchlist, Trakt and TMDB lists, and where each title streams.
// Used by: internal/server (routes), internal/jobs (list sync).
//
// Every poster carries the title's state in the library (internal/library.StatesFor), so a person sees at a glance
// what is there, wanted or downloading. Recommendations are computed here from TMDB's public lists: nothing about
// what the household watches is sent anywhere.
package discover

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/library"
	"reel/internal/logbook"
	"reel/internal/outside"
	"reel/internal/settings"
	"reel/internal/store"
	"reel/internal/tmdb"
	"reel/internal/trakt"
)

// Service is Discover.
type Service struct {
	App      core.App
	Settings *settings.Service
	Clients  *outside.Clients
	Library  *library.Service
	Log      *slog.Logger

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	at   time.Time
	data any
}

// New returns Discover.
func New(app core.App, svc *settings.Service, clients *outside.Clients, lib *library.Service) *Service {
	return &Service{App: app, Settings: svc, Clients: clients, Library: lib, Log: app.Logger(), cache: map[string]cached{}}
}

// Item is a poster.
type Item struct {
	TMDBID    int                   `json:"tmdb_id"`
	Kind      string                `json:"kind"`
	Title     string                `json:"title"`
	Original  string                `json:"original_title"`
	Year      int                   `json:"year"`
	Date      string                `json:"date"`
	Poster    string                `json:"poster"`
	Backdrop  string                `json:"backdrop"`
	Overview  string                `json:"overview"`
	Rating    float64               `json:"rating"`
	Votes     int                   `json:"votes"`
	Library   *library.LibraryState `json:"library"`
	Watchlist bool                  `json:"watchlist"`
	Reason    string                `json:"reason,omitempty"`
	// When is the date a Returning soon title's next episode airs; Note says which ("Season 5", "S5 E3").
	When string `json:"when,omitempty"`
	Note string `json:"note,omitempty"`
	// Who are the people in the household who watched or added it lately (Popular in your household).
	Who []string `json:"who,omitempty"`
}

// Shelf is a row of posters, or of collection cards (Type "collections") or decade tiles (Type "decades").
type Shelf struct {
	ID          string           `json:"id"`
	Title       string           `json:"title"`
	Reason      string           `json:"reason"`
	Type        string           `json:"type,omitempty"`
	Items       []Item           `json:"items"`
	Collections []CollectionCard `json:"collections,omitempty"`
	Decades     []DecadeTile     `json:"decades,omitempty"`
}

// Register adds the routes.
func (s *Service) Register(g *router.RouterGroup[*core.RequestEvent]) {
	g.GET("/discover", s.shelves)
	g.GET("/discover/list/{name}", s.list)
	g.GET("/discover/search", s.search)
	g.GET("/discover/title/{kind}/{tmdbId}", s.preview)
	g.GET("/discover/person/{id}", s.person)
	g.GET("/discover/providers", s.providersList)
	g.GET("/discover/genres", s.genres)
	g.GET("/discover/where", s.where)
	g.POST("/discover/dismiss", s.dismiss)
	g.DELETE("/discover/dismiss/{kind}/{tmdbId}", s.undismiss)
	g.GET("/watchlist", s.watchlist)
	g.POST("/watchlist", s.addWatchlist)
	g.DELETE("/watchlist/{kind}/{tmdbId}", s.removeWatchlist)
	g.GET("/lists", s.lists)
	g.POST("/lists", s.createList)
	g.PATCH("/lists/{id}", s.patchList)
	g.DELETE("/lists/{id}", s.deleteList)
	g.POST("/lists/{id}/sync", s.syncListRoute)
	g.GET("/lists/{id}", s.listItems)
}

func fail(e *core.RequestEvent, err error) error {
	switch {
	case outside.IsNotSetUp(err):
		return apierr.Write(e, http.StatusConflict, err.Error())
	case errors.Is(err, tmdb.ErrNotFound), errors.Is(err, store.ErrNotFound):
		return apierr.NotFound(e, "Not found")
	case errors.Is(err, tmdb.ErrAuth):
		return apierr.Write(e, http.StatusConflict, "TMDB refused the API key. Check it in Settings › Services.")
	}
	return library.Fail(e, err)
}

func kindOf(mediaType string) string {
	switch mediaType {
	case "tv", "series", "show":
		return "series"
	case "movie", "film":
		return "film"
	}
	return ""
}

func mediaType(kind string) string {
	if kind == "film" {
		return "movie"
	}
	return "tv"
}

func fromResult(r tmdb.Result, kind string) Item {
	k := r.Kind()
	if k == "" {
		k = kind
	}
	date := r.ReleaseDate
	if date == "" {
		date = r.FirstAirDate
	}
	original := r.OriginalTitle
	if original == "" {
		original = r.OriginalName
	}
	return Item{TMDBID: r.ID, Kind: k, Title: r.DisplayTitle(), Original: original, Year: r.Year(), Date: date, Poster: r.PosterPath,
		Backdrop: r.BackdropPath, Overview: r.Overview, Rating: r.VoteAverage, Votes: r.VoteCount}
}

// annotate adds library states, the watchlist mark, and drops people and items without a picture.
func (s *Service) annotate(userID string, items []Item) []Item {
	byKind := map[string][]int{}
	for _, it := range items {
		byKind[it.Kind] = append(byKind[it.Kind], it.TMDBID)
	}
	states := map[string]map[int]library.LibraryState{}
	for k, ids := range byKind {
		states[k] = s.Library.StatesFor(k, ids)
	}
	wl := s.watchlistSet(userID)
	out := make([]Item, 0, len(items))
	seen := map[string]bool{}
	for _, it := range items {
		key := it.Kind + strconv.Itoa(it.TMDBID)
		if it.Kind == "" || seen[key] || it.Poster == "" {
			continue
		}
		seen[key] = true
		if st, ok := states[it.Kind][it.TMDBID]; ok {
			st := st
			it.Library = &st
		}
		it.Watchlist = wl[key]
		out = append(out, it)
	}
	return out
}

func (s *Service) watchlistSet(userID string) map[string]bool {
	var rows []struct {
		Kind   string `db:"kind"`
		TMDBID int    `db:"tmdb_id"`
	}
	_ = s.App.DB().NewQuery(`SELECT kind, tmdb_id FROM watchlist WHERE user_id = {:u}`).Bind(dbx.Params{"u": userID}).All(&rows)
	out := map[string]bool{}
	for _, r := range rows {
		out[r.Kind+strconv.Itoa(r.TMDBID)] = true
	}
	return out
}

func (s *Service) dismissedSet(userID string) map[string]bool {
	var rows []struct {
		Kind   string `db:"kind"`
		TMDBID int    `db:"tmdb_id"`
	}
	_ = s.App.DB().NewQuery(`SELECT kind, tmdb_id FROM dismissed WHERE user_id = {:u}`).Bind(dbx.Params{"u": userID}).All(&rows)
	out := map[string]bool{}
	for _, r := range rows {
		out[r.Kind+strconv.Itoa(r.TMDBID)] = true
	}
	return out
}

func (s *Service) cached(key string, ttl time.Duration, fn func() (any, error)) (any, error) {
	s.mu.Lock()
	c, ok := s.cache[key]
	s.mu.Unlock()
	if ok && time.Since(c.at) < ttl {
		return c.data, nil
	}
	v, err := fn()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if len(s.cache) > 500 {
		s.cache = map[string]cached{}
	}
	s.cache[key] = cached{at: time.Now(), data: v}
	s.mu.Unlock()
	return v, nil
}

// seed is a title a person watched, for recommendations.
type seed struct {
	TitleID string `db:"title_id"`
	Kind    string `db:"kind"`
	TMDBID  int    `db:"tmdb_id"`
	Title   string `db:"title"`
	Last    string `db:"last"`
}

func (s *Service) seeds(userID string, limit int) []seed {
	var out []seed
	_ = s.App.DB().NewQuery(`SELECT p.title_id, t.kind, t.tmdb_id, t.title, MAX(p.updated_at) AS last FROM progress p
		JOIN titles t ON t.id = p.title_id WHERE p.user_id = {:u} AND t.tmdb_id > 0
		GROUP BY p.title_id ORDER BY last DESC LIMIT {:l}`).Bind(dbx.Params{"u": userID, "l": limit}).All(&out)
	return out
}

// forYou builds the personal shelves: one combined list and one row per recent title.
func (s *Service) forYou(ctx context.Context, c *tmdb.Client, userID, kind string) ([]Shelf, error) {
	seeds := s.seeds(userID, 8)
	if len(seeds) == 0 {
		// Nobody watched anything yet: lean on what the household has in the library.
		var lib []seed
		_ = s.App.DB().NewQuery(`SELECT id AS title_id, kind, tmdb_id, title, added_at AS last FROM titles WHERE tmdb_id > 0 ORDER BY added_at DESC LIMIT 6`).All(&lib)
		seeds = lib
	}
	dismissed := s.dismissedSet(userID)
	type scored struct {
		item  Item
		score float64
		from  []string
	}
	pool := map[string]*scored{}
	var rows []Shelf
	for i, sd := range seeds {
		if kind != "" && kind != "all" && sd.Kind != kind {
			continue
		}
		page, err := c.Recommendations(ctx, mediaType(sd.Kind), sd.TMDBID, 1)
		if err != nil {
			if errors.Is(err, tmdb.ErrAuth) {
				return nil, err
			}
			continue
		}
		var row []Item
		for rank, r := range page.Results {
			it := fromResult(r, sd.Kind)
			key := it.Kind + strconv.Itoa(it.TMDBID)
			if dismissed[key] {
				continue
			}
			row = append(row, it)
			weight := 1.0 / float64(i+1) // recent seeds count more
			p := pool[key]
			if p == nil {
				p = &scored{item: it}
				pool[key] = p
			}
			p.score += weight*(1-float64(rank)/40) + r.VoteAverage/50
			p.from = append(p.from, sd.Title)
		}
		if len(rows) < 4 && len(row) > 0 {
			rows = append(rows, Shelf{ID: "because-" + sd.TitleID, Title: "Because you watched " + sd.Title, Reason: "Recommended by TMDB for " + sd.Title, Items: row})
		}
	}
	var combined []*scored
	for _, p := range pool {
		combined = append(combined, p)
	}
	sort.Slice(combined, func(i, j int) bool { return combined[i].score > combined[j].score })
	var top []Item
	for _, p := range combined {
		it := p.item
		if len(p.from) > 1 {
			it.Reason = fmt.Sprintf("Like %s and %s", p.from[0], p.from[1])
		} else {
			it.Reason = "Like " + p.from[0]
		}
		top = append(top, it)
		if len(top) == 40 {
			break
		}
	}
	out := []Shelf{}
	if len(top) > 0 {
		out = append(out, Shelf{ID: "for-you", Title: "For you", Reason: "From what you watched lately", Items: top})
	}
	return append(out, rows...), nil
}

func (s *Service) shelves(e *core.RequestEvent) error {
	c, err := s.Clients.TMDB()
	if err != nil {
		return fail(e, err)
	}
	ctx := e.Request.Context()
	kind := e.Request.URL.Query().Get("kind")
	user := e.Auth.Id
	key := "shelves|" + user + "|" + kind
	v, err := s.cached(key, 30*time.Minute, func() (any, error) {
		shelves, err := s.forYou(ctx, c, user, kind)
		if err != nil {
			return nil, err
		}
		region := s.Clients.Region()
		add := func(id, title, reason string, page tmdb.Page, err error, k string) {
			if err != nil || len(page.Results) == 0 {
				return
			}
			items := make([]Item, 0, len(page.Results))
			for _, r := range page.Results {
				items = append(items, fromResult(r, k))
			}
			shelves = append(shelves, Shelf{ID: id, Title: title, Reason: reason, Items: items})
		}
		if kind != "film" {
			p, err := c.Trending(ctx, "tv", "week", 1)
			add("trending-series", "Trending series this week", "Most watched worldwide on TMDB", p, err, "series")
			p, err = c.Popular(ctx, "tv", 1)
			add("popular-series", "Popular series in "+regionName(region), "Popular with TMDB's visitors from "+regionName(region), p, err, "series")
		}
		if kind != "series" {
			p, err := c.Trending(ctx, "movie", "week", 1)
			add("trending-films", "Trending films this week", "Most watched worldwide on TMDB", p, err, "film")
			p, err = c.Popular(ctx, "movie", 1)
			add("popular-films", "Popular films in "+regionName(region), "Popular with TMDB's visitors from "+regionName(region), p, err, "film")
			p, err = c.UpcomingMovies(ctx, 1)
			add("coming-films", "Coming to cinemas", "Release dates for "+regionName(region), p, err, "film")
		}
		if kind != "film" {
			p, err := c.DiscoverTV(ctx, tmdb.DiscoverParams{"first_air_date.gte": store.Today(), "sort_by": "popularity.desc", "with_type": "2|4"}, 1)
			add("new-series", "New series on their way", "First episodes in the coming weeks", p, err, "series")
			p, err = c.TopRated(ctx, "tv", 1)
			add("top-series", "Highest rated series", "By TMDB's voters", p, err, "series")
		}
		if kind != "series" {
			p, err := c.TopRated(ctx, "movie", 1)
			add("top-films", "Highest rated films", "By TMDB's voters", p, err, "film")
		}
		return shelves, nil
	})
	if err != nil {
		return fail(e, err)
	}
	shelves := s.arrange(ctx, c, user, kind, v.([]Shelf))
	dismissed := s.dismissedSet(user)
	out := make([]Shelf, 0, len(shelves))
	for _, sh := range shelves {
		switch sh.Type {
		case "decades":
			if len(sh.Decades) > 0 {
				out = append(out, sh)
			}
			continue
		case "collections":
			if sh.Collections = s.annotateCollections(user, sh.Collections); len(sh.Collections) > 0 {
				out = append(out, sh)
			}
			continue
		}
		items := sh.Items[:0:0]
		for _, it := range sh.Items {
			if !dismissed[it.Kind+strconv.Itoa(it.TMDBID)] {
				items = append(items, it)
			}
		}
		sh.Items = s.annotate(user, items)
		if sh.ID == "gems" {
			sh.Items = outsideLibrary(sh.Items)
		}
		if len(sh.Items) >= minItems(sh.ID) {
			out = append(out, sh)
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"shelves": out})
}

var regions = map[string]string{"NL": "the Netherlands", "BE": "Belgium", "DE": "Germany", "GB": "the UK", "US": "the US", "FR": "France"}

func regionName(code string) string {
	if n, ok := regions[code]; ok {
		return n
	}
	return code
}

// list serves a paged list: trending, popular, top_rated, upcoming, on_the_air, genre-<id>, provider-<id>,
// decade-<year> (the best rated of a decade, by its first year: decade-1990).
func (s *Service) list(e *core.RequestEvent) error {
	c, err := s.Clients.TMDB()
	if err != nil {
		return fail(e, err)
	}
	ctx := e.Request.Context()
	q := e.Request.URL.Query()
	kind := q.Get("kind")
	if kind != "film" {
		kind = "series"
	}
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	mt := mediaType(kind)
	name := e.Request.PathValue("name")
	var res tmdb.Page
	switch {
	case name == "trending":
		res, err = c.Trending(ctx, mt, "week", page)
	case name == "popular":
		res, err = c.Popular(ctx, mt, page)
	case name == "top_rated":
		res, err = c.TopRated(ctx, mt, page)
	case name == "upcoming" && kind == "film":
		res, err = c.UpcomingMovies(ctx, page)
	case name == "upcoming":
		res, err = c.DiscoverTV(ctx, tmdb.DiscoverParams{"first_air_date.gte": store.Today(), "sort_by": "popularity.desc"}, page)
	case name == "on_the_air":
		res, err = c.OnTheAir(ctx, page)
	case strings.HasPrefix(name, "genre-"):
		p := tmdb.DiscoverParams{"with_genres": strings.TrimPrefix(name, "genre-"), "sort_by": "popularity.desc", "vote_count.gte": "50"}
		if kind == "film" {
			res, err = c.DiscoverMovie(ctx, p, page)
		} else {
			res, err = c.DiscoverTV(ctx, p, page)
		}
	case strings.HasPrefix(name, "decade-"):
		p, ok := decadeParams(strings.TrimPrefix(name, "decade-"), kind)
		if !ok {
			return apierr.NotFound(e, "Unknown list")
		}
		if kind == "film" {
			res, err = c.DiscoverMovie(ctx, p, page)
		} else {
			res, err = c.DiscoverTV(ctx, p, page)
		}
	case strings.HasPrefix(name, "provider-"):
		p := tmdb.DiscoverParams{"with_watch_providers": strings.TrimPrefix(name, "provider-"), "watch_region": s.Clients.Region(), "sort_by": "popularity.desc"}
		if kind == "film" {
			res, err = c.DiscoverMovie(ctx, p, page)
		} else {
			res, err = c.DiscoverTV(ctx, p, page)
		}
	default:
		return apierr.NotFound(e, "Unknown list")
	}
	if err != nil {
		return fail(e, err)
	}
	items := make([]Item, 0, len(res.Results))
	dismissed := s.dismissedSet(e.Auth.Id)
	for _, r := range res.Results {
		it := fromResult(r, kind)
		if !dismissed[it.Kind+strconv.Itoa(it.TMDBID)] {
			items = append(items, it)
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"page": res.Page, "total_pages": res.TotalPages, "items": s.annotate(e.Auth.Id, items)})
}

// PersonHit is a person TMDB found for a search: enough for a row that opens the person's page.
type PersonHit struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Department string `json:"department"`
	Picture    string `json:"picture"`
}

func (s *Service) search(e *core.RequestEvent) error {
	q := strings.TrimSpace(e.Request.URL.Query().Get("q"))
	if q == "" {
		return e.JSON(http.StatusOK, map[string]any{"library": []any{}, "results": []any{}})
	}
	// page 2 and later are TMDB's further results; the library answers once, with the first page.
	pageNo, _ := strconv.Atoi(e.Request.URL.Query().Get("page"))
	if pageNo < 1 {
		pageNo = 1
	}
	lib := []library.Card{}
	if pageNo == 1 {
		lib, _, _ = s.Library.Cards(library.ListOptions{Query: q, Limit: 12})
	}
	c, err := s.Clients.TMDB()
	if err != nil {
		// Without TMDB the library still answers.
		return e.JSON(http.StatusOK, map[string]any{"library": lib, "results": []any{}, "error": err.Error()})
	}
	page, err := c.SearchMulti(e.Request.Context(), q, pageNo)
	if err != nil {
		return fail(e, err)
	}
	items := make([]Item, 0, len(page.Results))
	people := []PersonHit{}
	for _, r := range page.Results {
		if k := r.Kind(); k == "series" || k == "film" {
			items = append(items, fromResult(r, k))
		} else if r.MediaType == "person" && len(people) < 5 {
			people = append(people, PersonHit{ID: r.ID, Name: r.DisplayTitle(), Department: r.KnownForDepartment, Picture: r.ProfilePath})
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"library": lib, "results": s.annotate(e.Auth.Id, items), "people": people, "more": page.Page < page.TotalPages})
}

// Preview is a title page for something not (necessarily) in the library.
type Preview struct {
	Item
	Tagline       string             `json:"tagline"`
	Genres        []string           `json:"genres"`
	Runtime       int                `json:"runtime"`
	Status        string             `json:"status"`
	Seasons       int                `json:"seasons"`
	Episodes      int                `json:"episodes"`
	Networks      []string           `json:"networks"`
	Certification string             `json:"certification"`
	Logo          string             `json:"logo"`
	Extra         library.Extra      `json:"extra"`
	Similar       []Item             `json:"similar"`
	Digital       string             `json:"digital_release"`
	OnProviders   []library.Provider `json:"on_subscriptions"`
	IMDBID        string             `json:"imdb_id"`
	// Videos are TMDB's YouTube trailers, teasers, clips and featurettes, trailers first.
	Videos []Video `json:"videos"`
	// Cast is the whole cast (Extra.Cast holds the first 15); Crew the people behind it who get a page link.
	Cast       []library.Person `json:"cast"`
	Crew       []CrewMember     `json:"crew"`
	Collection *CollectionRef   `json:"collection,omitempty"`
}

func (s *Service) preview(e *core.RequestEvent) error {
	c, err := s.Clients.TMDB()
	if err != nil {
		return fail(e, err)
	}
	kind := kindOf(e.Request.PathValue("kind"))
	id, _ := strconv.Atoi(e.Request.PathValue("tmdbId"))
	if kind == "" || id <= 0 {
		return apierr.NotFound(e, "Not found")
	}
	ctx := e.Request.Context()
	region := s.Clients.Region()
	var p Preview
	if kind == "film" {
		m, err := c.Movie(ctx, id)
		if err != nil {
			return fail(e, err)
		}
		p.Item = Item{TMDBID: m.ID, Kind: "film", Title: m.Title, Original: m.OriginalTitle, Date: m.ReleaseDate, Poster: m.PosterPath, Backdrop: m.BackdropPath, Overview: m.Overview, Rating: m.VoteAverage, Votes: m.VoteCount}
		p.Year = yearOf(m.ReleaseDate)
		p.Tagline, p.Runtime, p.Status, p.Certification, p.Digital = m.Tagline, m.Runtime, m.Status, m.Certification(region), m.DigitalRelease(region)
		for _, g := range m.Genres {
			p.Genres = append(p.Genres, g.Name)
		}
		p.Extra = extraOf(m.Credits, m.Videos, m.WatchProviders, region, m.Recommendations, "film")
		for _, cr := range m.Credits.Crew {
			if cr.Job == "Director" {
				p.Extra.Creators = append(p.Extra.Creators, cr.Name)
			}
		}
		p.Logo = c.Logo(m.Images.Logos)
		p.IMDBID = m.IMDBID
		p.Videos = videosOf(m.Videos)
		p.Cast = castOf(m.Credits)
		p.Crew = crewOf(m.Credits, nil)
		if m.Collection != nil {
			p.Collection = &CollectionRef{ID: m.Collection.ID, Name: m.Collection.Name}
		}
	} else {
		t, err := c.TV(ctx, id)
		if err != nil {
			return fail(e, err)
		}
		p.Item = Item{TMDBID: t.ID, Kind: "series", Title: t.Name, Original: t.OriginalName, Date: t.FirstAirDate, Poster: t.PosterPath, Backdrop: t.BackdropPath, Overview: t.Overview, Rating: t.VoteAverage, Votes: t.VoteCount}
		p.Year = yearOf(t.FirstAirDate)
		p.Tagline, p.Status, p.Seasons, p.Episodes, p.Certification = t.Tagline, t.Status, t.NumberOfSeasons, t.NumberOfEpisodes, t.Certification(region)
		if len(t.EpisodeRunTime) > 0 {
			p.Runtime = t.EpisodeRunTime[0]
		}
		for _, g := range t.Genres {
			p.Genres = append(p.Genres, g.Name)
		}
		for _, n := range t.Networks {
			p.Networks = append(p.Networks, n.Name)
		}
		p.Extra = extraOf(t.Credits, t.Videos, t.WatchProviders, region, t.Recommendations, "series")
		p.Logo = c.Logo(t.Images.Logos)
		p.IMDBID = t.ExternalIDs.IMDBID
		p.Videos = videosOf(t.Videos)
		p.Cast = castOf(t.Credits)
		p.Crew = crewOf(t.Credits, t.CreatedBy)
		for _, cr := range t.CreatedBy {
			p.Extra.Creators = append(p.Extra.Creators, cr.Name)
		}
	}
	ann := s.annotate(e.Auth.Id, []Item{p.Item})
	if len(ann) == 1 {
		p.Item = ann[0]
	} else if st, ok := s.Library.StatesFor(kind, []int{id})[id]; ok {
		p.Library = &st
	}
	for _, r := range p.Extra.Recommendations {
		p.Similar = append(p.Similar, Item{TMDBID: r.TMDBID, Kind: r.Kind, Title: r.Title, Year: r.Year, Poster: r.Poster, Rating: r.Rating})
	}
	p.Similar = s.annotate(e.Auth.Id, p.Similar)
	subs := map[int]bool{}
	for _, id := range s.Settings.Ints("discover.providers") {
		subs[id] = true
	}
	for _, pr := range p.Extra.Providers {
		if subs[pr.ID] {
			p.OnProviders = append(p.OnProviders, pr)
		}
	}
	if p.OnProviders == nil {
		p.OnProviders = []library.Provider{}
	}
	return e.JSON(http.StatusOK, p)
}

func yearOf(date string) int {
	if len(date) < 4 {
		return 0
	}
	y, _ := strconv.Atoi(date[:4])
	return y
}

func extraOf(cr tmdb.Credits, videos []tmdb.Video, providers map[string]tmdb.Providers, region string, recs tmdb.Page, kind string) library.Extra {
	x := library.Extra{Cast: []library.Person{}, Providers: []library.Provider{}, Recommendations: []library.Suggestion{}}
	for _, c := range cr.Cast {
		x.Cast = append(x.Cast, library.Person{ID: c.ID, Name: c.Name, Character: c.Character, Picture: c.ProfilePath})
		if len(x.Cast) == 15 {
			break
		}
	}
	for _, v := range videos {
		if v.Site == "YouTube" && v.Type == "Trailer" {
			x.Trailer = v.Key
			if v.Official {
				break
			}
		}
	}
	if p, ok := providers[region]; ok {
		x.ProvidersLink = p.Link
		seen := map[int]bool{}
		for _, list := range [][]tmdb.Provider{p.Flatrate, p.Free, p.Ads} {
			for _, pr := range list {
				if !seen[pr.ID] {
					seen[pr.ID] = true
					x.Providers = append(x.Providers, library.Provider{ID: pr.ID, Name: pr.Name, Logo: pr.LogoPath})
				}
			}
		}
	}
	for _, r := range recs.Results {
		k := r.Kind()
		if k == "" {
			k = kind
		}
		x.Recommendations = append(x.Recommendations, library.Suggestion{TMDBID: r.ID, Kind: k, Title: r.DisplayTitle(), Year: r.Year(), Poster: r.PosterPath, Rating: r.VoteAverage})
		if len(x.Recommendations) == 18 {
			break
		}
	}
	return x
}

func (s *Service) providersList(e *core.RequestEvent) error {
	c, err := s.Clients.TMDB()
	if err != nil {
		return fail(e, err)
	}
	ctx := e.Request.Context()
	seen := map[int]bool{}
	var out []tmdb.Provider
	for _, mt := range []string{"tv", "movie"} {
		list, err := c.ProviderList(ctx, mt)
		if err != nil {
			return fail(e, err)
		}
		for _, p := range list {
			if !seen[p.ID] {
				seen[p.ID] = true
				out = append(out, p)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].DisplayPriority < out[j].DisplayPriority })
	return e.JSON(http.StatusOK, map[string]any{"providers": out, "selected": s.Settings.Ints("discover.providers"), "region": s.Clients.Region()})
}

func (s *Service) genres(e *core.RequestEvent) error {
	c, err := s.Clients.TMDB()
	if err != nil {
		return fail(e, err)
	}
	kind := e.Request.URL.Query().Get("kind")
	list, err := c.Genres(e.Request.Context(), mediaType(kindOf(kind)))
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"genres": list})
}

// where answers which of the household's streaming services offer the given titles ("ids=series:1,film:2").
func (s *Service) where(e *core.RequestEvent) error {
	c, err := s.Clients.TMDB()
	if err != nil {
		return fail(e, err)
	}
	subs := map[int]bool{}
	for _, id := range s.Settings.Ints("discover.providers") {
		subs[id] = true
	}
	out := map[string][]library.Provider{}
	if len(subs) == 0 {
		return e.JSON(http.StatusOK, map[string]any{"where": out, "hide": false})
	}
	region := s.Clients.Region()
	ctx, cancel := context.WithTimeout(e.Request.Context(), 15*time.Second)
	defer cancel()
	parts := strings.Split(e.Request.URL.Query().Get("ids"), ",")
	if len(parts) > 60 {
		parts = parts[:60]
	}
	for _, p := range parts {
		kind, idStr, ok := strings.Cut(p, ":")
		id, err := strconv.Atoi(idStr)
		if !ok || err != nil || id <= 0 {
			continue
		}
		var providers map[string]tmdb.Providers
		if kind == "film" {
			m, err := c.Movie(ctx, id)
			if err != nil {
				continue
			}
			providers = m.WatchProviders
		} else {
			t, err := c.TV(ctx, id)
			if err != nil {
				continue
			}
			providers = t.WatchProviders
		}
		x := extraOf(tmdb.Credits{}, nil, providers, region, tmdb.Page{}, kind)
		for _, pr := range x.Providers {
			if subs[pr.ID] {
				out[p] = append(out[p], pr)
			}
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"where": out, "hide": s.Settings.Bool("discover.hide_on_providers", false)})
}

type kindID struct {
	Kind   string `json:"kind"`
	TMDBID int    `json:"tmdb_id"`
	Title  string `json:"title"`
	Year   int    `json:"year"`
	Poster string `json:"poster"`
}

func readKindID(e *core.RequestEvent) (kindID, error) {
	var b kindID
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 16<<10)).Decode(&b); err != nil {
		return b, apierr.BadRequest(e, "Request body must be JSON")
	}
	b.Kind = kindOf(b.Kind)
	if b.Kind == "" || b.TMDBID <= 0 {
		return b, apierr.BadRequest(e, "kind and tmdb_id are required")
	}
	return b, nil
}

func (s *Service) dismiss(e *core.RequestEvent) error {
	b, err := readKindID(e)
	if err != nil {
		return err
	}
	_ = store.Exec(s.App.DB(), `INSERT OR IGNORE INTO dismissed (id, user_id, kind, tmdb_id, at) VALUES ({:id}, {:u}, {:k}, {:t}, {:at})`,
		dbx.Params{"id": store.NewID(), "u": e.Auth.Id, "k": b.Kind, "t": b.TMDBID, "at": store.Now()})
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) undismiss(e *core.RequestEvent) error {
	id, _ := strconv.Atoi(e.Request.PathValue("tmdbId"))
	_ = store.Exec(s.App.DB(), `DELETE FROM dismissed WHERE user_id = {:u} AND kind = {:k} AND tmdb_id = {:t}`,
		dbx.Params{"u": e.Auth.Id, "k": kindOf(e.Request.PathValue("kind")), "t": id})
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) watchlist(e *core.RequestEvent) error {
	var rows []Item
	var raw []struct {
		Kind   string `db:"kind"`
		TMDBID int    `db:"tmdb_id"`
		Title  string `db:"title"`
		Year   int    `db:"year"`
		Poster string `db:"poster"`
	}
	_ = s.App.DB().NewQuery(`SELECT kind, tmdb_id, title, year, poster FROM watchlist WHERE user_id = {:u} ORDER BY added_at DESC`).
		Bind(dbx.Params{"u": e.Auth.Id}).All(&raw)
	for _, r := range raw {
		rows = append(rows, Item{Kind: r.Kind, TMDBID: r.TMDBID, Title: r.Title, Year: r.Year, Poster: r.Poster})
	}
	return e.JSON(http.StatusOK, map[string]any{"items": s.annotate(e.Auth.Id, rows)})
}

func (s *Service) addWatchlist(e *core.RequestEvent) error {
	b, err := readKindID(e)
	if err != nil {
		return err
	}
	if b.Title == "" {
		if c, err := s.Clients.TMDB(); err == nil {
			if b.Kind == "film" {
				if m, err := c.Movie(e.Request.Context(), b.TMDBID); err == nil {
					b.Title, b.Year, b.Poster = m.Title, yearOf(m.ReleaseDate), m.PosterPath
				}
			} else if t, err := c.TV(e.Request.Context(), b.TMDBID); err == nil {
				b.Title, b.Year, b.Poster = t.Name, yearOf(t.FirstAirDate), t.PosterPath
			}
		}
	}
	err = store.Exec(s.App.DB(), `INSERT OR IGNORE INTO watchlist (id, user_id, kind, tmdb_id, title, year, poster, source, added_at)
		VALUES ({:id}, {:u}, {:k}, {:t}, {:title}, {:y}, {:p}, 'manual', {:at})`,
		dbx.Params{"id": store.NewID(), "u": e.Auth.Id, "k": b.Kind, "t": b.TMDBID, "title": b.Title, "y": b.Year, "p": b.Poster, "at": store.Now()})
	if err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) removeWatchlist(e *core.RequestEvent) error {
	id, _ := strconv.Atoi(e.Request.PathValue("tmdbId"))
	_ = store.Exec(s.App.DB(), `DELETE FROM watchlist WHERE user_id = {:u} AND kind = {:k} AND tmdb_id = {:t}`,
		dbx.Params{"u": e.Auth.Id, "k": kindOf(e.Request.PathValue("kind")), "t": id})
	return e.NoContent(http.StatusNoContent)
}

// ListRow is a lists row.
type ListRow struct {
	ID        string `db:"id" json:"id"`
	Name      string `db:"name" json:"name"`
	Source    string `db:"source" json:"source"`
	Ref       string `db:"ref" json:"ref"`
	AutoAdd   bool   `db:"auto_add" json:"auto_add"`
	ProfileID string `db:"profile_id" json:"profile_id"`
	SyncedAt  string `db:"synced_at" json:"synced_at"`
	Error     string `db:"error" json:"error"`
	Count     int    `db:"-" json:"count"`
	Items     []byte `db:"items" json:"-"`
}

func (s *Service) lists(e *core.RequestEvent) error {
	var rows []ListRow
	_ = s.App.DB().NewQuery(`SELECT id, name, source, ref, auto_add, profile_id, synced_at, error, IFNULL(items, '[]') AS items FROM lists ORDER BY name`).All(&rows)
	for i := range rows {
		var items []kindID
		_ = json.Unmarshal(rows[i].Items, &items)
		rows[i].Count = len(items)
	}
	if rows == nil {
		rows = []ListRow{}
	}
	return e.JSON(http.StatusOK, map[string]any{"lists": rows})
}

func (s *Service) createList(e *core.RequestEvent) error {
	var b struct {
		Name    string `json:"name"`
		Source  string `json:"source"`
		Ref     string `json:"ref"`
		AutoAdd bool   `json:"auto_add"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 16<<10)).Decode(&b); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	b.Ref = strings.TrimSpace(b.Ref)
	switch b.Source {
	case "trakt":
		if _, _, ok := trakt.ParseListURL(b.Ref); !ok {
			return apierr.BadRequest(e, "Paste the address of a public Trakt list, like https://trakt.tv/users/name/lists/list.")
		}
	case "tmdb":
		b.Ref = strings.TrimPrefix(strings.TrimPrefix(b.Ref, "https://www.themoviedb.org/list/"), "https://themoviedb.org/list/")
		if i := strings.IndexAny(b.Ref, "-?/"); i > 0 {
			b.Ref = b.Ref[:i]
		}
		if _, err := strconv.Atoi(b.Ref); err != nil {
			return apierr.BadRequest(e, "Paste the address of a TMDB list, like https://www.themoviedb.org/list/12345.")
		}
	default:
		return apierr.BadRequest(e, "source must be trakt or tmdb")
	}
	if b.Name == "" {
		b.Name = b.Ref
	}
	id, err := store.Insert(s.App.DB(), "lists", dbx.Params{"name": b.Name, "source": b.Source, "ref": b.Ref, "auto_add": b.AutoAdd, "items": "[]", "added_by": e.Auth.Id})
	if err != nil {
		return fail(e, err)
	}
	if err := s.SyncList(e.Request.Context(), id); err != nil {
		_ = store.Update(s.App.DB(), "lists", id, dbx.Params{"error": err.Error()})
	}
	return s.lists(e)
}

func (s *Service) patchList(e *core.RequestEvent) error {
	var b struct {
		Name    *string `json:"name"`
		AutoAdd *bool   `json:"auto_add"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 16<<10)).Decode(&b); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	cols := dbx.Params{}
	if b.Name != nil {
		cols["name"] = *b.Name
	}
	if b.AutoAdd != nil {
		cols["auto_add"] = *b.AutoAdd
	}
	if len(cols) > 0 {
		if err := store.Update(s.App.DB(), "lists", e.Request.PathValue("id"), cols); err != nil {
			return fail(e, err)
		}
	}
	if b.AutoAdd != nil && *b.AutoAdd {
		go func(id string) { _ = s.SyncList(context.Background(), id) }(e.Request.PathValue("id"))
	}
	return s.lists(e)
}

func (s *Service) deleteList(e *core.RequestEvent) error {
	_ = store.Exec(s.App.DB(), `DELETE FROM lists WHERE id = {:id}`, dbx.Params{"id": e.Request.PathValue("id")})
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) syncListRoute(e *core.RequestEvent) error {
	if err := s.SyncList(e.Request.Context(), e.Request.PathValue("id")); err != nil {
		return fail(e, err)
	}
	return s.listItems(e)
}

func (s *Service) listItems(e *core.RequestEvent) error {
	var r ListRow
	if err := s.App.DB().NewQuery(`SELECT id, name, source, ref, auto_add, profile_id, synced_at, error, IFNULL(items, '[]') AS items FROM lists WHERE id = {:id}`).
		Bind(dbx.Params{"id": e.Request.PathValue("id")}).One(&r); err != nil {
		return apierr.NotFound(e, "Not found")
	}
	var raw []kindID
	_ = json.Unmarshal(r.Items, &raw)
	items := make([]Item, 0, len(raw))
	for _, k := range raw {
		items = append(items, Item{Kind: k.Kind, TMDBID: k.TMDBID, Title: k.Title, Year: k.Year, Poster: k.Poster})
	}
	r.Count = len(items)
	return e.JSON(http.StatusOK, map[string]any{"list": r, "items": s.annotate(e.Auth.Id, items)})
}

// SyncList reads a list again and, when it auto-adds, adds and follows its new titles.
func (s *Service) SyncList(ctx context.Context, id string) error {
	var r ListRow
	if err := s.App.DB().NewQuery(`SELECT id, name, source, ref, auto_add, profile_id FROM lists WHERE id = {:id}`).Bind(dbx.Params{"id": id}).One(&r); err != nil {
		return store.ErrNotFound
	}
	var items []kindID
	switch r.Source {
	case "trakt":
		c, err := s.Clients.Trakt()
		if err != nil {
			return err
		}
		user, slug, _ := trakt.ParseListURL(r.Ref)
		list, err := c.ListItems(ctx, user, slug)
		if err != nil {
			return fmt.Errorf("Trakt: %w", err)
		}
		for _, it := range list {
			if it.TMDBID > 0 {
				items = append(items, kindID{Kind: kindOf(it.Type), TMDBID: it.TMDBID, Title: it.Title, Year: it.Year})
			}
		}
	case "tmdb":
		c, err := s.Clients.TMDB()
		if err != nil {
			return err
		}
		for page := 1; page <= 20; page++ {
			p, err := c.List(ctx, r.Ref, page)
			if err != nil {
				return fmt.Errorf("TMDB list: %w", err)
			}
			for _, res := range p.Results {
				if k := res.Kind(); k != "" {
					items = append(items, kindID{Kind: k, TMDBID: res.ID, Title: res.DisplayTitle(), Year: res.Year(), Poster: res.PosterPath})
				}
			}
			if page >= p.TotalPages {
				break
			}
		}
	}
	// Trakt does not give pictures; fetch them through TMDB for the first items (cached there).
	if c, err := s.Clients.TMDB(); err == nil {
		for i := range items {
			if items[i].Poster != "" || i >= 100 {
				continue
			}
			if items[i].Kind == "film" {
				if m, err := c.Movie(ctx, items[i].TMDBID); err == nil {
					items[i].Poster = m.PosterPath
				}
			} else if t, err := c.TV(ctx, items[i].TMDBID); err == nil {
				items[i].Poster = t.PosterPath
			}
		}
	}
	if err := store.Update(s.App.DB(), "lists", id, dbx.Params{"items": store.JSON(items), "synced_at": store.Now(), "error": ""}); err != nil {
		return err
	}
	if !r.AutoAdd {
		return nil
	}
	added := 0
	for _, it := range items {
		if ctx.Err() != nil {
			break
		}
		if _, err := store.TitleByTMDB(s.App.DB(), it.Kind, it.TMDBID); err == nil {
			continue
		}
		if s.Library.NeverAdded(it.Kind, it.TMDBID) {
			// Removed from the library once: the list does not bring it back (Settings › Discover › Never add).
			s.Log.Info("list skips a title on the never-add list", "list", r.Name, "title", it.Title, "kind", it.Kind, "tmdb", it.TMDBID)
			continue
		}
		if _, err := s.Library.Add(ctx, it.Kind, it.TMDBID, library.AddOptions{Following: true, ProfileID: r.ProfileID, Seasons: "all", By: ""}); err != nil {
			logbook.Warn(logbook.Lists, fmt.Sprintf("%s: %s could not be added.", r.Name, it.Title), "tmdb", it.TMDBID, "error", err)
			continue
		}
		added++
	}
	if added == 1 {
		logbook.Info(logbook.Lists, fmt.Sprintf("%s: 1 new title added.", r.Name))
	} else if added > 1 {
		logbook.Info(logbook.Lists, fmt.Sprintf("%s: %d new titles added.", r.Name, added))
	}
	return nil
}

// SyncAll syncs every list (the daily job).
func (s *Service) SyncAll(ctx context.Context) {
	var ids []string
	_ = s.App.DB().NewQuery(`SELECT id FROM lists`).Column(&ids)
	for _, id := range ids {
		if err := s.SyncList(ctx, id); err != nil {
			_ = store.Update(s.App.DB(), "lists", id, dbx.Params{"error": err.Error()})
			var name string
			_ = s.App.DB().NewQuery(`SELECT name FROM lists WHERE id = {:id}`).Bind(dbx.Params{"id": id}).Row(&name)
			logbook.Warn(logbook.Lists, fmt.Sprintf("The list %s could not be synced.", name), "error", err)
		}
	}
}
