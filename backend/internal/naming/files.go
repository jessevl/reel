// @file files.go
// @description File-system guards for everything that writes into a library: atomic writes (a crash or a full disk never leaves a half-written NFO that Jellyfin then reads) and Within, the lexical containment check that every path built from titles, ids or request input passes before Reel creates, renames or deletes anything.
// Used by: the organizer, NFO and subtitle writers, and routes that touch library files.
package naming

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WriteFileAtomic writes data to a temp file in path's directory, syncs it and renames it
// over path, so readers see either the old file or the whole new one.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) (err error) {
	dir, base := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	f, err := os.CreateTemp(dir, "."+base+".tmp-*")
	if err != nil {
		return fmt.Errorf("write %s: %w", base, err)
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		return fmt.Errorf("write %s: %w", base, err)
	}
	if err = f.Sync(); err != nil {
		return fmt.Errorf("write %s: %w", base, err)
	}
	// CreateTemp makes 0600 files; the library is read by other services (Jellyfin, SMB).
	if err = f.Chmod(perm); err != nil {
		return fmt.Errorf("write %s: %w", base, err)
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("write %s: %w", base, err)
	}
	if err = os.Rename(tmp, path); err != nil {
		return fmt.Errorf("write %s: %w", base, err)
	}
	return nil
}

// Within reports whether path, once cleaned, lies strictly inside root ("root/x", never
// root itself or anything reached through ".."). Both must be absolute. The check is
// lexical: symlinks are not resolved, so callers that follow links resolve them first.
func Within(root, path string) bool {
	if root == "" || path == "" || !filepath.IsAbs(root) || !filepath.IsAbs(path) {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
