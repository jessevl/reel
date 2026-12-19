// @file scan.go
// @description The library scan: every folder under the series and films roots becomes a title, matched to TMDB by an id in its name, an .nfo, or its parsed title and year. Unsure matches wait in Needs a match with the top guesses. Files are linked to episodes by their names; files that disappeared are forgotten.
// Used by: routes.go (Scan now), internal/jobs (nightly scan), Match (after a person picks the title).
//
// The scan never renames, moves or deletes anything on disk, and scanned titles are not followed: following the
// existing library is a choice, so the first scan cannot start downloads.
package library

import (
	"context"
	"encoding/xml"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"reel/internal/logbook"
	"reel/internal/parse"
	"reel/internal/store"
	"reel/internal/tmdb"
)

// ScanStatus is what Settings › Library shows about the last scan.
type ScanStatus struct {
	Running    bool   `json:"running"`
	Started    string `json:"started"`
	Finished   string `json:"finished"`
	Folders    int    `json:"folders"`
	Matched    int    `json:"matched"`
	NeedsMatch int    `json:"needs_match"`
	NewFiles   int    `json:"new_files"`
	Gone       int    `json:"gone"`
	Error      string `json:"error"`
}

// VideoExts are the file types the library treats as videos.
var VideoExts = map[string]bool{".mkv": true, ".mp4": true, ".m4v": true, ".avi": true, ".mov": true, ".ts": true, ".m2ts": true, ".webm": true, ".wmv": true, ".mpg": true, ".mpeg": true}

// SubtitleExts are sidecar subtitle types.
var SubtitleExts = map[string]bool{".srt": true, ".ass": true, ".ssa": true, ".vtt": true}

// Status returns the state of the last or running scan.
func (s *Service) Status() ScanStatus {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	return s.scan
}

// StartScan runs a scan in the background; false when one is running.
func (s *Service) StartScan() bool {
	s.scanMu.Lock()
	if s.scan.Running {
		s.scanMu.Unlock()
		return false
	}
	s.scan = ScanStatus{Running: true, Started: store.Now()}
	s.scanMu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
		defer cancel()
		err := s.scanAll(ctx)
		s.scanMu.Lock()
		s.scan.Running = false
		s.scan.Finished = store.Now()
		if err != nil {
			s.scan.Error = err.Error()
		}
		s.scanMu.Unlock()
		if err != nil {
			logbook.Error(logbook.Library, "The library scan failed.", "error", err)
		}
	}()
	return true
}

func (s *Service) bump(f func(*ScanStatus)) {
	s.scanMu.Lock()
	f(&s.scan)
	s.scanMu.Unlock()
}

func (s *Service) scanAll(ctx context.Context) error {
	for _, kind := range []string{"series", "film"} {
		if err := s.scanRoot(ctx, kind); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) scanRoot(ctx context.Context, kind string) error {
	root := s.Root(kind)
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", root, err)
	}
	for _, e := range entries {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "@") {
			continue
		}
		if !e.IsDir() {
			// A loose film file at the root: it gets its own title, folder "" is not allowed, so it waits for a
			// match and is moved into a folder only when imported again. Series files at the root are ignored.
			continue
		}
		s.bump(func(st *ScanStatus) { st.Folders++ })
		t, err := s.titleForFolder(ctx, kind, name)
		if err != nil {
			logbook.Warn(logbook.Library, fmt.Sprintf("The scan skipped %s: it could not be matched or saved.", filepath.Join(root, name)), "error", err)
			continue
		}
		if t.Match == "needs_match" {
			s.bump(func(st *ScanStatus) { st.NeedsMatch++ })
		} else {
			s.bump(func(st *ScanStatus) { st.Matched++ })
		}
		n, gone, err := s.ScanFiles(t)
		if err != nil {
			logbook.Warn(logbook.Library, fmt.Sprintf("The scan could not read the files in %s.", filepath.Join(root, name)), "error", err)
		}
		s.bump(func(st *ScanStatus) { st.NewFiles += n; st.Gone += gone })
	}
	return nil
}

// titleForFolder finds or makes the title for a folder.
func (s *Service) titleForFolder(ctx context.Context, kind, folder string) (store.Title, error) {
	var t store.Title
	err := s.App.DB().Select("*").From("titles").Where(dbx.HashExp{"kind": kind, "folder": folder}).Limit(1).One(&t)
	if err == nil {
		return t, nil
	}
	tmdbID, imdbID, tvdbID := parse.FolderIDs(folder)
	if tmdbID == 0 {
		tmdbID, imdbID, tvdbID = nfoIDs(filepath.Join(s.Root(kind), folder), kind)
	}
	if tmdbID == 0 && (imdbID != "" || tvdbID > 0) {
		tmdbID = s.findExternal(ctx, kind, imdbID, tvdbID)
	}
	var guesses []Suggestion
	if tmdbID == 0 {
		r := parse.Parse(folder)
		title, year := r.Title, r.Year
		if title == "" {
			title = folder
		}
		var confident bool
		tmdbID, guesses, confident = s.guess(ctx, kind, title, year)
		if !confident {
			tmdbID = 0
		}
	}
	if tmdbID > 0 {
		if existing, err := store.TitleByTMDB(s.App.DB(), kind, tmdbID); err == nil {
			// The title is known under another folder (added from Discover before its folder existed, or a
			// duplicate). Take this folder when the old one is not on disk.
			if _, statErr := os.Stat(s.TitleDir(existing)); os.IsNotExist(statErr) || existing.Folder == "" {
				_ = store.Update(s.App.DB(), "titles", existing.ID, dbx.Params{"folder": folder})
				return store.GetTitle(s.App.DB(), existing.ID)
			}
			return store.Title{}, fmt.Errorf("the same title as %q", existing.Folder)
		}
		return s.create(ctx, kind, tmdbID, folder, AddOptions{Seasons: "none"})
	}
	// Needs a match.
	r := parse.Parse(folder)
	title := r.Title
	if title == "" {
		title = folder
	}
	id, err := store.Insert(s.App.DB(), "titles", dbx.Params{
		"kind": kind, "title": title, "sort_title": sortTitle(title), "year": r.Year, "folder": folder,
		"match": "needs_match", "match_guesses": store.JSON(guesses), "added_at": store.Now(), "genres": "[]",
		"networks": "[]", "aliases": "[]", "extra": "{}", "profile_id": s.DefaultProfileID(),
	})
	if err != nil {
		return store.Title{}, err
	}
	return store.GetTitle(s.App.DB(), id)
}

// create adds a matched title with a given folder (the scan) or a new one ("" picks the standard name).
func (s *Service) create(ctx context.Context, kind string, tmdbID int, folder string, opt AddOptions) (store.Title, error) {
	meta, err := s.fetch(ctx, kind, tmdbID)
	if err != nil {
		return store.Title{}, err
	}
	profile := opt.ProfileID
	if profile == "" {
		profile = s.DefaultProfileID()
	}
	id := store.NewID()
	err = s.App.RunInTransaction(func(tx core.App) error {
		cols := meta.columns()
		cols["id"], cols["kind"], cols["tmdb_id"] = id, kind, tmdbID
		cols["following"], cols["profile_id"], cols["match"] = opt.Following, profile, "matched"
		cols["added_by"], cols["added_at"], cols["refreshed_at"] = opt.By, store.Now(), store.Now()
		if folder == "" {
			folder = s.uniqueFolder(tx, kind, meta.folderName(kind, tmdbID), "")
		}
		cols["folder"] = folder
		if _, err := store.Insert(tx.DB(), "titles", cols); err != nil {
			return err
		}
		if kind == "series" {
			return s.syncEpisodes(tx.DB(), id, meta, opt.Following, followFrom(opt.Seasons, meta))
		}
		return nil
	})
	if err != nil {
		return store.Title{}, err
	}
	s.prefetch(meta)
	return store.GetTitle(s.App.DB(), id)
}

func (s *Service) findExternal(ctx context.Context, kind, imdbID string, tvdbID int) int {
	c, err := s.Clients.TMDB()
	if err != nil {
		return 0
	}
	try := func(id, source string) int {
		tv, mv, err := c.Find(ctx, id, source)
		if err != nil {
			return 0
		}
		list := mv
		if kind == "series" {
			list = tv
		}
		if len(list) > 0 {
			return list[0].ID
		}
		return 0
	}
	if imdbID != "" {
		if id := try(imdbID, "imdb_id"); id > 0 {
			return id
		}
	}
	if tvdbID > 0 {
		return try(strconv.Itoa(tvdbID), "tvdb_id")
	}
	return 0
}

// guess searches TMDB for a parsed title. confident means the first result's title (or original title) is the
// same after normalizing and the year agrees within one.
func (s *Service) guess(ctx context.Context, kind, title string, year int) (int, []Suggestion, bool) {
	c, err := s.Clients.TMDB()
	if err != nil {
		return 0, nil, false
	}
	search := func(y int) (tmdb.Page, error) {
		if kind == "film" {
			return c.SearchMovie(ctx, title, y)
		}
		return c.SearchTV(ctx, title, y)
	}
	page, err := search(year)
	if err == nil && len(page.Results) == 0 && year > 0 {
		page, err = search(0)
	}
	if err != nil || len(page.Results) == 0 {
		return 0, []Suggestion{}, false
	}
	guesses := suggestions(page, kind)
	if len(guesses) > 3 {
		guesses = guesses[:3]
	}
	for i, r := range page.Results {
		if i > 2 {
			break
		}
		sameTitle := parse.TitleMatches(title, r.DisplayTitle(), r.OriginalTitle, r.OriginalName)
		sameYear := year == 0 || r.Year() == 0 || abs(r.Year()-year) <= 1
		if sameTitle && sameYear && (year > 0 || i == 0) {
			return r.ID, guesses, true
		}
	}
	return page.Results[0].ID, guesses, false
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

var nfoUnique = regexp.MustCompile(`(?s)<uniqueid[^>]*type="(\w+)"[^>]*>\s*([^<\s]+)\s*</uniqueid>`)

// nfoIDs reads ids from tvshow.nfo or a movie's .nfo (Kodi and Jellyfin write them).
func nfoIDs(dir, kind string) (tmdbID int, imdbID string, tvdbID int) {
	var candidates []string
	if kind == "series" {
		candidates = []string{filepath.Join(dir, "tvshow.nfo")}
	} else {
		matches, _ := filepath.Glob(filepath.Join(dir, "*.nfo"))
		candidates = matches
	}
	for _, c := range candidates {
		data, err := os.ReadFile(c)
		if err != nil || len(data) > 1<<20 {
			continue
		}
		for _, m := range nfoUnique.FindAllStringSubmatch(string(data), -1) {
			switch strings.ToLower(m[1]) {
			case "tmdb":
				tmdbID, _ = strconv.Atoi(m[2])
			case "imdb":
				imdbID = m[2]
			case "tvdb":
				tvdbID, _ = strconv.Atoi(m[2])
			}
		}
		if tmdbID == 0 {
			var legacy struct {
				TMDB string `xml:"tmdbid"`
				IMDB string `xml:"imdbid"`
			}
			if xml.Unmarshal(data, &legacy) == nil {
				tmdbID, _ = strconv.Atoi(legacy.TMDB)
				if imdbID == "" {
					imdbID = legacy.IMDB
				}
			}
		}
		if tmdbID > 0 || imdbID != "" || tvdbID > 0 {
			return
		}
	}
	return
}

// ScanFiles links the video files in a title's folder to the title (and its episodes) and forgets files that are
// gone. It returns how many files are new and how many were forgotten.
func (s *Service) ScanFiles(t store.Title) (added, gone int, err error) {
	if t.Folder == "" {
		return 0, 0, nil
	}
	dir := s.TitleDir(t)
	known, err := store.Files(s.App.DB(), t.ID)
	if err != nil {
		return 0, 0, err
	}
	byPath := map[string]store.File{}
	for _, f := range known {
		byPath[f.Path] = f
	}
	var videos []string
	walkErr := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if VideoExts[strings.ToLower(filepath.Ext(path))] {
			videos = append(videos, path)
		}
		return nil
	})
	if walkErr != nil {
		return 0, 0, walkErr
	}
	present := map[string]bool{}
	if t.Kind == "film" {
		videos = mainFilmFiles(videos)
	}
	for _, path := range videos {
		present[path] = true
		if _, ok := byPath[path]; ok {
			continue
		}
		if t.Match != "matched" {
			continue
		}
		if ok, err := s.linkFile(t, path); err != nil {
			s.Log.Warn("scan: could not add a file", "path", path, "error", err)
		} else if ok {
			added++
		}
	}
	for path, f := range byPath {
		if present[path] {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			continue
		}
		if err := s.forgetFile(f.ID); err == nil {
			gone++
		}
	}
	return added, gone, nil
}

// mainFilmFiles drops samples and extras from a film folder's videos.
func mainFilmFiles(videos []string) []string {
	var out []string
	for _, v := range videos {
		r := parse.Parse(filepath.Base(v))
		low := strings.ToLower(v)
		if r.Sample || r.Extras || strings.Contains(low, "/extras/") || strings.Contains(low, "/featurettes/") || strings.Contains(low, "/trailers/") || strings.Contains(low, "/behind the scenes/") {
			continue
		}
		out = append(out, v)
	}
	return out
}

// linkFile adds a file found on disk to a matched title. false when it is not an episode of the title or the episode
// already has a file.
func (s *Service) linkFile(t store.Title, path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	r := parse.ParsePath(path)
	if r.Sample {
		return false, nil
	}
	var eps []store.Episode
	if t.Kind == "series" {
		eps, err = s.episodesFor(t.ID, r)
		if err != nil || len(eps) == 0 {
			return false, err
		}
		for _, e := range eps {
			if e.FileID != "" {
				if f, err := store.GetFile(s.App.DB(), e.FileID); err == nil {
					if _, statErr := os.Stat(f.Path); statErr == nil {
						return false, nil
					}
				}
			}
		}
	}
	quality := r.Quality.Name
	if quality == "Unknown" {
		quality = ""
	}
	revision := r.Revision
	if revision == 0 {
		revision = 1
	}
	err = s.App.RunInTransaction(func(tx core.App) error {
		id, err := store.Insert(tx.DB(), "files", dbx.Params{
			"title_id": t.ID, "path": path, "size": info.Size(), "quality": quality, "revision": revision,
			"release_group": r.Group, "release_name": strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
			"edition": r.Edition, "subtitles": store.JSON(findSidecars(path)), "added_at": store.Stamp(info.ModTime()),
			"media_info": "null",
		})
		if err != nil {
			return err
		}
		for _, e := range eps {
			if err := store.Update(tx.DB(), "episodes", e.ID, dbx.Params{"file_id": id}); err != nil {
				return err
			}
		}
		return nil
	})
	return err == nil, err
}

// episodesFor finds the episode rows a parsed name points at.
func (s *Service) episodesFor(titleID string, r parse.Release) ([]store.Episode, error) {
	all, err := store.Episodes(s.App.DB(), titleID)
	if err != nil {
		return nil, err
	}
	var out []store.Episode
	switch {
	case r.AirDate != "":
		for _, e := range all {
			if e.AirDate == r.AirDate {
				out = append(out, e)
			}
		}
	case r.Season >= 0 && len(r.Episodes) > 0:
		want := map[int]bool{}
		for _, n := range r.Episodes {
			want[n] = true
		}
		for _, e := range all {
			if e.Season == r.Season && want[e.Number] {
				out = append(out, e)
			}
		}
	}
	return out, nil
}

var langSuffix = regexp.MustCompile(`(?i)\.([a-z]{2,3})(?:[._-](forced|sdh|hi|cc))?(?:[._-](forced|sdh|hi|cc))?$`)

// findSidecars lists subtitle files next to a video that start with its name ("Film.nl.srt", "Film.en.forced.srt").
func findSidecars(video string) []store.Sidecar {
	base := strings.TrimSuffix(video, filepath.Ext(video))
	matches, _ := filepath.Glob(globEscape(base) + ".*")
	out := []store.Sidecar{}
	for _, m := range matches {
		ext := strings.ToLower(filepath.Ext(m))
		if !SubtitleExts[ext] {
			continue
		}
		rest := strings.TrimSuffix(strings.TrimPrefix(m, base), filepath.Ext(m))
		sc := store.Sidecar{Path: m, Source: "disk"}
		if mm := langSuffix.FindStringSubmatch(rest); mm != nil {
			sc.Language = normalizeLang(mm[1])
			for _, flag := range mm[2:] {
				switch strings.ToLower(flag) {
				case "forced":
					sc.Forced = true
				case "sdh", "hi", "cc":
					sc.HI = true
				}
			}
		}
		out = append(out, sc)
	}
	return out
}

func globEscape(s string) string {
	r := strings.NewReplacer("[", `\[`, "]", `\]`, "*", `\*`, "?", `\?`)
	return r.Replace(s)
}

var langs3 = map[string]string{"eng": "en", "dut": "nl", "nld": "nl", "ger": "de", "deu": "de", "fre": "fr", "fra": "fr", "spa": "es", "ita": "it", "jpn": "ja", "kor": "ko", "swe": "sv", "nor": "no", "dan": "da", "fin": "fi", "por": "pt", "pol": "pl", "rus": "ru", "chi": "zh", "zho": "zh"}

func normalizeLang(l string) string {
	l = strings.ToLower(l)
	if v, ok := langs3[l]; ok {
		return v
	}
	if len(l) == 2 {
		return l
	}
	return ""
}

// Match connects a title waiting in Needs a match to a TMDB entry, then links its files.
func (s *Service) Match(ctx context.Context, titleID string, tmdbID int) (store.Title, error) {
	t, err := store.GetTitle(s.App.DB(), titleID)
	if err != nil {
		return t, err
	}
	if other, err := store.TitleByTMDB(s.App.DB(), t.Kind, tmdbID); err == nil && other.ID != titleID {
		return t, invalid("%s is already in the library (folder %q)", other.Title, other.Folder)
	}
	meta, err := s.fetch(ctx, t.Kind, tmdbID)
	if err != nil {
		return t, err
	}
	err = s.App.RunInTransaction(func(tx core.App) error {
		cols := meta.columns()
		cols["tmdb_id"], cols["match"], cols["match_guesses"], cols["refreshed_at"] = tmdbID, "matched", "[]", store.Now()
		if err := store.Update(tx.DB(), "titles", titleID, cols); err != nil {
			return err
		}
		if t.Kind == "series" {
			return s.syncEpisodes(tx.DB(), titleID, meta, t.Following, followFrom("none", meta))
		}
		return nil
	})
	if err != nil {
		return t, err
	}
	s.prefetch(meta)
	t, err = store.GetTitle(s.App.DB(), titleID)
	if err != nil {
		return t, err
	}
	_, _, _ = s.ScanFiles(t)
	return t, nil
}
