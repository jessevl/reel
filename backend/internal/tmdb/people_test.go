// @file people_test.go
// @description Tests for person details with combined credits (the biography fallback, untranslated titles filled
// from the original) and film collections (parts stamped as films, ordered by release with undated parts last).
package tmdb

import (
	"context"
	"net/http"
	"testing"
)

func TestPersonReadsCreditsAndFallsBackForTheBiography(t *testing.T) {
	c, rec := serve(t, map[string]any{"/person/55638": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("language") == "en-US" {
			if r.URL.Query().Get("append_to_response") != "" {
				t.Errorf("the fallback should fetch the bare person")
			}
			_, _ = w.Write([]byte(`{"id":55638,"biography":"American actor and producer."}`))
			return
		}
		_, _ = w.Write(fixture(t, "person_55638.json"))
	})})
	p, err := c.Person(context.Background(), 55638)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Adam Scott" || p.Birthday != "1973-04-03" || p.KnownForDepartment != "Acting" || p.IMDBID != "nm0779084" {
		t.Fatalf("details: %+v", p)
	}
	if p.Biography != "American actor and producer." {
		t.Fatalf("biography = %q, want the English one", p.Biography)
	}
	if len(p.Credits.Cast) != 3 || len(p.Credits.Crew) != 1 {
		t.Fatalf("credits: %+v", p.Credits)
	}
	if got := p.Credits.Cast[1]; got.DisplayTitle() != "Parks and Recreation" || got.Kind() != "series" || got.EpisodeCount != 94 {
		t.Fatalf("an untranslated name keeps the original: %+v", got)
	}
	if got := p.Credits.Cast[2]; got.Kind() != "film" || got.Date() != "2008-07-25" {
		t.Fatalf("film credit: %+v", got)
	}
	if got := p.Credits.Crew[0]; got.Job != "Executive Producer" || got.Department != "Production" {
		t.Fatalf("crew credit: %+v", got)
	}
	if q := rec.reqs[0].URL.Query(); q.Get("append_to_response") != "combined_credits" {
		t.Fatalf("query = %v", q)
	}
	// Cached: a second read asks nothing.
	if _, err := c.Person(context.Background(), 55638); err != nil {
		t.Fatal(err)
	}
	if n := rec.count(""); n != 2 {
		t.Fatalf("requests = %d, want 2 (the person and the biography fallback)", n)
	}
}

func TestCollectionOrdersPartsByRelease(t *testing.T) {
	c, _ := serve(t, map[string]any{"/collection/726871": "collection_726871.json"})
	col, err := c.Collection(context.Background(), 726871)
	if err != nil {
		t.Fatal(err)
	}
	if col.Name != "Dune Collectie" || len(col.Parts) != 4 {
		t.Fatalf("collection: %+v", col)
	}
	var order []int
	for _, p := range col.Parts {
		if p.Kind() != "film" {
			t.Errorf("part %d is not a film: %q", p.ID, p.MediaType)
		}
		order = append(order, p.ID)
	}
	if order[0] != 438631 || order[1] != 693134 || order[2] != 1170608 || order[3] != 999 {
		t.Fatalf("order = %v, want release order with the undated part last", order)
	}
	if _, err := c.Collection(context.Background(), 0); err == nil {
		t.Fatal("a zero id should be refused")
	}
}
