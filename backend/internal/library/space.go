// @file space.go
// @description The free-space guard of the import and the no-replace publish of copied files. Before a download is
// placed, the file system of the title's folder is asked how much is free; when less than library.keep_free_gb
// would remain after the import, the import is refused with a SpaceError whose message is the sentence people read.
// A copy is written to a temporary name and published with a hard link (or a rename that first checks the name),
// so an existing file at the destination is never overwritten.
// Used by: importer.go (Import, copyFile); internal/acquire (SpaceError puts the grab under Needs you).
//
// Adapted from HolyArrs (AGPL-3.0), app/backend/internal/importer/rules.go, freespace_linux.go and rename.go.
package library

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"reel/internal/store"
)

// gib is the unit of the free-space settings ("GB" in the app).
const gib = int64(1) << 30

// DefaultKeepFreeGB and DefaultWarnFreeGB are the defaults of library.keep_free_gb and library.warn_free_gb.
const (
	DefaultKeepFreeGB = 20
	DefaultWarnFreeGB = 100
)

// SpaceError refuses an import that would leave less than the margin free.
type SpaceError struct {
	// Root is the library folder whose disk is short ("/data/media/tv").
	Root string
	// Left is what would be free after the import; Keep is library.keep_free_gb in bytes.
	Left, Keep int64
}

// Error is the sentence Activity shows under Needs you.
func (e *SpaceError) Error() string {
	return fmt.Sprintf("Not enough free space on %s: %s left, and Reel keeps %s free. Free some space, or lower the margin in Settings › Library.",
		e.Root, gbText(e.Left), gbText(e.Keep))
}

// KeepFree is library.keep_free_gb in bytes (0 turns the margin off).
func (s *Service) KeepFree() int64 {
	return int64(max(s.Settings.Int("library.keep_free_gb", DefaultKeepFreeGB), 0)) * gib
}

// checkSpace refuses the import of videos into t's folder when it would leave less than library.keep_free_gb free.
// Files on the same disk are hard-linked and take no new space; files on another are copied and count in full. The
// margin is kept either way: a disk already below it takes no more until someone frees space.
func (s *Service) checkSpace(t store.Title, videos []video) error {
	dir := existingDir(s.TitleDir(t))
	free, ok := freeBytes(dir)
	if !ok {
		return nil // unknown: the import goes ahead, as before the guard
	}
	var need int64
	for _, v := range videos {
		if !sameDisk(v.path, dir) {
			need += v.size
		}
	}
	keep := s.KeepFree()
	left := int64(free) - need
	if left >= keep {
		return nil
	}
	return &SpaceError{Root: s.Root(t.Kind), Left: max(left, 0), Keep: keep}
}

// existingDir is dir or its nearest parent that exists (a new title's folder is made during the import).
func existingDir(dir string) string {
	for p := dir; ; {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		up := filepath.Dir(p)
		if up == p {
			return dir
		}
		p = up
	}
}

// sameDisk reports whether a and b are on one file system (a hard link between them works).
func sameDisk(a, b string) bool {
	var sa, sb syscall.Stat_t
	if syscall.Stat(a, &sa) != nil || syscall.Stat(b, &sb) != nil {
		return false
	}
	return sa.Dev == sb.Dev
}

// gbText is "12 GB", or "0.4 GB" under 10 GB.
func gbText(n int64) string {
	g := float64(n) / float64(gib)
	if g >= 10 || g == 0 {
		return strconv.FormatInt(int64(g), 10) + " GB"
	}
	s := strconv.FormatFloat(g, 'f', 1, 64)
	return strings.TrimSuffix(s, ".0") + " GB"
}

// publish gives the finished temporary file tmp its name dest without ever replacing a file already there: a hard
// link fails when dest exists. Where the file system has no hard links, a rename after checking the name.
func publish(tmp, dest string) error {
	err := os.Link(tmp, dest)
	if err == nil {
		return os.Remove(tmp)
	}
	if errors.Is(err, fs.ErrExist) {
		return err
	}
	var linkErr *os.LinkError
	if errors.As(err, &linkErr) && (errors.Is(linkErr.Err, syscall.EPERM) || errors.Is(linkErr.Err, syscall.ENOTSUP) || errors.Is(linkErr.Err, syscall.EMLINK)) {
		if _, statErr := os.Lstat(dest); statErr == nil {
			return &os.LinkError{Op: "rename", Old: tmp, New: dest, Err: fs.ErrExist}
		}
		return os.Rename(tmp, dest)
	}
	return err
}
