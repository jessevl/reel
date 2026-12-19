// @file search.go
// @description Looking for subtitles: asking every site that is on (at once), scoring what they offer, taking the
// best one above the pass mark by itself, looking for a better one for 7 days, and saving a subtitle beside the
// video (the one it replaces goes to the replaced folder). Also the job's pass over files that are due, and
// "Search all now".
// Used by: routes.go, internal/play (the job, through Pass), internal/server (a file that arrived).
//
// Rules: a subtitle a person chose is never replaced by Reel; one Reel took is replaced only by one that scores
// clearly more (10 points) and is above the pass mark. OpenSubtitles' daily download limit stops it for the rest of
// the day; the other sites carry on.
package subtitles

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/logbook"
	"reel/internal/naming"
	"reel/internal/opensubs"
	"reel/internal/store"
	"reel/internal/stream"
	"reel/internal/subsites"
	"reel/internal/subtext"
)

// SiteProblem is a site that did not answer a search.
type SiteProblem struct {
	Site    string `json:"site"`
	Message string `json:"message"`
}

// gather asks every site that is on for subtitles in langs, scores them and answers them best first, with the
// number of sites that answered and the problems of those that did not.
func (s *Service) gather(ctx context.Context, fc *fileCtx, langs []string) ([]Scored, int, []SiteProblem) {
	type result struct {
		site  string
		cands []Candidate
		err   error
	}
	var jobs []func() result
	if s.enabled("opensubtitles") && !s.limited("opensubtitles") {
		if client, err := s.Clients.OpenSubtitles(); err == nil {
			jobs = append(jobs, func() result {
				c, err := s.searchOpenSubs(ctx, client, fc, langs)
				return result{"opensubtitles", c, err}
			})
		}
	}
	q := subsites.Query{Kind: fc.kind(), Title: fc.searchTitle(), Year: fc.title.Year, IMDBID: fc.title.IMDBID, TMDBID: fc.title.TMDBID,
		TVDBID: fc.title.TVDBID, Languages: langs}
	if fc.episode != nil {
		q.Season, q.Episode = fc.episode.Season, fc.episode.Number
	}
	if s.enabled("podnapisi") {
		jobs = append(jobs, func() result {
			c, err := s.Clients.Podnapisi().Search(ctx, q)
			return result{"podnapisi", fromSite(c), err}
		})
	}
	if s.enabled("gestdown") && fc.kind() == "episode" {
		jobs = append(jobs, func() result {
			c, err := s.Clients.Gestdown().Search(ctx, q)
			return result{"gestdown", fromSite(c), err}
		})
	}
	results := make([]result, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = j()
		}()
	}
	wg.Wait()

	pass := s.passMark(fc.kind())
	var out []Scored
	var problems []SiteProblem
	answered := 0
	for _, r := range results {
		if r.err != nil && ctx.Err() == nil {
			s.note(r.site, errKind(r.err))
			problems = append(problems, SiteProblem{Site: r.site, Message: siteMessage(r.site, r.err)})
			s.Log.Debug("subtitle site failed", "site", r.site, "error", r.err)
			if s.firstSiteMessage(r.site, siteMessage(r.site, r.err)) {
				logbook.Warn(logbook.Subtitles, siteMessage(r.site, r.err), "site", r.site, "error", r.err)
			}
		} else if r.err == nil {
			s.note(r.site, "")
		}
		if r.err == nil || len(r.cands) > 0 {
			answered++
		}
		for _, c := range r.cands {
			out = append(out, Score(fc.video, c, pass))
		}
	}
	rank(out)
	return out, answered, problems
}

// rank sorts best first: not refused, score, hash match, without hearing-impaired cues, downloads, site.
func rank(list []Scored) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Refused != b.Refused {
			return !a.Refused
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.HashMatch != b.HashMatch {
			return a.HashMatch
		}
		if a.HearingImpaired != b.HearingImpaired {
			return !a.HearingImpaired
		}
		return a.Downloads > b.Downloads
	})
}

func (s *Service) searchOpenSubs(ctx context.Context, client *opensubs.Client, fc *fileCtx, langs []string) ([]Candidate, error) {
	q := opensubs.Query{Languages: langs, IMDBID: fc.title.IMDBID}
	if fh, err := os.Open(fc.file.Path); err == nil {
		if st, err := fh.Stat(); err == nil {
			if h, err := opensubs.Hash(fh, st.Size()); err == nil {
				q.MovieHash = h
			}
		}
		fh.Close()
	}
	if fc.episode != nil {
		q.Type, q.ParentTMDBID, q.Season, q.Episode, q.IMDBID = "episode", fc.title.TMDBID, fc.episode.Season, fc.episode.Number, ""
	} else {
		q.Type, q.TMDBID = "movie", fc.title.TMDBID
	}
	found, err := client.Search(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]Candidate, 0, len(found))
	for _, f := range found {
		var rel []string
		if f.Release != "" {
			rel = append(rel, f.Release)
		}
		if f.FileName != "" {
			rel = append(rel, stripExt(f.FileName))
		}
		show := f.Release
		if show == "" {
			show = f.FileName
		}
		out = append(out, Candidate{Site: "opensubtitles", ID: strconv.Itoa(f.FileID), Language: f.Language, Release: show, Releases: rel,
			MatchedByID: true, HashMatch: f.HashMatch, HearingImpaired: f.HearingImpaired, Forced: f.Foreign,
			Machine: f.MachineTranslated || f.AITranslated, FPS: f.FPS, Downloads: f.Downloads, FileName: f.FileName})
	}
	return out, nil
}

func fromSite(list []subsites.Candidate) []Candidate {
	out := make([]Candidate, 0, len(list))
	for _, c := range list {
		show := ""
		if len(c.Releases) > 0 {
			show = c.Releases[0]
		} else if c.Title != "" {
			show = c.Title
		}
		out = append(out, Candidate{Site: c.Site, ID: c.ID, Language: c.Language, Release: show, Releases: c.Releases, Title: c.Title,
			Year: c.Year, Season: c.Season, Episode: c.Episode, MatchedByID: c.MatchedByID, HearingImpaired: c.HearingImpaired,
			Forced: c.Forced, FPS: c.FPS, Corrected: c.Corrected, Trusted: c.Trusted, Downloads: c.Downloads, Link: c.Link})
	}
	return out
}

func errKind(err error) string {
	switch {
	case errors.Is(err, opensubs.ErrAuth):
		return "refused"
	case errors.Is(err, opensubs.ErrQuota):
		return "limit"
	}
	var se *opensubs.StatusError
	if errors.As(err, &se) {
		if se.Status == 429 {
			return "refused"
		}
		return "down"
	}
	switch k := subsites.KindOf(err); k {
	case subsites.KindRefused:
		return "refused"
	case subsites.KindUnreadable:
		return "unreadable"
	}
	return "down"
}

func siteMessage(site string, err error) string {
	name := siteName(site)
	switch errKind(err) {
	case "refused":
		if site == "opensubtitles" {
			return "OpenSubtitles refused the key or account. Check them in Settings › Subtitles."
		}
		return name + " refused Reel's calls for now."
	case "limit":
		return "OpenSubtitles' daily download limit is reached. It resets tomorrow."
	case "unreadable":
		return name + " answered in a way Reel cannot read."
	}
	return name + " did not answer."
}

// Downloading and saving ------------------------------------------------------------------------------------------

// fetch downloads a candidate and answers its text (UTF-8) and format.
func (s *Service) fetch(ctx context.Context, c Candidate) (string, string, error) {
	var data []byte
	var err error
	name := c.FileName
	switch c.Site {
	case "opensubtitles":
		client, cerr := s.Clients.OpenSubtitles()
		if cerr != nil {
			return "", "", cerr
		}
		id, _ := strconv.Atoi(c.ID)
		var d opensubs.Download
		d, data, err = client.Download(ctx, id)
		if d.FileName != "" {
			name = d.FileName
		}
	case "podnapisi":
		data, err = s.Clients.Podnapisi().Download(ctx, subsites.Candidate{ID: c.ID, Link: c.Link})
	case "gestdown":
		data, err = s.Clients.Gestdown().Download(ctx, subsites.Candidate{ID: c.ID, Link: c.Link})
		if name == "" {
			name = "subtitle.srt"
		}
	default:
		return "", "", fmt.Errorf("unknown subtitle site %q", c.Site)
	}
	if err != nil {
		s.note(c.Site, errKind(err))
		return "", "", err
	}
	entries, err := subtext.Unpack(data, name)
	if err != nil {
		return "", "", err
	}
	e := pickEntry(entries, c)
	text, err := subtext.Clean(e.Data, e.Format)
	if err != nil {
		return "", "", err
	}
	return text, e.Format, nil
}

// pickEntry chooses from a zip: an SRT over other formats, then the entry whose name is closest to the release.
func pickEntry(entries []subtext.Entry, c Candidate) subtext.Entry {
	best, bestKey := entries[0], -1
	for _, e := range entries {
		key := 0
		if e.Format == subtext.SRT {
			key += 10
		}
		for _, r := range c.Releases {
			if subsites.SameName(stripExt(e.Name), r) {
				key += 5
			}
		}
		if key > bestKey {
			best, bestKey = e, key
		}
	}
	return best
}

// save writes text beside the video as the subtitle for lang, moving any full subtitle in that language aside
// first, and updates the row. have is "fetched" (Reel took it) or "chosen" (a person did).
func (s *Service) save(fc *fileCtx, row Row, sc Scored, text, format, have string) (Row, error) {
	f := fc.file
	target := naming.SidecarSubtitle(f.Path, row.Lang, false, sc.HearingImpaired, "."+format)
	if !s.inLibrary(target) {
		return row, fmt.Errorf("%s is outside the library folders", target)
	}
	for _, old := range f.SidecarList() {
		if old.Language == row.Lang && !old.Forced && s.inLibrary(old.Path) {
			if _, err := s.Library.MoveAside(kindOf(fc.title.Kind), old.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return row, fmt.Errorf("move the old subtitle aside: %w", err)
			}
		}
	}
	if _, err := os.Stat(target); err == nil {
		if _, err := s.Library.MoveAside(kindOf(fc.title.Kind), target); err != nil {
			return row, fmt.Errorf("move the old subtitle aside: %w", err)
		}
	}
	if err := naming.WriteFileAtomic(target, []byte(text), 0o664); err != nil {
		return row, err
	}
	subs, err := s.Library.RefreshSidecars(f.ID)
	if err == nil {
		source := sc.Site
		if have == "chosen" {
			source = "chosen"
		}
		for i := range subs {
			if subs[i].Path == target {
				subs[i].Source = source
			}
		}
		_ = store.Update(s.App.DB(), "files", f.ID, dbx.Params{"subtitles": store.JSON(subs)})
	}
	now := s.now()
	row.State, row.Have, row.Score, row.Best = "ok", have, sc.Score, max(row.Best, sc.Score)
	row.Site, row.SiteID, row.Path, row.TakenAt = sc.Site, sc.ID, target, store.Stamp(now)
	row.Reason = fmt.Sprintf("%s · %d: %s", siteName(sc.Site), sc.Score, firstSentence(sc.Reason))
	if have == "fetched" && sc.Score < 100 {
		row.BetterUntil = store.Stamp(now.Add(BetterWindow))
	} else {
		row.BetterUntil = ""
	}
	row.NextAt = next(row, store.ParseStamp(f.AddedAt), now)
	if err := s.saveRow(row); err != nil {
		return row, err
	}
	verb := "added"
	if have == "chosen" {
		verb = "chosen"
	}
	logbook.Info(logbook.Subtitles, fmt.Sprintf("%s subtitles %s for %s from %s (score %d).", langName(row.Lang), verb, fc.label(), siteName(sc.Site), sc.Score), "file", f.Path)
	_ = store.Record(s.App.DB(), fc.title.ID, s.episodeIDs(fc), "subtitles",
		fmt.Sprintf("%s subtitles %s for %s (%s, %d)", langName(row.Lang), verb, fc.label(), siteName(sc.Site), sc.Score),
		map[string]any{"file": f.ID, "lang": row.Lang, "site": sc.Site, "score": sc.Score})
	// The file changed on disk: read it again for the next save.
	if nf, err := store.GetFile(s.App.DB(), f.ID); err == nil {
		fc.file = nf
	}
	return row, nil
}

func (s *Service) episodeIDs(fc *fileCtx) []string {
	if fc.episode == nil {
		return nil
	}
	return []string{fc.episode.ID}
}

func kindOf(titleKind string) string {
	if titleKind == "film" {
		return "film"
	}
	return "series"
}

func firstSentence(r string) string {
	if i := strings.Index(r, ". "); i >= 0 {
		return r[:i+1]
	}
	return r
}

// Searching -------------------------------------------------------------------------------------------------------

// Result is what one search of a file did.
type Result struct {
	Added    []string      `json:"added"`    // languages saved
	Replaced []string      `json:"replaced"` // languages replaced by a better subtitle
	Rows     []Row         `json:"rows"`
	Problems []SiteProblem `json:"problems"`
}

// SearchFile searches a file's wanted languages that are missing, below the pass mark, or may still improve, and
// takes the best above the pass mark. due limits it to rows whose next search has come (the job); a person's
// search takes all of them.
func (s *Service) SearchFile(ctx context.Context, fileID string, due bool) (Result, error) {
	res := Result{Added: []string{}, Replaced: []string{}, Problems: []SiteProblem{}}
	fc, err := s.load(fileID)
	if err != nil {
		return res, err
	}
	rows, err := s.sync(fc)
	if err != nil {
		return res, err
	}
	now := s.now()
	_ = store.Update(s.App.DB(), "files", fc.file.ID, dbx.Params{"subs_searched_at": store.Stamp(now)})
	var targets []int
	var langs []string
	for i, r := range rows {
		improvable := r.State == "ok" && r.Have == "fetched" && r.Score < 100 && now.Before(store.ParseStamp(r.BetterUntil))
		if r.State == "ok" && !improvable {
			continue
		}
		if due && r.NextAt != "" && store.ParseStamp(r.NextAt).After(now) {
			continue
		}
		targets = append(targets, i)
		langs = append(langs, r.Lang)
	}
	res.Rows = rows
	if len(targets) == 0 {
		return res, nil
	}
	cands, answered, problems := s.gather(ctx, fc, langs)
	res.Problems = problems
	if answered == 0 && len(problems) == 0 {
		return res, ErrNoSite
	}
	pass := s.passMark(fc.kind())
	arrived := store.ParseStamp(fc.file.AddedAt)
	for _, i := range targets {
		r := rows[i]
		var best *Scored
		var top int
		for j := range cands {
			c := &cands[j]
			if c.Language != r.Lang || c.Refused {
				continue
			}
			if best == nil {
				best, top = c, c.Score
			}
		}
		s.remember(fc.file.ID, r.Lang, cands)
		r.SearchedAt, r.Sites = store.Stamp(now), answered
		switch {
		case r.State != "ok" && best != nil && best.Score >= pass:
			if nr, ok := s.take(ctx, fc, r, *best, "fetched"); ok {
				rows[i] = nr
				res.Added = append(res.Added, r.Lang)
				continue
			}
		case r.State == "ok" && best != nil && best.Score >= pass && clearlyBetter(*best, r.Score):
			if nr, ok := s.take(ctx, fc, r, *best, "fetched"); ok {
				rows[i] = nr
				res.Replaced = append(res.Replaced, r.Lang)
				continue
			}
		}
		if r.State != "ok" {
			r.Best = top
			switch {
			case best != nil:
				r.State = "below"
				r.Reason = fmt.Sprintf("Best was %d on %s: %s", best.Score, siteName(best.Site), firstSentence(best.Reason))
			case answered == 0:
				r.State, r.Reason = "missing", "No site answered."
			default:
				r.State, r.Reason = "missing", "Nothing on any site yet."
			}
		}
		r.NextAt = next(r, arrived, now)
		_ = s.saveRow(r)
		rows[i] = r
	}
	res.Rows = rows
	return res, nil
}

// take downloads and saves a candidate; a failure leaves the row as it was (the next search tries again).
func (s *Service) take(ctx context.Context, fc *fileCtx, r Row, c Scored, have string) (Row, bool) {
	text, format, err := s.fetch(ctx, c.Candidate)
	if err != nil {
		s.Log.Debug("subtitle download failed", "file", fc.file.ID, "site", c.Site, "error", err)
		logbook.Warn(logbook.Subtitles, fmt.Sprintf("Could not download the %s subtitles for %s from %s.", langName(r.Lang), fc.label(), siteName(c.Site)), "error", err)
		return r, false
	}
	nr, err := s.save(fc, r, c, text, format, have)
	if err != nil {
		s.Log.Warn("subtitle not saved", "file", fc.file.ID, "error", err)
		return r, false
	}
	return nr, true
}

// clearlyBetter: a subtitle replaces one Reel took when it scores 10 more, or is a hash match where that was not.
func clearlyBetter(c Scored, old int) bool {
	return c.Score >= old+clearlyBy || (c.HashMatch && old < 95)
}

func (s *Service) remember(fileID, lang string, list []Scored) {
	var mine []Scored
	for _, c := range list {
		if c.Language == lang {
			mine = append(mine, c)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.cache {
		if s.now().Sub(v.at) > 30*time.Minute {
			delete(s.cache, k)
		}
	}
	s.cache[fileID+":"+lang] = cached{at: s.now(), list: mine}
}

func (s *Service) recall(fileID, lang, site, id string) (Scored, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.cache[fileID+":"+lang].list {
		if c.Site == site && c.ID == id {
			return c, true
		}
	}
	return Scored{}, false
}

// Candidates lists every subtitle the sites offer for one file in lang, scored, best first.
func (s *Service) Candidates(ctx context.Context, fileID, lang string) (*fileCtx, []Scored, int, []SiteProblem, error) {
	fc, err := s.load(fileID)
	if err != nil {
		return nil, nil, 0, nil, err
	}
	if _, err := s.sync(fc); err != nil {
		return nil, nil, 0, nil, err
	}
	cands, answered, problems := s.gather(ctx, fc, []string{lang})
	if answered == 0 && len(problems) == 0 {
		return fc, nil, 0, nil, ErrNoSite
	}
	var mine []Scored
	for _, c := range cands {
		if c.Language == lang {
			mine = append(mine, c)
		}
	}
	s.remember(fileID, lang, mine)
	return fc, mine, answered, problems, nil
}

// Use saves the subtitle a person chose, whatever its score (the pass mark only guards what Reel does alone).
// Reel never replaces it by itself.
func (s *Service) Use(ctx context.Context, fileID, site, id, lang string) (Row, error) {
	fc, err := s.load(fileID)
	if err != nil {
		return Row{}, err
	}
	rows, err := s.sync(fc)
	if err != nil {
		return Row{}, err
	}
	var row *Row
	for i := range rows {
		if rows[i].Lang == lang {
			row = &rows[i]
		}
	}
	if row == nil {
		// A language outside the household's list: keep a row for it anyway, so the choice is remembered.
		r := Row{FileID: fc.file.ID, TitleID: fc.title.ID, Lang: lang, State: "missing"}
		idv, err := store.Insert(s.App.DB(), "subtitle_wants", rowParams(r))
		if err != nil {
			return Row{}, err
		}
		r.ID = idv
		row = &r
	}
	sc, ok := s.recall(fileID, lang, site, id)
	if !ok {
		// Not from a list shown in the last half hour: fetch it by its id; its score is unknown.
		sc = Scored{Candidate: Candidate{Site: site, ID: id, Language: lang}, Reason: "Chosen by hand."}
	}
	text, format, err := s.fetch(ctx, sc.Candidate)
	if err != nil {
		return *row, err
	}
	nr, err := s.save(fc, *row, sc, text, format, "chosen")
	if err != nil {
		return nr, err
	}
	s.fixed(fileID)
	return nr, nil
}

// Preview downloads a candidate and answers it as WebVTT text, for playing the file with it before choosing, and
// the end of its label ("(Podnapisi, preview)").
func (s *Service) Preview(ctx context.Context, fileID, site, id, lang string) ([]byte, string, error) {
	if _, err := store.GetFile(s.App.DB(), fileID); err != nil {
		return nil, "", err
	}
	sc, ok := s.recall(fileID, lang, site, id)
	if !ok {
		sc = Scored{Candidate: Candidate{Site: site, ID: id, Language: lang}}
	}
	text, format, err := s.fetch(ctx, sc.Candidate)
	if err != nil {
		return nil, "", err
	}
	vtt, err := toVTT(text, format)
	label := fmt.Sprintf("(%s, preview)", siteName(site)) // the player puts the language name before it
	return vtt, label, err
}

// Pass is the job: files never searched (newest first), then rows whose next search has come, at most limit files.
// It also makes rows for files that have none yet, so the missing list covers the whole library.
func (s *Service) Pass(ctx context.Context, limit int) int {
	s.Backfill(200)
	if !s.Settings.Bool("subtitles.enabled", true) {
		return 0
	}
	var ids []string
	_ = s.App.DB().NewQuery(`SELECT id FROM files WHERE subs_searched_at = '' AND probed_at != '' ORDER BY added_at DESC LIMIT {:l}`).
		Bind(dbx.Params{"l": limit}).Column(&ids)
	if room := limit - len(ids); room > 0 {
		var due []string
		_ = s.App.DB().NewQuery(`SELECT file_id FROM subtitle_wants WHERE next_at != '' AND next_at <= {:now} GROUP BY file_id ORDER BY MIN(next_at) LIMIT {:l}`).
			Bind(dbx.Params{"now": store.Stamp(s.now()), "l": room}).Column(&due)
		ids = append(ids, due...)
	}
	n := 0
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		res, err := s.SearchFile(ctx, id, true)
		if errors.Is(err, ErrNoSite) {
			break
		}
		n += len(res.Added) + len(res.Replaced)
	}
	return n
}

// Backfill makes rows for up to limit files that have none (no network).
func (s *Service) Backfill(limit int) {
	langs := s.Settings.Strings("subtitles.languages", []string{"en"})
	if len(langs) == 0 {
		return
	}
	// A file whose only wanted language is the one people hear wants nothing and never gets a row: leave it out, or
	// every call would look at it again.
	only := ""
	if len(langs) == 1 {
		only = langs[0]
	}
	var ids []string
	_ = s.App.DB().NewQuery(`SELECT f.id FROM files f JOIN titles t ON t.id = f.title_id
		WHERE f.id NOT IN (SELECT file_id FROM subtitle_wants) AND ({:only} = '' OR t.original_language != {:only})
		ORDER BY f.added_at DESC LIMIT {:l}`).
		Bind(dbx.Params{"l": limit, "only": only}).Column(&ids)
	for _, id := range ids {
		if fc, err := s.load(id); err == nil {
			_, _ = s.sync(fc)
		}
	}
}

// SearchAll searches every file with a language missing or below the pass mark, in the background, unless one
// runs already. It answers how many files it will search.
func (s *Service) SearchAll() (int, bool) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return 0, false
	}
	s.running = true
	s.mu.Unlock()
	s.Backfill(1000)
	var ids []string
	_ = s.App.DB().NewQuery(`SELECT file_id FROM subtitle_wants WHERE state != 'ok' GROUP BY file_id ORDER BY MAX(searched_at) LIMIT 500`).Column(&ids)
	go func() {
		defer func() {
			s.mu.Lock()
			s.running = false
			s.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()
		for _, id := range ids {
			if _, err := s.SearchFile(ctx, id, false); errors.Is(err, ErrNoSite) || ctx.Err() != nil {
				return
			}
		}
	}()
	return len(ids), true
}

// Searching reports whether a "Search all now" runs.
func (s *Service) Searching() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// OnArrived searches a file that just came into the library (wire it to library.OnImported).
func (s *Service) OnArrived(fileID string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if !s.Settings.Bool("subtitles.enabled", true) {
			if fc, err := s.load(fileID); err == nil {
				_, _ = s.sync(fc)
			}
			return
		}
		if _, err := s.SearchFile(ctx, fileID, false); err != nil && !errors.Is(err, ErrNoSite) {
			s.Log.Debug("subtitles after import", "file", fileID, "error", err)
		}
	}()
}

// toVTT turns subtitle text into WebVTT for the player.
func toVTT(text, format string) ([]byte, error) {
	switch format {
	case subtext.VTT:
		return []byte(text), nil
	case subtext.ASS, subtext.SSA:
		return stream.ASSToVTT([]byte(text))
	}
	return stream.SRTToVTT([]byte(text))
}

var (
	siteLogMu   sync.Mutex
	siteLogLast = map[string]struct {
		msg string
		at  time.Time
	}{}
)

// firstSiteMessage reports whether a site's failure is new: a different message, or the same one over an hour ago,
// so a site that is down fills the log with one line an hour, not one a search.
func (s *Service) firstSiteMessage(site, msg string) bool {
	siteLogMu.Lock()
	defer siteLogMu.Unlock()
	last, ok := siteLogLast[site]
	if ok && last.msg == msg && time.Since(last.at) < time.Hour {
		return false
	}
	siteLogLast[site] = struct {
		msg string
		at  time.Time
	}{msg, time.Now()}
	return true
}
