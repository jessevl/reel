// @file leftovers.go
// @description Files left in SABnzbd's complete folder: the files of a finished download that Reel could not place (recorded on the grab as grabs.leftover) and stray folders no grab claims. Lists them for Activity's "Left in downloads" and deletes one at once, after the safety checks below.
// Used by: routes.go (GET /downloads/leftovers, POST /downloads/leftovers/delete), downloads.go (a retry that places everything removes the folder).
//
// Rules it holds:
//   - A stray is an entry of the complete folder (or of Reel's category folders in it) that no grab's storage claims and
//     that was last changed more than an hour ago; a fresher one may still be unpacking or moving.
//   - Nothing is deleted unless its real path (symlinks resolved) is strictly inside SABnzbd's complete folder, is not
//     one of the category folders itself, and neither lies in nor contains a library root. Anything else is refused
//     with a plain sentence.
package acquire

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/library"
	"reel/internal/logbook"
	"reel/internal/sabnzbd"
	"reel/internal/store"
)

// strayAge is how long an unclaimed entry must have been untouched before Activity lists it.
const strayAge = time.Hour

// LeftoverItem is one entry of "Left in downloads": a download with files Reel could not place (Kind "grab"), or a
// stray entry of the downloads folder (Kind "stray").
type LeftoverItem struct {
	Kind        string             `json:"kind"`
	GrabID      string             `json:"grab_id,omitempty"`
	TitleID     string             `json:"title_id,omitempty"`
	Title       string             `json:"title,omitempty"`
	TitleKind   string             `json:"title_kind,omitempty"`
	Poster      string             `json:"poster,omitempty"`
	ReleaseName string             `json:"release_name,omitempty"`
	Episodes    []string           `json:"episodes"`
	Files       []library.Leftover `json:"files"`
	Path        string             `json:"path"`
	Name        string             `json:"name"`
	Size        int64              `json:"size"`
	HasVideo    bool               `json:"has_video"`
	At          string             `json:"at"`
}

// completeDir is SABnzbd's complete folder as Reel sees it, with the category folders Reel files jobs under.
func (s *Service) completeDir(ctx context.Context, sab *sabnzbd.Client) (string, []string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	dir, err := sab.CompleteDir(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("could not read SABnzbd's complete folder: %w", err)
	}
	dir = filepath.Clean(s.mapPath(dir))
	if !filepath.IsAbs(dir) || dir == "/" {
		return "", nil, invalid("SABnzbd's complete folder (%s) is not a usable path; check sabnzbd.path_from and sabnzbd.path_to in Settings", dir)
	}
	var cats []string
	for _, k := range []string{"sabnzbd.category_series", "sabnzbd.category_films"} {
		if c := strings.Trim(strings.TrimSpace(s.Settings.String(k)), "/"); c != "" && !strings.Contains(c, "..") {
			cats = append(cats, filepath.Join(dir, c))
		}
	}
	return dir, cats, nil
}

// notReels lists the entries of the complete folder that belong to something other than Reel: the folders of
// SABnzbd's other categories, and the jobs SABnzbd's history files under another category. Stray listing and
// deleting skip them, so Reel never offers to delete another category's downloads.
func (s *Service) notReels(ctx context.Context, sab *sabnzbd.Client, dir string) []string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	reels := map[string]bool{}
	for _, k := range []string{"sabnzbd.category_series", "sabnzbd.category_films"} {
		if c := strings.ToLower(strings.TrimSpace(s.Settings.String(k))); c != "" {
			reels[c] = true
		}
	}
	var out []string
	if cats, err := sab.Categories(ctx); err == nil {
		for _, c := range cats {
			if c = strings.TrimSpace(c); c != "" && c != "*" && !reels[strings.ToLower(c)] && !strings.ContainsAny(c, "/\\") && c != ".." {
				out = append(out, filepath.Join(dir, c))
			}
		}
	}
	if slots, err := sab.History(ctx, "", 1000); err == nil {
		for _, h := range slots {
			if h.Storage != "" && !reels[strings.ToLower(strings.TrimSpace(h.Category))] {
				out = append(out, filepath.Clean(s.mapPath(h.Storage)))
			}
		}
	}
	return out
}

// treeInfo is the size of a path, the newest change inside it and whether it holds a video file.
func treeInfo(p string) (size int64, newest time.Time, video bool) {
	_ = filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		if fi.ModTime().After(newest) {
			newest = fi.ModTime()
		}
		if !d.IsDir() {
			size += fi.Size()
			if library.VideoExts[strings.ToLower(filepath.Ext(q))] {
				video = true
			}
		}
		return nil
	})
	return
}

// Leftovers lists what is left in the downloads folder. Without SABnzbd set up or its folder known it lists the
// grabs' leftovers only.
func (s *Service) Leftovers(ctx context.Context) []LeftoverItem {
	out := []LeftoverItem{}
	views := s.grabViews(`IFNULL(g.leftover, '[]') NOT IN ('[]', 'null', '') AND g.storage != '' ORDER BY g.finished_at DESC`, dbx.Params{}, 200)
	claims := []string{}
	var all []string
	_ = s.App.DB().NewQuery(`SELECT storage FROM grabs WHERE storage != ''`).Column(&all)
	for _, p := range all {
		claims = append(claims, filepath.Clean(p))
	}
	for _, v := range views {
		if _, err := os.Stat(v.Storage); err != nil {
			continue
		}
		var raw string
		_ = s.App.DB().NewQuery(`SELECT IFNULL(leftover, '[]') FROM grabs WHERE id = {:id}`).Bind(dbx.Params{"id": v.ID}).Row(&raw)
		var files []library.Leftover
		_ = decodeString(raw, &files)
		size, _, video := treeInfo(v.Storage)
		at := v.FinishedAt
		if at == "" {
			at = v.GrabbedAt
		}
		out = append(out, LeftoverItem{Kind: "grab", GrabID: v.ID, TitleID: v.TitleID, Title: v.Title, TitleKind: v.Kind, Poster: v.Poster,
			ReleaseName: v.ReleaseName, Episodes: v.Episodes, Files: files, Path: v.Storage, Name: filepath.Base(v.Storage), Size: size, HasVideo: video, At: at})
	}
	sab, err := s.Clients.SAB()
	if err != nil {
		return out
	}
	dir, cats, err := s.completeDir(ctx, sab)
	if err != nil {
		return out
	}
	cut := s.now().Add(-strayAge)
	foreign := s.notReels(ctx, sab, dir)
	var scan func(parent string, level int)
	scan = func(parent string, level int) {
		entries, err := os.ReadDir(parent)
		if err != nil {
			return
		}
		for _, en := range entries {
			if strings.HasPrefix(en.Name(), ".") {
				continue
			}
			p := filepath.Join(parent, en.Name())
			if level == 0 && contains(cats, p) {
				scan(p, 1)
				continue
			}
			if claimed(claims, p) || claimed(foreign, p) {
				continue
			}
			size, newest, video := treeInfo(p)
			if newest.IsZero() || newest.After(cut) {
				continue
			}
			out = append(out, LeftoverItem{Kind: "stray", Episodes: []string{}, Files: []library.Leftover{}, Path: p, Name: en.Name(), Size: size, HasVideo: video, At: store.Stamp(newest.UTC())})
		}
	}
	scan(dir, 0)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

func contains(list []string, p string) bool {
	for _, x := range list {
		if x == p {
			return true
		}
	}
	return false
}

// claimed: some grab's storage is p, inside p or contains p.
func claimed(claims []string, p string) bool {
	for _, c := range claims {
		if c == p || strings.HasPrefix(c, p+string(filepath.Separator)) || strings.HasPrefix(p, c+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// within reports whether child is parent or lies below it.
func within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// safeTarget resolves p and checks it may be deleted: strictly inside the complete folder, not a category folder
// itself, no overlap with a library root. It returns the resolved path.
func (s *Service) safeTarget(ctx context.Context, sab *sabnzbd.Client, p string) (string, error) {
	dir, cats, err := s.completeDir(ctx, sab)
	if err != nil {
		return "", err
	}
	if p = filepath.Clean(p); !filepath.IsAbs(p) {
		return "", invalid("that is not a path inside the downloads folder")
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", invalid("SABnzbd's complete folder (%s) cannot be read from Reel", dir)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", store.ErrNotFound
		}
		return "", invalid("that path cannot be read")
	}
	if real == realDir || !within(realDir, real) {
		return "", invalid("Reel only deletes inside the downloads folder (%s), and not the folder itself", dir)
	}
	for _, c := range cats {
		if rc, err := filepath.EvalSymlinks(c); err == nil && rc == real {
			return "", invalid("that is one of the downloads folder's category folders, not a download")
		}
	}
	for _, kind := range []string{"series", "film"} {
		root := s.Library.Root(kind)
		if root == "" {
			continue
		}
		if rr, err := filepath.EvalSymlinks(root); err == nil {
			root = rr
		}
		if within(root, real) || within(real, root) {
			return "", invalid("that path is part of the library, which Reel does not delete from here")
		}
	}
	return real, nil
}

// removeInsideComplete deletes p after the safety checks; a path already gone is fine.
func (s *Service) removeInsideComplete(ctx context.Context, sab *sabnzbd.Client, p string) error {
	real, err := s.safeTarget(ctx, sab, p)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return os.RemoveAll(real)
}

// DeleteLeftover deletes a grab's leftover files (grabID) or a stray entry (path) at once and returns the bytes
// freed. The grab's leftover list is cleared.
func (s *Service) DeleteLeftover(ctx context.Context, grabID, path string) (int64, error) {
	sab, err := s.Clients.SAB()
	if err != nil {
		return 0, err
	}
	if grabID != "" {
		var g grabRow
		if err := s.App.DB().Select("*").From("grabs").Where(dbx.HashExp{"id": grabID}).One(&g); err != nil {
			return 0, store.ErrNotFound
		}
		if g.Storage == "" || !s.hasLeftovers(g.ID) {
			return 0, invalid("this download has no files left in the downloads folder")
		}
		var size int64
		real, err := s.safeTarget(ctx, sab, g.Storage)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return 0, err
		}
		if err == nil {
			size, _, _ = treeInfo(real)
			if err := os.RemoveAll(real); err != nil {
				return 0, fmt.Errorf("could not delete %s: %w", g.Storage, err)
			}
		}
		if g.NzoID != "" {
			_ = sab.DeleteHistory(ctx, g.NzoID, true)
		}
		_ = store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"leftover": "[]"})
		logbook.Info(logbook.Downloads, fmt.Sprintf("Deleted %s from the downloads folder (%s freed).", filepath.Base(g.Storage), humanBytes(size)), "release", g.ReleaseName)
		return size, nil
	}
	if strings.TrimSpace(path) == "" {
		return 0, invalid("say which download to delete")
	}
	path = filepath.Clean(path)
	var all []string
	_ = s.App.DB().NewQuery(`SELECT storage FROM grabs WHERE storage != ''`).Column(&all)
	for i := range all {
		all[i] = filepath.Clean(all[i])
	}
	if claimed(all, path) {
		return 0, invalid("a download in Reel's list owns this folder; delete it from its own entry")
	}
	if dir, _, err := s.completeDir(ctx, sab); err == nil && claimed(s.notReels(ctx, sab, dir), path) {
		return 0, invalid("this folder belongs to another SABnzbd category, not to Reel")
	}
	real, err := s.safeTarget(ctx, sab, path)
	if err != nil {
		return 0, err
	}
	size, _, _ := treeInfo(real)
	if err := os.RemoveAll(real); err != nil {
		return 0, fmt.Errorf("could not delete %s: %w", path, err)
	}
	logbook.Info(logbook.Downloads, fmt.Sprintf("Deleted %s from the downloads folder (%s freed).", filepath.Base(path), humanBytes(size)))
	return size, nil
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func (s *Service) leftoversRoute(e *core.RequestEvent) error {
	return e.JSON(http.StatusOK, map[string]any{"leftovers": s.Leftovers(e.Request.Context())})
}

func (s *Service) deleteLeftoverRoute(e *core.RequestEvent) error {
	var b struct {
		GrabID string `json:"grab_id"`
		Path   string `json:"path"`
	}
	if err := e.BindBody(&b); err != nil {
		return apierr.BadRequest(e, "Say which download to delete.")
	}
	freed, err := s.DeleteLeftover(e.Request.Context(), b.GrabID, b.Path)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"deleted": true, "freed_bytes": freed})
}

// decodeString decodes a JSON column read as text.
func decodeString(raw string, v any) error {
	return json.Unmarshal([]byte(raw), v)
}
