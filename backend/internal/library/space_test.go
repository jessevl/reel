// @file space_test.go
// @description Tests the no-replace publish of copied files and the free-space sentence.
package library

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestACopyNeverReplacesAnExistingFile(t *testing.T) {
	dir := t.TempDir()
	src, dest := filepath.Join(dir, "download.mkv"), filepath.Join(dir, "library.mkv")
	if err := os.WriteFile(src, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte("kept"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(src, dest); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("copy onto an existing file: %v, want ErrExist", err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "kept" {
		t.Errorf("the existing file now holds %q", b)
	}
	left, _ := filepath.Glob(filepath.Join(dir, ".reel-copy-*"))
	if len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
	fresh := filepath.Join(dir, "fresh.mkv")
	if err := copyFile(src, fresh); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(fresh); string(b) != "new" {
		t.Errorf("copy holds %q", b)
	}
}

func TestSpaceSentence(t *testing.T) {
	e := &SpaceError{Root: "/data/media/tv", Left: 12 * gib, Keep: 20 * gib}
	want := "Not enough free space on /data/media/tv: 12 GB left, and Reel keeps 20 GB free. Free some space, or lower the margin in Settings › Library."
	if e.Error() != want {
		t.Errorf("got %q", e.Error())
	}
	for n, w := range map[int64]string{0: "0 GB", gib / 2: "0.5 GB", 3 * gib: "3 GB", 125 * gib / 10: "12 GB"} {
		if got := gbText(n); got != w {
			t.Errorf("gbText(%d) = %q, want %q", n, got, w)
		}
	}
}
