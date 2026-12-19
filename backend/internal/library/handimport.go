// @file handimport.go
// @description Import files by hand (Settings › Import files): point Reel at a folder outside the library and it reads
// what is in it and says, for each video, what it would do, before anything moves. Each file's name is parsed (series
// with season and episode, films with a year), its length and tracks are read when ffprobe is there, and it is matched
// against the library first, then TMDB. Every file comes out matched, unsure, not matched or already here (its title
// and episode have a file of the same or better quality). The scan runs in the background with its progress.
// Used by: handimport_routes.go (the routes), handimport_adopt.go (adopting what the scan found).
// Adapted from HolyArrs (AGPL-3.0), app/backend/internal/library/adopt.go (the four outcomes; a close second guess
// makes a match unsure).
//
// The scan never changes anything on disk or in the library. A folder inside a library root is refused (the library
// scan adopts those), and library roots under the chosen folder are skipped.
package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/naming"
	"reel/internal/outside"
	"reel/internal/parse"
	"reel/internal/store"
	"reel/internal/tmdb"
)

// What a scanned file is, as the board's filter says it.
const (
	HandMatched    = "matched"
	HandUnsure     = "unsure"
	HandNotMatched = "not_matched"
	HandHere       = "already_here"
)

// handMaxFiles is how many videos one scan reads; a folder with more is read in part and says so.
const handMaxFiles = 5000

// HandCandidate is a title a file may be: one in the library (TitleID set) or one at TMDB.
type HandCandidate struct {
	TitleID   string `json:"title_id,omitempty"`
	TMDBID    int    `json:"tmdb_id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Year      int    `json:"year"`
	Poster    string `json:"poster"`
	InLibrary bool   `json:"in_library"`
}

// HandMedia is what ffprobe read from a file.
type HandMedia struct {
	Minutes    int      `json:"minutes"`
	Resolution int      `json:"resolution"`
	Summary    string   `json:"summary"`
	Audio      []string `json:"audio"`
	Subtitles  int      `json:"subtitles"`
}

// HandExisting is the file a title or episode has in the library now.
type HandExisting struct {
	FileID  string `json:"file_id"`
	Path    string `json:"path"`
	Quality string `json:"quality"`
}

// HandParsed is what a file's name says.
type HandParsed struct {
	Title    string `json:"title"`
	Year     int    `json:"year"`
	Season   int    `json:"season"`
	Episodes []int  `json:"episodes"`
}

// HandItem is one video file found by a scan and what Reel thinks it is.
type HandItem struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Name   string `json:"name"`
	Folder string `json:"folder"` // relative to the scanned folder, "" at its top
	Size   int64  `json:"size"`
	// Kind is what the name looks like: series (it has an episode or season) or film.
	Kind      string     `json:"kind"`
	Parsed    HandParsed `json:"parsed"`
	Quality   string     `json:"quality"`
	Media     *HandMedia `json:"media"`
	Subtitles []string   `json:"subtitles"` // the sidecar subtitles' languages ("" when the name says none)
	Status    string     `json:"status"`
	Why       string     `json:"why"`
	// Match is the best guess; Season and Episodes say which episode (-1 and none for a film).
	Match       *HandCandidate  `json:"match"`
	Season      int             `json:"season"`
	Episodes    []int           `json:"episodes"`
	EpisodeName string          `json:"episode_name"`
	Candidates  []HandCandidate `json:"candidates"`
	Existing    *HandExisting   `json:"existing"`
}

// HandJob is a scan or an adoption running in the background, and what it found or did.
type HandJob struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"` // scan, adopt
	Path     string `json:"path,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Running  bool   `json:"running"`
	Started  string `json:"started"`
	Finished string `json:"finished"`
	Done     int    `json:"done"`
	Total    int    `json:"total"`
	Error    string `json:"error"`
	// A scan: its files (sent once it has finished), the counts per status, the subtitles seen and how long it took.
	Items     []HandItem     `json:"items"`
	Counts    map[string]int `json:"counts"`
	Videos    int            `json:"videos"`
	SubFiles  int            `json:"subtitle_files"`
	Seconds   float64        `json:"seconds"`
	Truncated bool           `json:"truncated"`
	// An adoption: one result per file, in the order asked.
	Results []AdoptResult `json:"results"`
}

// handJobs keeps the last few scans and adoptions in memory while they run and after; finished ones are also kept in
// the database (handimport_store.go), so a restart keeps them.
type handJobs struct {
	mu    sync.Mutex
	jobs  map[string]*HandJob
	order []string
}

const handKeep = 8

func (h *handJobs) put(j *HandJob) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.jobs == nil {
		h.jobs = map[string]*HandJob{}
	}
	h.jobs[j.ID] = j
	h.order = append(h.order, j.ID)
	for len(h.order) > handKeep {
		old := h.order[0]
		if oj := h.jobs[old]; oj != nil && oj.Running {
			break
		}
		delete(h.jobs, old)
		h.order = h.order[1:]
	}
}

// running returns a job of the kind that is still running.
func (h *handJobs) running(kind string) *HandJob {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, j := range h.jobs {
		if j.Kind == kind && j.Running {
			return j
		}
	}
	return nil
}

// update changes a job under the lock.
func (h *handJobs) update(j *HandJob, f func(*HandJob)) {
	h.mu.Lock()
	f(j)
	h.mu.Unlock()
}

// get returns a copy of a job; a running scan comes without its items.
func (h *handJobs) get(id string) (HandJob, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	j, ok := h.jobs[id]
	if !ok {
		return HandJob{}, false
	}
	out := *j
	out.Counts = map[string]int{}
	for k, v := range j.Counts {
		out.Counts[k] = v
	}
	if j.Running && j.Kind == "scan" {
		out.Items = []HandItem{}
	} else {
		out.Items = append([]HandItem{}, j.Items...)
	}
	out.Results = append([]AdoptResult{}, j.Results...)
	return out, true
}

// HandJob returns a scan or an adoption by its id.
// After a restart a finished one comes from the database.
func (s *Service) HandJob(id string) (HandJob, bool) {
	if j, ok := s.hand.get(id); ok {
		return j, true
	}
	return s.handLoad(id)
}

// handFolderOK says why a folder cannot be read for import, or "" when it can.
func (s *Service) handFolderOK(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", invalid("Choose a folder first.")
	}
	if !filepath.IsAbs(path) {
		return "", invalid("Give the folder's full path, starting with /.")
	}
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return "", invalid("Reel cannot see a folder at %s. Check the path, and that Reel's container has it mounted.", path)
	}
	if !info.IsDir() {
		return "", invalid("%s is a file, not a folder.", path)
	}
	if _, err := os.ReadDir(path); err != nil {
		return "", invalid("Reel is not allowed to read %s. Give the user Reel runs as read access.", path)
	}
	if s.inLibrary(path) {
		return "", invalid("%s is inside the library. Files there are found by Scan now in Settings › Library.", path)
	}
	return path, nil
}

// inLibrary reports whether a path is a library root or inside one, symlinks resolved.
func (s *Service) inLibrary(path string) bool {
	resolved := path
	if r, err := filepath.EvalSymlinks(path); err == nil {
		resolved = r
	}
	for _, kind := range []string{"series", "film"} {
		root := s.Root(kind)
		roots := []string{root}
		if r, err := filepath.EvalSymlinks(root); err == nil && r != root {
			roots = append(roots, r)
		}
		for _, r := range roots {
			for _, p := range []string{filepath.Clean(path), resolved} {
				if p == r || naming.Within(r, p) {
					return true
				}
			}
		}
	}
	return false
}

// StartHandScan reads a folder in the background and returns the job to follow.
func (s *Service) StartHandScan(path string) (HandJob, error) {
	path, err := s.handFolderOK(path)
	if err != nil {
		return HandJob{}, err
	}
	if j := s.hand.running("scan"); j != nil {
		if j.Path == path {
			out, _ := s.hand.get(j.ID)
			return out, nil
		}
		return HandJob{}, invalid("Reel is still reading %s. Wait for it to finish, then look again.", j.Path)
	}
	j := &HandJob{ID: store.NewID(), Kind: "scan", Path: path, Running: true, Started: store.Now(), Counts: map[string]int{}, Items: []HandItem{}, Results: []AdoptResult{}}
	s.hand.put(j)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()
		began := time.Now()
		items, subs, truncated, err := s.handScan(ctx, path, func(done, total int) {
			s.hand.update(j, func(j *HandJob) { j.Done, j.Total = done, total })
		})
		s.hand.update(j, func(j *HandJob) {
			j.Running, j.Finished, j.Seconds = false, store.Now(), time.Since(began).Seconds()
			j.Items, j.Videos, j.SubFiles, j.Truncated = items, len(items), subs, truncated
			for _, it := range items {
				j.Counts[it.Status]++
			}
			if err != nil {
				j.Error = err.Error()
			}
		})
		if err != nil {
			s.Log.Warn("import files: scan stopped", "path", path, "error", err)
			return
		}
		if done, ok := s.hand.get(j.ID); ok {
			s.handSave(done)
		}
	}()
	out, _ := s.hand.get(j.ID)
	return out, nil
}

// handSkipDirs are folders a scan does not go into: samples and extras.
var handSkipDirs = map[string]bool{"sample": true, "samples": true, "extras": true, "featurettes": true, "behind the scenes": true,
	"deleted scenes": true, "trailers": true, "interviews": true, "bonus": true, ReplacedDir: true}

// handWalk lists the videos under a folder (no samples, extras, hidden folders or library roots) and counts subtitles.
func (s *Service) handWalk(ctx context.Context, root string) (videos []video, subs int, truncated bool, err error) {
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, werr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if werr != nil {
			return nil // an unreadable corner does not stop the scan
		}
		name := d.Name()
		if d.IsDir() {
			if p == root {
				return nil
			}
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "@") || handSkipDirs[strings.ToLower(name)] {
				return filepath.SkipDir
			}
			if s.inLibrary(p) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") || !d.Type().IsRegular() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		if SubtitleExts[ext] {
			subs++
			return nil
		}
		if !VideoExts[ext] {
			return nil
		}
		fi, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		r := parse.Parse(name)
		if r.Sample || r.Extras || (fi.Size() < 40<<20 && strings.Contains(strings.ToLower(name), "sample")) {
			return nil
		}
		if len(videos) >= handMaxFiles {
			truncated = true
			return filepath.SkipAll
		}
		videos = append(videos, video{p, fi.Size()})
		return nil
	})
	sort.Slice(videos, func(i, j int) bool { return videos[i].path < videos[j].path })
	return videos, subs, truncated, err
}

// handScan reads a folder and says what each video is; progress is called as files are done.
func (s *Service) handScan(ctx context.Context, root string, progress func(done, total int)) ([]HandItem, int, bool, error) {
	videos, subs, truncated, err := s.handWalk(ctx, root)
	if err != nil {
		return nil, subs, truncated, err
	}
	progress(0, len(videos))
	m := s.newHandMatcher(ctx)
	items := make([]HandItem, 0, len(videos))
	for i, v := range videos {
		if ctx.Err() != nil {
			return items, subs, truncated, ctx.Err()
		}
		it := m.item(root, v)
		it.ID = strconv.Itoa(i + 1)
		items = append(items, it)
		progress(i+1, len(videos))
	}
	return items, subs, truncated, nil
}

// handMatcher matches files during one scan, remembering what it looked up.
type handMatcher struct {
	s       *Service
	ctx     context.Context
	tmdb    *tmdb.Client
	tmdbErr error
	library map[string][]store.Title // by kind, matched titles only
	guesses map[string]handGuess
	seasons map[[2]int]map[int]tmdb.Episode
	probing bool
}

type handGuess struct {
	best       *HandCandidate
	sure       bool
	why        string
	candidates []HandCandidate
}

func (s *Service) newHandMatcher(ctx context.Context) *handMatcher {
	m := &handMatcher{s: s, ctx: ctx, library: map[string][]store.Title{}, guesses: map[string]handGuess{}, seasons: map[[2]int]map[int]tmdb.Episode{}, probing: s.Prober != nil}
	m.tmdb, m.tmdbErr = s.Clients.TMDB()
	for _, kind := range []string{"series", "film"} {
		var list []store.Title
		_ = s.App.DB().Select("*").From("titles").Where(dbx.HashExp{"kind": kind, "match": "matched"}).All(&list)
		m.library[kind] = list
	}
	return m
}

// kindOf says whether a parsed path is an episode (or a season) or a film.
func handKindOf(r parse.Release) string {
	if r.Season >= 0 || r.AirDate != "" || len(r.Episodes) > 0 || len(r.Absolute) > 0 {
		return "series"
	}
	return "film"
}

// item reads one file.
func (m *handMatcher) item(root string, v video) HandItem {
	r := parse.ParsePath(v.path)
	rel, _ := filepath.Rel(root, filepath.Dir(v.path))
	if rel == "." {
		rel = ""
	}
	it := HandItem{
		Path: v.path, Name: filepath.Base(v.path), Folder: rel, Size: v.size, Kind: handKindOf(r),
		Parsed: HandParsed{Title: r.Title, Year: r.Year, Season: r.Season, Episodes: append([]int{}, r.Episodes...)},
		Season: -1, Episodes: []int{}, Candidates: []HandCandidate{}, Subtitles: []string{},
		Quality: r.Quality.Name,
	}
	if it.Parsed.Episodes == nil {
		it.Parsed.Episodes = []int{}
	}
	if it.Quality == "Unknown" {
		it.Quality = ""
	}
	for _, sc := range findSidecars(v.path) {
		it.Subtitles = append(it.Subtitles, sc.Language)
	}
	m.probe(&it)

	tmdbHint, _, _ := parse.FolderIDs(v.path)
	if r.Title == "" && tmdbHint == 0 {
		it.Status, it.Why = HandNotMatched, "The name says nothing Reel can look up. Search for the title."
		return it
	}
	g := m.guess(it.Kind, r.Title, r.Year, tmdbHint)
	it.Match, it.Candidates, it.Why = g.best, g.candidates, g.why
	switch {
	case g.best == nil:
		it.Status = HandNotMatched
		return it
	case !g.sure:
		it.Status = HandUnsure
	default:
		it.Status = HandMatched
	}
	if it.Kind == "series" {
		m.episode(&it, r)
	}
	if it.Match.TitleID != "" && it.Status != HandNotMatched {
		m.alreadyHere(&it)
	}
	return it
}

// probe reads length and tracks; a missing ffprobe stops probing for the rest of the scan.
func (m *handMatcher) probe(it *HandItem) {
	if !m.probing {
		return
	}
	info, err := m.s.Prober.Probe(m.ctx, it.Path)
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			m.probing = false
		}
		return
	}
	media := &HandMedia{Minutes: int(info.Duration.Minutes() + 0.5), Resolution: info.Resolution(), Summary: info.Summary(), Audio: []string{}, Subtitles: len(info.Subtitles)}
	for _, a := range info.Audio {
		if a.Language != "" {
			media.Audio = append(media.Audio, a.Language)
		}
	}
	it.Media = media
	if it.Quality == "" {
		it.Quality = qualityFromProbe(info)
	}
}

func candidateOf(t store.Title) HandCandidate {
	return HandCandidate{TitleID: t.ID, TMDBID: t.TMDBID, Kind: t.Kind, Title: t.Title, Year: t.Year, Poster: t.Poster, InLibrary: true}
}

func yearFits(want, got int) bool { return want == 0 || got == 0 || abs(got-want) <= 1 }

// guess finds the title a name is: by a TMDB id in the path, in the library, then at TMDB. Remembered per name.
func (m *handMatcher) guess(kind, title string, year, tmdbHint int) handGuess {
	key := fmt.Sprintf("%s|%s|%d|%d", kind, parse.NormalizeTitle(title), year, tmdbHint)
	if g, ok := m.guesses[key]; ok {
		return g
	}
	g := m.lookup(kind, title, year, tmdbHint)
	if g.candidates == nil {
		g.candidates = []HandCandidate{}
	}
	m.guesses[key] = g
	return g
}

func (m *handMatcher) lookup(kind, title string, year, tmdbHint int) handGuess {
	if tmdbHint > 0 {
		if t, err := store.TitleByTMDB(m.s.App.DB(), kind, tmdbHint); err == nil && t.Match == "matched" {
			c := candidateOf(t)
			return handGuess{best: &c, sure: true, why: "Its folder names the TMDB number; it is in the library."}
		}
		if c, ok := m.tmdbTitle(kind, tmdbHint); ok {
			return handGuess{best: &c, sure: true, why: "Its folder names the TMDB number."}
		}
	}
	// The library first: a title there whose name (or original name, or another name) fits.
	var fits []store.Title
	for _, t := range m.library[kind] {
		names := []string{t.Title, t.OriginalTitle}
		var aliases []string
		store.Decode(t.Aliases, &aliases)
		names = append(names, aliases...)
		if parse.TitleMatches(title, names...) && yearFits(year, t.Year) {
			fits = append(fits, t)
		}
	}
	if len(fits) == 1 {
		c := candidateOf(fits[0])
		return handGuess{best: &c, sure: true, why: "Matched a title in the library by its name."}
	}
	if len(fits) > 1 {
		c := candidateOf(fits[0])
		g := handGuess{best: &c, why: "More than one title in the library has this name. Check it is the right one."}
		for _, t := range fits[1:] {
			if len(g.candidates) < 3 {
				g.candidates = append(g.candidates, candidateOf(t))
			}
		}
		return g
	}
	if m.tmdb == nil {
		why := "Nothing in the library has this name."
		if outside.IsNotSetUp(m.tmdbErr) {
			why += " Set up TMDB in Settings › Services to look further."
		}
		return handGuess{why: why}
	}
	search := func(y int) (tmdb.Page, error) {
		if kind == "film" {
			return m.tmdb.SearchMovie(m.ctx, title, y)
		}
		return m.tmdb.SearchTV(m.ctx, title, y)
	}
	page, err := search(year)
	if err == nil && len(page.Results) == 0 && year > 0 {
		page, err = search(0)
	}
	if err != nil {
		return handGuess{why: "TMDB could not be asked just now. Look again later, or search by hand."}
	}
	if len(page.Results) == 0 {
		return handGuess{why: "No title at TMDB fits this name. Search for it by hand."}
	}
	cands := make([]HandCandidate, 0, 4)
	for _, r := range page.Results {
		if len(cands) == 4 {
			break
		}
		cands = append(cands, m.fromResult(r, kind))
	}
	// Sure: one of the first three results has this very name and a fitting year, and no other one does as well
	// (a rival with a tenth of the votes, a short film of the same name, does not count).
	var hits []int
	nameOnly := -1
	for i, r := range page.Results {
		if i > 4 {
			break
		}
		if parse.TitleMatches(title, r.DisplayTitle(), r.OriginalTitle, r.OriginalName) {
			if yearFits(year, r.Year()) {
				hits = append(hits, i)
			} else if nameOnly < 0 {
				nameOnly = i
			}
		}
	}
	if len(hits) == 0 || hits[0] > 2 {
		if nameOnly >= 0 && year > 0 {
			r := page.Results[nameOnly]
			return handGuess{candidates: cands, why: fmt.Sprintf("TMDB has %s, but from %d, not %d. Search for the right title.", r.DisplayTitle(), r.Year(), year)}
		}
		first := page.Results[0]
		nt, nf := parse.NormalizeTitle(title), parse.NormalizeTitle(first.DisplayTitle())
		if nt != "" && nf != "" && (strings.Contains(nf, nt) || strings.Contains(nt, nf)) && yearFits(year, first.Year()) {
			return handGuess{best: &cands[0], candidates: cands[1:], why: "TMDB's best guess does not have quite this name. Check it."}
		}
		return handGuess{candidates: cands, why: "Nothing at TMDB has this name. Search for the title by hand."}
	}
	fitting := hits[0]
	lead := page.Results[fitting]
	others := 0
	for _, i := range hits[1:] {
		if r := page.Results[i]; lead.VoteCount >= 100 && lead.VoteCount >= 10*r.VoteCount {
			continue
		}
		others++
	}
	best := m.fromResult(page.Results[fitting], kind)
	rest := make([]HandCandidate, 0, 3)
	for i, c := range cands {
		if i != fitting && len(rest) < 3 {
			rest = append(rest, c)
		}
	}
	if others > 0 {
		why := "More than one title has this name"
		if year == 0 {
			why += " and the file name gives no year"
		}
		return handGuess{best: &best, candidates: rest, why: why + ". Check it is the right one."}
	}
	if year == 0 && kind == "film" && fitting > 0 {
		return handGuess{best: &best, candidates: rest, why: "The file name gives no year. Check it is the right film."}
	}
	why := "Matched at TMDB by its name"
	if year > 0 {
		why += " and year"
	}
	if best.InLibrary {
		why += "; it is in the library"
	}
	return handGuess{best: &best, sure: true, candidates: rest, why: why + "."}
}

// fromResult turns a TMDB result into a candidate, pointing at the library title when there is one.
func (m *handMatcher) fromResult(r tmdb.Result, kind string) HandCandidate {
	c := HandCandidate{TMDBID: r.ID, Kind: kind, Title: r.DisplayTitle(), Year: r.Year(), Poster: r.PosterPath}
	if t, err := store.TitleByTMDB(m.s.App.DB(), kind, r.ID); err == nil && t.Match == "matched" {
		c.TitleID, c.InLibrary = t.ID, true
	}
	return c
}

// tmdbTitle reads a title from TMDB by its number.
func (m *handMatcher) tmdbTitle(kind string, id int) (HandCandidate, bool) {
	if m.tmdb == nil {
		return HandCandidate{}, false
	}
	if kind == "film" {
		mv, err := m.tmdb.Movie(m.ctx, id)
		if err != nil {
			return HandCandidate{}, false
		}
		return HandCandidate{TMDBID: id, Kind: kind, Title: mv.Title, Year: tmdb.Result{ReleaseDate: mv.ReleaseDate}.Year(), Poster: mv.PosterPath}, true
	}
	tv, err := m.tmdb.TV(m.ctx, id)
	if err != nil {
		return HandCandidate{}, false
	}
	return HandCandidate{TMDBID: id, Kind: kind, Title: tv.Name, Year: tmdb.Result{FirstAirDate: tv.FirstAirDate}.Year(), Poster: tv.PosterPath}, true
}

// episode fills in which episode a series file is, its name, and checks its length when that is known.
func (m *handMatcher) episode(it *HandItem, r parse.Release) {
	c := it.Match
	if r.Season < 0 || len(r.Episodes) == 0 {
		if r.AirDate != "" && c.TitleID != "" {
			if eps, _ := m.s.episodesFor(c.TitleID, r); len(eps) == 1 {
				it.Season, it.Episodes, it.EpisodeName = eps[0].Season, []int{eps[0].Number}, eps[0].Name
				m.checkLength(it, eps[0].Runtime)
				return
			}
		}
		it.Status, it.Why = HandUnsure, "The name does not say which episode it is. Give the season and episode."
		return
	}
	it.Season, it.Episodes = r.Season, append([]int{}, r.Episodes...)
	code := fmt.Sprintf("S%d E%d", r.Season, r.Episodes[0])
	if c.TitleID != "" {
		eps, _ := m.s.episodesFor(c.TitleID, r)
		if len(eps) == 0 {
			it.Status, it.Why = HandUnsure, fmt.Sprintf("%s has no %s. Check the season and episode.", c.Title, code)
			return
		}
		it.EpisodeName = eps[0].Name
		runtime := 0
		for _, e := range eps {
			runtime += e.Runtime
		}
		m.checkLength(it, runtime)
		return
	}
	if m.tmdb == nil {
		return
	}
	key := [2]int{c.TMDBID, r.Season}
	eps, ok := m.seasons[key]
	if !ok {
		eps = map[int]tmdb.Episode{}
		if se, err := m.tmdb.Season(m.ctx, c.TMDBID, r.Season); err == nil {
			for _, e := range se.Episodes {
				eps[e.EpisodeNumber] = e
			}
		}
		m.seasons[key] = eps
	}
	e, found := eps[r.Episodes[0]]
	if !found {
		it.Status, it.Why = HandUnsure, fmt.Sprintf("TMDB knows no %s of %s. Check the season and episode.", code, c.Title)
		return
	}
	it.EpisodeName = e.Name
	m.checkLength(it, e.Runtime*len(r.Episodes))
}

// checkLength makes a file far shorter than its episode unsure (a sample or a broken file).
func (m *handMatcher) checkLength(it *HandItem, expected int) {
	if it.Media == nil || expected <= 0 || it.Media.Minutes <= 0 {
		return
	}
	if float64(it.Media.Minutes) < float64(expected)*0.4 {
		it.Status, it.Why = HandUnsure, fmt.Sprintf("It runs %d minutes, far shorter than the %d expected. It may be a sample or broken.", it.Media.Minutes, expected)
	}
}

// qualityRank is a quality's place on the ladder (0 when unknown).
func qualityRank(name string) int {
	if q, ok := parse.QualityByName(name); ok {
		return q.Rank
	}
	return 0
}

// alreadyHere looks at the file a library title (or its episode) has now: the same or a better quality makes the
// item already here; a worse one stays matched and is replaced when adopted.
func (m *handMatcher) alreadyHere(it *HandItem) {
	db := m.s.App.DB()
	var current []store.File
	if it.Kind == "series" {
		if it.Season < 0 || len(it.Episodes) == 0 {
			return
		}
		eps, _ := m.s.episodesFor(it.Match.TitleID, parse.Release{Season: it.Season, Episodes: it.Episodes})
		if len(eps) == 0 {
			return
		}
		for _, e := range eps {
			if e.FileID == "" {
				return // an episode without a file: adopting fills it
			}
			if f, err := store.GetFile(db, e.FileID); err == nil {
				current = append(current, f)
			}
		}
	} else {
		current, _ = store.Files(db, it.Match.TitleID)
	}
	src, _ := os.Stat(it.Path)
	for _, f := range current {
		st, err := os.Stat(f.Path)
		if err != nil {
			continue // known but gone from disk: adopting fills the gap
		}
		it.Existing = &HandExisting{FileID: f.ID, Path: f.Path, Quality: f.Quality}
		if src != nil && os.SameFile(src, st) {
			it.Status, it.Why = HandHere, "This very file is already in the library."
			return
		}
		if qualityRank(it.Quality) <= qualityRank(f.Quality) {
			it.Status, it.Why = HandHere, fmt.Sprintf("Already in the library in %s. Choose it to replace that file anyway.", orUnknown(f.Quality))
			return
		}
		if it.Status == HandMatched {
			it.Why = fmt.Sprintf("Better than the %s file in the library now; adopting replaces it (the old one is kept aside).", orUnknown(f.Quality))
		}
		return
	}
}
