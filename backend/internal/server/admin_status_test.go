// @file admin_status_test.go
// @description Tests /v1/jobs, /v1/logs and /v1/health/checks through the real router: admins only, the built-in
// jobs and the health job listed, a schedule changed within its choices, Run now, the log written to DATA_DIR/logs
// with secrets masked, and the health checks run on demand with the library folders, free space and set-up rows.
package server_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"reel/internal/logbook"
	"reel/internal/settings"
)

func TestJobsRoutes(t *testing.T) {
	a := newActors(t)
	if rec := a.do("GET", "/v1/jobs", a.user, ""); rec.Code != 403 {
		t.Fatalf("non-admin: %d", rec.Code)
	}
	rec := a.do("GET", "/v1/jobs", a.admin, "")
	if rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	var out struct {
		Jobs []struct {
			ID      string `json:"id"`
			Every   string `json:"every"`
			Fixed   bool   `json:"fixed"`
			Choices []struct {
				ID, Label string
			} `json:"choices"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, j := range out.Jobs {
		ids = append(ids, j.ID)
	}
	want := "downloads rss missing scan metadata probe subtitles lists replaced streams health"
	if strings.Join(ids, " ") != want {
		t.Errorf("jobs: %v", ids)
	}
	if out.Jobs[1].Every != "15m" || out.Jobs[0].Fixed != true || out.Jobs[3].Every != "at-03" {
		t.Errorf("schedules: %+v", out.Jobs[:4])
	}

	if rec := a.do("PATCH", "/v1/jobs/rss", a.admin, `{"every":"5m"}`); rec.Code != 400 {
		t.Errorf("below the minimum: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do("PATCH", "/v1/jobs/rss", a.admin, `{"every":"30m"}`); rec.Code != 200 || a.services.Settings.Int("acquire.rss_minutes", 0) != 30 {
		t.Errorf("rss every 30m: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do("PATCH", "/v1/jobs/scan", a.admin, `{"every":"12h"}`); rec.Code != 200 || a.services.Settings.String("jobs.scan.every") != "12h" {
		t.Errorf("scan: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do("PATCH", "/v1/jobs/scan", a.user, `{"every":"12h"}`); rec.Code != 403 {
		t.Errorf("non-admin patch: %d", rec.Code)
	}
	if rec := a.do("POST", "/v1/jobs/nope/run", a.admin, ""); rec.Code != 404 {
		t.Errorf("unknown job: %d", rec.Code)
	}
	if rec := a.do("POST", "/v1/jobs/health/run", a.admin, ""); rec.Code != 202 {
		t.Errorf("run now: %d %s", rec.Code, rec.Body)
	}
}

func TestLogsRoutes(t *testing.T) {
	a := newActors(t)
	if err := a.services.Settings.Update(map[string]any{"tmdb.api_key": "tmdb-secret-key-42"}, settings.SystemScope); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	logbook.Warn(logbook.Indexers, "Indexer A answered 401 for https://nzb.example/api?apikey=abcdef123456&t=caps", "body", "key tmdb-secret-key-42 echoed")
	if rec := a.do("GET", "/v1/logs", a.user, ""); rec.Code != 403 {
		t.Fatalf("non-admin: %d", rec.Code)
	}
	rec := a.do("GET", "/v1/logs?area=Indexers&level=warn&q=indexer%20a", a.admin, "")
	if rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Indexer A answered 401") || strings.Contains(body, "abcdef123456") || strings.Contains(body, "tmdb-secret-key-42") {
		t.Errorf("logs: %s", body)
	}
	if rec := a.do("GET", "/v1/logs?area=Nowhere", a.admin, ""); rec.Code != 400 {
		t.Errorf("unknown area: %d", rec.Code)
	}
	day := time.Now().Format("2006-01-02")
	if _, err := os.Stat(filepath.Join(a.dataDir, "logs", "reel-"+day+".jsonl")); err != nil {
		t.Errorf("no day file: %v", err)
	}
	rec = a.do("GET", "/v1/logs/download", a.admin, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Reel 1.2.3-test started.") || !strings.Contains(rec.Header().Get("Content-Disposition"), "reel-"+day+".log") {
		t.Errorf("download: %d %q", rec.Code, rec.Body.String())
	}
	if rec := a.do("GET", "/v1/logs/download?day=2001-01-01", a.admin, ""); rec.Code != 404 {
		t.Errorf("missing day: %d", rec.Code)
	}
}

func TestHealthChecksRoutes(t *testing.T) {
	a := newActors(t)
	series := filepath.Join(a.dataDir, "tv")
	if err := os.MkdirAll(series, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.services.Settings.Update(map[string]any{
		"library.series_root": series, "library.films_root": filepath.Join(a.dataDir, "missing-movies"),
		"library.keep_free_gb": 0, "library.warn_free_gb": 0,
	}, settings.SystemScope); err != nil {
		t.Fatal(err)
	}
	if rec := a.do("GET", "/v1/health/checks", a.user, ""); rec.Code != 403 {
		t.Fatalf("non-admin: %d", rec.Code)
	}
	type row struct {
		ID, Name, State, Sentence, Fix string
		Pending                        bool
	}
	type report struct {
		Summary struct {
			State    string `json:"state"`
			NeedsYou int    `json:"needs_you"`
			Title    string `json:"title"`
		} `json:"summary"`
		Groups []struct {
			Name string `json:"name"`
			Rows []row  `json:"rows"`
		} `json:"groups"`
	}
	run := func() report {
		rec := a.do("POST", "/v1/health/checks/run", a.admin, "")
		if rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body)
		}
		var r report
		if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := run()
	if first.Summary.NeedsYou != 0 {
		t.Errorf("one run counted problems: %+v", first.Summary)
	}
	second := run()
	rows := map[string]row{}
	var groups []string
	for _, g := range second.Groups {
		groups = append(groups, g.Name)
		for _, r := range g.Rows {
			rows[r.ID] = r
		}
	}
	if strings.Join(groups, ",") != "Storage,Downloads,Indexers,Services,Reel" {
		t.Errorf("groups: %v", groups)
	}
	if f := rows["folders"]; f.State != "bad" || !strings.Contains(f.Sentence, "missing-movies is not there") || f.Fix != "library" || f.Pending {
		t.Errorf("folders: %+v", f)
	}
	if s := rows["sabnzbd"]; s.State != "warn" || s.Fix != "downloads" {
		t.Errorf("sabnzbd: %+v", s)
	}
	if _, ok := rows["opensubtitles"]; ok {
		t.Error("OpenSubtitles is not set up, so it has no row")
	}
	if j := rows["jobs"]; j.State != "bad" {
		t.Errorf("jobs (scheduler not started in tests): %+v", j)
	}
	if d := rows["database"]; d.State != "ok" {
		t.Errorf("database: %+v", d)
	}
	if second.Summary.NeedsYou < 4 || second.Summary.State != "bad" {
		t.Errorf("summary: %+v", second.Summary)
	}
}
