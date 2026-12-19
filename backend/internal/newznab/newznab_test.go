// @file newznab_test.go
// @description Tests for the newznab client against httptest servers that replay indexer answers recorded in testdata/
// (Indexer A, Indexer B, Indexer C and indexer-d.example styles). They pin URL building, parsing quirks, error mapping, size caps,
// and that no API key ever reaches an error string.
package newznab

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// server replays body with status for every request and records the last request's URL.
func server(t *testing.T, status int, body []byte, header http.Header) (*httptest.Server, *url.URL) {
	t.Helper()
	got := &url.URL{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*got = *r.URL
		for k, v := range header {
			w.Header()[k] = v
		}
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func noKey(t *testing.T, err error, keys ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, k := range keys {
		if strings.Contains(err.Error(), k) {
			t.Fatalf("error leaks the key %q: %v", k, err)
		}
	}
}

func TestRedact(t *testing.T) {
	cases := map[string]string{
		"https://api.indexer-a.example/api?t=get&id=abc&apikey=SECRET1":                               "https://api.indexer-a.example/api?t=get&id=abc&apikey=REDACTED",
		"https://x/getnzb/abc.nzb&i=1&r=SECRET2":                                                      "https://x/getnzb/abc.nzb&i=1&r=REDACTED",
		`Get "https://x/api?APIKEY=SECRET3&t=caps": dial tcp: refused`:                                `Get "https://x/api?APIKEY=REDACTED&t=caps": dial tcp: refused`,
		"http://x/?api_key=SECRET4#frag":                                                              "http://x/?api_key=REDACTED#frag",
		"http://sab/api?mode=addurl&name=https%3A%2F%2Fx%2Fapi%3Ft%3Dget%26apikey%3DSECRET5%26id%3D1": "http://sab/api?mode=addurl&name=https%3A%2F%2Fx%2Fapi%3Ft%3Dget%26apikey%3DREDACTED%26id%3D1",
		"apikey=SECRET6":                     "apikey=REDACTED",
		"for=bar&order=new&year=2024":        "for=bar&order=new&year=2024",
		"no secrets here":                    "no secrets here",
		"https://x/getnzb/a.nzb;r=SECRET7;x": "https://x/getnzb/a.nzb;r=REDACTED;x",
	}
	for in, want := range cases {
		if got := Redact(in); got != want {
			t.Errorf("Redact(%q)\n got %q\nwant %q", in, got, want)
		}
	}
	if got := scrub("description mentions KEYKEY99 outright", "KEYKEY99"); strings.Contains(got, "KEYKEY99") {
		t.Errorf("scrub kept the key: %q", got)
	}
}

func TestEndpoint(t *testing.T) {
	cases := []struct{ base, apiPath, want string }{
		{"https://api.indexer-a.example", "", "https://api.indexer-a.example/api"},
		{"https://api.indexer-a.example/", "", "https://api.indexer-a.example/api"},
		{"https://api.indexer-a.example/api", "", "https://api.indexer-a.example/api"},
		{"https://api.indexer-a.example/api/", "/api", "https://api.indexer-a.example/api"},
		{"http://hydra:5076/hydra", "", "http://hydra:5076/hydra/api"},
		{"https://example.org", "api/v1/api", "https://example.org/api/v1/api"},
	}
	for _, c := range cases {
		u, err := Indexer{URL: c.base, APIPath: c.apiPath}.endpoint()
		if err != nil {
			t.Fatalf("%s: %v", c.base, err)
		}
		if u.String() != c.want {
			t.Errorf("endpoint(%q, %q) = %q, want %q", c.base, c.apiPath, u, c.want)
		}
	}
	_, err := Indexer{Name: "x", URL: "ftp://x/?apikey=PASTEDKEY", APIKey: "PASTEDKEY"}.endpoint()
	noKey(t, err, "PASTEDKEY")
}

func TestCaps(t *testing.T) {
	srv, got := server(t, 200, fixture(t, "caps_indexer_a.xml"), nil)
	caps, err := New().Caps(context.Background(), Indexer{Name: "a", URL: srv.URL, APIKey: "ASECRETKEY123"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != "/api" || got.Query().Get("t") != "caps" || got.Query().Get("apikey") != "ASECRETKEY123" {
		t.Errorf("request = %s", got)
	}
	if caps.LimitMax != 100 || caps.LimitDefault != 100 || caps.RetentionDays != 5600 {
		t.Errorf("limits = %+v", caps)
	}
	tv := caps.Searching["tv-search"]
	if !tv.Available || !tv.Supports("tvdbid") || !tv.Supports("season") || !tv.Supports("TVMAZEID") || tv.Supports("tmdbid") {
		t.Errorf("tv-search = %+v", tv)
	}
	if mv := caps.Searching["movie-search"]; !mv.Available || !slices.Equal(mv.SupportedParams, []string{"q", "imdbid", "tmdbid"}) {
		t.Errorf("movie-search = %+v", mv)
	}
	if b := caps.Searching["book-search"]; b.Available || len(b.SupportedParams) != 0 {
		t.Errorf("book-search = %+v", b)
	}
	if len(caps.Categories) != 3 || caps.Categories[1].ID != 5000 || caps.Categories[1].Subcats[3].ID != 5045 || caps.Categories[1].Subcats[3].Name != "UHD" {
		t.Errorf("categories = %+v", caps.Categories)
	}
}

func TestCapsDefaultsToQ(t *testing.T) {
	srv, _ := server(t, 200, fixture(t, "caps_indexer_b.xml"), nil)
	caps, err := New().Caps(context.Background(), Indexer{URL: srv.URL + "/api"})
	if err != nil {
		t.Fatal(err)
	}
	if s := caps.Searching["search"]; !s.Available || !slices.Equal(s.SupportedParams, []string{"q"}) {
		t.Errorf("search = %+v", s)
	}
	if a := caps.Searching["audio-search"]; a.Available || len(a.SupportedParams) != 0 {
		t.Errorf("audio-search = %+v", a)
	}
	if caps.RetentionDays != 0 {
		t.Errorf("retention = %d", caps.RetentionDays)
	}
}

func TestTVSearch(t *testing.T) {
	srv, got := server(t, 200, fixture(t, "tvsearch_indexer_a.xml"), nil)
	ix := Indexer{ID: "ix1", Name: "Indexer A", URL: srv.URL, APIKey: "ASECRETKEY123"}
	p, err := New().SearchPage(context.Background(), ix, Query{Type: TypeTVSearch, TVDBID: 372173, Season: "4", Episode: "5", IMDBID: "tt5875444"})
	if err != nil {
		t.Fatal(err)
	}
	q := got.Query()
	for k, want := range map[string]string{"t": "tvsearch", "tvdbid": "372173", "season": "4", "ep": "5", "imdbid": "5875444", "cat": "5000", "extended": "1", "apikey": "ASECRETKEY123"} {
		if q.Get(k) != want {
			t.Errorf("param %s = %q, want %q", k, q.Get(k), want)
		}
	}
	for _, k := range []string{"q", "tmdbid", "offset", "limit"} {
		if q.Has(k) {
			t.Errorf("param %s should be omitted", k)
		}
	}
	if p.Offset != 0 || p.Total != 2 || len(p.Items) != 2 {
		t.Fatalf("page = %d/%d with %d items", p.Offset, p.Total, len(p.Items))
	}
	it := p.Items[0]
	want := Item{
		GUID:        "https://indexer-a.example/details.php?guid=0c1e8f2b6d9a4e7f81aa2b3c4d5e6f70",
		Title:       "Slow.Horses.S04E05.1080p.WEB.H264-SuccessfulCrab",
		Link:        "https://api.indexer-a.example/api?t=get&id=0c1e8f2b6d9a4e7f81aa2b3c4d5e6f70&apikey=ASECRETKEY123",
		Size:        3197715968,
		PublishedAt: time.Date(2024, 10, 2, 3, 14, 7, 0, time.UTC),
		Categories:  []int{5000, 5040},
		Grabs:       1543,
		Files:       47,
		InfoURL:     "https://indexer-a.example/details.php?guid=0c1e8f2b6d9a4e7f81aa2b3c4d5e6f70",
		CommentsURL: "https://indexer-a.example/details.php?guid=0c1e8f2b6d9a4e7f81aa2b3c4d5e6f70#comments",
		TVDBID:      372173,
		IMDBID:      "tt5875444",
		Season:      "4",
		Episode:     "5",
		UsenetDate:  time.Date(2024, 10, 2, 3, 9, 51, 0, time.UTC),
		IndexerID:   "ix1",
		IndexerName: "Indexer A",
	}
	if !itemEqual(it, want) {
		t.Errorf("item\n got %+v\nwant %+v", it, want)
	}
	if second := p.Items[1]; !second.Password || second.Size != 511705088 || second.Grabs != 402 {
		t.Errorf("second item = %+v", second)
	}
}

func itemEqual(a, b Item) bool {
	return reflect.DeepEqual(a, b)
}

func TestMovieSearch(t *testing.T) {
	srv, got := server(t, 200, fixture(t, "movie_indexer_b.xml"), nil)
	ix := Indexer{Name: "Indexer B", URL: srv.URL, APIKey: "BSECRETKEY456", FilmCats: []int{2040, 2045}}
	items, err := New().Search(context.Background(), ix, Query{Type: "movie", IMDBID: "tt15239678", TMDBID: 693134, Limit: 50, Offset: 100})
	if err != nil {
		t.Fatal(err)
	}
	q := got.Query()
	for k, want := range map[string]string{"t": "movie", "imdbid": "15239678", "tmdbid": "693134", "cat": "2040,2045", "limit": "50", "offset": "100"} {
		if q.Get(k) != want {
			t.Errorf("param %s = %q, want %q", k, q.Get(k), want)
		}
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2 (the one without a link is dropped)", len(items))
	}
	uhd := items[0]
	if uhd.Size != 64424509440 {
		t.Errorf("size from enclosure = %d", uhd.Size)
	}
	if uhd.IMDBID != "tt15239678" || uhd.TMDBID != 693134 || uhd.Password {
		t.Errorf("ids = %+v", uhd)
	}
	if want := time.Date(2024, 6, 1, 16, 42, 11, 0, time.UTC); !uhd.PublishedAt.Equal(want) {
		t.Errorf("pubDate = %v, want %v", uhd.PublishedAt, want)
	}
	if uhd.InfoURL != "https://indexer-b.example/details/7d3a2b1c9e8f4a5b6c7d8e9f0a1b2c3d4e5f6a7b" {
		t.Errorf("info = %q", uhd.InfoURL)
	}
	if !items[1].Password {
		t.Error("password=1 not flagged")
	}
}

func TestSearchDefaultsAndLatin1(t *testing.T) {
	srv, got := server(t, 200, fixture(t, "search_indexer_c.xml"), nil)
	items, err := New().Search(context.Background(), Indexer{URL: srv.URL, APIKey: "PLANETKEY789"}, Query{Q: "  amelie  "})
	if err != nil {
		t.Fatal(err)
	}
	if q := got.Query(); q.Get("t") != "search" || q.Get("q") != "amelie" || q.Get("cat") != "5000,2000" {
		t.Errorf("request = %s", got.RawQuery)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items", len(items))
	}
	if items[0].Title != "Le.Fabuleux.Destin.d.Amélie.Poulain.2001.FRENCH.1080p.BluRay.x264-HDMaNiAcS" {
		t.Errorf("title = %q", items[0].Title)
	}
	if items[0].IMDBID != "tt0211915" || items[0].GUID != "a1b2c3d4e5f60718293a4b5c6d7e8f90" || items[0].InfoURL != "https://indexer-c.example/details/a1b2c3d4e5f60718293a4b5c6d7e8f90" {
		t.Errorf("item = %+v", items[0])
	}
	if want := time.Date(2024, 11, 12, 9, 15, 0, 0, time.UTC); !items[0].PublishedAt.Equal(want) {
		t.Errorf("GMT date = %v", items[0].PublishedAt)
	}
	daily := items[1]
	if daily.Season != "2024" || daily.Episode != "11/12" || daily.InfoURL != "" {
		t.Errorf("daily = %+v", daily)
	}
	if want := time.Date(2024, 11, 13, 9, 2, 19, 0, time.UTC); !daily.PublishedAt.Equal(want) {
		t.Errorf("-0500 date = %v", daily.PublishedAt)
	}
}

func TestSearchRejectsUnknownType(t *testing.T) {
	if _, err := New().Search(context.Background(), Indexer{URL: "http://127.0.0.1:1"}, Query{Type: "music"}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestRecent(t *testing.T) {
	srv, got := server(t, 200, fixture(t, "rss_indexer_d.xml"), nil)
	items, err := New().Recent(context.Background(), Indexer{URL: srv.URL, APIKey: "SUKEY0001"}, []int{5040, 5045, 2040}, 100)
	if err != nil {
		t.Fatal(err)
	}
	q := got.Query()
	if q.Get("t") != "search" || q.Has("q") || q.Get("cat") != "5040,5045,2040" || q.Get("limit") != "100" {
		t.Errorf("request = %s", got.RawQuery)
	}
	var titles []string
	for _, it := range items {
		titles = append(titles, strings.SplitN(it.Title, ".", 2)[0])
	}
	if !slices.Equal(titles, []string{"Andor", "The", "Shrinking"}) {
		t.Errorf("order = %v", titles)
	}
	if items[2].Season != "2" || items[2].Episode != "8" {
		t.Errorf("plain season/episode = %q/%q", items[2].Season, items[2].Episode)
	}
}

func TestErrors(t *testing.T) {
	const key = "TOPSECRETKEY"
	cases := []struct {
		name                  string
		status                int
		body                  []byte
		header                http.Header
		auth, limit, disabled bool
		notAPI                bool
		code                  int
	}{
		{name: "bad key", status: 200, body: fixture(t, "error_100.xml"), auth: true, code: 100},
		{name: "bad key with 401", status: 401, body: fixture(t, "error_100.xml"), auth: true, code: 100},
		{name: "disabled", status: 200, body: fixture(t, "error_910.xml"), disabled: true, code: 910},
		{name: "request limit", status: 200, body: fixture(t, "error_500.xml"), limit: true, code: 500},
		{name: "limit by text", status: 200, body: fixture(t, "error_limit_text.xml"), limit: true, code: 900},
		{name: "http 429", status: 429, body: []byte("Too Many Requests"), header: http.Header{"Retry-After": {"120"}}, limit: true},
		{name: "http 401", status: 401, body: []byte("Unauthorized"), auth: true},
		{name: "html", status: 200, body: fixture(t, "cloudflare.html"), notAPI: true},
		{name: "html 503", status: 503, body: fixture(t, "cloudflare.html")},
		{name: "garbage", status: 200, body: []byte("OK apikey=" + key), notAPI: true},
		{name: "json", status: 200, body: []byte(`{"error":"bad"}`), notAPI: true},
		{name: "wrong xml root", status: 200, body: []byte(`<?xml version="1.0"?><feed></feed>`), notAPI: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv, _ := server(t, c.status, c.body, c.header)
			_, err := New().Search(context.Background(), Indexer{Name: "ix", URL: srv.URL, APIKey: key}, Query{Q: "x"})
			noKey(t, err, key)
			if IsAuth(err) != c.auth || IsLimit(err) != c.limit || IsDisabled(err) != c.disabled || errors.Is(err, ErrNotAPI) != c.notAPI {
				t.Errorf("auth=%v limit=%v disabled=%v notAPI=%v for %v", IsAuth(err), IsLimit(err), IsDisabled(err), errors.Is(err, ErrNotAPI), err)
			}
			if e, ok := errors.AsType[*Error](err); ok != (c.code != 0) || (ok && e.Code != c.code) {
				t.Errorf("newznab error = %v", err)
			}
			if !strings.HasPrefix(err.Error(), "ix: ") {
				t.Errorf("error does not name the indexer: %v", err)
			}
		})
	}
	t.Run("retry after", func(t *testing.T) {
		srv, _ := server(t, 429, nil, http.Header{"Retry-After": {"90"}})
		_, err := New().Caps(context.Background(), Indexer{URL: srv.URL})
		if e, ok := errors.AsType[*StatusError](err); !ok || e.RetryAfter != 90*time.Second {
			t.Errorf("err = %v", err)
		}
	})
}

func TestTransportErrorHidesKey(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL
	srv.Close()
	_, err := New().Caps(context.Background(), Indexer{URL: base, APIKey: "CLOSEDSERVERKEY"})
	noKey(t, err, "CLOSEDSERVERKEY")
	if !strings.Contains(err.Error(), "apikey=REDACTED") {
		t.Errorf("expected the redacted URL in %v", err)
	}
}

func TestDeadlineAndCancel(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(block); srv.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := New().Caps(ctx, Indexer{URL: srv.URL, APIKey: "SLOWKEY1"})
	noKey(t, err, "SLOWKEY1")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want a deadline error", err)
	}
}

func TestBodyCap(t *testing.T) {
	big := append([]byte(`<?xml version="1.0"?><rss><channel>`), bytes.Repeat([]byte(" "), maxAPIBody)...)
	srv, _ := server(t, 200, big, nil)
	_, err := New().Search(context.Background(), Indexer{URL: srv.URL}, Query{Q: "x"})
	if !errors.Is(err, ErrTooLarge) {
		t.Errorf("err = %v, want ErrTooLarge", err)
	}
}

func TestZeroValueClient(t *testing.T) {
	var ua string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua = r.UserAgent()
		_, _ = w.Write(fixture(t, "caps_indexer_a.xml"))
	}))
	defer srv.Close()
	var c Client
	if _, err := c.Caps(context.Background(), Indexer{URL: srv.URL}); err != nil {
		t.Fatal(err)
	}
	if ua != defaultUserAgent {
		t.Errorf("User-Agent = %q", ua)
	}
}

func TestParseHelpers(t *testing.T) {
	for in, want := range map[string]string{"S04": "4", "s01": "1", "04": "4", "0": "0", "S00": "0", "2024": "2024", "11/12": "11/12", "": ""} {
		if got := trimMarker(in, 'S'); got != want {
			t.Errorf("trimMarker(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"tt0944947": "tt0944947", "944947": "tt0944947", "0": "", "tt": "", "abc": "", "15239678": "tt15239678"} {
		if got := normalizeIMDB(in); got != want {
			t.Errorf("normalizeIMDB(%q) = %q, want %q", in, got, want)
		}
	}
	want := time.Date(2024, 11, 2, 8, 5, 0, 0, time.UTC)
	for _, s := range []string{"Sat, 02 Nov 2024 08:05:00 +0000", "Sat, 2 Nov 2024 08:05:00 +0000", "Sat, 02 Nov 2024 08:05:00 UTC", "02 Nov 2024 08:05:00 +0000", "Sat, 02 Nov 2024 09:05 +0100", "2024-11-02T08:05:00Z", "1730534700"} {
		if got := parseDate(s); !got.Equal(want) {
			t.Errorf("parseDate(%q) = %v", s, got)
		}
	}
	if !parseDate("not a date").IsZero() {
		t.Error("junk date should be zero")
	}
}

func TestFetchNZB(t *testing.T) {
	nzb := fixture(t, "sample.nzb")
	t.Run("content disposition", func(t *testing.T) {
		srv, got := server(t, 200, nzb, http.Header{"Content-Disposition": {`attachment; filename="Slow.Horses.S04E05.1080p.WEB.H264-SuccessfulCrab.nzb"`}, "Content-Type": {"application/x-nzb"}})
		data, name, err := New().FetchNZB(context.Background(), srv.URL+"/api?t=get&id=abc&apikey=ASECRETKEY123")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, nzb) || name != "Slow.Horses.S04E05.1080p.WEB.H264-SuccessfulCrab.nzb" {
			t.Errorf("name = %q, %d bytes", name, len(data))
		}
		if got.Query().Get("apikey") != "ASECRETKEY123" {
			t.Errorf("link not followed as given: %s", got)
		}
	})
	t.Run("rfc 5987 and path tricks", func(t *testing.T) {
		srv, _ := server(t, 200, nzb, http.Header{"Content-Disposition": {`attachment; filename*=UTF-8''..%2F..%2FAm%C3%A9lie.2001.nzb`}})
		_, name, err := New().FetchNZB(context.Background(), srv.URL+"/x")
		if err != nil || name != "Amélie.2001.nzb" {
			t.Errorf("name = %q, err = %v", name, err)
		}
	})
	t.Run("name from nzedb path", func(t *testing.T) {
		srv, _ := server(t, 200, nzb, nil)
		_, name, err := New().FetchNZB(context.Background(), srv.URL+"/getnzb/7d3a2b1c.nzb&i=48213&r=BSECRETKEY456")
		if err != nil || name != "7d3a2b1c.nzb" {
			t.Errorf("name = %q, err = %v", name, err)
		}
	})
	t.Run("no name", func(t *testing.T) {
		srv, _ := server(t, 200, nzb, nil)
		_, name, err := New().FetchNZB(context.Background(), srv.URL+"/api?t=get&id=1")
		if err != nil || name != "" {
			t.Errorf("name = %q, err = %v", name, err)
		}
	})
	t.Run("gzip", func(t *testing.T) {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, _ = zw.Write(nzb)
		_ = zw.Close()
		srv, _ := server(t, 200, buf.Bytes(), http.Header{"Content-Type": {"application/x-gzip"}})
		data, _, err := New().FetchNZB(context.Background(), srv.URL)
		if err != nil || !bytes.Equal(data, nzb) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("bare nzb without declaration", func(t *testing.T) {
		srv, _ := server(t, 200, []byte("\xef\xbb\xbf\n<!-- made by an indexer -->\n<nzb xmlns=\"http://www.newzbin.com/DTD/2003/nzb\"></nzb>"), nil)
		if _, _, err := New().FetchNZB(context.Background(), srv.URL); err != nil {
			t.Error(err)
		}
	})

	const key = "NZBLINKKEY42"
	link := func(srv *httptest.Server) string { return srv.URL + "/api?t=get&id=1&apikey=" + key }
	t.Run("newznab error", func(t *testing.T) {
		srv, _ := server(t, 200, fixture(t, "error_300.xml"), nil)
		_, _, err := New().FetchNZB(context.Background(), link(srv))
		noKey(t, err, key)
		if e, ok := errors.AsType[*Error](err); !ok || e.Code != 300 {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("download limit", func(t *testing.T) {
		srv, _ := server(t, 200, []byte(`<?xml version="1.0" encoding="UTF-8"?><error code="501" description="Download limit reached"/>`), nil)
		_, _, err := New().FetchNZB(context.Background(), link(srv))
		if !IsLimit(err) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("html", func(t *testing.T) {
		srv, _ := server(t, 200, fixture(t, "cloudflare.html"), nil)
		_, _, err := New().FetchNZB(context.Background(), link(srv))
		noKey(t, err, key)
		if !errors.Is(err, ErrNotNZB) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("other xml", func(t *testing.T) {
		srv, _ := server(t, 200, fixture(t, "rss_indexer_d.xml"), nil)
		_, _, err := New().FetchNZB(context.Background(), link(srv))
		if !errors.Is(err, ErrNotNZB) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("empty", func(t *testing.T) {
		srv, _ := server(t, 200, nil, nil)
		_, _, err := New().FetchNZB(context.Background(), link(srv))
		if !errors.Is(err, ErrNotNZB) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("http 404", func(t *testing.T) {
		srv, _ := server(t, 404, []byte("Not found"), nil)
		_, _, err := New().FetchNZB(context.Background(), link(srv))
		noKey(t, err, key)
		if e, ok := errors.AsType[*StatusError](err); !ok || e.StatusCode != 404 {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("too large", func(t *testing.T) {
		big := append([]byte(`<nzb>`), bytes.Repeat([]byte(" "), maxNZBBody)...)
		srv, _ := server(t, 200, big, nil)
		_, _, err := New().FetchNZB(context.Background(), link(srv))
		if !errors.Is(err, ErrTooLarge) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("not http", func(t *testing.T) {
		_, _, err := New().FetchNZB(context.Background(), "file:///etc/passwd?apikey="+key)
		noKey(t, err, key)
	})
	t.Run("transport error", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		u := link(srv)
		srv.Close()
		_, _, err := New().FetchNZB(context.Background(), u)
		noKey(t, err, key)
	})
}

func TestIsNZB(t *testing.T) {
	yes := []string{
		"<nzb>",
		"<?xml version=\"1.0\"?>\n<!DOCTYPE nzb PUBLIC \"-//newzBin//DTD NZB 1.1//EN\" \"http://www.newzbin.com/DTD/nzb/nzb-1.1.dtd\">\n<nzb xmlns=\"x\">",
		"<?xml version=\"1.0\"?><!DOCTYPE nzb [ <!ENTITY a \"b\"> ]><NZB>",
	}
	no := []string{"", "<nzbx>", "<html><nzb>", "<?xml version=\"1.0\"?><error code=\"300\"/>", "nzb", "<?xml never closed"}
	for _, s := range yes {
		if !isNZB([]byte(s)) {
			t.Errorf("isNZB(%q) = false", s)
		}
	}
	for _, s := range no {
		if isNZB([]byte(s)) {
			t.Errorf("isNZB(%q) = true", s)
		}
	}
}
