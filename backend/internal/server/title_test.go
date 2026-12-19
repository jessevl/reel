// @file title_test.go
// @description One address per title through the real router: a library title is found by kind and TMDB number
// (the app's /title/{kind}/{tmdbId}), a title outside the library answers 404 there and TMDB's details instead, and the
// ratings route answers without an OMDb key (TMDB only) instead of failing.
package server_test

import (
	"strings"
	"testing"
)

func TestOneAddressPerTitle(t *testing.T) {
	f := newFlow(t)
	id := f.add(t)

	rec := f.do("GET", "/v1/titles/tmdb/series/4242", f.user, "")
	if rec.Code != 200 {
		t.Fatalf("by TMDB number: %d %s", rec.Code, rec.Body)
	}
	if got := decode(t, rec)["title"].(map[string]any)["id"]; got != id {
		t.Fatalf("by TMDB number answered %v, want %s", got, id)
	}
	for _, path := range []string{"/v1/titles/tmdb/film/4242", "/v1/titles/tmdb/series/1", "/v1/titles/tmdb/show/4242", "/v1/titles/tmdb/series/x"} {
		if rec := f.do("GET", path, f.user, ""); rec.Code != 404 {
			t.Errorf("%s: %d, want 404", path, rec.Code)
		}
	}

	rec = f.do("GET", "/v1/discover/title/series/4242", f.user, "")
	if rec.Code != 200 {
		t.Fatalf("details: %d %s", rec.Code, rec.Body)
	}
	p := decode(t, rec)
	if lib, _ := p["library"].(map[string]any); lib == nil || lib["id"] != id {
		t.Errorf("details do not point at the library title: %v", p["library"])
	}
	if p["imdb_id"] != "tt9999999" {
		t.Errorf("imdb_id = %v", p["imdb_id"])
	}
	if _, ok := p["videos"].([]any); !ok {
		t.Errorf("videos missing: %v", p["videos"])
	}

	rec = f.do("GET", "/v1/ratings/tt9999999", f.user, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"set_up":false`) {
		t.Fatalf("ratings without a key: %d %s", rec.Code, rec.Body)
	}
	if rec := f.do("GET", "/v1/ratings/nm123", f.user, ""); rec.Code != 404 {
		t.Errorf("a person id as ratings: %d", rec.Code)
	}
	if rec := f.do("POST", "/v1/services/omdb/test", f.admin, ""); rec.Code != 409 {
		t.Errorf("testing OMDb without a key: %d %s", rec.Code, rec.Body)
	}
}
