// @file shelves_test.go
// @description Tests for Discover's new rows and the person page against a temporary database and a stub TMDB:
// Returning soon (soonest first, one per series, the season it starts), Popular in your household (others only, with
// who, the person's own left out), Finish the collection (collections looked up for films that lack one, kept when the
// library has some but not all parts), decade filters, the filmography (one line per title, talk shows left out),
// videos (YouTube only, trailers first) and the crew worth a page.
package discover

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/library"
	"reel/internal/outside"
	"reel/internal/settings"
	"reel/internal/store"
	"reel/internal/testutil"
	"reel/internal/tmdb"
)

func newService(t *testing.T, routes map[string]string) (*Service, *tmdb.Client) {
	t.Helper()
	app := testutil.NewApp(t)
	svc := settings.New(app, "test-secret")
	clients := outside.New(svc)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if body, ok := routes[r.URL.Path]; ok {
			_, _ = io.WriteString(w, body)
			return
		}
		w.WriteHeader(404)
		_, _ = io.WriteString(w, `{"status_code":34,"status_message":"not found"}`)
	}))
	t.Cleanup(srv.Close)
	c := tmdb.New("k")
	c.BaseURL = srv.URL
	clients.SetTMDB(c)
	lib := library.New(app, svc, clients, nil, nil)
	return New(app, svc, clients, lib), c
}

func title(t *testing.T, s *Service, kind string, tmdbID int, name string, extra dbx.Params) string {
	t.Helper()
	cols := dbx.Params{"kind": kind, "tmdb_id": tmdbID, "title": name, "sort_title": strings.ToLower(name), "poster": "/p.jpg", "match": "matched",
		"added_at": "2020-01-01 00:00:00", "extra": "{}", "genres": "[]"}
	for k, v := range extra {
		cols[k] = v
	}
	id, err := store.Insert(s.App.DB(), "titles", cols)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func episode(t *testing.T, s *Service, titleID string, season, number int, air string) {
	t.Helper()
	if _, err := store.Insert(s.App.DB(), "episodes", dbx.Params{"title_id": titleID, "season": season, "number": number, "air_date": air, "following": true}); err != nil {
		t.Fatal(err)
	}
}

func day(offset int) string { return time.Now().UTC().AddDate(0, 0, offset).Format(store.DateLayout) }

func TestReturningSoonListsTheNextEpisodeOfLibrarySeries(t *testing.T) {
	s, _ := newService(t, nil)
	a := title(t, s, "series", 1, "Slow Horses", nil)
	episode(t, s, a, 5, 1, day(12))
	episode(t, s, a, 5, 2, day(19))
	b := title(t, s, "series", 2, "Shrinking", nil)
	episode(t, s, b, 3, 4, day(2))
	c := title(t, s, "series", 3, "Far Away", nil)
	episode(t, s, c, 2, 1, day(90))
	d := title(t, s, "series", 4, "Specials Only", nil)
	episode(t, s, d, 0, 1, day(3))
	sh := s.returningShelf()
	if len(sh.Items) != 2 {
		t.Fatalf("items = %+v", sh.Items)
	}
	if sh.Items[0].Title != "Shrinking" || sh.Items[0].Note != "S3 E4" || sh.Items[0].When != day(2) {
		t.Errorf("first = %+v", sh.Items[0])
	}
	if sh.Items[1].Title != "Slow Horses" || sh.Items[1].Note != "Season 5" || sh.Items[1].When != day(12) {
		t.Errorf("second = %+v", sh.Items[1])
	}
	if minItems(sh.ID) != 4 {
		t.Error("Returning soon should need four titles to show")
	}
}

func TestHouseholdLeavesOutYourOwnAndSaysWho(t *testing.T) {
	s, _ := newService(t, nil)
	me := testutil.CreateUser(t, s.App, "jelle@example.com", "password123")
	nina := testutil.CreateUser(t, s.App, "nina@example.com", "password123")
	nina.Set("name", "Nina")
	if err := s.App.Save(nina); err != nil {
		t.Fatal(err)
	}
	sam := testutil.CreateUser(t, s.App, "sam@example.com", "password123")
	recent := store.Stamp(time.Now().Add(-48 * time.Hour))
	dune := title(t, s, "film", 10, "Dune", nil)
	bear := title(t, s, "series", 11, "The Bear", dbx.Params{"added_by": sam.Id, "added_at": recent})
	mine := title(t, s, "film", 12, "Sicario", nil)
	old := title(t, s, "film", 13, "Old", nil)
	watch := func(user, titleID, at string) {
		if _, err := store.Insert(s.App.DB(), "progress", dbx.Params{"user_id": user, "title_id": titleID, "episode_id": "", "position": 10, "updated_at": at}); err != nil {
			t.Fatal(err)
		}
	}
	watch(nina.Id, dune, recent)
	watch(sam.Id, dune, recent)
	watch(nina.Id, mine, recent)
	watch(me.Id, mine, recent)
	watch(sam.Id, old, "2020-01-01 00:00:00")
	sh := s.householdShelf(me.Id, "")
	if len(sh.Items) != 2 {
		t.Fatalf("items = %+v", sh.Items)
	}
	if sh.Items[0].Title != "Dune" || len(sh.Items[0].Who) != 2 || !contains(sh.Items[0].Who, "Nina") || !contains(sh.Items[0].Who, "sam") {
		t.Errorf("first = %+v (two people come first)", sh.Items[0])
	}
	if sh.Items[1].Title != "The Bear" || len(sh.Items[1].Who) != 1 {
		t.Errorf("second = %+v (added by Sam)", sh.Items[1])
	}
	_ = bear
	if films := s.householdShelf(me.Id, "film"); len(films.Items) != 1 {
		t.Errorf("films only = %+v", films.Items)
	}
}

const collectionJSON = `{"id":726871,"name":"Dune","poster_path":"/c.jpg","backdrop_path":"/b.jpg","parts":[
{"id":438631,"title":"Dune","release_date":"2021-09-15","poster_path":"/d1.jpg"},
{"id":693134,"title":"Dune: Part Two","release_date":"2024-02-27","poster_path":"/d2.jpg"},
{"id":1170608,"title":"Dune: Part Three","release_date":"2026-12-16","poster_path":"/d3.jpg"},
{"id":5,"title":"Rumoured","release_date":""}]}`

func TestFinishTheCollection(t *testing.T) {
	s, c := newService(t, map[string]string{
		"/movie/438631":      `{"id":438631,"title":"Dune","belongs_to_collection":{"id":726871,"name":"Dune"}}`,
		"/collection/726871": collectionJSON,
	})
	// One film whose collection is not known yet (added before Reel kept it), one known to have none.
	dune := title(t, s, "film", 438631, "Dune", nil)
	title(t, s, "film", 77, "Alone", dbx.Params{"extra": `{"collection_id":0}`})
	sh, err := s.collectionShelf(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if len(sh.Collections) != 1 || len(sh.Collections[0].Parts) != 3 {
		t.Fatalf("collections = %+v", sh.Collections)
	}
	var cid int
	_ = s.App.DB().NewQuery(`SELECT json_extract(extra, '$.collection_id') FROM titles WHERE id = {:id}`).Bind(dbx.Params{"id": dune}).Row(&cid)
	if cid != 726871 {
		t.Errorf("collection id kept = %d", cid)
	}
	cards := s.annotateCollections("", sh.Collections)
	if len(cards) != 1 || cards[0].Have != 1 || cards[0].Parts[0].Library == nil || cards[0].Parts[1].Library != nil {
		t.Fatalf("cards = %+v", cards)
	}
	// With every part in the library the card goes.
	title(t, s, "film", 693134, "Dune: Part Two", nil)
	title(t, s, "film", 1170608, "Dune: Part Three", nil)
	if cards := s.annotateCollections("", sh.Collections); len(cards) != 0 {
		t.Fatalf("a complete collection is still shown: %+v", cards)
	}
}

func TestDecadeParams(t *testing.T) {
	p, ok := decadeParams("1990", "film")
	if !ok || p["primary_release_date.gte"] != "1990-01-01" || p["primary_release_date.lte"] != "1999-12-31" || p["sort_by"] != "vote_average.desc" {
		t.Fatalf("film = %v", p)
	}
	p, ok = decadeParams("2020", "series")
	if !ok || p["first_air_date.gte"] != "2020-01-01" || p["first_air_date.lte"] != "2029-12-31" {
		t.Fatalf("series = %v", p)
	}
	for _, bad := range []string{"1995", "abc", "1800", ""} {
		if _, ok := decadeParams(bad, "film"); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestFilmographyFoldsRolesAndLeavesOutAppearances(t *testing.T) {
	cc := tmdb.CombinedCredits{
		Cast: []tmdb.Credit{
			{ID: 1, MediaType: "tv", Name: "Severance", Character: "Mark Scout", FirstAirDate: "2022-02-17", EpisodeCount: 19},
			{ID: 2, MediaType: "tv", Name: "Late Night", Character: "Self", FirstAirDate: "2014-01-01", GenreIDs: []int{10767}},
			{ID: 3, MediaType: "movie", Title: "Step Brothers", Character: "Derek", ReleaseDate: "2008-07-25"},
			{ID: 4, MediaType: "movie", Title: "Announced", Character: "Lead"},
		},
		Crew: []tmdb.Credit{{ID: 1, MediaType: "tv", Name: "Severance", Job: "Executive Producer", Department: "Production", FirstAirDate: "2022-02-17"}},
	}
	got := mergeCredits(cc)
	if len(got) != 3 {
		t.Fatalf("credits = %+v", got)
	}
	if got[0].Title != "Announced" || got[1].Title != "Severance" || got[2].Title != "Step Brothers" {
		t.Errorf("order = %s, %s, %s", got[0].Title, got[1].Title, got[2].Title)
	}
	sev := got[1]
	if len(sev.Roles) != 2 || sev.Roles[1] != "Executive Producer" || !contains(sev.Departments, "Production") || !contains(sev.Departments, "Acting") || sev.Episodes != 19 {
		t.Errorf("Severance = %+v", sev)
	}
}

func TestVideosAndCrew(t *testing.T) {
	v := videosOf([]tmdb.Video{
		{Key: "c1", Site: "YouTube", Type: "Clip", Official: true},
		{Key: "v1", Site: "Vimeo", Type: "Trailer"},
		{Key: "t1", Site: "YouTube", Type: "Trailer", Official: true, PublishedAt: "2022-01-01"},
		{Key: "t2", Site: "YouTube", Type: "Trailer", Official: true, PublishedAt: "2024-01-01"},
		{Key: "b1", Site: "YouTube", Type: "Behind the Scenes"},
		{Key: "s1", Site: "YouTube", Type: "Teaser"},
	})
	var keys []string
	for _, x := range v {
		keys = append(keys, x.Key)
	}
	if strings.Join(keys, ",") != "t2,t1,s1,c1" {
		t.Fatalf("videos = %v", keys)
	}
	crew := crewOf(tmdb.Credits{Crew: []tmdb.Crew{
		{ID: 9, Name: "Gaffer", Job: "Gaffer"},
		{ID: 2, Name: "Ben Stiller", Job: "Director"},
		{ID: 2, Name: "Ben Stiller", Job: "Director"},
		{ID: 3, Name: "Mark Friedman", Job: "Producer"},
	}}, []tmdb.Creator{{ID: 1, Name: "Dan Erickson"}})
	if len(crew) != 3 || crew[0].Job != "Creator" || crew[1].Name != "Ben Stiller" || crew[2].Job != "Producer" {
		t.Fatalf("crew = %+v", crew)
	}
}
