// @file ratings_test.go
// @description Tests for the ratings cache: scores are kept a week (a second read asks OMDb nothing), "not found" is
// kept too, a hover card's cached read never calls OMDb, a refused key stops further calls and shows on Health, and
// without a key nothing is asked and Health says it is off.
package ratings

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/omdb"
	"reel/internal/outside"
	"reel/internal/settings"
	"reel/internal/store"
	"reel/internal/testutil"
)

func setup(t *testing.T, handler http.HandlerFunc) (*Service, *atomic.Int32) {
	t.Helper()
	app := testutil.NewApp(t)
	svc := settings.New(app, "test-secret")
	clients := outside.New(svc)
	var calls atomic.Int32
	if handler != nil {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			handler(w, r)
		}))
		t.Cleanup(srv.Close)
		c := omdb.New("k")
		c.BaseURL = srv.URL + "/"
		clients.SetOMDb(c)
	}
	return New(app, svc, clients), &calls
}

func TestScoresAreKeptAWeek(t *testing.T) {
	s, calls := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("i") == "tt0000404" {
			_, _ = w.Write([]byte(`{"Response":"False","Error":"Incorrect IMDb ID."}`))
			return
		}
		_, _ = w.Write([]byte(`{"imdbRating":"8.7","imdbVotes":"312,345","Metascore":"80","Ratings":[{"Source":"Rotten Tomatoes","Value":"96%"}],"Response":"True"}`))
	})
	ctx := context.Background()
	if got := s.get(ctx, "tt11280740", true); !got.SetUp || got.Found {
		t.Fatalf("cached read before any fetch = %+v", got)
	}
	if calls.Load() != 0 {
		t.Fatal("a cached read called OMDb")
	}
	got := s.get(ctx, "tt11280740", false)
	if !got.Found || got.IMDbRating != 8.7 || got.IMDbVotes != 312345 || got.RottenTomatoes != 96 || got.Metacritic != 80 {
		t.Fatalf("scores = %+v", got)
	}
	again := s.get(ctx, "tt11280740", false)
	if again != got || calls.Load() != 1 {
		t.Fatalf("second read = %+v after %d calls, want the kept scores after 1", again, calls.Load())
	}
	if c := s.get(ctx, "tt11280740", true); !c.Found || c.IMDbRating != 8.7 {
		t.Fatalf("cached read = %+v", c)
	}
	if nf := s.get(ctx, "tt0000404", false); nf.Found || !nf.SetUp || nf.Error != "" {
		t.Fatalf("not found = %+v", nf)
	}
	s.get(ctx, "tt0000404", false)
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2 (not found is kept as well)", calls.Load())
	}
	// A week later the scores are asked again.
	_ = store.Exec(s.App.DB(), `UPDATE ratings SET fetched_at = '2020-01-01 00:00:00' WHERE imdb_id = 'tt11280740'`, dbx.Params{})
	s.get(ctx, "tt11280740", false)
	if calls.Load() != 3 {
		t.Fatalf("calls = %d, want a fresh call for stale scores", calls.Load())
	}
	h, state, line := s.Health()
	if !h.SetUp || h.CallsToday != 3 || state != "ok" || line != "3 of 1,000 calls today" {
		t.Fatalf("health = %+v %q %q", h, state, line)
	}
}

func TestARefusedKeyStopsAsking(t *testing.T) {
	s, calls := setup(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"Response":"False","Error":"Invalid API key!"}`))
	})
	ctx := context.Background()
	first := s.get(ctx, "tt0903747", false)
	if first.Found || first.Error == "" {
		t.Fatalf("first = %+v", first)
	}
	s.get(ctx, "tt0944947", false)
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want OMDb asked once after it refused the key", calls.Load())
	}
	h, state, _ := s.Health()
	if !h.KeyRefused || state != "bad" {
		t.Fatalf("health = %+v %q", h, state)
	}
}

func TestWithoutAKeyNothingIsAsked(t *testing.T) {
	s, _ := setup(t, nil)
	if got := s.get(context.Background(), "tt0903747", false); got.SetUp || got.Found {
		t.Fatalf("scores = %+v", got)
	}
	h, state, _ := s.Health()
	if h.SetUp || state != "off" {
		t.Fatalf("health = %+v %q", h, state)
	}
}
