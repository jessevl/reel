// @file disk.go
// @description Facts about folders for the storage checks: whether a folder is there, holds something and takes a
// new file, and how much space its filesystem has free.
// Used by: the storage checks (internal/server/healthchecks.go).
package health

import (
	"os"
	"path/filepath"
	"syscall"
)

// FreeBytes is the space free to Reel on the filesystem holding path; ok is false when it cannot be read.
func FreeBytes(path string) (free uint64, ok bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, false
	}
	return st.Bavail * uint64(st.Bsize), true
}

// Folder says what a library folder looks like.
type Folder struct {
	Exists   bool
	Empty    bool
	Writable bool
}

const probeName = ".reel-write-check"

// LookAt checks a folder: there, not empty, and a file can be made and removed in it (the probe is a hidden file).
func LookAt(dir string) Folder {
	var f Folder
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return f
	}
	f.Exists = true
	if entries, err := os.ReadDir(dir); err == nil {
		f.Empty = true
		for _, e := range entries {
			if e.Name() != probeName {
				f.Empty = false
				break
			}
		}
	}
	probe := filepath.Join(dir, probeName)
	if err := os.WriteFile(probe, []byte("reel"), 0o644); err == nil {
		f.Writable = true
		_ = os.Remove(probe)
	}
	return f
}
