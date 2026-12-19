// @file sabnzbd_test.go
// @description Tests for the SABnzbd client against an httptest server that replays SABnzbd 4.3 answers from testdata/.
// They pin the request each call sends, the parsing of string-typed numbers, both error styles (JSON status:false and
// plain "error: ..."), ErrAuth and ErrUnsupported mapping, and that no key reaches an error string.
package sabnzbd

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const testKey = "0123456789abcdef0123456789abcdef"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fakeSAB answers by mode (or "mode/name" for queue and history actions) and records every request.
type fakeSAB struct {
	t       *testing.T
	mu      sync.Mutex
	answers map[string]func(w http.ResponseWriter, r *http.Request)
	reqs    []*http.Request
	uploads []upload
}

type upload struct {
	field, filename, contentType string
	data                         []byte
}

func newFake(t *testing.T, prefix string) (*fakeSAB, *Client) {
	f := &fakeSAB{t: t, answers: map[string]func(http.ResponseWriter, *http.Request){}}
	mux := http.NewServeMux()
	mux.HandleFunc(prefix+"/api", f.serve)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return f, New(srv.URL+prefix, testKey)
}

func (f *fakeSAB) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.reqs = append(f.reqs, r)
	if r.Method == http.MethodPost {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			f.t.Errorf("multipart: %v", err)
		}
		for field, files := range r.MultipartForm.File {
			for _, fh := range files {
				fd, _ := fh.Open()
				data, _ := io.ReadAll(fd)
				_ = fd.Close()
				f.uploads = append(f.uploads, upload{field, fh.Filename, fh.Header.Get("Content-Type"), data})
			}
		}
	}
	f.mu.Unlock()
	q := r.URL.Query()
	if q.Get("apikey") != testKey || q.Get("output") != "json" {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture(f.t, "error_key.json"))
		return
	}
	key := q.Get("mode")
	if n := q.Get("name"); (key == "queue" || key == "history") && n != "" {
		key += "/" + n
	}
	h, ok := f.answers[key]
	if !ok {
		_, _ = w.Write([]byte("error: not implemented"))
		return
	}
	h(w, r)
}

func (f *fakeSAB) json(key, file string) {
	f.answers[key] = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture(f.t, file))
	}
}

func (f *fakeSAB) raw(key string, status int, body string) {
	f.answers[key] = func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func (f *fakeSAB) last() url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reqs[len(f.reqs)-1].URL.Query()
}

func (f *fakeSAB) modes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, r := range f.reqs {
		out = append(out, r.URL.Query().Get("mode"))
	}
	return out
}

func noKey(t *testing.T, err error, keys ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, k := range append(keys, testKey) {
		if strings.Contains(err.Error(), k) {
			t.Fatalf("error leaks %q: %v", k, err)
		}
	}
}

var ctx = context.Background()

func TestVersionWithURLBase(t *testing.T) {
	f, c := newFake(t, "/sabnzbd")
	f.json("version", "version.json")
	c.BaseURL += "/"
	v, err := c.Version(ctx)
	if err != nil || v != "4.3.3" {
		t.Fatalf("version = %q, %v", v, err)
	}
	if f.reqs[0].URL.Path != "/sabnzbd/api" {
		t.Errorf("path = %s", f.reqs[0].URL.Path)
	}
}

func TestBaseURLEndingInAPI(t *testing.T) {
	f, c := newFake(t, "")
	f.json("version", "version.json")
	c.BaseURL += "/api"
	if _, err := c.Version(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestCheck(t *testing.T) {
	f, c := newFake(t, "")
	f.json("queue", "queue.json")
	if err := c.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if q := f.last(); q.Get("mode") != "queue" || q.Get("limit") != "1" {
		t.Errorf("request = %v", q)
	}

	c.APIKey = "wrongwrongwrong"
	err := c.Check(ctx)
	noKey(t, err, "wrongwrongwrong")
	if !errors.Is(err, ErrAuth) {
		t.Errorf("err = %v, want ErrAuth", err)
	}
}

func TestErrorStyles(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		auth   bool
		notAPI bool
		saberr bool
	}{
		{name: "json key", status: 200, body: `{"status": false, "error": "API Key Incorrect"}`, auth: true},
		{name: "json key required", status: 200, body: `{"status": false, "error": "API Key Required"}`, auth: true},
		{name: "text key", status: 200, body: "error: API Key Incorrect\n", auth: true},
		{name: "bare text key", status: 200, body: "API Key Incorrect", auth: true},
		{name: "text other", status: 200, body: "error: not implemented", saberr: true},
		{name: "json other", status: 200, body: `{"status": false, "error": "Invalid name"}`, saberr: true},
		{name: "http 403 html", status: 403, body: "<html>Access denied</html>", auth: true},
		{name: "http 401", status: 401, body: "", auth: true},
		{name: "login page", status: 200, body: "<!DOCTYPE html>\n<html><head><title>SABnzbd Login</title></head></html>", notAPI: true},
		{name: "http 502", status: 502, body: "Bad Gateway"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, c := newFake(t, "")
			f.raw("queue", tc.status, tc.body)
			err := c.Check(ctx)
			noKey(t, err)
			_, isSABErr := errors.AsType[*Error](err)
			if errors.Is(err, ErrAuth) != tc.auth || errors.Is(err, ErrNotAPI) != tc.notAPI || isSABErr != tc.saberr {
				t.Errorf("auth=%v notAPI=%v saberr=%v: %v", errors.Is(err, ErrAuth), errors.Is(err, ErrNotAPI), isSABErr, err)
			}
		})
	}
}

func TestCategories(t *testing.T) {
	f, c := newFake(t, "")
	f.json("get_cats", "get_cats.json")
	cats, err := c.Categories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cats, []string{"movies", "tv", "audio", "software"}) {
		t.Errorf("cats = %v", cats)
	}
}

func TestEnsureCategory(t *testing.T) {
	t.Run("exists", func(t *testing.T) {
		f, c := newFake(t, "")
		f.json("get_cats", "get_cats.json")
		if err := c.EnsureCategory(ctx, "TV"); err != nil {
			t.Fatal(err)
		}
		if m := f.modes(); !slices.Equal(m, []string{"get_cats"}) {
			t.Errorf("calls = %v", m)
		}
	})
	t.Run("created", func(t *testing.T) {
		f, c := newFake(t, "")
		created := false
		f.answers["get_cats"] = func(w http.ResponseWriter, r *http.Request) {
			if created {
				_, _ = w.Write([]byte(`{"categories": ["*", "movies", "tv", "reel-tv"]}`))
				return
			}
			_, _ = w.Write(fixture(t, "get_cats.json"))
		}
		f.answers["set_config"] = func(w http.ResponseWriter, r *http.Request) {
			created = true
			_, _ = w.Write(fixture(t, "set_config_categories.json"))
		}
		if err := c.EnsureCategory(ctx, "reel-tv"); err != nil {
			t.Fatal(err)
		}
		if m := f.modes(); !slices.Equal(m, []string{"get_cats", "set_config", "get_cats"}) {
			t.Errorf("calls = %v", m)
		}
		q := f.reqs[1].URL.Query()
		if q.Get("section") != "categories" || q.Get("keyword") != "reel-tv" || q.Get("name") != "reel-tv" {
			t.Errorf("set_config = %v", q)
		}
	})
	t.Run("refused", func(t *testing.T) {
		f, c := newFake(t, "")
		f.json("get_cats", "get_cats.json")
		f.raw("set_config", 200, `{"status": false, "error": "Config is locked"}`)
		if err := c.EnsureCategory(ctx, "reel-tv"); !errors.Is(err, ErrUnsupported) {
			t.Errorf("err = %v, want ErrUnsupported", err)
		}
	})
	t.Run("silently ignored", func(t *testing.T) {
		f, c := newFake(t, "")
		f.json("get_cats", "get_cats.json")
		f.json("set_config", "set_config_categories.json")
		if err := c.EnsureCategory(ctx, "reel-tv"); !errors.Is(err, ErrUnsupported) {
			t.Errorf("err = %v, want ErrUnsupported", err)
		}
	})
	t.Run("nzb key", func(t *testing.T) {
		f, c := newFake(t, "")
		f.json("get_cats", "get_cats.json")
		f.raw("set_config", 200, `{"status": false, "error": "API Key Incorrect"}`)
		if err := c.EnsureCategory(ctx, "reel-tv"); !errors.Is(err, ErrAuth) {
			t.Errorf("err = %v, want ErrAuth", err)
		}
	})
	t.Run("bad name", func(t *testing.T) {
		_, c := newFake(t, "")
		for _, n := range []string{"", "*", "a/b", "a,b"} {
			if err := c.EnsureCategory(ctx, n); err == nil {
				t.Errorf("%q accepted", n)
			}
		}
	})
}

func TestCompleteDir(t *testing.T) {
	f, c := newFake(t, "")
	f.json("get_config", "config_misc.json")
	dir, err := c.CompleteDir(ctx)
	if err != nil || dir != "/downloads/complete" {
		t.Fatalf("dir = %q, %v", dir, err)
	}
	if q := f.last(); q.Get("section") != "misc" {
		t.Errorf("request = %v", q)
	}
}

func TestAddFile(t *testing.T) {
	f, c := newFake(t, "")
	f.json("addfile", "add_ok.json")
	nzb := []byte(`<?xml version="1.0"?><nzb xmlns="http://www.newzbin.com/DTD/2003/nzb"></nzb>`)
	ids, err := c.AddFile(ctx, nzb, "Slow.Horses.S04E05.1080p.WEB.H264-SuccessfulCrab", "tv", PriorityHigh)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids, []string{"SABnzbd_nzo_kyt1f0pq"}) {
		t.Errorf("ids = %v", ids)
	}
	if r := f.reqs[0]; r.Method != http.MethodPost {
		t.Errorf("method = %s", r.Method)
	}
	q := f.last()
	if q.Get("mode") != "addfile" || q.Get("nzbname") != "Slow.Horses.S04E05.1080p.WEB.H264-SuccessfulCrab" || q.Get("cat") != "tv" || q.Get("priority") != "1" {
		t.Errorf("params = %v", q)
	}
	want := upload{"name", "Slow.Horses.S04E05.1080p.WEB.H264-SuccessfulCrab.nzb", "application/x-nzb", nzb}
	if len(f.uploads) != 1 || !reflect.DeepEqual(f.uploads[0], want) {
		t.Errorf("upload = %+v", f.uploads)
	}
}

func TestAddFileDefaults(t *testing.T) {
	f, c := newFake(t, "")
	f.json("addfile", "add_ok.json")
	if _, err := c.AddFile(ctx, []byte("<nzb/>"), "", "", PriorityDefault); err != nil {
		t.Fatal(err)
	}
	q := f.last()
	for _, k := range []string{"nzbname", "cat", "priority"} {
		if q.Has(k) {
			t.Errorf("%s should be left out: %v", k, q)
		}
	}
	if f.uploads[0].filename != "reel.nzb" {
		t.Errorf("filename = %q", f.uploads[0].filename)
	}
	if _, err := c.AddFile(ctx, nil, "x", "", PriorityNormal); err == nil {
		t.Error("empty NZB accepted")
	}
}

func TestAddRefused(t *testing.T) {
	f, c := newFake(t, "")
	f.json("addfile", "add_empty.json")
	if _, err := c.AddFile(ctx, []byte("<nzb/>"), "x", "", PriorityNormal); !errors.Is(err, ErrUnsupported) {
		t.Errorf("err = %v", err)
	}
	f.raw("addurl", 200, `{"status": true, "nzo_ids": []}`)
	if _, err := c.AddURL(ctx, "https://x/api?t=get&id=1&apikey=INDEXERKEY99", "x", "", PriorityNormal); !errors.Is(err, ErrUnsupported) {
		t.Errorf("err = %v", err)
	}
}

func TestAddURL(t *testing.T) {
	f, c := newFake(t, "")
	f.json("addurl", "add_ok.json")
	link := "https://api.indexer-a.example/api?t=get&id=0c1e8f2b&apikey=INDEXERKEY99"
	ids, err := c.AddURL(ctx, link, "Dune.Part.Two.2024", "movies", PriorityForce)
	if err != nil || len(ids) != 1 {
		t.Fatalf("ids = %v, %v", ids, err)
	}
	q := f.last()
	if q.Get("name") != link || q.Get("nzbname") != "Dune.Part.Two.2024" || q.Get("cat") != "movies" || q.Get("priority") != "2" {
		t.Errorf("params = %v", q)
	}

	srv := httptest.NewServer(http.NotFoundHandler())
	dead := New(srv.URL, testKey)
	srv.Close()
	_, err = dead.AddURL(ctx, link, "", "", PriorityDefault)
	noKey(t, err, "INDEXERKEY99")
}

func TestQueue(t *testing.T) {
	f, c := newFake(t, "")
	f.json("queue", "queue.json")
	q, err := c.Queue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mb := func(v float64) int64 { return int64(math.Round(v * 1024 * 1024)) }
	want := Queue{
		Paused:        false,
		SpeedBytes:    42318.77 * 1024,
		SizeLeftBytes: mb(12437.08),
		TimeLeft:      5 * time.Minute,
		Slots: []QueueSlot{
			{NzoID: "SABnzbd_nzo_p86tgx1u", Name: "Slow.Horses.S04E05.1080p.WEB.H264-SuccessfulCrab", Category: "tv", Status: "Downloading", Percentage: 64, SizeBytes: mb(3049.61), LeftBytes: mb(1074.37), TimeLeft: 26 * time.Second, Priority: "Normal"},
			{NzoID: "SABnzbd_nzo_3x8qf2zz", Name: "Dune.Part.Two.2024.1080p.WEB-DL.DDP5.1.Atmos.H.264-FLUX", Category: "movies", Status: "Queued", Percentage: 10, SizeBytes: mb(12752.83), LeftBytes: mb(11362.71), TimeLeft: 26*time.Hour + 4*time.Minute + 35*time.Second, Priority: "High"},
		},
	}
	if !reflect.DeepEqual(q, want) {
		t.Errorf("queue\n got %+v\nwant %+v", q, want)
	}
}

func TestQueueNumbersAsNumbers(t *testing.T) {
	f, c := newFake(t, "")
	f.raw("queue", 200, `{"queue": {"paused": true, "kbpersec": 0, "mbleft": 1.5, "timeleft": "0:00:00", "slots": [{"nzo_id": "a", "percentage": 50, "mb": 3, "mbleft": 1.5, "priority": 1, "timeleft": null}]}}`)
	q, err := c.Queue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !q.Paused || q.SizeLeftBytes != 1572864 || q.Slots[0].Percentage != 50 || q.Slots[0].SizeBytes != 3145728 || q.Slots[0].Priority != "1" {
		t.Errorf("queue = %+v", q)
	}
}

func TestHistory(t *testing.T) {
	f, c := newFake(t, "")
	f.json("history", "history.json")
	slots, err := c.History(ctx, "tv", 50)
	if err != nil {
		t.Fatal(err)
	}
	if q := f.last(); q.Get("category") != "tv" || q.Get("limit") != "50" {
		t.Errorf("request = %v", q)
	}
	if len(slots) != 4 {
		t.Fatalf("got %d slots", len(slots))
	}
	done := slots[0]
	want := HistorySlot{
		NzoID: "SABnzbd_nzo_a7d2kq9m", Name: "Slow.Horses.S04E04.1080p.WEB.H264-SuccessfulCrab", Category: "tv", Status: "Completed",
		Storage:      "/downloads/complete/tv/Slow.Horses.S04E04.1080p.WEB.H264-SuccessfulCrab",
		Path:         "/incomplete-downloads/Slow.Horses.S04E04.1080p.WEB.H264-SuccessfulCrab",
		Bytes:        3197715968,
		Completed:    time.Unix(1731573700, 0).UTC(),
		DownloadTime: 74 * time.Second,
		Stage:        "Unpack",
	}
	if len(done.StageLog) != 5 || done.StageLog[4].Name != "Unpack" || len(done.StageLog[4].Actions) != 1 {
		t.Errorf("stage log = %+v", done.StageLog)
	}
	done.StageLog = nil
	if !reflect.DeepEqual(done, want) {
		t.Errorf("completed\n got %+v\nwant %+v", done, want)
	}
	if s := slots[1]; s.Status != "Failed" || s.FailMessage != "Aborted, cannot be completed - https://sabnzbd.org/not-complete" || s.Storage != "" {
		t.Errorf("failed = %+v", s)
	}
	if s := slots[2]; s.FailMessage != "Unpacking failed, archive requires a password" {
		t.Errorf("password = %+v", s)
	}
	if s := slots[3]; s.Status != "Extracting" || !s.Completed.IsZero() || s.Stage != "Unpacking: 01/02" {
		t.Errorf("running = %+v", s)
	}

	if _, err := c.History(ctx, "", 0); err != nil {
		t.Fatal(err)
	}
	if q := f.last(); q.Has("category") || q.Has("limit") {
		t.Errorf("request = %v", q)
	}
}

func TestHistoryKeepsTheStageLogOfFailures(t *testing.T) {
	f, c := newFake(t, "")
	f.json("history", "history_failures.json")
	slots, err := c.HistoryByIDs(ctx, []string{"SABnzbd_nzo_repair01"})
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 7 {
		t.Fatalf("got %d slots", len(slots))
	}
	repair := slots[0]
	if repair.Stage != "Repair" || len(repair.StageLog) != 2 || repair.StageLog[1].Name != "Repair" ||
		!strings.Contains(repair.StageLog[1].Actions[0], "not enough repair blocks") {
		t.Errorf("repair = %+v", repair)
	}
	if missing := slots[3]; len(missing.StageLog) != 1 || len(missing.StageLog[0].Actions) != 2 {
		t.Errorf("missing articles = %+v", missing.StageLog)
	}
}

func TestHistoryByIDs(t *testing.T) {
	f, c := newFake(t, "")
	f.json("history", "history.json")
	if _, err := c.HistoryByIDs(ctx, []string{"SABnzbd_nzo_a7d2kq9m", "SABnzbd_nzo_f4il3d01"}); err != nil {
		t.Fatal(err)
	}
	if q := f.last(); q.Get("nzo_ids") != "SABnzbd_nzo_a7d2kq9m,SABnzbd_nzo_f4il3d01" {
		t.Errorf("request = %v", q)
	}
	if s, err := c.HistoryByIDs(ctx, nil); err != nil || s != nil || len(f.reqs) != 1 {
		t.Errorf("empty ids made a call or failed: %v", err)
	}
}

func TestJobActions(t *testing.T) {
	f, c := newFake(t, "")
	f.json("history/delete", "status_true.json")
	f.json("queue/delete", "add_ok.json")
	f.json("queue/pause", "add_ok.json")
	f.json("queue/resume", "add_ok.json")
	steps := []struct {
		call func() error
		want url.Values
	}{
		{func() error { return c.DeleteHistory(ctx, "SABnzbd_nzo_a", true) }, url.Values{"mode": {"history"}, "name": {"delete"}, "value": {"SABnzbd_nzo_a"}, "del_files": {"1"}}},
		{func() error { return c.DeleteHistory(ctx, "SABnzbd_nzo_a", false) }, url.Values{"mode": {"history"}, "name": {"delete"}, "value": {"SABnzbd_nzo_a"}}},
		{func() error { return c.DeleteQueue(ctx, "SABnzbd_nzo_b", true) }, url.Values{"mode": {"queue"}, "name": {"delete"}, "value": {"SABnzbd_nzo_b"}, "del_files": {"1"}}},
		{func() error { return c.PauseItem(ctx, "SABnzbd_nzo_c") }, url.Values{"mode": {"queue"}, "name": {"pause"}, "value": {"SABnzbd_nzo_c"}}},
		{func() error { return c.ResumeItem(ctx, "SABnzbd_nzo_c") }, url.Values{"mode": {"queue"}, "name": {"resume"}, "value": {"SABnzbd_nzo_c"}}},
	}
	for i, s := range steps {
		if err := s.call(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		got := f.last()
		got.Del("apikey")
		got.Del("output")
		if !reflect.DeepEqual(got, s.want) {
			t.Errorf("step %d: %v, want %v", i, got, s.want)
		}
	}
	for _, id := range []string{"", "all", "a,b"} {
		if err := c.DeleteQueue(ctx, id, true); err == nil {
			t.Errorf("id %q accepted", id)
		}
	}
	f.raw("history/delete", 200, `{"status": false}`)
	if err := c.DeleteHistory(ctx, "x", false); !errors.Is(err, ErrUnsupported) {
		t.Errorf("status false = %v", err)
	}
}

func TestDeadline(t *testing.T) {
	f, c := newFake(t, "")
	f.answers["version"] = func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
	cctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	_, err := c.Version(cctx)
	noKey(t, err)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
}

func TestBodyCap(t *testing.T) {
	f, c := newFake(t, "")
	f.raw("queue", 200, `{"queue": {"slots": [], "x": "`+strings.Repeat("a", maxBody)+`"}}`)
	if _, err := c.Queue(ctx); err == nil || !strings.Contains(err.Error(), "over 10 MB") {
		t.Errorf("err = %v", err)
	}
}

func TestBadBaseURL(t *testing.T) {
	c := New("sabnzbd:8080?apikey="+testKey, testKey)
	_, err := c.Version(ctx)
	noKey(t, err)
}

func TestParseTimeLeft(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"0:12:31":    12*time.Minute + 31*time.Second,
		"1:02:04:35": 26*time.Hour + 4*time.Minute + 35*time.Second,
		"12:31":      12*time.Minute + 31*time.Second,
		"":           0,
		"unknown":    0,
		"0:-1:00":    0,
	} {
		if got := parseTimeLeft(in); got != want {
			t.Errorf("parseTimeLeft(%q) = %v, want %v", in, got, want)
		}
	}
}
