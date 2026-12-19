// @file subsites_test.go
// @description Tests for the Podnapisi and Gestdown clients against httptest servers that answer with recorded
// replies (testdata): the query each sends, flags and ids read from the answer, completed-only on Gestdown, links
// that leave the site refused, and error kinds. No network.
package subsites

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func fast(c *client) { c.gap = 0 }

func TestPodnapisiSearch(t *testing.T) {
	var gotQuery, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/subtitles/search/advanced":
			gotQuery, gotUA = r.URL.RawQuery, r.Header.Get("User-Agent")
			_, _ = w.Write(fixture(t, "podnapisi-search.json"))
		case "/subtitles/pN1/download":
			_, _ = w.Write([]byte("PK-zip"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	p, err := NewPodnapisi(srv.URL, "Reel/test", nil)
	if err != nil {
		t.Fatal(err)
	}
	fast(p.c)
	got, err := p.Search(context.Background(), Query{Kind: "film", Title: "The Lantern", Year: 2010, IMDBID: "tt0101", Languages: []string{"nl"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotQuery, "keywords=The+Lantern") || !strings.Contains(gotQuery, "movie_type=movie") || !strings.Contains(gotQuery, "year=2010") || !strings.Contains(gotQuery, "language=nl") {
		t.Errorf("query %q", gotQuery)
	}
	if gotUA != "Reel/test" {
		t.Errorf("user agent %q", gotUA)
	}
	// pN3 is French (dropped); pN1, pN2, pN4 stay.
	if len(got) != 3 {
		t.Fatalf("got %d candidates: %+v", len(got), got)
	}
	if !got[0].MatchedByID || !got[0].Trusted || got[0].FPS != 23.976 || got[0].Releases[0] != "The.Lantern.2010.1080p.BluRay.x264-GRP" {
		t.Errorf("first %+v", got[0])
	}
	if !got[1].HearingImpaired || got[1].MatchedByID {
		t.Errorf("second %+v", got[1])
	}
	if !got[2].Forced {
		t.Errorf("third should be foreign parts only: %+v", got[2])
	}
	if b, err := p.Download(context.Background(), got[0]); err != nil || string(b) != "PK-zip" {
		t.Errorf("download %q, %v", b, err)
	}
	// A link to another host is refused, never fetched.
	if _, err := p.Download(context.Background(), got[2]); KindOf(err) != KindUnreadable {
		t.Errorf("off-site link: %v", err)
	}
	// Without a link, the id makes the download path.
	if b, err := p.Download(context.Background(), Candidate{ID: "pN1"}); err != nil || string(b) != "PK-zip" {
		t.Errorf("download by id %q, %v", b, err)
	}
}

func TestPodnapisiEpisodeQuery(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()
	p, _ := NewPodnapisi(srv.URL, "", nil)
	fast(p.c)
	if _, err := p.Search(context.Background(), Query{Kind: "episode", Title: "Quiet Harbour", Season: 1, Episode: 2, Languages: []string{"en"}}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"movie_type=tv-series", "seasons=1", "episodes=2"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q lacks %s", gotQuery, want)
		}
	}
}

func TestGestdownSearch(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.EscapedPath())
		switch {
		case strings.HasPrefix(r.URL.Path, "/shows/search/"):
			_, _ = w.Write(fixture(t, "gestdown-show-search.json"))
		case strings.HasPrefix(r.URL.Path, "/subtitles/get/"):
			_, _ = w.Write(fixture(t, "gestdown-subtitles.json"))
		case r.URL.Path == "/subtitles/download/a1":
			_, _ = w.Write([]byte("1\n00:00:01,000 --> 00:00:02,000\nHoi\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	g, _ := NewGestdown(srv.URL, "", nil)
	fast(g.c)
	// Films are not on the site: no call at all.
	if got, err := g.Search(context.Background(), Query{Kind: "film", Title: "X"}); err != nil || got != nil || len(paths) != 0 {
		t.Fatalf("film search: %v %v %v", got, err, paths)
	}
	got, err := g.Search(context.Background(), Query{Kind: "episode", Title: "Quiet Harbour", Season: 1, Episode: 2, TVDBID: 555, Languages: []string{"nl", "xx"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || paths[1] != "/subtitles/get/7d0c5b3e-0000-4000-8000-000000000001/1/2/Dutch" {
		t.Errorf("paths %v", paths)
	}
	if len(got) != 2 {
		t.Fatalf("got %d, want the 2 completed ones", len(got))
	}
	if got[0].Releases[0] != "Quiet Harbour.S01E02.1080p.WEB.h264-GRP" || !got[0].MatchedByID || !got[0].Corrected || got[0].Language != "nl" {
		t.Errorf("first %+v", got[0])
	}
	if !got[1].HearingImpaired {
		t.Errorf("second %+v", got[1])
	}
	if b, err := g.Download(context.Background(), got[0]); err != nil || !strings.Contains(string(b), "Hoi") {
		t.Errorf("download %q %v", b, err)
	}
}

func TestErrorKinds(t *testing.T) {
	status := http.StatusTooManyRequests
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
	defer srv.Close()
	p, _ := NewPodnapisi(srv.URL, "", nil)
	fast(p.c)
	q := Query{Title: "X", Languages: []string{"nl"}}
	if _, err := p.Search(context.Background(), q); KindOf(err) != KindRefused {
		t.Errorf("429: %v", err)
	}
	status = http.StatusBadGateway
	if _, err := p.Search(context.Background(), q); KindOf(err) != KindDown {
		t.Errorf("502: %v", err)
	}
	srv.Close()
	_, err := p.Search(context.Background(), q)
	var se *Error
	if !errors.As(err, &se) || se.Kind != KindDown || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("closed: %v", err)
	}
	if _, err := NewGestdown("ftp://x", "", nil); err == nil {
		t.Error("ftp address accepted")
	}
}
