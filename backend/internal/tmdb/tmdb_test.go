// @file tmdb_test.go
// @description Tests for the TMDB client against an httptest server serving fixtures modeled on real v3 answers. No
// network. They pin the decoding of appended parts, the language fallback, auth modes, caching, 429 handling and that
// the key never leaks into errors.
package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

const testKey = "abc123secretkey"

type recorder struct {
	mu   sync.Mutex
	reqs []*http.Request
}

func (r *recorder) add(req *http.Request) {
	r.mu.Lock()
	r.reqs = append(r.reqs, req)
	r.mu.Unlock()
}

func (r *recorder) count(path string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, q := range r.reqs {
		if path == "" || q.URL.Path == path {
			n++
		}
	}
	return n
}

func (r *recorder) last() *http.Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reqs[len(r.reqs)-1]
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// serve starts a server whose routes map a path to a fixture name, or to a handler for anything special.
func serve(t *testing.T, routes map[string]any) (*Client, *recorder) {
	t.Helper()
	rec := &recorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r)
		switch h := routes[r.URL.Path].(type) {
		case string:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(fixture(t, h))
		case http.HandlerFunc:
			h(w, r)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write(fixture(t, "error_404.json"))
		}
	}))
	t.Cleanup(srv.Close)
	c := New(testKey)
	c.Language, c.Region = "nl-NL", "NL" // not the fallback language, so a test can tell the two apart
	c.BaseURL = srv.URL
	return c, rec
}

func TestTVDecodesAppendedParts(t *testing.T) {
	c, rec := serve(t, map[string]any{"/tv/95480": "tv_95480.json"})
	tv, err := c.TV(context.Background(), 95480)
	if err != nil {
		t.Fatal(err)
	}
	q := rec.last().URL.Query()
	if q.Get("api_key") != testKey || q.Get("language") != "nl-NL" ||
		q.Get("append_to_response") != tvAppend || q.Get("include_image_language") != "nl,en,null" ||
		q.Get("include_video_language") != "nl,en" {
		t.Fatalf("query = %v", q)
	}
	if tv.Name != "Slow Horses" || tv.NumberOfSeasons != 5 || len(tv.Genres) != 3 || tv.Networks[0].Name != "Apple TV+" {
		t.Fatalf("base fields: %+v", tv)
	}
	if tv.ExternalIDs.IMDBID != "tt5875444" || tv.ExternalIDs.TVDBID != 382182 {
		t.Fatalf("external ids: %+v", tv.ExternalIDs)
	}
	if tv.Certification("nl") != "16" || len(tv.ContentRatings) != 3 {
		t.Fatalf("content ratings: %+v", tv.ContentRatings)
	}
	if len(tv.Credits.Cast) != 2 || tv.Credits.Cast[0].Character != "Jackson Lamb" || tv.Credits.Crew[0].Job != "Showrunner" {
		t.Fatalf("credits: %+v", tv.Credits)
	}
	if tv.Recommendations.TotalResults != 40 || tv.Recommendations.Results[0].Kind() != "series" {
		t.Fatalf("recommendations: %+v", tv.Recommendations)
	}
	if tv.Similar.Results[0].MediaType != "tv" {
		t.Fatalf("similar media type not stamped: %+v", tv.Similar.Results[0])
	}
	if len(tv.Videos) != 1 || tv.Videos[0].Key != "dQ1Xmn7JQc0" || !tv.Videos[0].Official {
		t.Fatalf("videos: %+v", tv.Videos)
	}
	nl := tv.WatchProviders["NL"]
	if len(nl.Flatrate) != 1 || nl.Flatrate[0].ID != 350 || nl.Flatrate[0].Name != "Apple TV+" || nl.Link == "" {
		t.Fatalf("providers: %+v", tv.WatchProviders)
	}
	if len(tv.Images.Logos) != 1 || len(tv.Images.Posters) != 2 || tv.Images.Backdrops[0].ISO6391 != "" {
		t.Fatalf("images: %+v", tv.Images)
	}
	if len(tv.AlternativeTitles) != 3 || tv.AlternativeTitles[0] != "Slow Horses : Les Chevaux lents" {
		t.Fatalf("alternative titles (deduped): %v", tv.AlternativeTitles)
	}
	if tv.NextEpisodeToAir != nil || tv.LastEpisodeToAir == nil || tv.LastEpisodeToAir.EpisodeNumber != 6 {
		t.Fatalf("episodes to air: %+v %+v", tv.NextEpisodeToAir, tv.LastEpisodeToAir)
	}
	// Overview present: no fallback request.
	if n := rec.count(""); n != 1 {
		t.Fatalf("requests = %d, want 1", n)
	}
	// The flattened shape round-trips through our own JSON for the frontend.
	b, _ := json.Marshal(tv)
	if !strings.Contains(string(b), `"watch_providers":{"BE"`) || !strings.Contains(string(b), `"content_ratings":[{`) {
		t.Fatalf("marshal shape: %s", b)
	}
}

func TestTVFallbackFillsBlankOverviewOnly(t *testing.T) {
	var nl map[string]any
	if err := json.Unmarshal(fixture(t, "tv_95480.json"), &nl); err != nil {
		t.Fatal(err)
	}
	nl["overview"] = ""
	nlBody, _ := json.Marshal(nl)
	en := `{"id":95480,"name":"Slow Horses","overview":"A team of MI5 agents.","tagline":"Failure is an option.",
		"seasons":[{"season_number":1,"overview":"Season one in English."},{"season_number":2,"overview":"English two."}],
		"last_episode_to_air":{"episode_number":6,"season_number":5,"name":"How to Catch a Fox","overview":"x"}}`
	c, rec := serve(t, map[string]any{"/tv/95480": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("language") == "en-US" {
			if r.URL.Query().Get("append_to_response") != "" {
				t.Errorf("fallback should fetch the bare object")
			}
			_, _ = w.Write([]byte(en))
			return
		}
		_, _ = w.Write(nlBody)
	})})
	tv, err := c.TV(context.Background(), 95480)
	if err != nil {
		t.Fatal(err)
	}
	if tv.Overview != "A team of MI5 agents." || tv.Tagline != "Failure is an option." {
		t.Fatalf("blanks not filled: %q %q", tv.Overview, tv.Tagline)
	}
	if tv.Seasons[0].Overview != "Season one in English." || tv.Seasons[1].Overview != "Het team onderzoekt de dood van een oude spion." {
		t.Fatalf("season overviews: %+v", tv.Seasons)
	}
	if tv.LastEpisodeToAir.Name != "Hoe je een vos vangt" {
		t.Fatalf("filled a non-blank name: %q", tv.LastEpisodeToAir.Name)
	}
	if n := rec.count(""); n != 2 {
		t.Fatalf("requests = %d, want 2", n)
	}
	// Both answers are cached: a second call costs nothing.
	if _, err := c.TV(context.Background(), 95480); err != nil || rec.count("") != 2 {
		t.Fatalf("second call: err %v, requests %d", err, rec.count(""))
	}
}

func TestFallbackOffWhenSameLanguage(t *testing.T) {
	c, rec := serve(t, map[string]any{"/movie/693134": "movie_693134.json"})
	c.FallbackLanguage = "nl-NL"
	m, err := c.Movie(context.Background(), 693134)
	if err != nil {
		t.Fatal(err)
	}
	if m.Overview != "" || rec.count("") != 1 {
		t.Fatalf("fallback ran: overview %q, requests %d", m.Overview, rec.count(""))
	}
}

func TestSeasonFallbackPerEpisode(t *testing.T) {
	c, rec := serve(t, map[string]any{"/tv/95480/season/1": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("language") == "en-US" {
			_, _ = w.Write(fixture(t, "season_95480_1_en.json"))
			return
		}
		_, _ = w.Write(fixture(t, "season_95480_1.json"))
	})})
	s, err := c.Season(context.Background(), 95480, 1)
	if err != nil {
		t.Fatal(err)
	}
	if s.EpisodeCount != 3 || s.Name != "Seizoen 1" || s.Overview != "Disgraced MI5 agents work in Slough House." {
		t.Fatalf("season: %+v", s.SeasonSummary)
	}
	e := s.Episodes
	if e[0].Name != "Mislukkelingen" || e[0].Overview != "River Cartwright verpest een oefening en belandt in Slough House." {
		t.Fatalf("Dutch episode overwritten: %+v", e[0])
	}
	if e[1].Name != "Work Drinks" || e[1].Overview != "The slow horses look into a kidnapping." {
		t.Fatalf("placeholder not replaced: %+v", e[1])
	}
	// Both languages only have a placeholder: keep the Dutch one.
	if e[2].Name != "Aflevering 3" || e[2].Overview != "" {
		t.Fatalf("episode 3: %+v", e[2])
	}
	if rec.count("") != 2 {
		t.Fatalf("requests = %d", rec.count(""))
	}
}

func TestMovieDecodeAndReleaseHelpers(t *testing.T) {
	c, rec := serve(t, map[string]any{"/movie/693134": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("language") == "en-US" {
			_, _ = w.Write(fixture(t, "movie_693134_en.json"))
			return
		}
		_, _ = w.Write(fixture(t, "movie_693134.json"))
	})})
	m, err := c.Movie(context.Background(), 693134)
	if err != nil {
		t.Fatal(err)
	}
	if rec.reqs[0].URL.Query().Get("append_to_response") != movieAppend {
		t.Fatalf("append = %q", rec.reqs[0].URL.Query().Get("append_to_response"))
	}
	if m.Overview == "" || !strings.HasPrefix(m.Overview, "Follow the mythic") || m.Tagline != "Long live the fighters." {
		t.Fatalf("fallback: %q %q", m.Overview, m.Tagline)
	}
	if m.IMDBID != "tt15239678" || m.Runtime != 167 || m.Collection == nil || m.Collection.ID != 726871 {
		t.Fatalf("base: %+v", m)
	}
	if m.DigitalRelease("NL") != "2024-04-25" || m.DigitalRelease("us") != "2024-04-16" {
		t.Fatalf("digital NL %q US %q", m.DigitalRelease("NL"), m.DigitalRelease("us"))
	}
	// No digital date in DE or BE: earliest anywhere.
	if m.DigitalRelease("DE") != "2024-04-16" || m.DigitalRelease("BE") != "2024-04-16" {
		t.Fatalf("digital fallback %q", m.DigitalRelease("DE"))
	}
	if m.Certification("NL") != "12" || m.Certification("US") != "PG-13" || m.Certification("BE") != "" {
		t.Fatalf("certification %q %q", m.Certification("NL"), m.Certification("US"))
	}
	if len(m.AlternativeTitles) != 3 || m.AlternativeTitles[0] != "Dune: Deel Twee" {
		t.Fatalf("alt titles from \"titles\": %v", m.AlternativeTitles)
	}
	if m.WatchProviders["NL"].Rent[0].Name != "Apple TV" || len(m.Videos) != 1 || m.Similar.Results[0].Kind() != "film" {
		t.Fatalf("parts: %+v", m.WatchProviders)
	}
}

func TestBearerToken(t *testing.T) {
	c, rec := serve(t, map[string]any{"/configuration": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"images":{}}`))
	})})
	c.APIKey = "eyJhbGciOiJIUzI1NiJ9.payload.sig"
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	r := rec.last()
	if r.Header.Get("Authorization") != "Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig" || r.URL.Query().Has("api_key") {
		t.Fatalf("auth: header %q query %q", r.Header.Get("Authorization"), r.URL.RawQuery)
	}
}

func TestErrorsMapAndNeverLeakKey(t *testing.T) {
	c, _ := serve(t, map[string]any{"/configuration": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write(fixture(t, "error_401.json"))
	})})
	err := c.Check(context.Background())
	if !errors.Is(err, ErrAuth) || strings.Contains(err.Error(), testKey) {
		t.Fatalf("check err = %v", err)
	}
	_, err = c.TV(context.Background(), 1)
	var se *StatusError
	if !errors.Is(err, ErrNotFound) || !errors.As(err, &se) || se.Status != 404 || strings.Contains(err.Error(), testKey) {
		t.Fatalf("404 err = %v", err)
	}

	// A transport failure: net/http's url.Error would print the full URL with api_key.
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	c2 := New(testKey)
	c2.BaseURL = srv.URL
	err = c2.Check(context.Background())
	if err == nil || strings.Contains(err.Error(), testKey) {
		t.Fatalf("transport err = %v", err)
	}
}

func TestCacheAndClear(t *testing.T) {
	c, rec := serve(t, map[string]any{"/genre/tv/list": "genres_tv.json"})
	for range 3 {
		g, err := c.Genres(context.Background(), "tv")
		if err != nil || len(g) != 5 || g[3].Name != "Misdaad" {
			t.Fatalf("genres %v %v", g, err)
		}
	}
	if rec.count("") != 1 {
		t.Fatalf("requests = %d, want 1 (cached)", rec.count(""))
	}
	for k := range c.cache.m {
		if strings.Contains(k, testKey) {
			t.Fatalf("cache key holds the API key: %q", k)
		}
	}
	c.ClearCache()
	if _, err := c.Genres(context.Background(), "tv"); err != nil || rec.count("") != 2 {
		t.Fatalf("after clear: %v, requests %d", err, rec.count(""))
	}
}

func TestCacheEviction(t *testing.T) {
	cc := newCache(3)
	cc.put("a", []byte("1"), time.Hour)
	cc.put("b", []byte("2"), time.Minute)
	cc.put("c", []byte("3"), 2*time.Hour)
	cc.put("d", []byte("4"), time.Hour)
	if _, ok := cc.get("b"); ok {
		t.Fatal("soonest-expiring entry should be evicted")
	}
	for _, k := range []string{"a", "c", "d"} {
		if _, ok := cc.get(k); !ok {
			t.Fatalf("%s evicted", k)
		}
	}
	cc.put("e", []byte("5"), -time.Second) // already expired entries go first
	cc.put("f", []byte("6"), time.Hour)
	if len(cc.m) > 3 {
		t.Fatalf("cache size %d", len(cc.m))
	}
}

func TestRetryOnce429(t *testing.T) {
	calls := 0
	c, _ := serve(t, map[string]any{"/tv/popular": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write(fixture(t, "search_tv.json"))
	})})
	p, err := c.Popular(context.Background(), "tv", 2)
	if err != nil || calls != 2 || p.Results[0].Kind() != "series" {
		t.Fatalf("p=%+v err=%v calls=%d", p, err, calls)
	}

	c2, rec := serve(t, map[string]any{"/tv/popular": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	})})
	_, err = c2.Popular(context.Background(), "tv", 1)
	var se *StatusError
	if !errors.As(err, &se) || se.Status != 429 || rec.count("") != 2 {
		t.Fatalf("err=%v requests=%d", err, rec.count(""))
	}
}

func TestRetryAfterCapped(t *testing.T) {
	h := http.Header{}
	h.Set("Retry-After", "120")
	if d := retryAfter(h); d != maxRetryAfter {
		t.Fatalf("retryAfter = %v", d)
	}
	if d := retryAfter(http.Header{}); d != time.Second {
		t.Fatalf("default retryAfter = %v", d)
	}
}

func TestBucketPaces(t *testing.T) {
	b := newBucket(100, 1)
	start := time.Now()
	for range 6 {
		if err := b.wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	// One token up front, then five at 10 ms each.
	if el := time.Since(start); el < 40*time.Millisecond {
		t.Fatalf("6 tokens in %v: not paced", el)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	slow := newBucket(1, 1)
	_ = slow.wait(context.Background())
	if err := slow.wait(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled wait = %v", err)
	}
}

func TestBodyCap(t *testing.T) {
	c, _ := serve(t, map[string]any{"/configuration": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"x":"`))
		_, _ = w.Write([]byte(strings.Repeat("a", maxBody)))
		_, _ = w.Write([]byte(`"}`))
	})})
	if err := c.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("err = %v", err)
	}
}

func TestSearchAndKinds(t *testing.T) {
	c, rec := serve(t, map[string]any{
		"/search/tv":                "search_tv.json",
		"/search/movie":             "search_tv.json",
		"/trending/all/week":        "trending_all_week.json",
		"/search/multi":             "trending_all_week.json",
		"/movie/upcoming":           "search_tv.json",
		"/tv/on_the_air":            "search_tv.json",
		"/tv/95480/recommendations": "search_tv.json",
	})
	ctx := context.Background()
	p, err := c.SearchTV(ctx, "slow horses", 2022)
	if err != nil {
		t.Fatal(err)
	}
	q := rec.last().URL.Query()
	if q.Get("query") != "slow horses" || q.Get("first_air_date_year") != "2022" || q.Get("include_adult") != "false" {
		t.Fatalf("query %v", q)
	}
	r := p.Results[0]
	if r.MediaType != "tv" || r.Kind() != "series" || r.DisplayTitle() != "Slow Horses" || r.Year() != 2022 {
		t.Fatalf("result %+v", r)
	}
	if _, err := c.SearchMovie(ctx, "dune", 2024); err != nil || rec.last().URL.Query().Get("year") != "2024" {
		t.Fatalf("search movie: %v %v", err, rec.last().URL.Query())
	}
	tr, err := c.Trending(ctx, "all", "week", 1)
	if err != nil {
		t.Fatal(err)
	}
	if tr.TotalPages != 500 || tr.Results[0].Kind() != "film" || tr.Results[0].Year() != 2024 || tr.Results[1].Kind() != "series" ||
		tr.Results[2].Kind() != "" || tr.Results[2].ProfilePath == "" || tr.Results[2].KnownForDepartment != "Acting" {
		t.Fatalf("trending %+v", tr.Results)
	}
	if _, err := c.SearchMulti(ctx, "oldman", 2); err != nil || rec.last().URL.Query().Get("page") != "2" {
		t.Fatalf("multi: %v", err)
	}
	if _, err := c.UpcomingMovies(ctx, 1); err != nil || rec.last().URL.Query().Get("region") != "NL" {
		t.Fatalf("upcoming: %v %v", err, rec.last().URL.Query())
	}
	if _, err := c.OnTheAir(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if rp, err := c.Recommendations(ctx, "tv", 95480, 1); err != nil || rp.Results[0].MediaType != "tv" {
		t.Fatalf("recommendations: %v", err)
	}
	for _, bad := range []func() error{
		func() error { _, err := c.Trending(ctx, "person", "week", 1); return err },
		func() error { _, err := c.Trending(ctx, "all", "month", 1); return err },
		func() error { _, err := c.Popular(ctx, "../x", 1); return err },
		func() error { _, err := c.Genres(ctx, "anime"); return err },
		func() error { _, _, err := c.Find(ctx, "tt1", "tmdb_id"); return err },
	} {
		if bad() == nil {
			t.Fatal("bad input accepted")
		}
	}
}

func TestFind(t *testing.T) {
	c, rec := serve(t, map[string]any{"/find/tt5875444": "find_tt5875444.json"})
	tv, movies, err := c.Find(context.Background(), "tt5875444", "imdb_id")
	if err != nil {
		t.Fatal(err)
	}
	if len(tv) != 1 || tv[0].ID != 95480 || tv[0].Kind() != "series" || len(movies) != 0 {
		t.Fatalf("tv %+v movies %+v", tv, movies)
	}
	if rec.last().URL.Query().Get("external_source") != "imdb_id" {
		t.Fatal("external_source missing")
	}
}

func TestDiscoverPassthrough(t *testing.T) {
	c, rec := serve(t, map[string]any{"/discover/movie": "trending_all_week.json"})
	p, err := c.DiscoverMovie(context.Background(), DiscoverParams{
		"with_watch_providers": "8|1899", "watch_region": "NL", "sort_by": "popularity.desc",
		"vote_count.gte": "50", "api_key": "attacker",
	}, 3)
	if err != nil {
		t.Fatal(err)
	}
	q := rec.last().URL.Query()
	if q.Get("with_watch_providers") != "8|1899" || q.Get("vote_count.gte") != "50" || q.Get("page") != "3" ||
		q.Get("language") != "nl-NL" || q.Get("api_key") != testKey {
		t.Fatalf("query %v", q)
	}
	// Discover rows keep TMDB's media_type where present and get "movie" where absent.
	if p.Results[1].MediaType != "tv" || p.Results[0].MediaType != "movie" {
		t.Fatalf("media types %+v", p.Results)
	}
	if _, err := c.DiscoverTV(context.Background(), nil, 0); err == nil {
		t.Fatal("discover/tv has no route here and should 404")
	}
}

func TestProviderListSortedForRegion(t *testing.T) {
	c, rec := serve(t, map[string]any{"/watch/providers/tv": "providers_tv.json"})
	list, err := c.ProviderList(context.Background(), "tv")
	if err != nil {
		t.Fatal(err)
	}
	if rec.last().URL.Query().Get("watch_region") != "NL" {
		t.Fatal("watch_region missing")
	}
	var names []string
	for _, p := range list {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "Netflix,Videoland,HBO Max,Apple TV+" {
		t.Fatalf("order %v", names)
	}
}

func TestList(t *testing.T) {
	c, rec := serve(t, map[string]any{"/list/8299473": "list_8299473.json"})
	p, err := c.List(context.Background(), "8299473", 1)
	if err != nil {
		t.Fatal(err)
	}
	if p.TotalResults != 2 || p.Results[0].Kind() != "film" || p.Results[1].Kind() != "series" {
		t.Fatalf("list %+v", p)
	}
	if _, err := c.List(context.Background(), "../../configuration", 1); err == nil {
		t.Fatal("escaped id should not reach another endpoint")
	}
	if got := rec.last().URL.EscapedPath(); !strings.HasPrefix(got, "/list/") {
		t.Fatalf("path %q", got)
	}
}

func TestDefaultsOnZeroClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("language") != "en-US" {
			t.Errorf("language %q", r.URL.Query().Get("language"))
		}
		_, _ = w.Write(fixture(t, "genres_tv.json"))
	}))
	defer srv.Close()
	c := &Client{APIKey: testKey, BaseURL: srv.URL}
	if _, err := c.Genres(context.Background(), "movie"); err != nil {
		t.Fatal(err)
	}
}

func TestResultYearAndKindWithoutMediaType(t *testing.T) {
	r := Result{Title: "X", ReleaseDate: "1999-03-31"}
	if r.Kind() != "film" || r.Year() != 1999 {
		t.Fatalf("%+v", r)
	}
	if (Result{Name: "Y", FirstAirDate: "bad"}).Kind() != "series" || (Result{}).Year() != 0 {
		t.Fatal("series/empty")
	}
}
