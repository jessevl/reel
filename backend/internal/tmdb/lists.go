// @file lists.go
// @description Paged lists (search, find, trending, discover, popular, upcoming, recommendations, user lists) and the
// small reference lists (genres, providers). Media types and windows are checked against fixed sets before they
// become path segments. Search answers are not cached (people retype), list answers are cached for six hours.
// Used by: discovery rows, search, the request flow, list imports.
package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DiscoverParams pass straight through to /discover (with_genres, sort_by, with_watch_providers, watch_region,
// vote_count.gte, primary_release_date.gte, first_air_date.gte, with_original_language, ...).
type DiscoverParams map[string]string

func checkMediaType(mt string) error {
	if mt != "tv" && mt != "movie" {
		return fmt.Errorf("tmdb: media type %q is not tv or movie", mt)
	}
	return nil
}

// paged fetches a Page and stamps mediaType on rows that lack it.
func (c *Client) paged(ctx context.Context, path string, p url.Values, page int, ttl time.Duration, mediaType string) (Page, error) {
	if page > 0 {
		p.Set("page", strconv.Itoa(page))
	}
	var out Page
	if err := c.get(ctx, path, p, ttl, &out); err != nil {
		return Page{}, err
	}
	if mediaType != "" {
		out.setMediaType(mediaType)
	}
	return out, nil
}

func (c *Client) searchParams(q string) url.Values {
	p := c.langParams()
	p.Set("query", q)
	p.Set("include_adult", "false")
	return p
}

// SearchTV searches series; year filters on first air year.
func (c *Client) SearchTV(ctx context.Context, q string, year int) (Page, error) {
	p := c.searchParams(q)
	if year > 0 {
		p.Set("first_air_date_year", strconv.Itoa(year))
	}
	return c.paged(ctx, "/search/tv", p, 0, 0, "tv")
}

// SearchMovie searches films. year (not primary_release_year) matches any release that year, which suits release
// names whose year is a festival or foreign premiere.
func (c *Client) SearchMovie(ctx context.Context, q string, year int) (Page, error) {
	p := c.searchParams(q)
	if year > 0 {
		p.Set("year", strconv.Itoa(year))
	}
	return c.paged(ctx, "/search/movie", p, 0, 0, "movie")
}

// SearchMulti searches films, series and people together.
func (c *Client) SearchMulti(ctx context.Context, q string, page int) (Page, error) {
	return c.paged(ctx, "/search/multi", c.searchParams(q), page, 0, "")
}

// Find looks up TMDB entries by an outside id; source is "imdb_id" or "tvdb_id".
func (c *Client) Find(ctx context.Context, externalID, source string) (tv []Result, movies []Result, err error) {
	if source != "imdb_id" && source != "tvdb_id" {
		return nil, nil, fmt.Errorf("tmdb: find source %q is not imdb_id or tvdb_id", source)
	}
	externalID = strings.TrimSpace(externalID)
	if externalID == "" {
		return nil, nil, fmt.Errorf("tmdb: find needs an id")
	}
	p := c.langParams()
	p.Set("external_source", source)
	var out struct {
		MovieResults []Result `json:"movie_results"`
		TVResults    []Result `json:"tv_results"`
	}
	if err := c.get(ctx, "/find/"+url.PathEscape(externalID), p, ttlDetails, &out); err != nil {
		return nil, nil, err
	}
	for i := range out.TVResults {
		out.TVResults[i].MediaType = "tv"
	}
	for i := range out.MovieResults {
		out.MovieResults[i].MediaType = "movie"
	}
	return out.TVResults, out.MovieResults, nil
}

// Trending lists what is trending; mediaType all|tv|movie, window day|week.
func (c *Client) Trending(ctx context.Context, mediaType, window string, page int) (Page, error) {
	if mediaType != "all" && mediaType != "tv" && mediaType != "movie" {
		return Page{}, fmt.Errorf("tmdb: trending media type %q is not all, tv or movie", mediaType)
	}
	if window != "day" && window != "week" {
		return Page{}, fmt.Errorf("tmdb: trending window %q is not day or week", window)
	}
	mt := mediaType
	if mt == "all" {
		mt = ""
	}
	return c.paged(ctx, "/trending/"+mediaType+"/"+window, c.langParams(), page, ttlLists, mt)
}

func (c *Client) discover(ctx context.Context, mediaType string, dp DiscoverParams, page int) (Page, error) {
	p := c.langParams()
	for k, v := range dp {
		p.Set(k, v)
	}
	return c.paged(ctx, "/discover/"+mediaType, p, page, ttlLists, mediaType)
}

// DiscoverTV runs /discover/tv with the given filters.
func (c *Client) DiscoverTV(ctx context.Context, p DiscoverParams, page int) (Page, error) {
	return c.discover(ctx, "tv", p, page)
}

// DiscoverMovie runs /discover/movie with the given filters.
func (c *Client) DiscoverMovie(ctx context.Context, p DiscoverParams, page int) (Page, error) {
	return c.discover(ctx, "movie", p, page)
}

// Popular lists popular tv or movie titles.
func (c *Client) Popular(ctx context.Context, mediaType string, page int) (Page, error) {
	if err := checkMediaType(mediaType); err != nil {
		return Page{}, err
	}
	return c.paged(ctx, "/"+mediaType+"/popular", c.langParams(), page, ttlLists, mediaType)
}

// TopRated lists top rated tv or movie titles.
func (c *Client) TopRated(ctx context.Context, mediaType string, page int) (Page, error) {
	if err := checkMediaType(mediaType); err != nil {
		return Page{}, err
	}
	return c.paged(ctx, "/"+mediaType+"/top_rated", c.langParams(), page, ttlLists, mediaType)
}

// UpcomingMovies lists films about to open in the client's region.
func (c *Client) UpcomingMovies(ctx context.Context, page int) (Page, error) {
	p := c.langParams()
	p.Set("region", c.region())
	return c.paged(ctx, "/movie/upcoming", p, page, ttlLists, "movie")
}

// OnTheAir lists series with an episode in the coming week.
func (c *Client) OnTheAir(ctx context.Context, page int) (Page, error) {
	return c.paged(ctx, "/tv/on_the_air", c.langParams(), page, ttlLists, "tv")
}

// Recommendations lists TMDB's recommendations for one title.
func (c *Client) Recommendations(ctx context.Context, mediaType string, id, page int) (Page, error) {
	if err := checkMediaType(mediaType); err != nil {
		return Page{}, err
	}
	if id <= 0 {
		return Page{}, fmt.Errorf("tmdb: invalid %s id %d", mediaType, id)
	}
	return c.paged(ctx, "/"+mediaType+"/"+strconv.Itoa(id)+"/recommendations", c.langParams(), page, ttlLists, mediaType)
}

// Genres lists the genre names for tv or movie in the client's language.
func (c *Client) Genres(ctx context.Context, mediaType string) ([]Genre, error) {
	if err := checkMediaType(mediaType); err != nil {
		return nil, err
	}
	var out struct {
		Genres []Genre `json:"genres"`
	}
	if err := c.get(ctx, "/genre/"+mediaType+"/list", c.langParams(), ttlLists, &out); err != nil {
		return nil, err
	}
	return out.Genres, nil
}

// ProviderList lists streaming services offered in the client's region, ordered by that region's display priority.
func (c *Client) ProviderList(ctx context.Context, mediaType string) ([]Provider, error) {
	if err := checkMediaType(mediaType); err != nil {
		return nil, err
	}
	p := c.langParams()
	p.Set("watch_region", c.region())
	var out struct {
		Results []struct {
			Provider
			DisplayPriorities map[string]int `json:"display_priorities"`
		} `json:"results"`
	}
	if err := c.get(ctx, "/watch/providers/"+mediaType, p, ttlLists, &out); err != nil {
		return nil, err
	}
	list := make([]Provider, 0, len(out.Results))
	for _, r := range out.Results {
		pr := r.Provider
		if n, ok := r.DisplayPriorities[c.region()]; ok {
			pr.DisplayPriority = n
		}
		list = append(list, pr)
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].DisplayPriority < list[j].DisplayPriority })
	return list, nil
}

// List reads a public v3 list; its items carry media_type. Lists are edited by people, so they are cached an hour.
func (c *Client) List(ctx context.Context, id string, page int) (Page, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Page{}, fmt.Errorf("tmdb: list needs an id")
	}
	p := c.langParams()
	if page > 0 {
		p.Set("page", strconv.Itoa(page))
	}
	var out struct {
		Page         int      `json:"page"`
		TotalPages   int      `json:"total_pages"`
		TotalResults int      `json:"total_results"`
		ItemCount    int      `json:"item_count"`
		Items        []Result `json:"items"`
	}
	if err := c.get(ctx, "/list/"+url.PathEscape(id), p, ttlDetails, &out); err != nil {
		return Page{}, err
	}
	pg := Page{Page: out.Page, TotalPages: out.TotalPages, TotalResults: out.TotalResults, Results: out.Items}
	if pg.TotalResults == 0 {
		pg.TotalResults = out.ItemCount
	}
	if pg.Page == 0 {
		pg.Page, pg.TotalPages = 1, 1
	}
	return pg, nil
}

// Check verifies the key against /configuration; a bad key gives an error matching ErrAuth.
func (c *Client) Check(ctx context.Context) error {
	var raw json.RawMessage
	return c.get(ctx, "/configuration", nil, 0, &raw)
}
