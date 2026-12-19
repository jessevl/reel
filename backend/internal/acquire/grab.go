// @file grab.go
// @description Grabbing a release: fetch the NZB from the indexer (counted against its grab limit), hand it to SABnzbd in Reel's category, and record the grab. Also the in-memory cache of interactive search results, so the app can grab one by key without sending the NZB link (which holds the indexer's key) to the browser.
// Used by: search.go, rss.go, routes.go.
package acquire

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/decide"
	"reel/internal/logbook"
	"reel/internal/newznab"
	"reel/internal/parse"
	"reel/internal/sabnzbd"
	"reel/internal/store"
)

// Grab sends a release to SABnzbd and records it. trigger says why: search, rss, missing, manual, retry.
func (s *Service) Grab(ctx context.Context, titleID string, episodeIDs []string, item newznab.Item, ix IndexerRow, trigger string) (string, error) {
	t, err := store.GetTitle(s.App.DB(), titleID)
	if err != nil {
		return "", err
	}
	if ix.DailyGrabLimit > 0 && s.usage(ix.ID).Grabs >= ix.DailyGrabLimit {
		return "", fmt.Errorf("%s reached its daily download limit", ix.Name)
	}
	sab, err := s.Clients.SAB()
	if err != nil {
		return "", err
	}
	nzb, _, err := s.Clients.Newznab().FetchNZB(ctx, item.Link)
	s.count(ix.ID, "grabs")
	if err != nil {
		s.noteResult(ix, err)
		if !newznab.IsLimit(err) && !newznab.IsAuth(err) {
			s.Blocklist(titleID, item.GUID, item.Title, ix.Name, "The indexer did not hand out a valid NZB.")
		}
		return "", fmt.Errorf("fetch the NZB from %s: %s", ix.Name, indexerMessage(err))
	}
	category := s.Settings.String("sabnzbd.category_series")
	if t.Kind == "film" {
		category = s.Settings.String("sabnzbd.category_films")
	}
	_ = sab.EnsureCategory(ctx, category)
	ids, err := sab.AddFile(ctx, nzb, item.Title, category, sabnzbd.PriorityDefault)
	if err != nil {
		return "", fmt.Errorf("SABnzbd refused the download: %w", err)
	}
	if len(ids) == 0 {
		return "", fmt.Errorf("SABnzbd accepted the download but gave no id")
	}
	if episodeIDs == nil {
		episodeIDs = []string{}
	}
	r := parse.Parse(item.Title)
	id, err := store.Insert(s.App.DB(), "grabs", dbx.Params{
		"title_id": titleID, "episode_ids": store.JSON(episodeIDs), "release_name": item.Title, "guid": item.GUID,
		"release": store.JSON(item), "indexer_id": ix.ID, "indexer_name": ix.Name, "nzo_id": ids[0], "state": "queued",
		"size": item.Size, "trigger": trigger, "grabbed_at": store.Now(), "quality": r.Quality.Name,
	})
	if err != nil {
		return "", err
	}
	_ = store.Record(s.App.DB(), titleID, episodeIDs, "grabbed",
		fmt.Sprintf("%s sent to SABnzbd from %s", item.Title, ix.Name),
		map[string]any{"release": item.Title, "indexer": ix.Name, "size": item.Size, "quality": r.Quality.Name, "trigger": trigger})
	logbook.Info(logbook.Downloads, fmt.Sprintf("Grabbed %s for %s from %s.", item.Title, t.Title, ix.Name),
		"quality", r.Quality.Name, "size_bytes", item.Size, "trigger", trigger)
	return id, nil
}

// cachedRelease is an interactive search result kept for a later grab.
type cachedRelease struct {
	item       newznab.Item
	indexerID  string
	titleID    string
	episodeIDs []string
	expires    time.Time
}

type releaseCache struct {
	mu    sync.Mutex
	items map[string]cachedRelease
}

func (c *releaseCache) put(r cachedRelease) string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	key := hex.EncodeToString(b)
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for k, v := range c.items {
		if now.After(v.expires) {
			delete(c.items, k)
		}
	}
	r.expires = now.Add(45 * time.Minute)
	c.items[key] = r
	return key
}

func (c *releaseCache) get(key string) (cachedRelease, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.items[key]
	if !ok || time.Now().After(r.expires) {
		return cachedRelease{}, false
	}
	return r, true
}

// ReleaseView is a release in the interactive search panel.
type ReleaseView struct {
	Key       string   `json:"key"`
	Name      string   `json:"name"`
	Indexer   string   `json:"indexer"`
	Size      int64    `json:"size"`
	AgeHours  float64  `json:"age_hours"`
	Quality   string   `json:"quality"`
	Languages []string `json:"languages"`
	Group     string   `json:"group"`
	Grabs     int      `json:"grabs"`
	Score     int      `json:"score"`
	Accepted  bool     `json:"accepted"`
	// Held: no size or posting date yet, so Reel does not take it on its own; a person still may.
	Held   bool   `json:"held"`
	Reason string `json:"reason"`
	Info   string `json:"info_url"`
}

// Releases searches for a title's episodes (or film) and returns every release with its decision.
func (s *Service) Releases(ctx context.Context, titleID string, episodeIDs []string, season int) ([]ReleaseView, []string, error) {
	t, err := store.GetTitle(s.App.DB(), titleID)
	if err != nil {
		return nil, nil, err
	}
	tg := target{title: t, season: -1}
	if t.Kind == "series" {
		eps, err := store.Episodes(s.App.DB(), titleID)
		if err != nil {
			return nil, nil, err
		}
		only := map[string]bool{}
		for _, id := range episodeIDs {
			only[id] = true
		}
		for _, e := range eps {
			if (len(only) > 0 && only[e.ID]) || (len(only) == 0 && e.Season == season) {
				tg.eps = append(tg.eps, e)
			}
		}
		if len(tg.eps) == 0 {
			return nil, nil, invalid("choose an episode or a season")
		}
		tg.season = tg.eps[0].Season
		tg.seasonPack = len(only) == 0
		// An episode that has a file is searched as an upgrade of it.
		if len(tg.eps) == 1 && tg.eps[0].FileID != "" {
			if f, err := store.GetFile(s.App.DB(), tg.eps[0].FileID); err == nil {
				if q, ok := parse.QualityByName(f.Quality); ok {
					tg.current, tg.currentRev = &q, f.Revision
				}
			}
		}
	} else if f, err := store.FilmFile(s.App.DB(), titleID); err == nil {
		if q, ok := parse.QualityByName(f.Quality); ok {
			tg.current, tg.currentRev = &q, f.Revision
		}
	}
	fs, problems := s.gather(ctx, tg)
	byKey := index(fs)
	profile := s.profileFor(t)
	want := s.want(tg)
	if tg.current != nil {
		// In the panel a person may take a release that is not an upgrade; show it as accepted when the profile
		// allows it at all, with the reason.
		profile.Upgrades = true
	}
	decisions := decide.Evaluate(profile, want, candidates(fs))
	out := make([]ReleaseView, 0, len(decisions))
	now := s.now()
	for _, d := range decisions {
		f := byKey[d.GUID]
		key := s.releases.put(cachedRelease{item: f.item, indexerID: f.indexer.ID, titleID: titleID, episodeIDs: tg.episodeIDs()})
		langs := d.Release.Languages
		if langs == nil {
			langs = []string{}
		}
		out = append(out, ReleaseView{
			Key: key, Name: f.item.Title, Indexer: f.indexer.Name, Size: f.item.Size,
			AgeHours: now.Sub(f.item.PublishedAt).Hours(), Quality: d.Release.Quality.Name, Languages: langs,
			Group: d.Release.Group, Grabs: f.item.Grabs, Score: d.Score, Accepted: d.Accepted, Held: d.Held, Reason: d.Reason,
			Info: f.item.InfoURL,
		})
	}
	return out, problems, nil
}

// GrabKey grabs a release from an interactive search by its key.
func (s *Service) GrabKey(ctx context.Context, key string) (string, error) {
	r, ok := s.releases.get(key)
	if !ok {
		return "", invalid("this search result has expired; search again")
	}
	var ix IndexerRow
	if err := s.App.DB().Select("*").From("indexers").Where(dbx.HashExp{"id": r.indexerID}).One(&ix); err != nil {
		return "", invalid("the indexer of this result is gone")
	}
	return s.Grab(ctx, r.titleID, r.episodeIDs, r.item, ix, "manual")
}

// RemoveGrab stops a download: it is removed from SABnzbd (with its files) and marked removed. With blocklist the
// release is blocklisted and a new search starts.
func (s *Service) RemoveGrab(ctx context.Context, grabID string, blocklist bool) error {
	var g grabRow
	if err := s.App.DB().Select("*").From("grabs").Where(dbx.HashExp{"id": grabID}).One(&g); err != nil {
		return store.ErrNotFound
	}
	if sab, err := s.Clients.SAB(); err == nil && g.NzoID != "" {
		if err := sab.DeleteQueue(ctx, g.NzoID, true); err != nil {
			_ = sab.DeleteHistory(ctx, g.NzoID, true)
		}
	}
	if err := store.Update(s.App.DB(), "grabs", g.ID, dbx.Params{"state": "removed", "finished_at": store.Now()}); err != nil {
		return err
	}
	if blocklist {
		s.Blocklist(g.TitleID, g.GUID, g.ReleaseName, g.IndexerName, "Removed by hand.")
		s.SearchInBackground(g.TitleID, g.episodeIDs(), "retry")
	}
	_ = store.Record(s.App.DB(), g.TitleID, g.episodeIDs(), "removed", fmt.Sprintf("%s removed from the downloads", g.ReleaseName), nil)
	return nil
}

func trimMessage(m string) string {
	m = strings.TrimSpace(m)
	if len(m) > 300 {
		m = m[:300] + "…"
	}
	return m
}
