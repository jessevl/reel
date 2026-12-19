// @file leftovers_test.go
// @description Files left in the downloads folder, end to end against the stub SABnzbd: a season pack fills the episodes that have no file yet and keeps the rest on disk as leftovers; a download with nothing to place keeps its folder and still fails over to another release; Activity's leftovers list holds the grabs' leftovers and old unclaimed folders (not fresh or claimed ones); delete refuses paths outside the downloads folder, the folder itself, a category folder, the library and symlink escapes, and deletes a valid one; a retry that places everything removes the folder.
package server_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"reel/internal/library"
)

type leftoverList struct {
	Leftovers []struct {
		Kind   string `json:"kind"`
		GrabID string `json:"grab_id"`
		Title  string `json:"title"`
		Path   string `json:"path"`
		Name   string `json:"name"`
		Files  []struct {
			Path   string `json:"path"`
			Reason string `json:"reason"`
		} `json:"files"`
		Size     int64 `json:"size"`
		HasVideo bool  `json:"has_video"`
	} `json:"leftovers"`
}

func getLeftovers(t *testing.T, f *flow) leftoverList {
	t.Helper()
	rec := f.do("GET", "/v1/downloads/leftovers", f.admin, "")
	if rec.Code != 200 {
		t.Fatalf("leftovers: %d %s", rec.Code, rec.Body)
	}
	var out leftoverList
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func grabLeftover(t *testing.T, f *flow, id string) string {
	t.Helper()
	var raw string
	_ = f.s.App.DB().NewQuery(`SELECT IFNULL(leftover, '') FROM grabs WHERE id = {:i}`).Bind(map[string]any{"i": id}).Row(&raw)
	return raw
}

func TestAPackFillsMissingEpisodesAndKeepsWhatItCannotPlace(t *testing.T) {
	f, q, _, titleID := queuedFlow(t)
	g := oneGrab(t, f)
	q.finishWith(t, g.NzoID, "Reel.Test.Show.S01E01.1080p.WEB-DL.mkv", "Reel.Test.Show.S01E02.1080p.WEB-DL.mkv", "Mystery.Clip.mkv")
	if err := f.services.Acquire.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := oneGrab(t, f); got.State != "imported" {
		t.Fatalf("grab = %+v", got)
	}
	var withFile int
	_ = f.s.App.DB().NewQuery(`SELECT COUNT(*) FROM episodes WHERE title_id = {:t} AND IFNULL(file_id, '') != ''`).Bind(map[string]any{"t": titleID}).Row(&withFile)
	if withFile != 2 {
		t.Fatalf("%d episodes have a file, want both (E02 was not requested but had none)", withFile)
	}
	list := getLeftovers(t, f)
	if len(list.Leftovers) != 1 || list.Leftovers[0].Kind != "grab" || list.Leftovers[0].GrabID != g.ID {
		t.Fatalf("leftovers = %+v", list)
	}
	l := list.Leftovers[0]
	if len(l.Files) != 1 || !strings.HasSuffix(l.Files[0].Path, "Mystery.Clip.mkv") || l.Files[0].Reason == "" || l.Title != "Reel Test Show" || l.Size == 0 {
		t.Errorf("leftover = %+v", l)
	}
	if _, err := os.Stat(l.Path); err != nil {
		t.Errorf("the files were not kept: %v", err)
	}
	// Not for people who are not admins.
	if rec := f.do("GET", "/v1/downloads/leftovers", f.user, ""); rec.Code != 403 {
		t.Errorf("non-admin list: %d", rec.Code)
	}
	// Deleting it frees the folder and clears the entry.
	rec := f.do("POST", "/v1/downloads/leftovers/delete", f.admin, `{"grab_id":"`+g.ID+`"}`)
	if rec.Code != 200 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(l.Path); err == nil {
		t.Error("the folder is still there")
	}
	if n := len(getLeftovers(t, f).Leftovers); n != 0 {
		t.Errorf("%d leftovers after the delete", n)
	}
}

func TestAnUnrequestedEpisodeThatHasAFileIsSkippedWithAReason(t *testing.T) {
	f, q, _, titleID := queuedFlow(t)
	g := oneGrab(t, f)
	q.finishWith(t, g.NzoID, "Reel.Test.Show.S01E01.1080p.WEB-DL.mkv", "Reel.Test.Show.S01E02.1080p.WEB-DL.mkv")
	if err := f.services.Acquire.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	var e1 string
	_ = f.s.App.DB().NewQuery(`SELECT id FROM episodes WHERE title_id = {:t} AND number = 1`).Bind(map[string]any{"t": titleID}).Row(&e1)
	dir := t.TempDir()
	for _, n := range []string{"Reel.Test.Show.S01E01.1080p.WEB-DL.mkv", "Reel.Test.Show.S01E02.1080p.WEB-DL.mkv"} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte("other video"), 0o644)
	}
	res, err := f.services.Library.Import(t.Context(), library.ImportRequest{TitleID: titleID, EpisodeIDs: []string{e1}, Path: dir, ReleaseName: "Reel.Test.Show.S01.1080p.WEB-DL"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Leftovers) != 1 || !strings.Contains(res.Leftovers[0].Reason, "S01E02") || !strings.Contains(res.Leftovers[0].Reason, "already has a file") {
		t.Fatalf("leftovers = %+v skipped = %v", res.Leftovers, res.Skipped)
	}
	if len(res.Skipped) != 1 {
		t.Errorf("skipped sentences = %v", res.Skipped)
	}
}

func TestAFailedImportKeepsTheFilesAndStillSearchesAgain(t *testing.T) {
	f, q, _, _ := queuedFlow(t)
	g := oneGrab(t, f)
	q.finishWith(t, g.NzoID, "readme.txt")
	if err := f.services.Acquire.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := oneGrab(t, f); got.State != "failed" {
		t.Fatalf("grab = %+v", got)
	}
	list := getLeftovers(t, f)
	if len(list.Leftovers) != 1 || list.Leftovers[0].GrabID != g.ID {
		t.Fatalf("leftovers = %+v", list)
	}
	if _, err := os.Stat(list.Leftovers[0].Path); err != nil {
		t.Errorf("the files were not kept: %v", err)
	}
	var n int
	_ = f.s.App.DB().NewQuery(`SELECT COUNT(*) FROM blocklist`).Row(&n)
	if n != 1 {
		t.Errorf("%d blocklist rows, want the release blocklisted", n)
	}
}

func TestLeftoversListStraysAndDeleteIsSafe(t *testing.T) {
	f, q, _, _ := queuedFlow(t)
	old := time.Now().Add(-3 * time.Hour)
	mk := func(rel string, mtime time.Time) string {
		p := filepath.Join(q.dir, rel)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		fp := filepath.Join(p, "movie.mkv")
		_ = os.WriteFile(fp, []byte("0123456789"), 0o644)
		_ = os.Chtimes(fp, mtime, mtime)
		_ = os.Chtimes(p, mtime, mtime)
		return p
	}
	stray := mk("Old.Stray.Release", old)
	inCat := mk("reel-series/Old.In.Category", old)
	fresh := mk("Fresh.Release", time.Now().Add(-10*time.Minute))
	// Another SABnzbd category's folder (and what is in it) is not Reel's to list or delete.
	foreign := mk("software/Some.Program", old)
	// A grab's own folder (still downloading or imported) is claimed.
	g := oneGrab(t, f)
	claimedDir := mk("Claimed.Release", old)
	if _, err := f.s.App.DB().NewQuery(`UPDATE grabs SET storage = {:p} WHERE id = {:i}`).Bind(map[string]any{"p": claimedDir, "i": g.ID}).Execute(); err != nil {
		t.Fatal(err)
	}
	list := getLeftovers(t, f)
	got := map[string]bool{}
	for _, l := range list.Leftovers {
		got[l.Path] = true
		if l.Kind == "stray" && (!l.HasVideo || l.Size != 10) {
			t.Errorf("stray %s: %+v", l.Path, l)
		}
	}
	if !got[stray] || !got[inCat] || got[fresh] || got[foreign] || got[filepath.Join(q.dir, "software")] || got[claimedDir] || got[filepath.Join(q.dir, "reel-series")] || len(got) != 2 {
		t.Fatalf("listed %v", got)
	}

	del := func(path string) int {
		b, _ := json.Marshal(map[string]string{"path": path})
		return f.do("POST", "/v1/downloads/leftovers/delete", f.admin, string(b)).Code
	}
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "keep.txt"), []byte("x"), 0o644)
	_ = os.Symlink(outside, filepath.Join(q.dir, "escape"))
	// The library root inside the downloads folder.
	libDir := filepath.Join(q.dir, "tv")
	_ = os.MkdirAll(filepath.Join(libDir, "Show"), 0o755)
	if rec := f.do("PUT", "/v1/settings", f.admin, `{"library.series_root":"`+libDir+`"}`); rec.Code != 200 {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body)
	}
	for name, path := range map[string]string{
		"outside":        outside,
		"relative":       "Old.Stray.Release",
		"complete root":  q.dir,
		"category root":  filepath.Join(q.dir, "reel-series"),
		"library root":   libDir,
		"inside library": filepath.Join(libDir, "Show"),
		"symlink escape": filepath.Join(q.dir, "escape"),
		"through link":   filepath.Join(q.dir, "escape", "keep.txt"),
		"claimed":        claimedDir,
		"parent of root": filepath.Dir(q.dir),
		"other category": foreign,
	} {
		if code := del(path); code != 400 {
			t.Errorf("%s: status %d, want 400", name, code)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "keep.txt")); err != nil {
		t.Fatalf("a refused delete removed something outside: %v", err)
	}
	if rec := f.do("POST", "/v1/downloads/leftovers/delete", f.user, `{"path":"`+stray+`"}`); rec.Code != 403 {
		t.Errorf("non-admin delete: %d", rec.Code)
	}
	if code := del(stray); code != 200 {
		t.Fatalf("valid delete: %d", code)
	}
	if _, err := os.Stat(stray); err == nil {
		t.Error("the stray is still there")
	}
	if _, err := os.Stat(inCat); err != nil {
		t.Error("another stray went with it")
	}
	if _, err := os.Stat(filepath.Join(q.dir, "reel-series")); err != nil {
		t.Error("the category folder was removed")
	}
}

func TestARetryThatPlacesEverythingRemovesTheFolder(t *testing.T) {
	f, q, _, _ := queuedFlow(t)
	g := oneGrab(t, f)
	// The second file is not named like an episode, so it is left over.
	q.finishWith(t, g.NzoID, "Reel.Test.Show.S01E01.1080p.WEB-DL.mkv", "extra.mkv")
	if err := f.services.Acquire.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if grabLeftover(t, f, g.ID) == "" || grabLeftover(t, f, g.ID) == "[]" {
		t.Fatal("no leftovers recorded")
	}
	folder := filepath.Join(q.dir, q.names[g.NzoID])
	// A person fixes the name; the retry places it.
	_ = os.Rename(filepath.Join(folder, "extra.mkv"), filepath.Join(folder, "Reel.Test.Show.S01E02.1080p.WEB-DL.mkv"))
	_ = os.Remove(filepath.Join(folder, "Reel.Test.Show.S01E01.1080p.WEB-DL.mkv"))
	if rec := f.do("POST", "/v1/grabs/"+g.ID+"/retry", f.user, ""); rec.Code != 200 {
		t.Fatalf("retry: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(folder); err == nil {
		t.Error("the folder stayed after everything was placed")
	}
	if l := grabLeftover(t, f, g.ID); l != "[]" {
		t.Errorf("leftover = %q", l)
	}
	if n := len(getLeftovers(t, f).Leftovers); n != 0 {
		t.Errorf("%d leftovers", n)
	}
}
