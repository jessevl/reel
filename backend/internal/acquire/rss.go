// @file rss.go
// @description The RSS sync: every acquire.rss_minutes each indexer's newest releases are read with one cheap call and matched against everything followed that is missing or below its cutoff. It is how new episodes are picked up within minutes of being posted, without a search per episode.
// Used by: internal/jobs.
//
// Releases are matched by the ids indexers attach (TVDB, IMDb, TMDB) first, then by title. For each episode or film
// the best accepted release across all indexers wins; nothing already downloading is grabbed again.
package acquire

import (
	"context"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/decide"
	"reel/internal/parse"
	"reel/internal/store"
)

type rssTitle struct {
	title  store.Title
	titles []string
}

// RSSSync reads the indexers' newest releases and grabs what is wanted. It returns how many it grabbed.
func (s *Service) RSSSync(ctx context.Context) (int, error) {
	if !s.rssMu.TryLock() {
		return 0, nil
	}
	defer s.rssMu.Unlock()
	if _, err := s.Clients.SAB(); err != nil {
		return 0, nil // nothing can be grabbed; spare the indexers
	}
	var titles []store.Title
	if err := s.App.DB().Select("*").From("titles").Where(dbx.HashExp{"following": true, "match": "matched"}).All(&titles); err != nil {
		return 0, err
	}
	if len(titles) == 0 {
		return 0, nil
	}
	byTVDB, byIMDB, byTMDB := map[int]*rssTitle{}, map[string]*rssTitle{}, map[int]*rssTitle{}
	var all []*rssTitle
	for _, t := range titles {
		rt := &rssTitle{title: t, titles: t.AliasList()}
		if len(rt.titles) == 0 {
			rt.titles = []string{t.Title}
		}
		all = append(all, rt)
		if t.TVDBID > 0 && t.Kind == "series" {
			byTVDB[t.TVDBID] = rt
		}
		if t.IMDBID != "" {
			byIMDB[t.Kind+t.IMDBID] = rt
		}
		if t.TMDBID > 0 {
			byTMDB[t.TMDBID] = rt
		}
	}
	rows, err := s.indexers(true)
	if err != nil {
		return 0, err
	}
	// Collect candidates per target key ("<titleID>|S04E03" or "<titleID>|film").
	type bucket struct {
		tg    target
		found []found
	}
	buckets := map[string]*bucket{}
	for _, r := range rows {
		if ctx.Err() != nil {
			break
		}
		ix := s.client(r)
		cats := append(append([]int{}, ix.SeriesCats...), ix.FilmCats...)
		s.count(r.ID, "api")
		items, err := s.Clients.Newznab().Recent(ctx, ix, cats, 100)
		s.noteResult(r, err)
		if err != nil {
			continue
		}
		_ = store.Update(s.App.DB(), "indexers", r.ID, dbx.Params{"rss_seen_at": store.Now()})
		for _, it := range items {
			rel := parse.Parse(it.Title)
			var rt *rssTitle
			switch {
			case it.TVDBID > 0 && byTVDB[it.TVDBID] != nil:
				rt = byTVDB[it.TVDBID]
			case it.IMDBID != "" && (byIMDB["series"+it.IMDBID] != nil || byIMDB["film"+it.IMDBID] != nil):
				if rel.Season >= 0 || rel.AirDate != "" {
					rt = byIMDB["series"+it.IMDBID]
				} else {
					rt = byIMDB["film"+it.IMDBID]
				}
			default:
				if rel.Title == "" {
					continue
				}
				for _, cand := range all {
					isSeries := rel.Season >= 0 || rel.AirDate != ""
					if (cand.title.Kind == "series") != isSeries {
						continue
					}
					if parse.TitleMatches(rel.Title, cand.titles...) {
						rt = cand
						break
					}
				}
			}
			if rt == nil {
				continue
			}
			tg, ok := s.rssTarget(rt.title, rel)
			if !ok {
				continue
			}
			key := rt.title.ID + "|" + tg.label()
			b := buckets[key]
			if b == nil {
				b = &bucket{tg: tg}
				buckets[key] = b
			}
			b.found = append(b.found, found{item: it, indexer: r})
		}
	}
	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	grabbed := 0
	busyEps, busyFilms := s.grabbing()
	for _, k := range keys {
		b := buckets[k]
		if busy(b.tg, busyEps, busyFilms) || s.triesExhausted(b.tg) {
			continue
		}
		decisions := decide.Evaluate(s.profileFor(b.tg.title), s.want(b.tg), candidates(b.found))
		byKey := index(b.found)
		for _, d := range decisions {
			if !d.Accepted {
				break
			}
			f := byKey[d.GUID]
			if _, err := s.Grab(ctx, b.tg.title.ID, b.tg.episodeIDs(), f.item, f.indexer, "rss"); err == nil {
				grabbed++
				for _, e := range b.tg.eps {
					busyEps[e.ID] = true
				}
				busyFilms[b.tg.title.ID] = b.tg.title.Kind == "film"
				break
			}
		}
	}
	return grabbed, nil
}

func busy(tg target, eps map[string]bool, films map[string]bool) bool {
	if tg.title.Kind == "film" {
		return films[tg.title.ID]
	}
	for _, e := range tg.eps {
		if eps[e.ID] {
			return true
		}
	}
	return false
}

// rssTarget turns a release of a followed title into a target when the episodes (or film) in it are wanted: missing
// and aired, or below the cutoff.
func (s *Service) rssTarget(t store.Title, rel parse.Release) (target, bool) {
	profile := s.profileFor(t)
	if t.Kind == "film" {
		f, err := store.FilmFile(s.App.DB(), t.ID)
		if err == store.ErrNotFound {
			return target{title: t, season: -1}, true
		}
		if err == nil && len(s.replacing(t.ID)) > 0 {
			return target{title: t, season: -1}, true
		}
		if err != nil || !profile.Upgrades {
			return target{}, false
		}
		q, ok := parse.QualityByName(f.Quality)
		if !ok || profile.MeetsCutoff(q) {
			return target{}, false
		}
		return target{title: t, season: -1, current: &q, currentRev: f.Revision}, true
	}
	all, err := store.Episodes(s.App.DB(), t.ID)
	if err != nil {
		return target{}, false
	}
	today := s.today()
	var eps []store.Episode
	switch {
	case rel.AirDate != "":
		for _, e := range all {
			if e.AirDate == rel.AirDate {
				eps = append(eps, e)
			}
		}
	case rel.Season >= 0 && len(rel.Episodes) > 0:
		want := map[int]bool{}
		for _, n := range rel.Episodes {
			want[n] = true
		}
		for _, e := range all {
			if e.Season == rel.Season && want[e.Number] {
				eps = append(eps, e)
			}
		}
	case rel.Season > 0 && rel.FullSeason:
		var missing, aired int
		for _, e := range all {
			if e.Season != rel.Season {
				continue
			}
			if !e.Aired(today) {
				return target{}, false // a pack of a season still airing is incomplete
			}
			aired++
			if e.Following && e.FileID == "" {
				eps = append(eps, e)
				missing++
			}
		}
		if missing < 2 || missing*2 < aired {
			return target{}, false
		}
		return target{title: t, eps: eps, season: rel.Season, seasonPack: true}, true
	default:
		return target{}, false
	}
	if len(eps) == 0 {
		return target{}, false
	}
	var current *parse.Quality
	rev := 0
	repl := s.replacing(t.ID)
	for _, e := range eps {
		if !e.Following || !e.Aired(today) {
			return target{}, false
		}
		if e.FileID == "" || repl[e.FileID] {
			continue
		}
		if !profile.Upgrades {
			return target{}, false
		}
		f, err := store.GetFile(s.App.DB(), e.FileID)
		if err != nil {
			continue
		}
		q, ok := parse.QualityByName(f.Quality)
		if !ok || profile.MeetsCutoff(q) {
			return target{}, false
		}
		if current == nil || q.Rank < current.Rank {
			cq := q
			current, rev = &cq, f.Revision
		}
	}
	return target{title: t, eps: eps, season: eps[0].Season, current: current, currentRev: rev}, true
}
