// @file handimport_adopt.go
// @description Adopting files found by Import files: titles not in the library are added without following them (so
// nothing downloads), then each file goes through the importer like a finished download: Jellyfin naming, NFO files,
// sidecar subtitles, the history. "link" hard-links (or copies across disks) and leaves the originals; "move" renames
// (or copies, checks the copy and only then removes the original).
// Used by: handimport_routes.go.
//
// Nothing in the library is overwritten: a title or episode that has a file already is skipped unless the person chose
// to replace it, and then the old file goes to .reel-replaced like any upgrade.
package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/parse"
	"reel/internal/store"
)

// AdoptItem is one file to adopt: the library title it is, or a TMDB title to add, and for series the episode.
type AdoptItem struct {
	Path    string `json:"path"`
	TitleID string `json:"title_id"`
	Kind    string `json:"kind"`
	TMDBID  int    `json:"tmdb_id"`
	// Season and Episode say which episode a series file is; left out, the file name says.
	Season  *int `json:"season"`
	Episode *int `json:"episode"`
	// Replace lets the file take the place of the one the title or episode has now.
	Replace bool `json:"replace"`
}

// AdoptResult is what happened to one file.
type AdoptResult struct {
	Path     string   `json:"path"`
	Status   string   `json:"status"` // imported, skipped, failed
	Message  string   `json:"message"`
	TitleID  string   `json:"title_id"`
	Title    string   `json:"title"`
	Dest     string   `json:"dest"`
	How      string   `json:"how"` // linked, copied, moved
	Replaced []string `json:"replaced"`
}

// StartAdopt adopts files in the background and returns the job to follow. mode is "link" or "move".
func (s *Service) StartAdopt(items []AdoptItem, mode, by string) (HandJob, error) {
	if mode != "link" && mode != "move" {
		return HandJob{}, invalid("mode must be link or move")
	}
	if len(items) == 0 {
		return HandJob{}, invalid("Choose at least one file to adopt.")
	}
	if len(items) > handMaxFiles {
		return HandJob{}, invalid("Adopt at most %d files at a time.", handMaxFiles)
	}
	if j := s.hand.running("adopt"); j != nil {
		return HandJob{}, invalid("Reel is still adopting files. Wait for it to finish.")
	}
	j := &HandJob{ID: store.NewID(), Kind: "adopt", Mode: mode, Running: true, Started: store.Now(), Total: len(items), Counts: map[string]int{}, Items: []HandItem{}, Results: []AdoptResult{}}
	s.hand.put(j)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
		defer cancel()
		s.adopt(ctx, items, mode == "move", by, func(r AdoptResult) {
			s.hand.update(j, func(j *HandJob) {
				j.Results = append(j.Results, r)
				j.Done++
				j.Counts[r.Status]++
			})
		})
		s.hand.update(j, func(j *HandJob) { j.Running, j.Finished = false, store.Now() })
		if done, ok := s.hand.get(j.ID); ok {
			s.handSave(done)
			s.handMarkAdopted(done.Results)
		}
	}()
	out, _ := s.hand.get(j.ID)
	return out, nil
}

// Adopt adopts files and returns one result per file, in order. Used by StartAdopt and the tests.
func (s *Service) Adopt(ctx context.Context, items []AdoptItem, move bool, by string) []AdoptResult {
	out := make([]AdoptResult, 0, len(items))
	s.adopt(ctx, items, move, by, func(r AdoptResult) { out = append(out, r) })
	return out
}

func (s *Service) adopt(ctx context.Context, items []AdoptItem, move bool, by string, report func(AdoptResult)) {
	added := map[string]store.Title{} // kind|tmdb → title, so a series with many files is added once
	for _, it := range items {
		if ctx.Err() != nil {
			report(AdoptResult{Path: it.Path, Status: "failed", Message: "Stopped before this file: it took too long."})
			continue
		}
		report(s.adoptOne(ctx, it, move, by, added))
	}
}

func skipped(r AdoptResult, format string, a ...any) AdoptResult {
	r.Status, r.Message = "skipped", fmt.Sprintf(format, a...)
	return r
}

func failed(r AdoptResult, format string, a ...any) AdoptResult {
	r.Status, r.Message = "failed", fmt.Sprintf(format, a...)
	return r
}

// adoptFile checks the file to adopt: a video, on disk, outside the library.
func (s *Service) adoptFile(path string) (video, string) {
	path = filepath.Clean(strings.TrimSpace(path))
	if !filepath.IsAbs(path) {
		return video{}, "The path is not a full path."
	}
	if !VideoExts[strings.ToLower(filepath.Ext(path))] {
		return video{}, "It is not a video file."
	}
	if s.inLibrary(path) {
		return video{}, "It is already inside the library."
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return video{}, "It is no longer there."
	}
	return video{path, info.Size()}, ""
}

func (s *Service) adoptOne(ctx context.Context, it AdoptItem, move bool, by string, added map[string]store.Title) AdoptResult {
	res := AdoptResult{Path: it.Path, Replaced: []string{}}
	v, why := s.adoptFile(it.Path)
	if why != "" {
		return failed(res, "%s", why)
	}
	res.Path = v.path

	// The title: one in the library, or one from TMDB added now (not followed, so nothing downloads).
	var t store.Title
	var err error
	switch {
	case it.TitleID != "":
		t, err = store.GetTitle(s.App.DB(), it.TitleID)
		if err != nil {
			return failed(res, "That title is no longer in the library.")
		}
	case (it.Kind == "series" || it.Kind == "film") && it.TMDBID > 0:
		key := fmt.Sprintf("%s|%d", it.Kind, it.TMDBID)
		if known, ok := added[key]; ok {
			t = known
			break
		}
		t, err = s.Add(ctx, it.Kind, it.TMDBID, AddOptions{Following: false, Seasons: "none", NoSearch: true, By: by})
		if err != nil {
			return failed(res, "The title could not be added: %s", strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
		}
		added[key] = t
	default:
		return failed(res, "Say which title it is first.")
	}
	res.TitleID, res.Title = t.ID, displayName(t)
	if t.Match != "matched" {
		return failed(res, "%s still needs a match. Pick its title on its page first.", t.Title)
	}
	if t.Folder == "" {
		folder := s.uniqueFolder(s.App, t.Kind, folderFor(t), t.ID)
		if err := store.Update(s.App.DB(), "titles", t.ID, dbx.Params{"folder": folder}); err != nil {
			return failed(res, "The title's folder could not be set: %s", err.Error())
		}
		t.Folder = folder
	}

	r := parse.ParsePath(v.path)
	release := parse.Parse(filepath.Base(v.path))
	release.Raw = strings.TrimSuffix(filepath.Base(v.path), filepath.Ext(v.path))

	// The episodes: the season and episode asked, or what the name says. A name with several episodes keeps them
	// when the first is the one asked.
	var eps []store.Episode
	if t.Kind == "series" {
		want := parse.Release{Season: r.Season, Episodes: r.Episodes, AirDate: r.AirDate}
		if it.Season != nil && it.Episode != nil {
			want = parse.Release{Season: *it.Season, Episodes: []int{*it.Episode}}
			if r.Season == *it.Season && len(r.Episodes) > 1 && r.Episodes[0] == *it.Episode {
				want.Episodes = r.Episodes
			}
		}
		if want.AirDate == "" && (want.Season < 0 || len(want.Episodes) == 0) {
			return failed(res, "Say which season and episode it is.")
		}
		eps, err = s.episodesFor(t.ID, want)
		if err != nil {
			return failed(res, "The episodes could not be read: %s", err.Error())
		}
		if len(eps) == 0 {
			code := "that episode"
			if len(want.Episodes) > 0 {
				code = fmt.Sprintf("S%d E%d", want.Season, want.Episodes[0])
			}
			return failed(res, "%s has no %s. Check the season and episode.", t.Title, code)
		}
		r.Season, r.Episodes = eps[0].Season, nil
		for _, e := range eps {
			r.Episodes = append(r.Episodes, e.Number)
		}
	}

	// What is there now. Nothing is replaced unless the person chose to.
	if have, quality := s.currentFile(t, eps); have != "" {
		src, _ := os.Stat(v.path)
		if st, err := os.Stat(have); err == nil && src != nil && os.SameFile(src, st) {
			return skipped(res, "This very file is already in the library.")
		}
		if !it.Replace {
			return skipped(res, "Already in the library in %s, so it was left alone.", orUnknown(quality))
		}
	}

	imp, reason := s.place(ctx, t, v, eps, r, release, placeOptions{Move: move, ByHand: true})
	if reason != "" {
		return failed(res, "%s%s.", strings.ToUpper(reason[:1]), reason[1:])
	}
	res.Status, res.Dest, res.How, res.Replaced = "imported", imp.File.Path, imp.How, imp.Replaced
	if res.Replaced == nil {
		res.Replaced = []string{}
	}
	what := describe(t, eps)
	switch imp.How {
	case "moved":
		res.Message = fmt.Sprintf("Moved into the library as %s.", what)
	case "copied":
		res.Message = fmt.Sprintf("Copied into the library as %s; the original stays.", what)
	default:
		res.Message = fmt.Sprintf("Linked into the library as %s; the original stays.", what)
	}
	if len(imp.Replaced) > 0 {
		res.Message += " The file it replaced is kept aside."
	}
	return res
}

// currentFile is the path and quality of the file on disk that a title (a film) or its episodes have now; "" when none.
func (s *Service) currentFile(t store.Title, eps []store.Episode) (string, string) {
	var files []store.File
	if t.Kind == "series" {
		for _, e := range eps {
			if e.FileID == "" {
				continue
			}
			if f, err := store.GetFile(s.App.DB(), e.FileID); err == nil {
				files = append(files, f)
			}
		}
	} else {
		files, _ = store.Files(s.App.DB(), t.ID)
	}
	for _, f := range files {
		if _, err := os.Stat(f.Path); err == nil {
			return f.Path, f.Quality
		}
	}
	return "", ""
}
