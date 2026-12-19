// @file flow_test.go
// @description The whole path through the real router and services, against stub TMDB, Newznab and SABnzbd servers: add a series, search, grab a season pack, follow it through SABnzbd, import it into the library with standard names, and see the episodes available; then a failed download is blocklisted and the next release is grabbed.
package server_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"reel/internal/logbook"
	"reel/internal/outside"
	"reel/internal/server"
	"reel/internal/store"
	"reel/internal/testutil"
	"reel/internal/tmdb"
)

const tvJSON = `{"id":4242,"name":"Reel Test Show","original_name":"Reel Test Show","original_language":"en","overview":"A show for tests.",
"first_air_date":"2022-04-01","last_air_date":"2022-04-08","status":"Ended","type":"Scripted","episode_run_time":[45],
"genres":[{"id":18,"name":"Drama"}],"networks":[{"id":1,"name":"Apple TV+"}],"vote_average":8,"vote_count":10,
"number_of_seasons":1,"number_of_episodes":2,"seasons":[{"id":1,"season_number":1,"episode_count":2,"name":"Season 1","air_date":"2022-04-01"}],
"external_ids":{"imdb_id":"tt9999999","tvdb_id":999},"credits":{"cast":[],"crew":[]},"content_ratings":{"results":[]},
"videos":{"results":[]},"watch/providers":{"results":{}},"images":{"logos":[],"posters":[],"backdrops":[]},
"alternative_titles":{"results":[]},"recommendations":{"page":1,"results":[]},"similar":{"page":1,"results":[]}}`

const seasonJSON = `{"id":1,"season_number":1,"name":"Season 1","air_date":"2022-04-01","overview":"",
"episodes":[{"id":11,"episode_number":1,"season_number":1,"name":"Pilot","overview":"First.","air_date":"2022-04-01","runtime":45},
{"id":12,"episode_number":2,"season_number":1,"name":"Second","overview":"Next.","air_date":"2022-04-08","runtime":45}]}`

func stubTMDB(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/tv/4242":
			io.WriteString(w, tvJSON)
		case r.URL.Path == "/tv/4242/season/1":
			io.WriteString(w, seasonJSON)
		default:
			w.WriteHeader(404)
			io.WriteString(w, `{"status_code":34,"status_message":"not found"}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// indexer serves caps, a TV search with the releases in order, and their NZBs.
type indexer struct {
	srv      *httptest.Server
	mu       sync.Mutex
	releases []string
	searches int
}

func newIndexer(t *testing.T, releases ...string) *indexer {
	ix := &indexer{releases: releases}
	caps, err := os.ReadFile("../newznab/testdata/caps_indexer_a.xml")
	if err != nil {
		t.Fatal(err)
	}
	ix.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/nzb":
			w.Header().Set("Content-Type", "application/x-nzb")
			fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><nzb xmlns="http://www.newzbin.com/DTD/2003/nzb"><file poster="a" date="1" subject="%s"><groups><group>a.b</group></groups><segments><segment bytes="1" number="1">x@y</segment></segments></file></nzb>`, q.Get("id"))
		case q.Get("t") == "caps":
			w.Write(caps)
		case q.Get("t") == "tvsearch" || q.Get("t") == "search":
			ix.mu.Lock()
			ix.searches++
			list := append([]string{}, ix.releases...)
			ix.mu.Unlock()
			var items strings.Builder
			for i, name := range list {
				fmt.Fprintf(&items, `<item><title>%s</title><guid>guid-%d</guid><link>%s/nzb?id=%s&amp;apikey=SECRET</link>
<pubDate>%s</pubDate><enclosure url="%s/nzb?id=%s" length="%d" type="application/x-nzb"/>
<newznab:attr name="size" value="%d"/><newznab:attr name="category" value="5040"/></item>`,
					name, i, ix.srv.URL, name, time.Now().Add(-3*time.Hour).Format(time.RFC1123Z), ix.srv.URL, name, int64(4)<<30, int64(4)<<30)
			}
			fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0" xmlns:newznab="http://www.newznab.com/DTD/2010/feeds/attributes/"><channel><newznab:response offset="0" total="%d"/>%s</channel></rss>`, len(list), items.String())
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(ix.srv.Close)
	return ix
}

// sab pretends to download: an added NZB lands in the history at once, completed (with two episode files on disk)
// or failed when its name says FAIL.
type sab struct {
	srv       *httptest.Server
	dir       string
	mu        sync.Mutex
	jobs      map[string]string // nzo id → name
	deleted   []string
	completes func(name string) bool
}

func newSAB(t *testing.T) *sab {
	s := &sab{dir: t.TempDir(), jobs: map[string]string{}, completes: func(name string) bool { return !strings.Contains(name, "FAIL") }}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("apikey") != "sabkey" && r.FormValue("apikey") != "sabkey" {
			io.WriteString(w, `{"status": false, "error": "API Key Incorrect"}`)
			return
		}
		mode := r.URL.Query().Get("mode")
		if mode == "" {
			mode = r.FormValue("mode")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		switch mode {
		case "version":
			io.WriteString(w, `{"version": "4.3.3"}`)
		case "get_cats":
			io.WriteString(w, `{"categories": ["*", "reel-series", "reel-films"]}`)
		case "addfile":
			name := r.FormValue("nzbname")
			id := fmt.Sprintf("SABnzbd_nzo_%d", len(s.jobs)+1)
			s.jobs[id] = name
			if s.completes(name) {
				dir := filepath.Join(s.dir, name)
				_ = os.MkdirAll(dir, 0o755)
				for _, ep := range []string{"E01", "E02"} {
					file := strings.Replace(name, "S01.", "S01"+ep+".", 1) + ".mkv"
					_ = os.WriteFile(filepath.Join(dir, file), []byte("video "+ep), 0o644)
				}
			}
			fmt.Fprintf(w, `{"status": true, "nzo_ids": ["%s"]}`, id)
		case "queue":
			if r.URL.Query().Get("name") == "delete" {
				io.WriteString(w, `{"status": true}`)
				return
			}
			io.WriteString(w, `{"queue": {"paused": false, "kbpersec": "0", "mbleft": "0", "timeleft": "0:00:00", "slots": []}}`)
		case "history":
			if r.URL.Query().Get("name") == "delete" {
				s.deleted = append(s.deleted, r.URL.Query().Get("value"))
				io.WriteString(w, `{"status": true}`)
				return
			}
			var slots []string
			for _, id := range strings.Split(r.URL.Query().Get("nzo_ids"), ",") {
				name, ok := s.jobs[id]
				if !ok {
					continue
				}
				status, fail, storage := "Completed", "", filepath.Join(s.dir, name)
				if !s.completes(name) {
					status, fail, storage = "Failed", "Aborted, cannot be completed - https://sabnzbd.org/not-complete", ""
				}
				b, _ := json.Marshal(map[string]any{"nzo_id": id, "name": name, "status": status, "fail_message": fail, "storage": storage,
					"category": "reel-series", "completed": time.Now().Unix(), "bytes": 100})
				slots = append(slots, string(b))
			}
			fmt.Fprintf(w, `{"history": {"slots": [%s]}}`, strings.Join(slots, ","))
		default:
			io.WriteString(w, `{"status": true}`)
		}
	}))
	t.Cleanup(s.srv.Close)
	return s
}

type flow struct {
	*actors
	library string
	ix      *indexer
	sab     *sab
}

func newFlow(t *testing.T, releases ...string) *flow {
	t.Helper()
	tm := stubTMDB(t)
	f := &flow{library: t.TempDir(), ix: newIndexer(t, releases...), sab: newSAB(t)}
	f.actors = newActors(t, server.WithClients(func(c *outside.Clients) {
		client := tmdb.New("test-key")
		client.BaseURL = tm.URL
		c.SetTMDB(client)
	}))
	// Searches run synchronously in these tests.
	f.services.Library.OnAdded = nil
	f.services.Library.OnImported = nil
	set := `{"tmdb.api_key":"test-key","sabnzbd.url":"` + f.sab.srv.URL + `","sabnzbd.api_key":"sabkey",
		"library.series_root":"` + filepath.Join(f.library, "tv") + `","library.films_root":"` + filepath.Join(f.library, "movies") + `","library.keep_free_gb":0}`
	if rec := f.do("PUT", "/v1/settings", f.admin, set); rec.Code != 200 {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body)
	}
	rec := f.do("POST", "/v1/indexers", f.admin, `{"name":"Stub","url":"`+f.ix.srv.URL+`","api_key":"SECRET"}`)
	if rec.Code != 201 {
		t.Fatalf("indexer: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "SECRET") {
		t.Error("the indexer key came back in the API")
	}
	return f
}

func (f *flow) add(t *testing.T) string {
	t.Helper()
	rec := f.do("POST", "/v1/titles", f.user, `{"kind":"series","tmdb_id":4242,"seasons":"all"}`)
	if rec.Code != 201 {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	return decode(t, rec)["title"].(map[string]any)["id"].(string)
}

func (f *flow) states(t *testing.T, id string) []string {
	t.Helper()
	rec := f.do("GET", "/v1/titles/"+id, f.user, "")
	var page struct {
		Seasons []struct {
			Episodes []struct {
				State string `json:"state"`
			} `json:"episodes"`
		} `json:"seasons"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("title page: %s", rec.Body)
	}
	var out []string
	for _, s := range page.Seasons {
		for _, e := range s.Episodes {
			out = append(out, e.State)
		}
	}
	return out
}

func TestAddSearchDownloadImport(t *testing.T) {
	f := newFlow(t, "Reel.Test.Show.S01.1080p.WEB-DL.DDP5.1.H.264-NTb", "Reel.Test.Show.S01.2160p.WEB-DL.DDP5.1.HDR.H.265-FLUX")
	id := f.add(t)
	if got := f.states(t, id); len(got) != 2 || got[0] != "wanted" || got[1] != "wanted" {
		t.Fatalf("after adding: %v", got)
	}
	ctx := t.Context()
	res, err := f.services.Acquire.Search(ctx, id, nil, "test")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Grabbed) != 1 || !strings.Contains(res.Grabbed[0], "1080p") {
		t.Fatalf("grabbed %v (problems %v, not found %v)", res.Grabbed, res.Problems, res.NotFound)
	}
	if got := f.states(t, id); got[0] != "queued" {
		t.Fatalf("after the grab: %v", got)
	}
	if err := f.services.Acquire.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.states(t, id); got[0] != "available" || got[1] != "available" {
		t.Fatalf("after the import: %v", got)
	}
	want := filepath.Join(f.library, "tv", "Reel Test Show (2022) [tmdbid-4242]", "Season 01", "Reel Test Show (2022) - S01E01 - Pilot [WEBDL-1080p].mkv")
	if _, err := os.Stat(want); err != nil {
		t.Errorf("imported file not at %s: %v", want, err)
	}
	if _, err := os.Stat(filepath.Join(f.library, "tv", "Reel Test Show (2022) [tmdbid-4242]", "tvshow.nfo")); err != nil {
		t.Errorf("tvshow.nfo: %v", err)
	}
	if len(f.sab.deleted) != 1 {
		t.Errorf("SABnzbd's history entry was not cleaned up: %v", f.sab.deleted)
	}
	var state string
	_ = f.s.App.DB().NewQuery(`SELECT state FROM grabs`).Row(&state)
	if state != "imported" {
		t.Errorf("grab state %q", state)
	}
	rec := f.do("GET", "/v1/activity", f.user, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "imported") {
		t.Errorf("activity: %d %s", rec.Code, rec.Body)
	}
	// Tonight shows the new episodes.
	rec = f.do("GET", "/v1/tonight", f.user, "")
	if !strings.Contains(rec.Body.String(), "Reel Test Show") {
		t.Errorf("tonight: %s", rec.Body)
	}
	// A second search finds nothing to do.
	res, _ = f.services.Acquire.Search(ctx, id, nil, "test")
	if res.Targets != 0 {
		t.Errorf("searched again for files that are there: %+v", res)
	}
}

func TestAFailedDownloadIsBlocklistedAndTheNextReleaseGrabbed(t *testing.T) {
	f := newFlow(t, "Reel.Test.Show.S01.1080p.WEB-DL.DDP5.1.H.264-FAIL", "Reel.Test.Show.S01.1080p.WEBRip.x264-GOOD")
	id := f.add(t)
	ctx := t.Context()
	res, err := f.services.Acquire.Search(ctx, id, nil, "test")
	if err != nil || len(res.Grabbed) != 1 || !strings.Contains(res.Grabbed[0], "FAIL") {
		t.Fatalf("first grab: %v %+v", err, res)
	}
	if err := f.services.Acquire.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	var blocked int
	_ = f.s.App.DB().NewQuery(`SELECT COUNT(*) FROM blocklist WHERE release_name LIKE '%FAIL%'`).Row(&blocked)
	if blocked != 1 {
		t.Fatalf("the failed release is not blocklisted")
	}
	// The retry search runs in the background; wait for it.
	deadline := time.Now().Add(5 * time.Second)
	for f.services.Acquire.Searching(id) || countGrabs(f, "queued") == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no new grab after the failure")
		}
		time.Sleep(20 * time.Millisecond)
	}
	var name string
	_ = f.s.App.DB().NewQuery(`SELECT release_name FROM grabs WHERE state = 'queued'`).Row(&name)
	if !strings.Contains(name, "GOOD") {
		t.Fatalf("grabbed %q after the failure", name)
	}
	if err := f.services.Acquire.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.states(t, id); got[0] != "available" {
		t.Fatalf("after the retry: %v", got)
	}
	rec := f.do("GET", "/v1/blocklist", f.user, "")
	if !strings.Contains(rec.Body.String(), "missing from Usenet") {
		t.Errorf("blocklist reason: %s", rec.Body)
	}
}

func testutilRequest(method, url string) testutil.Request {
	return testutil.Request{Method: method, URL: url}
}

func countGrabs(f *flow, state string) int {
	var n int
	_ = f.s.App.DB().NewQuery(`SELECT COUNT(*) FROM grabs WHERE state = '` + state + `'`).Row(&n)
	return n
}

func TestScanFindsAndMatchesAnExistingFolder(t *testing.T) {
	f := newFlow(t)
	dir := filepath.Join(f.library, "tv", "Reel Test Show (2022) {tmdb-4242}", "Season 1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "reel.test.show.s01e02.720p.hdtv.x264-grp.mkv"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !f.services.Library.StartScan() {
		t.Fatal("scan did not start")
	}
	deadline := time.Now().Add(5 * time.Second)
	for f.services.Library.Status().Running {
		if time.Now().After(deadline) {
			t.Fatal("scan did not finish")
		}
		time.Sleep(20 * time.Millisecond)
	}
	st := f.services.Library.Status()
	if st.Matched != 1 || st.NewFiles != 1 || st.Error != "" {
		t.Fatalf("scan: %+v", st)
	}
	var tt store.Title
	if err := f.s.App.DB().NewQuery(`SELECT * FROM titles`).One(&tt); err != nil || tt.Following {
		t.Fatalf("scanned title %+v (%v): must not be followed", tt, err)
	}
	if got := f.states(t, tt.ID); got[0] != "skipped" || got[1] != "available" {
		t.Errorf("states after the scan: %v", got)
	}
}

func TestPlayPlansSignedStreamsAndProgress(t *testing.T) {
	f := newFlow(t, "Reel.Test.Show.S01.1080p.WEB-DL.DDP5.1.H.264-NTb")
	id := f.add(t)
	ctx := t.Context()
	if _, err := f.services.Acquire.Search(ctx, id, nil, "test"); err != nil {
		t.Fatal(err)
	}
	if err := f.services.Acquire.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	var fileID, epID string
	_ = f.s.App.DB().NewQuery(`SELECT file_id, id FROM episodes WHERE season = 1 AND number = 1`).Row(&fileID, &epID)
	// Media facts as ffprobe would give them for an MP4 with H.264 and AAC (ffprobe is not on the test machine).
	info := `{"Path":"x","FormatName":"mov,mp4","Container":"mp4","Duration":2700000000000,"Size":10,"Bitrate":1,
		"Video":{"Index":0,"Codec":"h264","Width":1920,"Height":1080},
		"Audio":[{"Index":0,"StreamIndex":1,"Codec":"aac","Language":"en","Channels":2,"Default":true}],"Subtitles":[],
		"Chapters":[{"Start":0,"End":512000000000,"Title":"Opening"},{"Start":512000000000,"End":2700000000000,"Title":"The rest"}]}`
	if _, err := f.s.App.DB().NewQuery(`UPDATE files SET media_info = {:i}, probed_at = 'x' WHERE id = {:f}`).Bind(map[string]any{"i": info, "f": fileID}).Execute(); err != nil {
		t.Fatal(err)
	}
	caps := `{"caps":{"Containers":["mp4"],"Video":["h264"],"Audio":["aac"],"MSE":true},"episode_id":"` + epID + `"}`
	rec := f.do("POST", "/v1/play/"+fileID, f.user, caps)
	if rec.Code != 200 {
		t.Fatalf("plan: %d %s", rec.Code, rec.Body)
	}
	plan := decode(t, rec)
	if plan["method"] != "direct" || plan["item"].(map[string]any)["episode_id"] != epID {
		t.Fatalf("plan: %v", plan)
	}
	// A file with chapters: PocketBase writes JSON with encoding/json/v2, which refuses a time.Duration.
	chapters, _ := plan["chapters"].([]any)
	if len(chapters) != 2 || chapters[1].(map[string]any)["Start"] != 512e9 || chapters[1].(map[string]any)["Title"] != "The rest" {
		t.Errorf("chapters: %v", plan["chapters"])
	}
	if next, _ := plan["next"].(map[string]any); next == nil || next["episode_id"] == "" {
		t.Errorf("no next episode in the plan: %v", plan["next"])
	}
	url := plan["url"].(string)
	got := f.s.Do(testutilRequest("GET", url))
	if got.Code != 200 || got.Body.String() != "video E01" {
		t.Fatalf("stream: %d %q", got.Code, got.Body.String())
	}
	parts := strings.Split(url, "/")
	tok := []byte(parts[3])
	if tok[len(tok)-2] == 'A' {
		tok[len(tok)-2] = 'B'
	} else {
		tok[len(tok)-2] = 'A'
	}
	parts[3] = string(tok)
	if bad := f.s.Do(testutilRequest("GET", strings.Join(parts, "/"))); bad.Code != 403 {
		t.Errorf("a changed token played: %d", bad.Code)
	}
	if page := logbook.Default().Query(logbook.Filter{Area: logbook.Playback, Q: "refused a stream"}); len(page.Entries) == 0 {
		t.Error("a refused stream token left nothing in Logs")
	}
	// Progress puts it in Continue watching; near the end it counts as watched.
	body := `{"title_id":"` + id + `","episode_id":"` + epID + `","position":600,"duration":2700,"device":"test"}`
	if rec := f.do("PUT", "/v1/progress", f.user, body); rec.Code != 200 {
		t.Fatalf("progress: %d %s", rec.Code, rec.Body)
	}
	tonight := decode(t, f.do("GET", "/v1/tonight", f.user, ""))
	if cont, _ := tonight["continue"].([]any); len(cont) != 1 {
		t.Fatalf("continue watching: %v", tonight["continue"])
	}
	// Another person's Tonight is their own.
	if other := decode(t, f.do("GET", "/v1/tonight", f.admin, "")); len(other["continue"].([]any)) != 0 {
		t.Error("progress leaked to another person")
	}
	body = strings.Replace(body, `"position":600`, `"position":2690`, 1)
	if rec := f.do("PUT", "/v1/progress", f.user, body); !strings.Contains(rec.Body.String(), `"finished":true`) {
		t.Fatalf("near the end: %s", rec.Body)
	}
	tonight = decode(t, f.do("GET", "/v1/tonight", f.user, ""))
	if next, _ := tonight["next_up"].([]any); len(next) != 1 {
		t.Errorf("next up after finishing E01: %v", tonight["next_up"])
	}
}
