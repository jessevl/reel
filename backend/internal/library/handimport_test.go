// @file handimport_test.go
// @description Import files by hand against a temporary library and a stub TMDB: what a scan of a folder says about
// each file (matched, unsure, not matched, already here), which folders it refuses, adopting by link and by move
// (names, NFO, sidecars, titles added without following), never replacing a file unless asked, and the admin-only
// routes with the folder browser and the title search.
package library_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"reel/internal/config"
	"reel/internal/library"
	"reel/internal/outside"
	"reel/internal/probe"
	"reel/internal/server"
	"reel/internal/settings"
	"reel/internal/store"
	"reel/internal/testutil"
	"reel/internal/tmdb"
)

const showJSON = `{"id":4242,"name":"Reel Test Show","original_name":"Reel Test Show","first_air_date":"2022-04-01","status":"Ended",
"episode_run_time":[45],"seasons":[{"id":1,"season_number":1,"episode_count":2,"name":"Season 1","air_date":"2022-04-01"}]}`

const showSeasonJSON = `{"id":1,"season_number":1,"name":"Season 1","episodes":[
{"id":11,"episode_number":1,"season_number":1,"name":"Pilot","air_date":"2022-04-01","runtime":45},
{"id":12,"episode_number":2,"season_number":1,"name":"Second","air_date":"2022-04-08","runtime":45}]}`

const fightClubJSON = `{"id":550,"title":"Fight Club","original_title":"Fight Club","release_date":"1999-10-15","runtime":139,"poster_path":"/fc.jpg"}`

// stubTMDB answers the searches and details the tests need; anything else is "not found".
func stubTMDB(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		q := strings.ToLower(r.URL.Query().Get("query"))
		switch {
		case r.URL.Path == "/tv/4242":
			io.WriteString(w, showJSON)
		case r.URL.Path == "/tv/4242/season/1":
			io.WriteString(w, showSeasonJSON)
		case r.URL.Path == "/movie/550":
			io.WriteString(w, fightClubJSON)
		case r.URL.Path == "/search/movie" && q == "fight club":
			io.WriteString(w, `{"page":1,"total_pages":1,"results":[{"id":550,"title":"Fight Club","original_title":"Fight Club","release_date":"1999-10-15","poster_path":"/fc.jpg"}]}`)
		case r.URL.Path == "/search/movie" && q == "dune":
			io.WriteString(w, `{"page":1,"total_pages":1,"results":[{"id":438631,"title":"Dune","original_title":"Dune","release_date":"2021-09-15"},{"id":841,"title":"Dune","original_title":"Dune","release_date":"1984-12-14"}]}`)
		case r.URL.Path == "/search/tv" && q == "reel test show":
			io.WriteString(w, `{"page":1,"total_pages":1,"results":[{"id":4242,"name":"Reel Test Show","original_name":"Reel Test Show","first_air_date":"2022-04-01"}]}`)
		case strings.HasPrefix(r.URL.Path, "/search/"):
			io.WriteString(w, `{"page":1,"total_pages":0,"results":[]}`)
		default:
			w.WriteHeader(404)
			io.WriteString(w, `{"status_code":34,"status_message":"not found"}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

type rig struct {
	s       *testutil.Server
	lib     *library.Service
	root    string // the library
	src     string // the folder to import from
	admin   string
	user    string
	adminID string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	tm := stubTMDB(t)
	dir := t.TempDir()
	env := map[string]string{"SECRET_KEY": "test-secret", "DATA_DIR": dir, "REEL_DEV": "true"}
	cfg, err := config.Load(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{root: filepath.Join(dir, "media"), src: filepath.Join(dir, "from-old-pc")}
	var svcs *server.Services
	r.s = testutil.NewServer(t, func(app *tests.TestApp) {
		svcs = server.Setup(app, cfg, "test", server.WithClients(func(c *outside.Clients) {
			client := tmdb.New("test-key")
			client.BaseURL = tm.URL
			c.SetTMDB(client)
		}))
	})
	r.lib = svcs.Library
	r.lib.OnAdded, r.lib.OnImported, r.lib.Prober = nil, nil, nil
	if err := svcs.Settings.Update(map[string]any{
		"tmdb.api_key": "test-key", "library.series_root": filepath.Join(r.root, "tv"), "library.films_root": filepath.Join(r.root, "movies"),
	}, settings.SystemScope); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{filepath.Join(r.root, "tv"), filepath.Join(r.root, "movies"), r.src} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	admin := testutil.CreateUser(t, r.s.App, "admin@example.com", "correct horse battery")
	admin.Set("admin", true)
	if err := r.s.App.Save(admin); err != nil {
		t.Fatal(err)
	}
	user := testutil.CreateUser(t, r.s.App, "user@example.com", "correct horse battery")
	r.admin, r.user, r.adminID = "Bearer "+testutil.Token(t, admin), "Bearer "+testutil.Token(t, user), admin.Id
	return r
}

// file writes a small file under the import folder.
func (r *rig) file(t *testing.T, rel string) string {
	t.Helper()
	p := filepath.Join(r.src, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("video "+rel), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func (r *rig) do(method, url, token, body string) *httptest.ResponseRecorder {
	return r.s.Do(testutil.Request{Method: method, URL: url, Token: token, Body: body})
}

// scan runs a scan through the service and waits for it.
func (r *rig) scan(t *testing.T, path string) library.HandJob {
	t.Helper()
	j, err := r.lib.StartHandScan(path)
	if err != nil {
		t.Fatal(err)
	}
	return r.wait(t, j.ID)
}

func (r *rig) wait(t *testing.T, id string) library.HandJob {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		j, ok := r.lib.HandJob(id)
		if !ok {
			t.Fatalf("job %s is gone", id)
		}
		if !j.Running {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the job did not finish")
	return library.HandJob{}
}

func byName(j library.HandJob) map[string]library.HandItem {
	out := map[string]library.HandItem{}
	for _, it := range j.Items {
		out[it.Name] = it
	}
	return out
}

func intp(n int) *int { return &n }

// addShowWithPilot puts the test show in the library with S01E01 as a WEBDL-1080p file.
func (r *rig) addShowWithPilot(t *testing.T) store.Title {
	t.Helper()
	show, err := r.lib.Add(t.Context(), "series", 4242, library.AddOptions{Seasons: "none", NoSearch: true})
	if err != nil {
		t.Fatal(err)
	}
	pilot := r.file(t, "earlier/Reel.Test.Show.S01E01.1080p.WEB-DL.DDP5.1.H.264-NTb.mkv")
	res := r.lib.Adopt(t.Context(), []library.AdoptItem{{Path: pilot, TitleID: show.ID}}, true, r.adminID)
	if res[0].Status != "imported" {
		t.Fatalf("pilot: %+v", res[0])
	}
	return show
}

func TestScanSaysWhatEachFileIs(t *testing.T) {
	r := newRig(t)
	r.addShowWithPilot(t)
	r.file(t, "Reel.Test.Show.S01E01.720p.HDTV.x264-LOL.mkv")
	r.file(t, "Reel.Test.Show.S01E02.2160p.WEB-DL.H.265-FLUX.mkv")
	r.file(t, "Reel.Test.Show.S01E09.1080p.WEB-DL.mkv")
	r.file(t, "films/Fight.Club.1999.1080p.BluRay.x264-GRP.mkv")
	r.file(t, "films/Fight.Club.1999.1080p.BluRay.x264-GRP.en.srt")
	r.file(t, "films/Dune.mkv")
	r.file(t, "family-holiday-2019.mp4")
	r.file(t, "films/Fight.Club.2010.mkv")
	r.file(t, "films/Sample/Fight.Club.sample.mkv")
	r.file(t, ".hidden/Fight.Club.1999.1080p.BluRay.mkv")
	r.file(t, "notes.txt")

	j := r.scan(t, r.src)
	if j.Error != "" {
		t.Fatal(j.Error)
	}
	items := byName(j)
	if len(j.Items) != 7 {
		t.Fatalf("found %d files, want 7 (no samples, hidden folders or other files): %v", len(j.Items), items)
	}
	if j.SubFiles != 1 {
		t.Errorf("subtitle files %d, want 1", j.SubFiles)
	}
	check := func(name, status string) library.HandItem {
		t.Helper()
		it, ok := items[name]
		if !ok {
			t.Fatalf("%s not found", name)
		}
		if it.Status != status {
			t.Errorf("%s: %s (%s), want %s", name, it.Status, it.Why, status)
		}
		return it
	}
	here := check("Reel.Test.Show.S01E01.720p.HDTV.x264-LOL.mkv", library.HandHere)
	if here.Existing == nil || here.Existing.Quality != "WEBDL-1080p" {
		t.Errorf("already here without the file there now: %+v", here.Existing)
	}
	better := check("Reel.Test.Show.S01E02.2160p.WEB-DL.H.265-FLUX.mkv", library.HandMatched)
	if better.Match == nil || !better.Match.InLibrary || better.Season != 1 || len(better.Episodes) != 1 || better.Episodes[0] != 2 || better.EpisodeName != "Second" {
		t.Errorf("episode match: %+v %+v", better, better.Match)
	}
	check("Reel.Test.Show.S01E09.1080p.WEB-DL.mkv", library.HandUnsure)
	film := check("Fight.Club.1999.1080p.BluRay.x264-GRP.mkv", library.HandMatched)
	if film.Match == nil || film.Match.TMDBID != 550 || film.Match.InLibrary || film.Quality != "Bluray-1080p" || film.Folder != "films" {
		t.Errorf("film: %+v %+v", film, film.Match)
	}
	if len(film.Subtitles) != 1 || film.Subtitles[0] != "en" {
		t.Errorf("film subtitles %v", film.Subtitles)
	}
	dune := check("Dune.mkv", library.HandUnsure)
	if dune.Match == nil || len(dune.Candidates) == 0 {
		t.Errorf("an unsure match should offer the other title: %+v", dune)
	}
	check("family-holiday-2019.mp4", library.HandNotMatched)
	// The name fits a title from another year: not matched, but offered in the picker.
	wrongYear := check("Fight.Club.2010.mkv", library.HandNotMatched)
	if wrongYear.Match != nil || len(wrongYear.Candidates) != 1 || !strings.Contains(wrongYear.Why, "1999") {
		t.Errorf("wrong year: %+v", wrongYear)
	}
	if j.Counts[library.HandMatched] != 2 || j.Counts[library.HandUnsure] != 2 || j.Counts[library.HandNotMatched] != 2 || j.Counts[library.HandHere] != 1 {
		t.Errorf("counts %v", j.Counts)
	}
}

func TestScanRefusesFoldersItCannotUse(t *testing.T) {
	r := newRig(t)
	for _, p := range []string{"", "relative/path", filepath.Join(r.src, "missing"), filepath.Join(r.root, "tv"), filepath.Join(r.root, "movies", "Some Film (2001)")} {
		if p != "" {
			_ = os.MkdirAll(filepath.Join(r.root, "movies", "Some Film (2001)"), 0o755)
		}
		if _, err := r.lib.StartHandScan(p); err == nil {
			t.Errorf("a scan of %q was started", p)
		}
	}
	// A folder that holds the library: the library itself is skipped.
	r.addShowWithPilot(t)
	j := r.scan(t, filepath.Dir(r.root))
	for _, it := range j.Items {
		if strings.HasPrefix(it.Path, r.root+string(filepath.Separator)) {
			t.Errorf("read a file inside the library: %s", it.Path)
		}
	}
}

func TestAdoptLinksAndAddsTheTitleWithoutFollowing(t *testing.T) {
	r := newRig(t)
	src := r.file(t, "Fight.Club.1999.1080p.BluRay.x264-GRP.mkv")
	r.file(t, "Fight.Club.1999.1080p.BluRay.x264-GRP.en.srt")
	res := r.lib.Adopt(t.Context(), []library.AdoptItem{{Path: src, Kind: "film", TMDBID: 550}}, false, r.adminID)
	if len(res) != 1 || res[0].Status != "imported" {
		t.Fatalf("result %+v", res)
	}
	want := filepath.Join(r.root, "movies", "Fight Club (1999) [tmdbid-550]", "Fight Club (1999) [Bluray-1080p].mkv")
	if res[0].Dest != want {
		t.Errorf("dest %s, want %s", res[0].Dest, want)
	}
	a, err := os.Stat(src)
	if err != nil {
		t.Fatal("the original is gone after a link")
	}
	b, err := os.Stat(want)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(a, b) || res[0].How != "linked" {
		t.Errorf("not a hard link (%s)", res[0].How)
	}
	if _, err := os.Stat(strings.TrimSuffix(want, ".mkv") + ".en.srt"); err != nil {
		t.Errorf("subtitle not brought along: %v", err)
	}
	if _, err := os.Stat(strings.TrimSuffix(want, ".mkv") + ".nfo"); err != nil {
		t.Errorf("no NFO: %v", err)
	}
	ti, err := store.TitleByTMDB(r.s.App.DB(), "film", 550)
	if err != nil {
		t.Fatal(err)
	}
	if ti.Following {
		t.Error("an adopted title is followed, so it would download")
	}
	var events int
	_ = r.s.App.DB().NewQuery(`SELECT COUNT(*) FROM history WHERE title_id = {:t} AND event = 'imported'`).Bind(map[string]any{"t": ti.ID}).Row(&events)
	if events != 1 {
		t.Errorf("history events %d", events)
	}
}

func TestAdoptMoveTakesTheOriginalAway(t *testing.T) {
	r := newRig(t)
	show, err := r.lib.Add(t.Context(), "series", 4242, library.AddOptions{Seasons: "none", NoSearch: true})
	if err != nil {
		t.Fatal(err)
	}
	// The name gives no episode; the person said S1 E2.
	src := r.file(t, "show/second one.mkv")
	sub := r.file(t, "show/second one.nl.srt")
	res := r.lib.Adopt(t.Context(), []library.AdoptItem{{Path: src, TitleID: show.ID, Season: intp(1), Episode: intp(2)}}, true, r.adminID)
	if res[0].Status != "imported" || res[0].How != "moved" {
		t.Fatalf("result %+v", res[0])
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Error("the original is still there after a move")
	}
	if _, err := os.Stat(sub); !os.IsNotExist(err) {
		t.Error("the video's own subtitle stayed behind after a move")
	}
	want := filepath.Join(r.root, "tv", "Reel Test Show (2022) [tmdbid-4242]", "Season 01", "Reel Test Show (2022) - S01E02 - Second.mkv")
	if res[0].Dest != want {
		t.Errorf("dest %s, want %s", res[0].Dest, want)
	}
	if _, err := os.Stat(want); err != nil {
		t.Error(err)
	}
}

func TestAdoptNeverReplacesUnlessAsked(t *testing.T) {
	r := newRig(t)
	show := r.addShowWithPilot(t)
	src := r.file(t, "Reel.Test.Show.S01E01.2160p.WEB-DL.H.265-FLUX.mkv")
	res := r.lib.Adopt(t.Context(), []library.AdoptItem{{Path: src, TitleID: show.ID}}, false, r.adminID)
	if res[0].Status != "skipped" {
		t.Fatalf("replaced a file without being asked: %+v", res[0])
	}
	res = r.lib.Adopt(t.Context(), []library.AdoptItem{{Path: src, TitleID: show.ID, Replace: true}}, false, r.adminID)
	if res[0].Status != "imported" || len(res[0].Replaced) != 1 {
		t.Fatalf("replace: %+v", res[0])
	}
	aside, _ := filepath.Glob(filepath.Join(r.root, "tv", library.ReplacedDir, "*", "*", "Season 01", "*.mkv"))
	if len(aside) != 1 {
		t.Errorf("the replaced file is not kept aside: %v", aside)
	}
	// A file inside the library, or one that is not a video, is refused.
	res = r.lib.Adopt(t.Context(), []library.AdoptItem{{Path: res[0].Dest, TitleID: show.ID}, {Path: r.file(t, "a.txt"), TitleID: show.ID}}, false, r.adminID)
	if res[0].Status != "failed" || res[1].Status != "failed" {
		t.Errorf("refusals: %+v", res)
	}
}

func TestImportFilesRoutesAreForAdmins(t *testing.T) {
	r := newRig(t)
	r.file(t, "Fight.Club.1999.1080p.BluRay.x264-GRP.mkv")
	if rec := r.do("POST", "/v1/import-files/scan", r.user, `{"path":"`+r.src+`"}`); rec.Code != 403 {
		t.Fatalf("a person without admin scanned: %d", rec.Code)
	}
	if rec := r.do("GET", "/v1/import-files/dirs", r.user, ""); rec.Code != 403 {
		t.Fatalf("a person without admin browsed folders: %d", rec.Code)
	}
	rec := r.do("POST", "/v1/import-files/scan", r.admin, `{"path":"`+r.src+`"}`)
	if rec.Code != 202 {
		t.Fatalf("scan: %d %s", rec.Code, rec.Body)
	}
	var j library.HandJob
	_ = json.Unmarshal(rec.Body.Bytes(), &j)
	r.wait(t, j.ID)
	rec = r.do("GET", "/v1/import-files/scan/"+j.ID, r.admin, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"status":"matched"`) {
		t.Fatalf("scan result: %d %s", rec.Code, rec.Body)
	}
	if rec := r.do("GET", "/v1/import-files/scan/nope", r.admin, ""); rec.Code != 404 {
		t.Errorf("unknown scan: %d", rec.Code)
	}
	if rec := r.do("POST", "/v1/import-files/scan", r.admin, `{"path":"`+filepath.Join(r.root, "tv")+`"}`); rec.Code != 400 || !strings.Contains(rec.Body.String(), "inside the library") {
		t.Errorf("a library folder: %d %s", rec.Code, rec.Body)
	}

	// The folder browser lists subfolders and marks the library.
	rec = r.do("GET", "/v1/import-files/dirs?path="+filepath.Dir(r.root), r.admin, "")
	var dirs struct {
		Dirs []library.HandDir `json:"dirs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &dirs); err != nil || rec.Code != 200 {
		t.Fatalf("dirs: %d %s", rec.Code, rec.Body)
	}
	marks := map[string]bool{}
	for _, d := range dirs.Dirs {
		marks[d.Name] = d.Library
	}
	if _, ok := marks["from-old-pc"]; !ok || marks["from-old-pc"] {
		t.Errorf("dirs %+v", dirs.Dirs)
	}

	// Adopting through the route.
	rec = r.do("POST", "/v1/import-files/adopt", r.admin, `{"mode":"link","items":[{"path":"`+filepath.Join(r.src, "Fight.Club.1999.1080p.BluRay.x264-GRP.mkv")+`","kind":"film","tmdb_id":550}]}`)
	if rec.Code != 202 {
		t.Fatalf("adopt: %d %s", rec.Code, rec.Body)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &j)
	done := r.wait(t, j.ID)
	if len(done.Results) != 1 || done.Results[0].Status != "imported" {
		t.Fatalf("adopt results %+v", done.Results)
	}
	if rec := r.do("POST", "/v1/import-files/adopt", r.admin, `{"mode":"copy","items":[]}`); rec.Code != 400 {
		t.Errorf("a bad mode: %d", rec.Code)
	}

	// The search: the library first, then TMDB.
	rec = r.do("GET", "/v1/import-files/search?kind=film&q=fight+club", r.admin, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"in_library":true`) {
		t.Errorf("search: %d %s", rec.Code, rec.Body)
	}
}

func TestScanReadsLengthAndTracks(t *testing.T) {
	r := newRig(t)
	if _, err := r.lib.Add(t.Context(), "series", 4242, library.AddOptions{Seasons: "none", NoSearch: true}); err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile(filepath.Join("..", "probe", "testdata", "mp4_h264_aac.json"))
	if err != nil {
		t.Fatal(err)
	}
	r.lib.Prober = &probe.Prober{Run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if strings.Contains(args[len(args)-1], "Pilot") {
			return []byte(strings.Replace(string(fixture), `"2701.440000"`, `"300.0"`, 1)), nil
		}
		return fixture, nil
	}}
	r.file(t, "Reel Test Show - 1x01 - Pilot.mkv")
	r.file(t, "Reel Test Show - 1x02.mkv")
	items := byName(r.scan(t, r.src))
	short := items["Reel Test Show - 1x01 - Pilot.mkv"]
	if short.Status != library.HandUnsure || !strings.Contains(short.Why, "far shorter") {
		t.Errorf("a five-minute episode: %s (%s)", short.Status, short.Why)
	}
	full := items["Reel Test Show - 1x02.mkv"]
	if full.Status != library.HandMatched || full.Media == nil || full.Media.Minutes != 45 || full.Media.Resolution != 1080 || full.Quality != "WEBDL-1080p" {
		t.Errorf("probed file: %s %+v %q", full.Status, full.Media, full.Quality)
	}
}

// A finished scan and adoption survive a restart (a new Service on the same database): the folder view shows the
// scan with what was adopted marked as already here, files gone from disk are dropped, and a new scan starts afresh.
func TestScanAndAdoptionSurviveARestart(t *testing.T) {
	r := newRig(t)
	keep := r.file(t, "Fight.Club.1999.1080p.BluRay.x264-GRP.mkv")
	gone := r.file(t, "Reel.Test.Show.S01E02.2160p.WEB-DL.H.265-FLUX.mkv")
	r.file(t, "family-holiday-2019.mp4")
	scan := r.scan(t, r.src)
	if scan.Videos != 3 {
		t.Fatalf("scan read %d videos", scan.Videos)
	}
	restarted := func() *library.Service {
		return library.New(r.s.App, r.lib.Settings, r.lib.Clients, r.lib.Images, r.lib.Prober)
	}
	waitFor := func(what string, ok func(scan, adopt *library.HandJob) bool) (*library.HandJob, *library.HandJob) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if s, a := restarted().HandLast(); ok(s, a) {
				return s, a
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("after a restart: %s", what)
		return nil, nil
	}

	s, a := waitFor("the scan", func(s, a *library.HandJob) bool { return s != nil })
	if s.ID != scan.ID || s.Videos != 3 || len(s.Items) != 3 || a != nil {
		t.Fatalf("restored scan %+v adopt %v", s, a)
	}
	if got, ok := restarted().HandJob(scan.ID); !ok || len(got.Items) != 3 {
		t.Errorf("the scan by its id after a restart: %v %d", ok, len(got.Items))
	}

	j, err := r.lib.StartAdopt([]library.AdoptItem{{Path: keep, Kind: "film", TMDBID: 550}}, "link", r.adminID)
	if err != nil {
		t.Fatal(err)
	}
	r.wait(t, j.ID)
	s, a = waitFor("the adoption", func(s, a *library.HandJob) bool { return a != nil })
	if a.ID != j.ID || a.Counts["imported"] != 1 || len(a.Results) != 1 {
		t.Errorf("restored adoption %+v", a)
	}
	if it := byName(*s)[filepath.Base(keep)]; it.Status != library.HandHere {
		t.Errorf("an adopted file is %q in the stored scan, want already_here", it.Status)
	}
	if s.Counts[library.HandHere] != 1 {
		t.Errorf("counts %v", s.Counts)
	}

	// A file that vanished is dropped, not shown.
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	s, _ = restarted().HandLast()
	if s == nil || s.Videos != 2 || len(s.Items) != 2 || byName(*s)[filepath.Base(gone)].ID != "" {
		t.Fatalf("scan with a vanished file: %+v", s)
	}
	// Every file gone: there is no scan to show.
	_ = os.RemoveAll(r.src)
	if s, _ = restarted().HandLast(); s != nil {
		t.Errorf("a scan of a vanished folder is still shown: %+v", s)
	}

	// The route answers the same, for admins.
	res := r.do("GET", "/v1/import-files/last", r.admin, "")
	if res.Code != 200 || !strings.Contains(res.Body.String(), `"scan"`) {
		t.Errorf("last route: %d %s", res.Code, res.Body.String())
	}
	if res := r.do("GET", "/v1/import-files/last", r.user, ""); res.Code != 403 {
		t.Errorf("last route for a member: %d", res.Code)
	}
}
