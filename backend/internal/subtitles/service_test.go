// @file service_test.go
// @description Tests the subtitle service on a temporary library with stub Podnapisi and Gestdown servers (no
// network): the automatic search takes the best above the pass mark and saves it beside the video; below the pass
// mark it takes nothing and says why; look for better replaces a subtitle Reel took with a clearly better one (the
// old one goes to the replaced folder); Use saves a person's choice and calls OnFixed; a timing fix writes a fixed
// copy and keeps the original; the missing list groups a season.
package subtitles

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/library"
	"reel/internal/outside"
	"reel/internal/settings"
	"reel/internal/store"
	"reel/internal/subsites"
	"reel/internal/testutil"
)

const body = "1\n00:00:01,000 --> 00:00:02,000\nHallo.\n\n2\n00:00:05,000 --> 00:00:06,000\nDag.\n"

// stubSites serves Podnapisi (films: the given releases) and Gestdown (nothing).
type stubSites struct {
	mu       sync.Mutex
	releases []string // Podnapisi's answer, one subtitle per release, ids p0, p1…
	searches int
}

func (st *stubSites) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		defer st.mu.Unlock()
		switch {
		case r.URL.Path == "/subtitles/search/advanced":
			st.searches++
			var items []string
			for i, rel := range st.releases {
				items = append(items, `{"id":"p`+string(rune('0'+i))+`","language":"nl","flags":[],"releases":["`+rel+`"],"download":"/subtitles/p`+string(rune('0'+i))+`/download","movie":{"title":"The Lantern","year":2010,"providers":["imdb:tt0101"]},"stats":{"downloads":5},"author":{"trusted":false}}`)
			}
			_, _ = w.Write([]byte(`{"data":[` + strings.Join(items, ",") + `]}`))
		case strings.HasSuffix(r.URL.Path, "/download"):
			var buf bytes.Buffer
			zw := zip.NewWriter(&buf)
			f, _ := zw.Create("sub.srt")
			_, _ = f.Write([]byte(body))
			_ = zw.Close()
			_, _ = w.Write(buf.Bytes())
		default:
			http.NotFound(w, r)
		}
	})
}

type env struct {
	svc   *Service
	root  string
	file  string
	video string
	sites *stubSites
}

func newEnv(t *testing.T, release string) *env {
	t.Helper()
	app := testutil.NewApp(t)
	set := settings.New(app, "test-secret")
	if err := set.Seed(); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := set.Update(map[string]any{"library.films_root": filepath.Join(root, "movies"), "library.series_root": filepath.Join(root, "tv"),
		"subtitles.languages": []any{"nl"}}, settings.SystemScope); err != nil {
		t.Fatal(err)
	}
	clients := outside.New(set)
	st := &stubSites{}
	srv := httptest.NewServer(st.handler(t))
	t.Cleanup(srv.Close)
	p, _ := subsites.NewPodnapisi(srv.URL, "", srv.Client())
	g, _ := subsites.NewGestdown(srv.URL, "", srv.Client())
	p.SetGap(0)
	g.SetGap(0)
	clients.SetPodnapisi(p)
	clients.SetGestdown(g)
	lib := library.New(app, set, clients, nil, nil)
	svc := New(app, set, clients, lib)

	dir := filepath.Join(root, "movies", "The Lantern (2010) [tmdbid-1]")
	_ = os.MkdirAll(dir, 0o755)
	video := filepath.Join(dir, "The Lantern (2010) [Bluray-1080p].mkv")
	if err := os.WriteFile(video, []byte("not really a film"), 0o644); err != nil {
		t.Fatal(err)
	}
	titleID, err := store.Insert(app.DB(), "titles", dbx.Params{"kind": "film", "tmdb_id": 1, "imdb_id": "tt0101", "title": "The Lantern",
		"original_title": "The Lantern", "original_language": "en", "year": 2010, "folder": filepath.Base(dir), "match": "matched"})
	if err != nil {
		t.Fatal(err)
	}
	fileID, err := store.Insert(app.DB(), "files", dbx.Params{"title_id": titleID, "path": video, "release_name": release,
		"subtitles": "[]", "media_info": "null", "added_at": store.Now(), "probed_at": store.Now()})
	if err != nil {
		t.Fatal(err)
	}
	return &env{svc: svc, root: root, file: fileID, video: video, sites: st}
}

func (e *env) row(t *testing.T) Row {
	t.Helper()
	rows, err := e.svc.rows(e.file)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows %v %v", rows, err)
	}
	return rows[0]
}

func replaced(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	_ = filepath.Walk(filepath.Join(root, "movies", ".reel-replaced"), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			out = append(out, filepath.Base(p))
		}
		return nil
	})
	return out
}

func TestSearchTakesTheBestAboveThePassMark(t *testing.T) {
	e := newEnv(t, "The.Lantern.2010.1080p.BluRay.x264-GRP")
	e.sites.releases = []string{"The.Lantern.2010.720p.WEB.x264-OTHER", "The.Lantern.2010.1080p.BluRay.x264-GRP"}
	res, err := e.svc.SearchFile(context.Background(), e.file, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 1 || res.Added[0] != "nl" {
		t.Fatalf("added %v (problems %v)", res.Added, res.Problems)
	}
	sidecar := strings.TrimSuffix(e.video, ".mkv") + ".nl.srt"
	got, err := os.ReadFile(sidecar)
	if err != nil || !strings.Contains(string(got), "Hallo.") {
		t.Fatalf("sidecar %q %v", got, err)
	}
	r := e.row(t)
	if r.State != "ok" || r.Have != "fetched" || r.Site != "podnapisi" || r.SiteID != "p1" || r.Score < 70 {
		t.Errorf("row %+v", r)
	}
	// Under 100: Reel looks for a better one for 7 days, every 12 hours.
	if r.Score < 100 && (r.BetterUntil == "" || r.NextAt == "") {
		t.Errorf("no look for better: %+v", r)
	}
	f, _ := store.GetFile(e.svc.App.DB(), e.file)
	if subs := f.SidecarList(); len(subs) != 1 || subs[0].Source != "podnapisi" {
		t.Errorf("sidecars %+v", subs)
	}
}

func TestBelowThePassMarkTakesNothing(t *testing.T) {
	e := newEnv(t, "The.Lantern.2010.1080p.BluRay.x264-GRP")
	e.sites.releases = []string{"The.Lantern.2010.720p.HDTV.x264-OTHER"}
	if err := e.svc.Settings.Update(map[string]any{"subtitles.pass_mark_film": 95}, settings.SystemScope); err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.SearchFile(context.Background(), e.file, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 0 {
		t.Fatalf("took %v below the pass mark", res.Added)
	}
	r := e.row(t)
	if r.State != "below" || r.Best == 0 || !strings.Contains(r.Reason, "Best was") || r.NextAt == "" {
		t.Errorf("row %+v", r)
	}
	if _, err := os.Stat(strings.TrimSuffix(e.video, ".mkv") + ".nl.srt"); err == nil {
		t.Error("a subtitle was written")
	}
	// The job does not search it again before its time.
	before := e.sites.searches
	if _, err := e.svc.SearchFile(context.Background(), e.file, true); err != nil {
		t.Fatal(err)
	}
	if e.sites.searches != before {
		t.Error("searched again before next_at")
	}
	// Missing list: one group under "below".
	m, err := e.svc.MissingList("below")
	if err != nil {
		t.Fatal(err)
	}
	if m.Counts["below"] != 1 || len(m.Groups) != 1 || m.Groups[0].Langs[0].State != "below" || !strings.Contains(m.Groups[0].Reason, "best was") {
		t.Errorf("missing list %+v", m)
	}
}

func TestLookForBetterReplacesAndKeepsTheOld(t *testing.T) {
	e := newEnv(t, "The.Lantern.2010.1080p.BluRay.x264-GRP")
	e.sites.releases = []string{"The.Lantern.2010.1080p.WEB.x264-OTHER"}
	if err := e.svc.Settings.Update(map[string]any{"subtitles.pass_mark_film": 50}, settings.SystemScope); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SearchFile(context.Background(), e.file, false); err != nil {
		t.Fatal(err)
	}
	first := e.row(t)
	if first.State != "ok" || first.Score >= 90 {
		t.Fatalf("first %+v", first)
	}
	// A clearly better one appears.
	e.sites.releases = []string{"The.Lantern.2010.1080p.BluRay.x264-GRP"}
	res, err := e.svc.SearchFile(context.Background(), e.file, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Replaced) != 1 {
		t.Fatalf("replaced %v", res.Replaced)
	}
	if r := e.row(t); r.SiteID != "p0" || r.Score < first.Score+10 {
		t.Errorf("row %+v", r)
	}
	if old := replaced(t, e.root); len(old) != 1 || !strings.HasSuffix(old[0], ".nl.srt") {
		t.Errorf("replaced folder %v", old)
	}
}

func TestUseSavesAChoiceAndCallsOnFixed(t *testing.T) {
	e := newEnv(t, "The.Lantern.2010.1080p.BluRay.x264-GRP")
	e.sites.releases = []string{"The.Lantern.2010.720p.HDTV.x264-OTHER"}
	var fixed []string
	e.svc.OnFixed = func(id string) { fixed = append(fixed, id) }
	_, list, _, _, err := e.svc.Candidates(context.Background(), e.file, "nl")
	if err != nil || len(list) != 1 || list[0].Pass {
		t.Fatalf("candidates %+v %v", list, err)
	}
	r, err := e.svc.Use(context.Background(), e.file, "podnapisi", "p0", "nl")
	if err != nil {
		t.Fatal(err)
	}
	if r.State != "ok" || r.Have != "chosen" || r.Score != list[0].Score || r.NextAt != "" {
		t.Errorf("row %+v", r)
	}
	if len(fixed) != 1 || fixed[0] != e.file {
		t.Errorf("OnFixed %v", fixed)
	}
	// Reel never replaces a person's choice.
	e.sites.releases = []string{"The.Lantern.2010.1080p.BluRay.x264-GRP"}
	res, _ := e.svc.SearchFile(context.Background(), e.file, false)
	if len(res.Replaced) != 0 || len(res.Added) != 0 {
		t.Errorf("a choice was replaced: %+v", res)
	}
}

func TestFixTimingWritesACopyAndKeepsTheOriginal(t *testing.T) {
	e := newEnv(t, "The.Lantern.2010.1080p.BluRay.x264-GRP")
	sidecar := strings.TrimSuffix(e.video, ".mkv") + ".nl.srt"
	if err := os.WriteFile(sidecar, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Library.RefreshSidecars(e.file); err != nil {
		t.Fatal(err)
	}
	var fixed int
	e.svc.OnFixed = func(string) { fixed++ }
	if _, err := e.svc.FixTiming(e.file, "s0", Timing{OffsetMS: 1800, Scope: "everyone"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(sidecar)
	if !strings.Contains(string(got), "00:00:02,800 --> 00:00:03,800") {
		t.Errorf("fixed copy:\n%s", got)
	}
	if old := replaced(t, e.root); len(old) != 1 {
		t.Errorf("original not kept: %v", old)
	}
	if fixed != 1 {
		t.Error("OnFixed not called")
	}
	if _, err := e.svc.FixTiming(e.file, "e2", Timing{OffsetMS: 100}); err != ErrInsideFile {
		t.Errorf("embedded: %v", err)
	}
	if _, err := e.svc.FixTiming(e.file, "s5", Timing{OffsetMS: 100}); err != ErrNoTrack {
		t.Errorf("no such track: %v", err)
	}
}

func TestNext(t *testing.T) {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	arrived := now.Add(-time.Hour)
	if got := next(Row{State: "missing"}, arrived, now); got != store.Stamp(now.Add(12*time.Hour)) {
		t.Errorf("missing, new: %s", got)
	}
	if got := next(Row{State: "missing"}, now.Add(-10*24*time.Hour), now); got != store.Stamp(now.Add(7*24*time.Hour)) {
		t.Errorf("missing, old: %s", got)
	}
	if got := next(Row{State: "ok", Have: "disk"}, arrived, now); got != "" {
		t.Errorf("ok from disk: %s", got)
	}
	if got := next(Row{State: "ok", Have: "fetched", Score: 100, BetterUntil: store.Stamp(now.Add(time.Hour))}, arrived, now); got != "" {
		t.Errorf("ok 100: %s", got)
	}
}

func TestEpisodeRange(t *testing.T) {
	fs := func(n ...int) []*fileState {
		var out []*fileState
		for _, x := range n {
			out = append(out, &fileState{number: x})
		}
		return out
	}
	for _, c := range []struct {
		files  []*fileState
		onDisk int
		want   string
	}{
		{fs(7), 10, "S2 E7"}, {fs(1, 2, 3, 4, 5, 6), 8, "S2 E1–E6"}, {fs(1, 2, 3), 3, "S2"}, {fs(1, 3), 5, "S2 E1, E3"},
	} {
		if got := episodeRange(2, c.files, c.onDisk); got != c.want {
			t.Errorf("%v → %q, want %q", c.files, got, c.want)
		}
	}
}
