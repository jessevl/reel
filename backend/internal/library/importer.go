// @file importer.go
// @description Importing a finished download: pick the video files (no samples or extras), map them to the episodes or film they are, check their length, hardlink them into the library under standard names, bring sidecar subtitles along, write NFO files and record the files. A file that replaces another moves the old one aside, kept for library.keep_replaced_days, and tells OnReplaced (problems reported on the old file close).
// Used by: internal/acquire (after SABnzbd reports a download complete), routes.go (manual import of a folder),
// handimport_adopt.go (Import files by hand: place, with a move instead of a link when asked).
//
// Hardlinks keep a single copy on the disk; Yard puts downloads and the library on one disk so they always work. When
// they cannot (another file system), the file is copied to a temporary name and published without replacing anything
// (space.go). The download itself is never changed: SABnzbd's history entry and its files are removed by acquire once
// the import succeeded. Before anything is placed the free-space guard runs (space.go): an import that would leave
// less than library.keep_free_gb free is refused with a SpaceError.
package library

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"reel/internal/naming"
	"reel/internal/parse"
	"reel/internal/probe"
	"reel/internal/store"
)

// ImportRequest is one download to import.
type ImportRequest struct {
	TitleID     string
	EpisodeIDs  []string // the episodes the grab was for; empty for films
	Path        string   // the download's folder or file
	ReleaseName string   // the release as grabbed; its quality wins over the file name's
}

// Imported is one file that made it into the library.
type Imported struct {
	File     store.File `json:"file"`
	Replaced []string   `json:"replaced"`
	// How the file got there: "linked", "copied" or "moved".
	How string `json:"how,omitempty"`
}

// ImportResult says what happened to each video file.
type ImportResult struct {
	Imported []Imported `json:"imported"`
	Skipped  []string   `json:"skipped"` // one plain sentence per file that was not imported
	// Leftovers are the video files (or the folder, when it has none) that Reel could not place, with the plain
	// reason; the download keeps them on disk for a person to match by hand.
	Leftovers []Leftover `json:"leftovers"`
}

// Leftover is a file of a download that was not placed in the library.
type Leftover struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	Size   int64  `json:"size"`
}

// ErrNothingToImport means the download held no usable video file; the reasons are in the result.
var ErrNothingToImport = errors.New("nothing to import")

// Import imports a finished download.
func (s *Service) Import(ctx context.Context, req ImportRequest) (ImportResult, error) {
	var res ImportResult
	t, err := store.GetTitle(s.App.DB(), req.TitleID)
	if err != nil {
		return res, err
	}
	if t.Folder == "" {
		folder := s.uniqueFolder(s.App, t.Kind, folderFor(t), t.ID)
		if err := store.Update(s.App.DB(), "titles", t.ID, dbx.Params{"folder": folder}); err != nil {
			return res, err
		}
		t.Folder = folder
	}
	videos, err := downloadVideos(req.Path)
	if err != nil {
		return res, err
	}
	if len(videos) == 0 {
		res.Skipped = append(res.Skipped, "The download has no video file.")
		res.Leftovers = append(res.Leftovers, Leftover{Path: req.Path, Reason: "The download has no video file."})
		return res, ErrNothingToImport
	}
	release := parse.Parse(req.ReleaseName)
	if t.Kind == "film" {
		// The biggest file is the film; the rest are extras.
		sort.Slice(videos, func(i, j int) bool { return videos[i].size > videos[j].size })
		videos = videos[:1]
	}
	if err := s.checkSpace(t, videos); err != nil {
		return res, err
	}
	wanted := map[string]bool{}
	for _, id := range req.EpisodeIDs {
		wanted[id] = true
	}
	for _, v := range videos {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		imp, reason := s.importOne(ctx, t, v, release, wanted, len(videos) == 1)
		if reason != "" {
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s: %s", filepath.Base(v.path), reason))
			res.Leftovers = append(res.Leftovers, Leftover{Path: v.path, Reason: reason, Size: v.size})
			continue
		}
		res.Imported = append(res.Imported, imp)
	}
	if len(res.Imported) == 0 {
		return res, ErrNothingToImport
	}
	return res, nil
}

func folderFor(t store.Title) string {
	if t.Kind == "film" {
		return naming.FilmFolder(t.Title, t.Year, t.TMDBID)
	}
	return naming.SeriesFolder(t.Title, t.Year, t.TMDBID)
}

type video struct {
	path string
	size int64
}

// downloadVideos lists the video files of a download, without samples.
func downloadVideos(path string) ([]video, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("the download is not on disk at %s: %w", path, err)
	}
	if !info.IsDir() {
		return []video{{path, info.Size()}}, nil
	}
	var out []video
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			low := strings.ToLower(d.Name())
			if p != path && (low == "sample" || low == "samples" || low == "extras" || low == "featurettes" || strings.HasPrefix(low, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !VideoExts[strings.ToLower(filepath.Ext(p))] {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		r := parse.Parse(d.Name())
		if r.Sample || (fi.Size() < 40<<20 && strings.Contains(strings.ToLower(d.Name()), "sample")) {
			return nil
		}
		out = append(out, video{p, fi.Size()})
		return nil
	})
	return out, err
}

// importOne imports one video file; reason is set when it was skipped.
func (s *Service) importOne(ctx context.Context, t store.Title, v video, release parse.Release, wanted map[string]bool, only bool) (Imported, string) {
	r := parse.ParsePath(v.path)
	var eps []store.Episode
	if t.Kind == "series" {
		var err error
		eps, err = s.episodesFor(t.ID, r)
		if err != nil {
			return Imported{}, "could not read the episodes"
		}
		if len(eps) == 0 && (release.Season >= 0 && len(release.Episodes) > 0) && only {
			// Obfuscated file names: the release name says which episode it is.
			eps, _ = s.episodesFor(t.ID, release)
		}
		if len(eps) == 0 && only && len(wanted) == 1 {
			for id := range wanted {
				if e, err := store.GetEpisode(s.App.DB(), id); err == nil {
					eps = []store.Episode{e}
				}
			}
		}
		if len(eps) == 0 {
			return Imported{}, "its name does not say which episode it is"
		}
		if len(wanted) > 0 {
			for _, e := range eps {
				// An episode that was not asked for is taken when it has no file yet (a season pack fills gaps).
				if !wanted[e.ID] && s.episodeHasFile(e.ID) {
					return Imported{}, fmt.Sprintf("%s was not part of this download's request and already has a file", e.Code())
				}
			}
		}
	}
	return s.place(ctx, t, v, eps, r, release, placeOptions{})
}

// episodeHasFile reports whether an episode already has a file in the library.
func (s *Service) episodeHasFile(episodeID string) bool {
	var n int
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM episodes WHERE id = {:e} AND IFNULL(file_id, '') != ''`).Bind(dbx.Params{"e": episodeID}).Row(&n)
	return n > 0
}

// placeOptions say how place puts a file into the library.
type placeOptions struct {
	// Move takes the file away from where it was (Import files by hand, Move); otherwise it is hard-linked or copied
	// and the original stays.
	Move bool
	// ByHand marks the history event as an import by hand.
	ByHand bool
}

// place puts one video file into the library as the given episodes (none for a film): quality, length check,
// standard name, moving aside what it replaces, sidecar subtitles, NFO, the file row and the history event.
// r is what the file's path says; release what the grab's name says (it wins for quality, group and edition).
func (s *Service) place(ctx context.Context, t store.Title, v video, eps []store.Episode, r, release parse.Release, opt placeOptions) (Imported, string) {
	quality, revision, group, edition := release.Quality.Name, release.Revision, release.Group, release.Edition
	if quality == "" || quality == "Unknown" {
		quality, revision = r.Quality.Name, r.Revision
	}
	if group == "" {
		group = r.Group
	}
	if edition == "" {
		edition = r.Edition
	}
	var info *probe.Info
	if s.Prober != nil {
		if pi, err := s.Prober.Probe(ctx, v.path); err == nil {
			info = &pi
			if quality == "" || quality == "Unknown" {
				quality = qualityFromProbe(pi)
			}
			expected := t.Runtime
			if len(eps) > 0 && eps[0].Runtime > 0 {
				expected = eps[0].Runtime * len(eps)
			}
			if expected > 0 && pi.Duration > 0 && pi.Duration < time.Duration(expected)*time.Minute*4/10 {
				return Imported{}, fmt.Sprintf("it runs %d minutes, far shorter than the %d expected", int(pi.Duration.Minutes()), expected)
			}
		}
	}
	if quality == "Unknown" {
		quality = ""
	}
	if revision == 0 {
		revision = 1
	}
	dest := s.destination(t, eps, quality, edition, filepath.Ext(v.path))
	root := s.Root(t.Kind)
	if !naming.Within(root, dest) {
		return Imported{}, "the library path it would get is outside the library"
	}
	// What this file replaces: the episodes' current files, or the film's.
	var old []store.File
	if t.Kind == "series" {
		seen := map[string]bool{}
		for _, e := range eps {
			if e.FileID != "" && !seen[e.FileID] {
				seen[e.FileID] = true
				if f, err := store.GetFile(s.App.DB(), e.FileID); err == nil {
					old = append(old, f)
				}
			}
		}
	} else if files, err := store.Files(s.App.DB(), t.ID); err == nil {
		old = files
	}
	var replaced, replacedIDs []string
	for _, f := range old {
		replacedIDs = append(replacedIDs, f.ID)
		if f.Path == dest {
			continue
		}
		if err := s.recycle(t.Kind, f.Path); err != nil && !os.IsNotExist(err) {
			return Imported{}, "the file it replaces could not be moved aside: " + err.Error()
		}
		replaced = append(replaced, f.Path)
	}
	if _, err := os.Stat(dest); err == nil {
		if err := s.recycle(t.Kind, dest); err != nil {
			return Imported{}, "a file with the same name could not be moved aside"
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o775); err != nil {
		return Imported{}, "the folder could not be made: " + err.Error()
	}
	how, err := transfer(v.path, dest, opt.Move)
	if err != nil {
		return Imported{}, "it could not be placed in the library: " + err.Error()
	}
	subs := s.bringSubtitles(v.path, dest, opt.Move)
	s.writeNFO(t, eps, dest, edition)

	var file store.File
	err = s.App.RunInTransaction(func(tx core.App) error {
		for _, f := range old {
			if f.Path == dest {
				continue
			}
			if err := s.dropFileRow(tx.DB(), f.ID); err != nil {
				return err
			}
		}
		// The same path may be known already (the scan found it before, or an earlier import of it).
		_ = store.Exec(tx.DB(), `DELETE FROM files WHERE path = {:p}`, dbx.Params{"p": dest})
		mi := "null"
		probed := ""
		if info != nil {
			mi = store.JSON(info)
			probed = store.Now()
		}
		id, err := store.Insert(tx.DB(), "files", dbx.Params{
			"title_id": t.ID, "path": dest, "size": v.size, "quality": quality, "revision": revision, "release_group": group,
			"release_name": release.Raw, "edition": edition, "media_info": mi, "subtitles": store.JSON(subs),
			"added_at": store.Now(), "probed_at": probed,
		})
		if err != nil {
			return err
		}
		for _, e := range eps {
			if err := store.Update(tx.DB(), "episodes", e.ID, dbx.Params{"file_id": id}); err != nil {
				return err
			}
		}
		file, err = store.GetFile(tx.DB(), id)
		return err
	})
	if err != nil {
		return Imported{}, "the library could not record it: " + err.Error()
	}
	event, what := "imported", describe(t, eps)
	msg := fmt.Sprintf("%s imported in %s", what, orUnknown(quality))
	if len(replaced) > 0 {
		event = "upgraded"
		msg = fmt.Sprintf("%s upgraded to %s", what, orUnknown(quality))
	}
	ids := make([]string, len(eps))
	for i, e := range eps {
		ids[i] = e.ID
	}
	data := map[string]any{"path": dest, "release": release.Raw, "replaced": replaced}
	if opt.ByHand {
		data["by_hand"], data["from"], data["how"] = true, v.path, how
	}
	_ = store.Record(s.App.DB(), t.ID, ids, event, msg, data)
	if s.OnImported != nil {
		s.OnImported(file.ID)
	}
	if s.OnReplaced != nil && len(replacedIDs) > 0 {
		s.OnReplaced(replacedIDs, file)
	}
	return Imported{File: file, Replaced: replaced, How: how}, ""
}

func orUnknown(q string) string {
	if q == "" {
		return "unknown quality"
	}
	return q
}

func describe(t store.Title, eps []store.Episode) string {
	if len(eps) == 0 {
		return displayName(t)
	}
	codes := make([]string, len(eps))
	for i, e := range eps {
		codes[i] = e.Code()
	}
	return t.Title + " " + strings.Join(codes, ", ")
}

// destination is the library path of a file.
func (s *Service) destination(t store.Title, eps []store.Episode, quality, edition, ext string) string {
	dir := s.TitleDir(t)
	if t.Kind == "film" {
		return filepath.Join(dir, naming.FilmFile(t.Title, t.Year, edition, quality, strings.ToLower(ext)))
	}
	numbers := make([]int, len(eps))
	names := make([]string, 0, len(eps))
	for i, e := range eps {
		numbers[i] = e.Number
		if e.Name != "" && (len(names) == 0 || names[len(names)-1] != e.Name) {
			names = append(names, e.Name)
		}
	}
	name := strings.Join(names, " + ")
	return filepath.Join(dir, naming.SeasonFolder(eps[0].Season), naming.EpisodeFile(t.Title, t.Year, eps[0].Season, numbers, name, quality, strings.ToLower(ext)))
}

func qualityFromProbe(pi probe.Info) string {
	switch pi.Resolution() {
	case 2160:
		return "WEBDL-2160p"
	case 1080:
		return "WEBDL-1080p"
	case 720:
		return "WEBDL-720p"
	case 480, 576:
		return "SDTV"
	}
	return ""
}

// transfer puts src at dest: with move a rename, or a verified copy and then the original removed when they are
// on different disks; otherwise a hard link, or a copy when a link is not possible. It says which it did.
func transfer(src, dest string, move bool) (string, error) {
	if !move {
		info, err := os.Stat(src)
		if err != nil {
			return "", err
		}
		if err := linkOrCopy(src, dest); err != nil {
			return "", err
		}
		if st, err := os.Stat(dest); err == nil && os.SameFile(info, st) {
			return "linked", nil
		}
		return "copied", nil
	}
	if _, err := os.Lstat(dest); err == nil {
		return "", &os.LinkError{Op: "move", Old: src, New: dest, Err: os.ErrExist}
	}
	if err := os.Rename(src, dest); err == nil {
		return "moved", nil
	}
	info, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	if err := copyFile(src, dest); err != nil {
		return "", err
	}
	// The original goes only once the copy is there in full.
	st, err := os.Stat(dest)
	if err != nil || st.Size() != info.Size() {
		_ = os.Remove(dest) // the half copy is Reel's own, made a moment ago
		return "", fmt.Errorf("the copy did not come out whole, so the original was kept")
	}
	if err := os.Remove(src); err != nil {
		return "copied", nil // the copy stands; the original stays where it was
	}
	return "moved", nil
}

// linkOrCopy hardlinks src to dest, copying when a link is not possible.
func linkOrCopy(src, dest string) error {
	err := os.Link(src, dest)
	if err == nil {
		return nil
	}
	var linkErr *os.LinkError
	if errors.As(err, &linkErr) && (errors.Is(linkErr.Err, syscall.EXDEV) || errors.Is(linkErr.Err, syscall.EPERM) || errors.Is(linkErr.Err, syscall.ENOTSUP)) {
		return copyFile(src, dest)
	}
	if os.IsExist(err) {
		return err
	}
	return copyFile(src, dest)
}

func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".reel-copy-*")
	if err != nil {
		return err
	}
	_, err = io.Copy(tmp, in)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	_ = os.Chmod(tmp.Name(), 0o664)
	if err := publish(tmp.Name(), dest); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// bringSubtitles copies subtitle files from the download next to the imported video, named for it. With move, the
// subtitles named for the video itself ("Film.en.srt") are moved along with it, while loose ones that may belong to
// other videos too ("en.srt", Subs/) are still copied.
func (s *Service) bringSubtitles(src, dest string, move bool) []store.Sidecar {
	out := []store.Sidecar{}
	dir := filepath.Dir(src)
	base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	entries, _ := os.ReadDir(dir)
	subsDir := filepath.Join(dir, "Subs")
	if more, err := os.ReadDir(subsDir); err == nil {
		for _, m := range more {
			entries = append(entries, dirEntryIn{m, subsDir})
		}
	}
	taken := map[string]bool{}
	for _, e := range entries {
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if e.IsDir() || !SubtitleExts[ext] {
			continue
		}
		srcDir := dir
		if d, ok := e.(dirEntryIn); ok {
			srcDir = d.dir
		}
		name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		lang, forced, hi := "", false, false
		rest := strings.TrimPrefix(name, base)
		if m := langSuffix.FindStringSubmatch(rest); m != nil {
			lang = normalizeLang(m[1])
			for _, f := range m[2:] {
				forced = forced || strings.EqualFold(f, "forced")
				hi = hi || strings.EqualFold(f, "sdh") || strings.EqualFold(f, "hi") || strings.EqualFold(f, "cc")
			}
		} else if l := normalizeLang(strings.TrimLeft(strings.ToLower(name), "0123456789_ ")); l != "" {
			lang = l // Subs/2_English.srt style is too loose; only a bare language code counts
		}
		if lang == "" {
			continue
		}
		target := naming.SidecarSubtitle(dest, lang, forced, hi, ext)
		if taken[target] {
			continue
		}
		taken[target] = true
		own := srcDir == dir && strings.HasPrefix(e.Name(), base+".")
		if _, err := transfer(filepath.Join(srcDir, e.Name()), target, move && own); err != nil && !os.IsExist(err) {
			continue
		}
		out = append(out, store.Sidecar{Path: target, Language: lang, Forced: forced, HI: hi, Source: "download"})
	}
	return out
}

type dirEntryIn struct {
	fs.DirEntry
	dir string
}

// writeNFO writes tvshow.nfo (once) and an episode or movie .nfo beside the file.
func (s *Service) writeNFO(t store.Title, eps []store.Episode, dest, edition string) {
	if !s.Settings.Bool("library.write_nfo", true) {
		return
	}
	ids := naming.IDs{TMDB: t.TMDBID, IMDB: t.IMDBID, TVDB: t.TVDBID}
	base := strings.TrimSuffix(dest, filepath.Ext(dest)) + ".nfo"
	if t.Kind == "film" {
		n := naming.MovieNFO{Title: t.Title, OriginalTitle: t.OriginalTitle, Plot: t.Overview, Tagline: t.Tagline, Premiered: t.ReleaseDate, Year: t.Year, Runtime: t.Runtime, Genres: t.GenreNames(), Rating: t.Rating, IDs: ids, Edition: edition}
		_ = naming.WriteFileAtomic(base, n.XML(), 0o664)
		return
	}
	show := filepath.Join(s.TitleDir(t), "tvshow.nfo")
	if _, err := os.Stat(show); os.IsNotExist(err) {
		n := naming.ShowNFO{Title: t.Title, OriginalTitle: t.OriginalTitle, Plot: t.Overview, Premiered: t.FirstAir, Status: t.Status, Year: t.Year, Genres: t.GenreNames(), Rating: t.Rating, IDs: ids}
		_ = naming.WriteFileAtomic(show, n.XML(), 0o664)
	}
	if len(eps) > 0 {
		e := eps[0]
		n := naming.EpisodeNFO{Show: t.Title, Title: e.Name, Plot: e.Overview, Aired: e.AirDate, Season: e.Season, Episode: e.Number, IDs: naming.IDs{}}
		_ = naming.WriteFileAtomic(base, n.XML(), 0o664)
	}
}
