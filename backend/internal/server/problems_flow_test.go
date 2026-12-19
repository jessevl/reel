// @file problems_flow_test.go
// @description A problem reported through the API, the whole way: an imported episode is reported (sound, wrong
// language), its release is blocklisted while the file stays, another release is grabbed, Activity counts the open
// problem and Problems shows the download, and the import of the new file closes the problem by itself.
package server_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"reel/internal/store"
)

func TestAReportedFileIsReplacedAndTheProblemClosesItself(t *testing.T) {
	f := newFlow(t, "Reel.Test.Show.S01E01.1080p.WEB-DL.DDP5.1.H.264-NTb", "Reel.Test.Show.S01E01.1080p.WEBRip.x264-GOOD")
	id := f.add(t)
	ctx := t.Context()
	if res, err := f.services.Acquire.Search(ctx, id, nil, "test"); err != nil || len(res.Grabbed) != 1 || !strings.Contains(res.Grabbed[0], "NTb") {
		t.Fatalf("first grab: %v %+v", err, res)
	}
	if err := f.services.Acquire.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	eps, _ := store.Episodes(f.s.App.DB(), id)
	ep := eps[0]
	if ep.FileID == "" {
		t.Fatal("the first episode was not imported")
	}
	oldFile, _ := store.GetFile(f.s.App.DB(), ep.FileID)

	// Facts before the report: no ffprobe in tests, so only the release is known.
	rec := f.do("GET", "/v1/problems/facts/"+ep.FileID, f.user, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Reel.Test.Show.S01E01.1080p.WEB-DL.DDP5.1.H.264-NTb") {
		t.Fatalf("facts: %d %s", rec.Code, rec.Body)
	}

	body := `{"title_id":"` + id + `","episode_id":"` + ep.ID + `","kind":"sound","detail":"wrong_language","source":"player","context":{"position":1864,"method":"remux"}}`
	rec = f.do("POST", "/v1/problems", f.user, body)
	if rec.Code != 201 {
		t.Fatalf("report: %d %s", rec.Code, rec.Body)
	}
	var made struct {
		ID       string `json:"id"`
		State    string `json:"state"`
		Label    string `json:"label"`
		Reporter struct {
			Name string `json:"name"`
		} `json:"reporter"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &made)
	if made.State != "replacing" || made.Label != "Sound: wrong language" || made.Reporter.Name == "" {
		t.Fatalf("report answered %s", rec.Body)
	}
	if rec := f.do("POST", "/v1/problems", f.admin, body); rec.Code != 409 {
		t.Errorf("the same problem twice: %d %s", rec.Code, rec.Body)
	}
	var reason string
	_ = f.s.App.DB().NewQuery(`SELECT reason FROM blocklist WHERE release_name LIKE '%NTb'`).Row(&reason)
	if reason != "Reported: sound, wrong language." {
		t.Errorf("blocklist reason %q", reason)
	}
	if _, err := store.GetFile(f.s.App.DB(), oldFile.ID); err != nil {
		t.Fatal("the file left before its replacement came")
	}

	deadline := time.Now().Add(5 * time.Second)
	for f.services.Acquire.Searching(id) || countGrabs(f, "queued") == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no replacement was grabbed")
		}
		time.Sleep(20 * time.Millisecond)
	}
	rec = f.do("GET", "/v1/activity", f.user, "")
	if !strings.Contains(rec.Body.String(), `"problems_open":1`) {
		t.Errorf("activity does not count the problem: %s", rec.Body)
	}
	rec = f.do("GET", "/v1/problems", f.user, "")
	var list struct {
		Problems []struct {
			Replacement *struct {
				ReleaseName string `json:"release_name"`
				State       string `json:"state"`
			} `json:"replacement"`
		} `json:"problems"`
		Open int `json:"open"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if list.Open != 1 || len(list.Problems) != 1 || list.Problems[0].Replacement == nil || !strings.Contains(list.Problems[0].Replacement.ReleaseName, "GOOD") {
		t.Fatalf("problems: %s", rec.Body)
	}

	if err := f.services.Acquire.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetFile(f.s.App.DB(), oldFile.ID); err == nil {
		t.Fatal("the old file is still the episode's")
	}
	rec = f.do("GET", "/v1/problems?state=fixed", f.user, "")
	if !strings.Contains(rec.Body.String(), "Replaced by Reel.Test.Show.S01E01.1080p.WEBRip.x264-GOOD.") {
		t.Fatalf("fixed lately: %s", rec.Body)
	}
	rec = f.do("GET", "/v1/activity", f.user, "")
	if !strings.Contains(rec.Body.String(), `"problems_open":0`) {
		t.Errorf("activity after the fix: %s", rec.Body)
	}
	// Reopened and marked fixed by hand.
	rec = f.do("PATCH", "/v1/problems/"+made.ID, f.user, `{"state":"open"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"state":"open"`) {
		t.Fatalf("reopen: %d %s", rec.Code, rec.Body)
	}
	rec = f.do("PATCH", "/v1/problems/"+made.ID, f.user, `{"state":"fixed"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Marked fixed by") {
		t.Fatalf("mark fixed: %d %s", rec.Code, rec.Body)
	}
}
