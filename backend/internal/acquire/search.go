// @file search.go
// @description Searching the indexers for what a title wants: the targets (a season pack when most of an aired season is missing, single episodes otherwise, a film), the Newznab query each indexer supports best, and the decisions. Automatic searches grab the best accepted release; interactive ones return every release with the reason it was or was not accepted.
// Used by: routes.go (Search, Releases), rss.go (shares want building), jobs (missing search), the library's OnAdded hook.
//
// Queries prefer ids (TVDB, IMDb, TMDB) when the indexer says it supports them, and fall back to the title when an id
// search finds nothing. Every call counts against the indexer's daily API limit.
package acquire

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/decide"
	"reel/internal/library"
	"reel/internal/logbook"
	"reel/internal/newznab"
	"reel/internal/parse"
	"reel/internal/store"
)

// target is one thing to search for.
type target struct {
	title      store.Title
	eps        []store.Episode // series; empty for films
	season     int
	seasonPack bool
	current    *parse.Quality
	currentRev int
}

func (tg target) episodeIDs() []string {
	ids := make([]string, len(tg.eps))
	for i, e := range tg.eps {
		ids[i] = e.ID
	}
	return ids
}

func (tg target) label() string {
	if tg.title.Kind == "film" {
		return tg.title.Title
	}
	if tg.seasonPack {
		return fmt.Sprintf("%s season %d", tg.title.Title, tg.season)
	}
	codes := make([]string, len(tg.eps))
	for i, e := range tg.eps {
		codes[i] = e.Code()
	}
	return tg.title.Title + " " + strings.Join(codes, ", ")
}

// grabbing lists the episode ids (and film title ids) with a grab in flight.
func (s *Service) grabbing() (episodes map[string]bool, films map[string]bool) {
	episodes, films = map[string]bool{}, map[string]bool{}
	var rows []struct {
		TitleID string `db:"title_id"`
		Eps     string `db:"episode_ids"`
	}
	_ = s.App.DB().NewQuery(`SELECT title_id, IFNULL(episode_ids, '[]') AS episode_ids FROM grabs WHERE state IN ('queued','downloading','importing')`).All(&rows)
	for _, r := range rows {
		var ids []string
		store.Decode([]byte(r.Eps), &ids)
		if len(ids) == 0 {
			films[r.TitleID] = true
		}
		for _, id := range ids {
			episodes[id] = true
		}
	}
	return episodes, films
}

// targets works out what to search for. With episodeIDs only those episodes are considered, followed or not.
// upgrades adds targets for files below the profile's cutoff.
func (s *Service) targets(t store.Title, episodeIDs []string, upgrades bool) ([]target, error) {
	profile := s.profileFor(t)
	busyEps, busyFilms := s.grabbing()
	repl := s.replacing(t.ID)
	if t.Kind == "film" {
		if busyFilms[t.ID] {
			return nil, nil
		}
		f, err := store.FilmFile(s.App.DB(), t.ID)
		if err == store.ErrNotFound {
			if len(episodeIDs) == 0 && !(t.Following && library.FilmReleased(t, s.today())) && !explicit(episodeIDs) {
				return nil, nil
			}
			return []target{{title: t, season: -1}}, nil
		}
		if err != nil {
			return nil, err
		}
		if len(repl) > 0 {
			// A file someone turned down: any accepted release will do, whatever the quality on disk.
			return []target{{title: t, season: -1}}, nil
		}
		if q, ok := parse.QualityByName(f.Quality); ok && upgrades && profile.Upgrades && !profile.MeetsCutoff(q) {
			return []target{{title: t, season: -1, current: &q, currentRev: f.Revision}}, nil
		}
		return nil, nil
	}
	only := map[string]bool{}
	for _, id := range episodeIDs {
		only[id] = true
	}
	eps, err := store.Episodes(s.App.DB(), t.ID)
	if err != nil {
		return nil, err
	}
	today := s.today()
	bySeason := map[int][]store.Episode{}
	airedIn := map[int]int{}
	allAired := map[int]bool{}
	var out []target
	for _, e := range eps {
		if e.Season == 0 && len(only) == 0 {
			continue
		}
		if e.Season > 0 {
			if e.Aired(today) {
				airedIn[e.Season]++
			}
			if _, ok := allAired[e.Season]; !ok {
				allAired[e.Season] = true
			}
			if !e.Aired(today) {
				allAired[e.Season] = false
			}
		}
		if len(only) > 0 {
			if !only[e.ID] {
				continue
			}
		} else if (!t.Following || !e.Following || !e.Aired(today)) && !repl[e.FileID] {
			continue
		}
		if busyEps[e.ID] {
			continue
		}
		if e.FileID == "" {
			bySeason[e.Season] = append(bySeason[e.Season], e)
			continue
		}
		if repl[e.FileID] {
			out = append(out, target{title: t, eps: []store.Episode{e}, season: e.Season})
			continue
		}
		if !upgrades || !profile.Upgrades {
			continue
		}
		f, err := store.GetFile(s.App.DB(), e.FileID)
		if err != nil {
			continue
		}
		if q, ok := parse.QualityByName(f.Quality); ok && !profile.MeetsCutoff(q) {
			out = append(out, target{title: t, eps: []store.Episode{e}, season: e.Season, current: &q, currentRev: f.Revision})
		}
	}
	seasons := make([]int, 0, len(bySeason))
	for n := range bySeason {
		seasons = append(seasons, n)
	}
	sort.Ints(seasons)
	var missing []target
	for _, n := range seasons {
		list := bySeason[n]
		if n > 0 && allAired[n] && len(list) >= 2 && len(list)*2 >= airedIn[n] {
			missing = append(missing, target{title: t, eps: list, season: n, seasonPack: true})
			continue
		}
		for _, e := range list {
			missing = append(missing, target{title: t, eps: []store.Episode{e}, season: n})
		}
	}
	return append(missing, out...), nil
}

func explicit(ids []string) bool { return len(ids) > 0 }

// replacing lists a title's files that someone turned down from a problem report (internal/problems, state
// replacing). Until a new file replaces one, it counts as wanted whatever its quality, while it stays on disk.
func (s *Service) replacing(titleID string) map[string]bool {
	var ids []string
	_ = s.App.DB().NewQuery(`SELECT file_id FROM problems WHERE title_id = {:t} AND state = 'replacing' AND file_id != ''`).
		Bind(dbx.Params{"t": titleID}).Column(&ids)
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// want builds the decide.Want for a target.
func (s *Service) want(tg target) decide.Want {
	t := tg.title
	titles := t.AliasList()
	if len(titles) == 0 {
		titles = []string{t.Title}
	}
	w := decide.Want{
		Kind: t.Kind, Titles: titles, Year: t.Year, OriginalLanguage: t.OriginalLanguage, Season: tg.season,
		SeasonPack: tg.seasonPack, RuntimeMinutes: t.Runtime, Current: tg.current, CurrentRevision: tg.currentRev,
		Blocklisted: s.blocklisted(t.ID), TurnedDown: s.turnedDown(t.ID), Now: s.now(),
		Recheck: time.Duration(max(s.Settings.Int("acquire.rss_minutes", 15), 10)) * time.Minute,
	}
	for _, e := range tg.eps {
		w.Episodes = append(w.Episodes, e.Number)
		if e.AirDate != "" {
			w.AirDates = append(w.AirDates, e.AirDate)
		}
		if at := airedAt(e); !at.IsZero() {
			if w.AirTimes == nil {
				w.AirTimes = map[int]time.Time{}
			}
			w.AirTimes[e.Number] = at
		}
		if e.Runtime > 0 {
			w.RuntimeMinutes = e.Runtime
		}
	}
	if t.Kind == "film" {
		w.ReleasedAt = earliestRelease(t)
	}
	return w
}

// airedAt is when an episode aired: its air time when known, else the start of its air date (UTC).
func airedAt(e store.Episode) time.Time {
	if at := store.ParseStamp(e.AirAt); !at.IsZero() {
		return at
	}
	if d, err := time.Parse(store.DateLayout, e.AirDate); err == nil {
		return d
	}
	return time.Time{}
}

// earliestRelease is a film's first release anywhere (cinema or digital); zero when neither date is known.
func earliestRelease(t store.Title) time.Time {
	var first time.Time
	for _, v := range []string{t.ReleaseDate, t.DigitalRelease} {
		if d, err := time.Parse(store.DateLayout, v); err == nil && (first.IsZero() || d.Before(first)) {
			first = d
		}
	}
	return first
}

// query builds the Newznab query for a target on an indexer, by what its capabilities say it supports.
func query(tg target, caps newznab.Caps, ids bool) newznab.Query {
	t := tg.title
	supports := func(kind, param string) bool {
		c, ok := caps.Searching[kind]
		if !ok {
			// Unknown capabilities: the common parameters work on every Newznab indexer.
			return param == "q" || param == "season" || param == "ep" || param == "imdbid"
		}
		if !c.Available {
			return false
		}
		for _, p := range c.SupportedParams {
			if strings.EqualFold(p, param) {
				return true
			}
		}
		return false
	}
	if t.Kind == "film" {
		q := newznab.Query{Type: "movie"}
		if _, known := caps.Searching["movie-search"]; known && !caps.Searching["movie-search"].Available {
			q.Type = "search"
		}
		if ids && q.Type == "movie" && t.IMDBID != "" && supports("movie-search", "imdbid") {
			q.IMDBID = t.IMDBID
		} else if ids && q.Type == "movie" && t.TMDBID > 0 && supports("movie-search", "tmdbid") {
			q.TMDBID = t.TMDBID
		} else {
			q.Q = searchTitle(t.Title)
			if t.Year > 0 {
				q.Q += " " + strconv.Itoa(t.Year)
			}
		}
		return q
	}
	q := newznab.Query{Type: "tvsearch"}
	if _, known := caps.Searching["tv-search"]; known && !caps.Searching["tv-search"].Available {
		q.Type = "search"
	}
	if q.Type == "search" {
		q.Q = searchTitle(t.Title) + " " + seasonEpisode(tg)
		return q
	}
	switch {
	case ids && t.TVDBID > 0 && supports("tv-search", "tvdbid"):
		q.TVDBID = t.TVDBID
	case ids && t.IMDBID != "" && supports("tv-search", "imdbid"):
		q.IMDBID = t.IMDBID
	case ids && t.TMDBID > 0 && supports("tv-search", "tmdbid"):
		q.TMDBID = t.TMDBID
	default:
		q.Q = searchTitle(t.Title)
	}
	q.Season = strconv.Itoa(tg.season)
	if !tg.seasonPack && len(tg.eps) == 1 {
		q.Episode = strconv.Itoa(tg.eps[0].Number)
	}
	return q
}

func usesIDs(q newznab.Query) bool { return q.TVDBID > 0 || q.TMDBID > 0 || q.IMDBID != "" }

func seasonEpisode(tg target) string {
	if tg.seasonPack || len(tg.eps) != 1 {
		return fmt.Sprintf("S%02d", tg.season)
	}
	return tg.eps[0].Code()
}

// searchTitle drops characters indexers treat badly in a text search.
func searchTitle(t string) string {
	r := strings.NewReplacer(":", " ", "'", "", "’", "", "&", "and", "!", "", "?", "", ",", " ", "(", " ", ")", " ")
	return strings.Join(strings.Fields(r.Replace(t)), " ")
}

// found is a release as returned by an indexer, with the row it came from.
type found struct {
	item    newznab.Item
	indexer IndexerRow
}

// gather asks every usable indexer for a target.
func (s *Service) gather(ctx context.Context, tg target) ([]found, []string) {
	rows, err := s.indexers(true)
	if err != nil {
		return nil, []string{err.Error()}
	}
	var out []found
	var problems []string
	for _, r := range rows {
		ix, caps := s.client(r), s.caps(r)
		items, err := s.search(ctx, r, ix, query(tg, caps, true))
		if err == nil && len(items) == 0 && usesIDs(query(tg, caps, true)) {
			items, err = s.search(ctx, r, ix, query(tg, caps, false))
		}
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %s", r.Name, indexerMessage(err)))
			continue
		}
		for _, it := range items {
			out = append(out, found{item: it, indexer: r})
		}
	}
	return out, problems
}

func (s *Service) search(ctx context.Context, r IndexerRow, ix newznab.Indexer, q newznab.Query) ([]newznab.Item, error) {
	if r.DailyAPILimit > 0 && s.usage(r.ID).API >= r.DailyAPILimit {
		return nil, nil
	}
	s.count(r.ID, "api")
	q.Limit = 100
	items, err := s.Clients.Newznab().Search(ctx, ix, q)
	s.noteResult(r, err)
	return items, err
}

func candidates(fs []found) []decide.Candidate {
	out := make([]decide.Candidate, 0, len(fs))
	seen := map[string]bool{}
	for _, f := range fs {
		key := f.item.GUID
		if key == "" {
			key = f.indexer.ID + "|" + f.item.Title
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, decide.Candidate{
			GUID: key, IndexerID: f.indexer.ID, IndexerName: f.indexer.Name, IndexerPriority: f.indexer.Priority,
			Release: parse.Parse(f.item.Title), Size: f.item.Size, PublishedAt: f.item.PublishedAt, Grabs: f.item.Grabs,
			Password: f.item.Password,
		})
	}
	return out
}

// SearchResult summarizes an automatic search.
type SearchResult struct {
	Targets  int      `json:"targets"`
	Grabbed  []string `json:"grabbed"`
	NotFound []string `json:"not_found"`
	Problems []string `json:"problems"`
}

// Search searches for a title's wanted episodes (or the given ones) and grabs the best releases.
func (s *Service) Search(ctx context.Context, titleID string, episodeIDs []string, trigger string) (SearchResult, error) {
	var res SearchResult
	t, err := store.GetTitle(s.App.DB(), titleID)
	if err != nil {
		return res, err
	}
	if t.Match != "matched" {
		return res, invalid("match this title to TMDB before searching")
	}
	tgs, err := s.targets(t, episodeIDs, true)
	if err != nil {
		return res, err
	}
	if len(tgs) > 40 {
		tgs = tgs[:40] // a huge backlog is worked through by the daily missing search
	}
	res.Targets = len(tgs)
	for _, tg := range tgs {
		if ctx.Err() != nil {
			break
		}
		ok, problems := s.searchAndGrab(ctx, tg, trigger)
		res.Problems = append(res.Problems, problems...)
		if ok != "" {
			res.Grabbed = append(res.Grabbed, ok)
			continue
		}
		if tg.seasonPack {
			// No pack: try the episodes one by one (at most ten, to spare the indexers' limits).
			for i, e := range tg.eps {
				if i == 10 {
					break
				}
				single := target{title: t, eps: []store.Episode{e}, season: e.Season}
				if ok, p := s.searchAndGrab(ctx, single, trigger); ok != "" {
					res.Grabbed = append(res.Grabbed, ok)
				} else {
					res.NotFound = append(res.NotFound, single.label())
					res.Problems = append(res.Problems, p...)
				}
			}
			continue
		}
		res.NotFound = append(res.NotFound, tg.label())
	}
	stamp := store.Now()
	_ = store.Update(s.App.DB(), "titles", t.ID, dbx.Params{"searched_at": stamp})
	for _, tg := range tgs {
		for _, e := range tg.eps {
			_ = store.Update(s.App.DB(), "episodes", e.ID, dbx.Params{"searched_at": stamp})
		}
	}
	res.Problems = dedupe(res.Problems)
	return res, nil
}

// searchAndGrab searches one target and grabs the best accepted release; it returns the grabbed release's name.
func (s *Service) searchAndGrab(ctx context.Context, tg target, trigger string) (string, []string) {
	if s.triesExhausted(tg) {
		return "", []string{tg.label() + ": tried " + strconv.Itoa(s.maxTries()) + " releases this week; waiting for you"}
	}
	fs, problems := s.gather(ctx, tg)
	decisions := decide.Evaluate(s.profileFor(tg.title), s.want(tg), candidates(fs))
	byKey := index(fs)
	for _, d := range decisions {
		if !d.Accepted {
			break
		}
		f, ok := byKey[d.GUID]
		if !ok {
			continue
		}
		if _, err := s.Grab(ctx, tg.title.ID, tg.episodeIDs(), f.item, f.indexer, trigger); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", f.item.Title, err))
			continue
		}
		return f.item.Title, problems
	}
	return "", problems
}

func index(fs []found) map[string]found {
	m := map[string]found{}
	for _, f := range fs {
		key := f.item.GUID
		if key == "" {
			key = f.indexer.ID + "|" + f.item.Title
		}
		if _, ok := m[key]; !ok {
			m[key] = f
		}
	}
	return m
}

func (s *Service) maxTries() int { return s.Settings.Int("acquire.max_tries", 3) }

// triesExhausted reports whether this week's failed grabs for the target reached acquire.max_tries.
func (s *Service) triesExhausted(tg target) bool {
	since := store.Stamp(s.now().Add(-7 * 24 * time.Hour))
	var rows []string
	_ = s.App.DB().NewQuery(`SELECT IFNULL(episode_ids, '[]') FROM grabs WHERE title_id = {:t} AND state = 'failed' AND grabbed_at >= {:since}`).
		Bind(dbx.Params{"t": tg.title.ID, "since": since}).Column(&rows)
	if tg.title.Kind == "film" {
		return len(rows) >= s.maxTries()
	}
	want := map[string]bool{}
	for _, e := range tg.eps {
		want[e.ID] = true
	}
	n := 0
	for _, r := range rows {
		var ids []string
		store.Decode([]byte(r), &ids)
		for _, id := range ids {
			if want[id] {
				n++
				break
			}
		}
	}
	return n >= s.maxTries()
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// titleName is a title's name for the log, or its id when it is gone.
func (s *Service) titleName(id string) string {
	if t, err := store.GetTitle(s.App.DB(), id); err == nil {
		return t.Title
	}
	return id
}

// SearchInBackground starts Search for a title unless one runs; it is what "Search" in the app and the add hook use.
func (s *Service) SearchInBackground(titleID string, episodeIDs []string, trigger string) bool {
	return s.startSearch(titleID, func(ctx context.Context) {
		res, err := s.Search(ctx, titleID, episodeIDs, trigger)
		if err != nil {
			logbook.Warn(logbook.Indexers, fmt.Sprintf("The search for %s failed.", s.titleName(titleID)), "error", err, "trigger", trigger)
			return
		}
		if len(res.Problems) > 0 {
			logbook.Info(logbook.Indexers, fmt.Sprintf("The search for %s had problems: %s", s.titleName(titleID), strings.Join(res.Problems, " ")), "trigger", trigger)
		}
	})
}

// MissingSearch searches wanted titles that were not searched in the last day, at most limit targets, oldest first.
// A title with a file being replaced after a problem report counts as wanted, followed or not.
func (s *Service) MissingSearch(ctx context.Context, limit int) int {
	day := store.Stamp(s.now().Add(-24 * time.Hour))
	var ids []string
	_ = s.App.DB().NewQuery(`SELECT DISTINCT t.id FROM titles t
		LEFT JOIN episodes e ON e.title_id = t.id
		WHERE t.match = 'matched' AND t.searched_at < {:day} AND ((t.following = 1 AND (
			(t.kind = 'film' AND NOT EXISTS (SELECT 1 FROM files f WHERE f.title_id = t.id)) OR
			(e.following = 1 AND e.file_id = '' AND e.season > 0 AND e.air_date != '' AND e.air_date <= {:today})))
			OR EXISTS (SELECT 1 FROM problems p WHERE p.title_id = t.id AND p.state = 'replacing'))
		ORDER BY t.searched_at LIMIT {:limit}`).
		Bind(dbx.Params{"day": day, "today": s.today(), "limit": limit}).Column(&ids)
	n := 0
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		if res, err := s.Search(ctx, id, nil, "missing"); err == nil {
			n += res.Targets
		}
	}
	return n
}
