// @file trakt_test.go
// @description Tests for the Trakt list reader against an httptest server with fixtures shaped like Trakt's list
// items: headers, pagination, season/episode folding, errors and URL parsing. No network.
package trakt

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const testClientID = "trakt-client-id-secret"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func server(t *testing.T) *Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("trakt-api-version") != "2" || r.Header.Get("trakt-api-key") != testClientID {
			t.Errorf("headers %v", r.Header)
		}
		if r.URL.Query().Get("limit") != "100" {
			t.Errorf("limit %q", r.URL.Query().Get("limit"))
		}
		switch r.URL.Path {
		case "/users/jelle/lists/kerst/items":
			w.Header().Set("X-Pagination-Page-Count", "2")
			if r.URL.Query().Get("page") == "2" {
				_, _ = w.Write(fixture(t, "list_items_p2.json"))
				return
			}
			_, _ = w.Write(fixture(t, "list_items_p1.json"))
		case "/users/jelle/watchlist":
			_, _ = w.Write(fixture(t, "watchlist.json"))
		case "/users/jelle/lists/private/items":
			w.WriteHeader(http.StatusUnauthorized)
		case "/users/jelle/lists/broken/items":
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return &Client{ClientID: testClientID, BaseURL: srv.URL}
}

func TestListItemsPagesAndFolds(t *testing.T) {
	c := server(t)
	items, err := c.ListItems(context.Background(), "jelle", "kerst")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		got = append(got, it.Type+":"+it.Title)
	}
	// The season of Slow Horses folds into the show already listed; the episode becomes Breaking Bad; the person is skipped.
	want := "movie:Dune: Part Two,show:Slow Horses,show:Breaking Bad,movie:Zwartboek"
	if strings.Join(got, ",") != want {
		t.Fatalf("items\n got %s\nwant %s", strings.Join(got, ","), want)
	}
	if items[0].TMDBID != 693134 || items[0].IMDBID != "tt15239678" || items[0].Year != 2024 || items[0].TVDBID != 0 {
		t.Fatalf("movie ids %+v", items[0])
	}
	if items[1].TMDBID != 95480 || items[1].TVDBID != 382182 {
		t.Fatalf("show ids %+v", items[1])
	}
}

func TestWatchlist(t *testing.T) {
	c := server(t)
	for _, get := range []func() ([]ListItem, error){
		func() ([]ListItem, error) { return c.Watchlist(context.Background(), "jelle") },
		func() ([]ListItem, error) { return c.ListItems(context.Background(), "jelle", "watchlist") },
	} {
		items, err := get()
		if err != nil || len(items) != 2 || items[1].Title != "De Luizenmoeder" || items[1].Type != "show" {
			t.Fatalf("items %+v err %v", items, err)
		}
	}
}

func TestErrors(t *testing.T) {
	c := server(t)
	ctx := context.Background()
	if _, err := c.ListItems(ctx, "jelle", "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("404: %v", err)
	}
	if _, err := c.ListItems(ctx, "jelle", "private"); !errors.Is(err, ErrAuth) || strings.Contains(err.Error(), testClientID) {
		t.Fatalf("401: %v", err)
	}
	var se *StatusError
	if _, err := c.ListItems(ctx, "jelle", "broken"); !errors.As(err, &se) || se.Status != 503 {
		t.Fatalf("503: %v", err)
	}
	if _, err := c.ListItems(ctx, "../admin", "x"); err == nil {
		t.Fatal("bad user accepted")
	}
}

func TestParseListURL(t *testing.T) {
	cases := []struct {
		in, user, slug string
		ok             bool
	}{
		{"https://trakt.tv/users/jelle/lists/kerst-2026?sort=rank,asc", "jelle", "kerst-2026", true},
		{"https://app.trakt.tv/users/sean_k/lists/top-100/", "sean_k", "top-100", true},
		{"trakt.tv/users/jelle/watchlist", "jelle", "watchlist", true},
		{"https://trakt.tv/users/jelle/watchlist?display=movie", "jelle", "watchlist", true},
		{"jelle/kerst", "jelle", "kerst", true},
		{"jelle/watchlist", "jelle", "watchlist", true},
		{" jelle/kerst?x=1 ", "jelle", "kerst", true},
		{"https://evil.example/users/jelle/lists/kerst", "", "", false},
		{"https://trakt.tv/lists/123456", "", "", false},
		{"https://trakt.tv/users/jelle/lists", "", "", false},
		{"jelle", "", "", false},
		{"a/b/c", "", "", false},
		{"../x", "", "", false},
		{"", "", "", false},
	}
	for _, tc := range cases {
		u, s, ok := ParseListURL(tc.in)
		if u != tc.user || s != tc.slug || ok != tc.ok {
			t.Errorf("ParseListURL(%q) = %q %q %v", tc.in, u, s, ok)
		}
	}
}
