// @file downloads_test.go
// @description Following downloads patiently, against a stub SABnzbd whose queue the test controls and a clock it
// moves: a grab is gone only after three missed reads and ten minutes; a sync that changes nothing writes nothing; a
// download without progress for 6 hours shows as stalled, Keep waiting restarts its clock, and at 24 hours it is
// removed, blocklisted and replaced; an import that would leave too little free space waits under Needs you; a title
// removed from the library goes on the never-add list and a list's sync does not add it again.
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

	"reel/internal/outside"
	"reel/internal/server"
	"reel/internal/tmdb"
)

// queueSAB is a SABnzbd whose queue holds every added job at the percentage the test sets; a job moved to done is
// in the history, completed, with one episode file on disk.
type queueSAB struct {
	srv     *httptest.Server
	dir     string
	mu      sync.Mutex
	names   map[string]string  // nzo id → name
	queue   map[string]float64 // nzo id → percentage, while queued
	done    map[string]bool    // in the history, completed
	deleted []string           // removed from the queue
}

func newQueueSAB(t *testing.T) *queueSAB {
	s := &queueSAB{dir: t.TempDir(), names: map[string]string{}, queue: map[string]float64{}, done: map[string]bool{}}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mode := r.URL.Query().Get("mode")
		if mode == "" {
			mode = r.FormValue("mode")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		switch mode {
		case "version":
			io.WriteString(w, `{"version": "4.3.3"}`)
		case "get_config":
			fmt.Fprintf(w, `{"config": {"misc": {"complete_dir": %q}}}`, s.dir)
		case "get_cats":
			io.WriteString(w, `{"categories": ["*", "reel-series", "reel-films", "software"]}`)
		case "addfile":
			id := fmt.Sprintf("SABnzbd_nzo_q%d", len(s.names)+1)
			s.names[id] = r.FormValue("nzbname")
			s.queue[id] = 0
			fmt.Fprintf(w, `{"status": true, "nzo_ids": ["%s"]}`, id)
		case "queue":
			if r.URL.Query().Get("name") == "delete" {
				id := r.URL.Query().Get("value")
				s.deleted = append(s.deleted, id)
				delete(s.queue, id)
				io.WriteString(w, `{"status": true}`)
				return
			}
			var slots []string
			for id, pct := range s.queue {
				b, _ := json.Marshal(map[string]any{"nzo_id": id, "filename": s.names[id], "cat": "reel-series", "status": "Downloading",
					"percentage": fmt.Sprint(pct), "mb": "1000", "mbleft": "500", "timeleft": "0:10:00", "priority": "Normal"})
				slots = append(slots, string(b))
			}
			fmt.Fprintf(w, `{"queue": {"paused": false, "kbpersec": "0", "mbleft": "0", "timeleft": "0:00:00", "slots": [%s]}}`, strings.Join(slots, ","))
		case "history":
			if r.URL.Query().Get("name") == "delete" {
				io.WriteString(w, `{"status": true}`)
				return
			}
			var slots []string
			for _, id := range strings.Split(r.URL.Query().Get("nzo_ids"), ",") {
				if !s.done[id] {
					continue
				}
				b, _ := json.Marshal(map[string]any{"nzo_id": id, "name": s.names[id], "status": "Completed", "storage": filepath.Join(s.dir, s.names[id]),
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

// finish moves a job to the history with an episode file on disk.
func (s *queueSAB) finish(t *testing.T, id string) {
	s.finishWith(t, id, "Reel.Test.Show.S01E01.1080p.WEB-DL.mkv")
}

// finishWith moves a job to the history with the given files in its folder.
func (s *queueSAB) finishWith(t *testing.T, id string, files ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Join(s.dir, s.names[id])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("video"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	delete(s.queue, id)
	s.done[id] = true
}

func (s *queueSAB) set(id string, pct float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue[id] = pct
}

func (s *queueSAB) vanish(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.queue, id)
}

// grabRow reads what the tests look at in the one grab.
type grabState struct {
	ID, NzoID, State, Error string
	NeedsSpace              bool
}

func oneGrab(t *testing.T, f *flow) grabState {
	t.Helper()
	var g struct {
		ID         string `db:"id"`
		NzoID      string `db:"nzo_id"`
		State      string `db:"state"`
		Error      string `db:"error"`
		NeedsSpace bool   `db:"needs_space"`
	}
	if err := f.s.App.DB().NewQuery(`SELECT id, nzo_id, state, error, needs_space FROM grabs ORDER BY grabbed_at LIMIT 1`).One(&g); err != nil {
		t.Fatal(err)
	}
	return grabState{g.ID, g.NzoID, g.State, g.Error, g.NeedsSpace}
}

// queuedFlow is a flow whose SABnzbd is a queueSAB, with one episode grabbed and a clock the test moves.
func queuedFlow(t *testing.T) (*flow, *queueSAB, *time.Time, string) {
	t.Helper()
	f := newFlow(t, "Reel.Test.Show.S01E01.1080p.WEB-DL.DDP5.1.H.264-NTb")
	q := newQueueSAB(t)
	if rec := f.do("PUT", "/v1/settings", f.admin, `{"sabnzbd.url":"`+q.srv.URL+`"}`); rec.Code != 200 {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body)
	}
	clock := time.Now().UTC()
	f.services.Acquire.Now = func() time.Time { return clock }
	id := f.add(t)
	// A failure starts a search in the background; it must end before the app does.
	t.Cleanup(func() {
		for deadline := time.Now().Add(5 * time.Second); f.services.Acquire.Searching(id) && time.Now().Before(deadline); {
			time.Sleep(10 * time.Millisecond)
		}
	})
	var ep string
	_ = f.s.App.DB().NewQuery(`SELECT id FROM episodes WHERE title_id = {:t} AND number = 1`).Bind(map[string]any{"t": id}).Row(&ep)
	res, err := f.services.Acquire.Search(t.Context(), id, []string{ep}, "test")
	if err != nil || len(res.Grabbed) != 1 {
		t.Fatalf("grab: %v %+v", err, res)
	}
	return f, q, &clock, id
}

func TestAGrabIsGoneOnlyAfterThreeMissesAndTenMinutes(t *testing.T) {
	f, q, clock, _ := queuedFlow(t)
	ctx := t.Context()
	g := oneGrab(t, f)
	q.vanish(g.NzoID)
	for i, step := range []time.Duration{0, time.Minute, time.Minute, 5 * time.Minute} {
		*clock = clock.Add(step)
		if err := f.services.Acquire.Sync(ctx); err != nil {
			t.Fatal(err)
		}
		if s := oneGrab(t, f).State; s != "queued" {
			t.Fatalf("read %d (%v in): state %s, want it kept", i+1, step, s)
		}
	}
	// Back in the queue: the count starts over.
	q.set(g.NzoID, 10)
	if err := f.services.Acquire.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	q.vanish(g.NzoID)
	for _, step := range []time.Duration{0, 11 * time.Minute} {
		*clock = clock.Add(step)
		if err := f.services.Acquire.Sync(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if s := oneGrab(t, f).State; s != "downloading" {
		t.Fatalf("two misses over eleven minutes: state %s, want it kept until the third", s)
	}
	*clock = clock.Add(time.Minute)
	if err := f.services.Acquire.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if got := oneGrab(t, f); got.State != "removed" || got.Error != "Removed from SABnzbd." {
		t.Fatalf("after four misses over 12 minutes: %+v", got)
	}
}

func TestASyncThatChangesNothingWritesNothing(t *testing.T) {
	f, q, _, _ := queuedFlow(t)
	ctx := t.Context()
	g := oneGrab(t, f)
	q.set(g.NzoID, 40)
	if err := f.services.Acquire.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	db := f.s.App.DB()
	for _, sql := range []string{
		`CREATE TABLE test_writes (n INTEGER)`, `INSERT INTO test_writes VALUES (0)`,
		`CREATE TRIGGER test_count_writes AFTER UPDATE ON grabs BEGIN UPDATE test_writes SET n = n + 1; END`,
	} {
		if _, err := db.NewQuery(sql).Execute(); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		if err := f.services.Acquire.Sync(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	_ = db.NewQuery(`SELECT n FROM test_writes`).Row(&n)
	if n != 0 {
		t.Errorf("%d writes for three reads that changed nothing", n)
	}
	q.set(g.NzoID, 41)
	if err := f.services.Acquire.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	_ = db.NewQuery(`SELECT n FROM test_writes`).Row(&n)
	if n != 1 {
		t.Errorf("%d writes for one change, want 1", n)
	}
}

func activityGrab(t *testing.T, f *flow, list string) map[string]any {
	t.Helper()
	rec := f.do("GET", "/v1/activity", f.user, "")
	body := decode(t, rec)
	items, _ := body[list].([]any)
	if len(items) == 0 {
		return nil
	}
	return items[0].(map[string]any)
}

func TestAStalledDownloadIsSaidThenReplaced(t *testing.T) {
	f, q, clock, _ := queuedFlow(t)
	ctx := t.Context()
	g := oneGrab(t, f)
	q.set(g.NzoID, 64)
	if err := f.services.Acquire.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	*clock = clock.Add(5 * time.Hour)
	_ = f.services.Acquire.Sync(ctx)
	if a := activityGrab(t, f, "active"); a == nil || a["stalled_since"] != "" {
		t.Fatalf("after 5 hours: %v", a)
	}
	*clock = clock.Add(2 * time.Hour)
	_ = f.services.Acquire.Sync(ctx)
	a := activityGrab(t, f, "active")
	if a == nil || a["stalled_since"] == "" {
		t.Fatalf("after 7 hours without progress: %v", a)
	}
	stalled, err := f.services.Acquire.StalledGrabs()
	if err != nil || len(stalled) != 1 || stalled[0].ID != g.ID {
		t.Fatalf("StalledGrabs = %v %v", stalled, err)
	}
	// Keep waiting restarts the clock.
	if rec := f.do("POST", "/v1/grabs/"+g.ID+"/keep-waiting", f.user, ""); rec.Code != 204 {
		t.Fatalf("keep waiting: %d %s", rec.Code, rec.Body)
	}
	if a := activityGrab(t, f, "active"); a["stalled_since"] != "" {
		t.Fatalf("after Keep waiting: %v", a)
	}
	// 100 % (post-processing) never stalls.
	*clock = clock.Add(23 * time.Hour)
	q.set(g.NzoID, 100)
	_ = f.services.Acquire.Sync(ctx)
	*clock = clock.Add(2 * time.Hour)
	_ = f.services.Acquire.Sync(ctx)
	if got := oneGrab(t, f); got.State != "downloading" {
		t.Fatalf("at 100 %%: %+v", got)
	}
	// Back below 100 % (a repair started over) is no new high: 24 hours after the last one Reel gives up.
	q.set(g.NzoID, 90)
	*clock = clock.Add(24 * time.Hour)
	_ = f.services.Acquire.Sync(ctx)
	got := oneGrab(t, f)
	if got.State != "failed" || got.Error != "Stalled for 24 hours." {
		t.Fatalf("after 24 hours without progress: %+v", got)
	}
	if len(q.deleted) != 1 || q.deleted[0] != g.NzoID {
		t.Errorf("not removed from SABnzbd: %v", q.deleted)
	}
	var reason string
	_ = f.s.App.DB().NewQuery(`SELECT reason FROM blocklist`).Row(&reason)
	if reason != "Stalled for 24 hours." {
		t.Errorf("blocklist reason %q", reason)
	}
}

func TestAnImportWaitsForFreeSpace(t *testing.T) {
	f, q, _, _ := queuedFlow(t)
	ctx := t.Context()
	g := oneGrab(t, f)
	// A margin no test disk has.
	if rec := f.do("PUT", "/v1/settings", f.admin, `{"library.keep_free_gb": 1000000}`); rec.Code != 200 {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body)
	}
	q.finish(t, g.NzoID)
	if err := f.services.Acquire.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	got := oneGrab(t, f)
	if got.State != "importing" || !got.NeedsSpace || !strings.HasPrefix(got.Error, "Not enough free space on "+filepath.Join(f.library, "tv")+": ") ||
		!strings.Contains(got.Error, "and Reel keeps 1000000 GB free. Free some space, or lower the margin in Settings › Library.") {
		t.Fatalf("grab = %+v", got)
	}
	if a := activityGrab(t, f, "needs_you"); a == nil || a["needs_space"] != true {
		t.Fatalf("needs you: %v", a)
	}
	if a := activityGrab(t, f, "active"); a != nil {
		t.Errorf("also listed as on its way: %v", a)
	}
	if _, err := os.Stat(filepath.Join(f.library, "tv", "Reel Test Show (2022) [tmdbid-4242]", "Season 01")); err == nil {
		t.Error("something was placed in the library")
	}
	if rec := f.do("PUT", "/v1/settings", f.admin, `{"library.keep_free_gb": 0}`); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	if rec := f.do("POST", "/v1/grabs/"+g.ID+"/retry", f.user, ""); rec.Code != 200 {
		t.Fatalf("retry: %d %s", rec.Code, rec.Body)
	}
	if got := oneGrab(t, f); got.State != "imported" || got.NeedsSpace {
		t.Fatalf("after freeing space: %+v", got)
	}
}

func TestARemovedTitleIsNeverAddedByAList(t *testing.T) {
	list := `{"id":77,"page":1,"total_pages":1,"total_results":1,"items":[{"id":4242,"media_type":"tv","name":"Reel Test Show","first_air_date":"2022-04-01","poster_path":"/p.jpg"}]}`
	tm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/tv/4242":
			io.WriteString(w, tvJSON)
		case "/tv/4242/season/1":
			io.WriteString(w, seasonJSON)
		case "/list/77":
			io.WriteString(w, list)
		default:
			w.WriteHeader(404)
			io.WriteString(w, `{"status_code":34,"status_message":"not found"}`)
		}
	}))
	t.Cleanup(tm.Close)
	a := newActors(t, server.WithClients(withTMDB(tm.URL)))
	a.services.Library.OnAdded = nil
	if rec := a.do("PUT", "/v1/settings", a.admin, `{"tmdb.api_key":"test-key"}`); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	rec := a.do("POST", "/v1/lists", a.user, `{"name":"Ours","source":"tmdb","ref":"77","auto_add":true}`)
	if rec.Code != 200 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	var titleID, listID string
	_ = a.s.App.DB().NewQuery(`SELECT id FROM titles WHERE tmdb_id = 4242`).Row(&titleID)
	_ = a.s.App.DB().NewQuery(`SELECT id FROM lists`).Row(&listID)
	if titleID == "" {
		t.Fatal("the list did not add its title")
	}
	if rec := a.do("DELETE", "/v1/titles/"+titleID, a.user, ""); rec.Code != 204 {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	rec = a.do("GET", "/v1/never-add", a.user, "")
	var out struct {
		NeverAdd []struct {
			ID     string `json:"id"`
			Kind   string `json:"kind"`
			TMDBID int    `json:"tmdb_id"`
			Title  string `json:"title"`
			Reason string `json:"reason"`
		} `json:"never_add"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.NeverAdd) != 1 {
		t.Fatalf("never add: %s", rec.Body)
	}
	if n := out.NeverAdd[0]; n.Kind != "series" || n.TMDBID != 4242 || n.Title != "Reel Test Show" || n.Reason != "Removed from the library." {
		t.Errorf("entry = %+v", n)
	}
	if err := a.services.Discover.SyncList(t.Context(), listID); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = a.s.App.DB().NewQuery(`SELECT COUNT(*) FROM titles`).Row(&n)
	if n != 0 {
		t.Fatal("the list sync added a removed title again")
	}
	// Taken off the list, the next sync adds it.
	if rec := a.do("DELETE", "/v1/never-add/"+out.NeverAdd[0].ID, a.user, ""); rec.Code != 204 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do("DELETE", "/v1/never-add/"+out.NeverAdd[0].ID, a.user, ""); rec.Code != 404 {
		t.Errorf("second delete: %d", rec.Code)
	}
	if err := a.services.Discover.SyncList(t.Context(), listID); err != nil {
		t.Fatal(err)
	}
	_ = a.s.App.DB().NewQuery(`SELECT COUNT(*) FROM titles`).Row(&n)
	if n != 1 {
		t.Fatal("the list did not add the title once it was off the never-add list")
	}
	// A person adding a title takes it off the list.
	_ = a.s.App.DB().NewQuery(`SELECT id FROM titles WHERE tmdb_id = 4242`).Row(&titleID)
	_ = a.do("DELETE", "/v1/titles/"+titleID, a.user, "")
	if rec := a.do("POST", "/v1/titles", a.user, `{"kind":"series","tmdb_id":4242,"seasons":"none"}`); rec.Code != 201 {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	rec = a.do("GET", "/v1/never-add", a.user, "")
	if !strings.Contains(rec.Body.String(), `"never_add":[]`) {
		t.Errorf("after adding it by hand: %s", rec.Body)
	}
}

func withTMDB(base string) func(*outside.Clients) {
	return func(c *outside.Clients) {
		client := tmdb.New("test-key")
		client.BaseURL = base
		c.SetTMDB(client)
	}
}
