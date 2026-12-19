// @file files.go
// @description Work on files already in the library: moving a replaced or deleted file aside (kept in <root>/.reel-replaced for library.keep_replaced_days, then purged), forgetting a file that vanished, deleting one on request, and probing files that have no media facts yet.
// Used by: importer.go, scan.go, service.go (Remove), routes.go, internal/jobs.
//
// Nothing is deleted outright from the library: a mistake can be undone from the replaced-files folder until it is
// purged. The folder sits on the same disk as the library, so moving into it is a rename.
package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"reel/internal/naming"
	"reel/internal/store"
)

// ReplacedDir is the folder under each root that holds files moved aside.
const ReplacedDir = ".reel-replaced"

// recycle moves a file and its sidecars into <root>/.reel-replaced/<date>/.
func (s *Service) recycle(kind, path string) error {
	root := s.Root(kind)
	if !naming.Within(root, path) {
		return fmt.Errorf("refusing to move %s: outside the library", path)
	}
	if _, err := os.Stat(path); err != nil {
		return err
	}
	day := time.Now().UTC().Format("2006-01-02")
	rel, _ := filepath.Rel(root, path)
	target := filepath.Join(root, ReplacedDir, day, rel)
	if err := os.MkdirAll(filepath.Dir(target), 0o775); err != nil {
		return err
	}
	if _, err := os.Stat(target); err == nil {
		target = strings.TrimSuffix(target, filepath.Ext(target)) + fmt.Sprintf(".%d", time.Now().Unix()) + filepath.Ext(target)
	}
	if err := os.Rename(path, target); err != nil {
		return fmt.Errorf("move aside: %w", err)
	}
	for _, sc := range findSidecars(path) {
		_ = os.Rename(sc.Path, filepath.Join(filepath.Dir(target), filepath.Base(sc.Path)))
	}
	nfo := strings.TrimSuffix(path, filepath.Ext(path)) + ".nfo"
	_ = os.Rename(nfo, strings.TrimSuffix(target, filepath.Ext(target))+".nfo")
	return nil
}

// MoveAside moves one file (a subtitle beside a video) into <root>/.reel-replaced/<date>/, keeping its place under
// the root, and answers where it went. Unlike recycle it takes nothing else along.
func (s *Service) MoveAside(kind, path string) (string, error) {
	root := s.Root(kind)
	if !naming.Within(root, path) {
		return "", fmt.Errorf("refusing to move %s: outside the library", path)
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", err
	}
	target := filepath.Join(root, ReplacedDir, time.Now().UTC().Format("2006-01-02"), rel)
	if err := os.MkdirAll(filepath.Dir(target), 0o775); err != nil {
		return "", err
	}
	if _, err := os.Stat(target); err == nil {
		target = strings.TrimSuffix(target, filepath.Ext(target)) + fmt.Sprintf(".%d", time.Now().UnixNano()) + filepath.Ext(target)
	}
	if err := os.Rename(path, target); err != nil {
		return "", fmt.Errorf("move aside: %w", err)
	}
	return target, nil
}

// PurgeReplaced deletes moved-aside files older than library.keep_replaced_days.
func (s *Service) PurgeReplaced() int {
	keep := s.Settings.Int("library.keep_replaced_days", 7)
	cutoff := time.Now().UTC().AddDate(0, 0, -keep).Format("2006-01-02")
	removed := 0
	for _, kind := range []string{"series", "film"} {
		dir := filepath.Join(s.Root(kind), ReplacedDir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() && e.Name() < cutoff {
				if err := os.RemoveAll(filepath.Join(dir, e.Name())); err == nil {
					removed++
				}
			}
		}
	}
	return removed
}

// dropFileRow deletes a file row and clears the episodes that pointed at it.
func (s *Service) dropFileRow(db dbx.Builder, fileID string) error {
	if err := store.Exec(db, `UPDATE episodes SET file_id = '' WHERE file_id = {:f}`, dbx.Params{"f": fileID}); err != nil {
		return err
	}
	return store.Exec(db, `DELETE FROM files WHERE id = {:f}`, dbx.Params{"f": fileID})
}

// forgetFile drops a file that is no longer on disk.
func (s *Service) forgetFile(fileID string) error {
	f, err := store.GetFile(s.App.DB(), fileID)
	if err != nil {
		return err
	}
	if err := s.App.RunInTransaction(func(tx core.App) error { return s.dropFileRow(tx.DB(), fileID) }); err != nil {
		return err
	}
	_ = store.Record(s.App.DB(), f.TitleID, nil, "missing", fmt.Sprintf("%s is no longer on disk", filepath.Base(f.Path)), map[string]any{"path": f.Path})
	return nil
}

// DeleteFile moves a file aside and forgets it. The episodes become wanted again if they are followed.
func (s *Service) DeleteFile(fileID string) error {
	f, err := store.GetFile(s.App.DB(), fileID)
	if err != nil {
		return err
	}
	t, err := store.GetTitle(s.App.DB(), f.TitleID)
	if err != nil {
		return err
	}
	if err := s.recycle(t.Kind, f.Path); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := s.App.RunInTransaction(func(tx core.App) error { return s.dropFileRow(tx.DB(), fileID) }); err != nil {
		return err
	}
	_ = store.Record(s.App.DB(), t.ID, nil, "deleted", fmt.Sprintf("%s deleted", filepath.Base(f.Path)), map[string]any{"path": f.Path})
	return nil
}

// removeEmptyDirs removes dir and its empty parents up to (not including) root.
func removeEmptyDirs(dir, root string) {
	root = filepath.Clean(root)
	for d := filepath.Clean(dir); d != root && naming.Within(root, d); d = filepath.Dir(d) {
		entries, err := os.ReadDir(d)
		if err != nil {
			return
		}
		// Only NFO files and pictures left counts as empty.
		for _, e := range entries {
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if e.IsDir() || !(ext == ".nfo" || ext == ".jpg" || ext == ".png") {
				return
			}
		}
		if os.RemoveAll(d) != nil {
			return
		}
	}
}

// ProbePending reads media facts for files that have none, at most limit per call. Files whose quality is unknown
// get one from the resolution.
func (s *Service) ProbePending(ctx context.Context, limit int) int {
	if s.Prober == nil {
		return 0
	}
	var files []store.File
	err := s.App.DB().Select("*").From("files").Where(dbx.HashExp{"probed_at": ""}).OrderBy("added_at DESC").Limit(int64(limit)).All(&files)
	if err != nil {
		return 0
	}
	done := 0
	for _, f := range files {
		if ctx.Err() != nil {
			break
		}
		info, err := s.Prober.Probe(ctx, f.Path)
		cols := dbx.Params{"probed_at": store.Now()}
		if err != nil {
			s.Log.Debug("probe failed", "path", f.Path, "error", err)
			cols["media_info"] = "null"
		} else {
			cols["media_info"] = store.JSON(info)
			if f.Quality == "" {
				cols["quality"] = qualityFromProbe(info)
			}
			done++
		}
		if st, err := os.Stat(f.Path); err == nil {
			cols["size"] = st.Size()
		}
		_ = store.Update(s.App.DB(), "files", f.ID, cols)
	}
	return done
}

// RefreshSidecars re-reads the subtitle files next to a video.
func (s *Service) RefreshSidecars(fileID string) ([]store.Sidecar, error) {
	f, err := store.GetFile(s.App.DB(), fileID)
	if err != nil {
		return nil, err
	}
	subs := findSidecars(f.Path)
	// Keep the source of subtitles Reel fetched itself.
	prev := map[string]string{}
	for _, sc := range f.SidecarList() {
		prev[sc.Path] = sc.Source
	}
	for i := range subs {
		if src, ok := prev[subs[i].Path]; ok {
			subs[i].Source = src
		}
	}
	return subs, store.Update(s.App.DB(), "files", fileID, dbx.Params{"subtitles": store.JSON(subs)})
}
