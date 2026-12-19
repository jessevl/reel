// @file metadata.go
// @description TMDB details turned into library rows: a title's columns, its seasons and episodes, and the "extra" blob (cast, trailer, where to watch, recommendations) the title page shows. Refresh keeps them current on a schedule that follows how often a title changes.
// Used by: service.go (add), scan.go (matching), internal/jobs (RefreshDue).
//
// A refresh never touches what people chose (following, profile, folder) and never deletes an episode that has a
// file; an episode TMDB dropped without a file is removed.
package library

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"reel/internal/logbook"
	"reel/internal/naming"
	"reel/internal/store"
	"reel/internal/tmdb"
)

type seasonMeta struct {
	Number                      int
	Name, Overview, Poster, Air string
	EpisodeCount                int
	Episodes                    []episodeMeta
}

type episodeMeta struct {
	Season, Number             int
	Name, Overview, Air, Still string
	Runtime                    int
}

// Person is a cast member as the title page shows them.
type Person struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Character string `json:"character"`
	Picture   string `json:"picture"`
}

// Suggestion is a related title on the title page.
type Suggestion struct {
	TMDBID int     `json:"tmdb_id"`
	Kind   string  `json:"kind"`
	Title  string  `json:"title"`
	Year   int     `json:"year"`
	Poster string  `json:"poster"`
	Rating float64 `json:"rating"`
	// Library is the title's state in the library, filled when a page is built (not stored).
	Library *LibraryState `json:"library,omitempty"`
}

// Provider is a streaming service offering a title in the region.
type Provider struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Logo string `json:"logo"`
}

// Extra is the "extra" column: what the title page shows besides the core facts.
type Extra struct {
	Cast            []Person     `json:"cast"`
	Creators        []string     `json:"creators"`
	Trailer         string       `json:"trailer"` // YouTube key
	Providers       []Provider   `json:"providers"`
	ProvidersLink   string       `json:"providers_link"`
	Recommendations []Suggestion `json:"recommendations"`
	Collection      string       `json:"collection"`
	// CollectionID is the film's TMDB collection (0: none). Rows written before it existed lack the key, which
	// Discover's Finish the collection reads as "not known yet".
	CollectionID int    `json:"collection_id"`
	Type         string `json:"type"` // series: Scripted, Reality, Documentary, News, Talk Show, Miniseries
}

type metadata struct {
	title, original, originalLang, overview, tagline, status, certification string
	year, runtime, votes, tvdb                                              int
	imdb                                                                    string
	rating                                                                  float64
	genres, networks, aliases                                               []string
	poster, backdrop, logo                                                  string
	firstAir, lastAir, nextAir, releaseDate, digital                        string
	extra                                                                   Extra
	seasons                                                                 []seasonMeta
}

func (m metadata) columns() dbx.Params {
	return dbx.Params{
		"title": m.title, "original_title": m.original, "original_language": m.originalLang, "sort_title": sortTitle(m.title),
		"year": m.year, "overview": m.overview, "tagline": m.tagline, "status": m.status, "genres": store.JSON(nonNil(m.genres)),
		"runtime": m.runtime, "certification": m.certification, "networks": store.JSON(nonNil(m.networks)),
		"rating": m.rating, "votes": m.votes, "poster": m.poster, "backdrop": m.backdrop, "logo": m.logo,
		"first_air": m.firstAir, "last_air": m.lastAir, "next_air": m.nextAir, "release_date": m.releaseDate,
		"digital_release": m.digital, "aliases": store.JSON(nonNil(m.aliases)), "extra": store.JSON(m.extra),
		"imdb_id": m.imdb, "tvdb_id": m.tvdb,
	}
}

func (m metadata) folderName(kind string, tmdbID int) string {
	if kind == "film" {
		return naming.FilmFolder(m.title, m.year, tmdbID)
	}
	return naming.SeriesFolder(m.title, m.year, tmdbID)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func yearOf(date string) int {
	if len(date) < 4 {
		return 0
	}
	y, _ := strconv.Atoi(date[:4])
	return y
}

// fetch reads a title, and for a series every season, from TMDB.
func (s *Service) fetch(ctx context.Context, kind string, tmdbID int) (metadata, error) {
	c, err := s.Clients.TMDB()
	if err != nil {
		return metadata{}, err
	}
	region := s.Clients.Region()
	if kind == "film" {
		mv, err := c.Movie(ctx, tmdbID)
		if err != nil {
			return metadata{}, fmt.Errorf("TMDB film %d: %w", tmdbID, err)
		}
		m := filmMeta(mv, region)
		m.logo = c.Logo(mv.Images.Logos)
		return m, nil
	}
	tv, err := c.TV(ctx, tmdbID)
	if err != nil {
		return metadata{}, fmt.Errorf("TMDB series %d: %w", tmdbID, err)
	}
	m := seriesMeta(tv, region)
	m.logo = c.Logo(tv.Images.Logos)
	for _, sum := range tv.Seasons {
		se, err := c.Season(ctx, tmdbID, sum.SeasonNumber)
		if err != nil {
			return metadata{}, fmt.Errorf("TMDB series %d season %d: %w", tmdbID, sum.SeasonNumber, err)
		}
		sm := seasonMeta{Number: sum.SeasonNumber, Name: sum.Name, Overview: se.Overview, Poster: sum.PosterPath, Air: sum.AirDate, EpisodeCount: len(se.Episodes)}
		for _, e := range se.Episodes {
			sm.Episodes = append(sm.Episodes, episodeMeta{Season: sum.SeasonNumber, Number: e.EpisodeNumber, Name: e.Name, Overview: e.Overview, Air: e.AirDate, Still: e.StillPath, Runtime: e.Runtime})
		}
		m.seasons = append(m.seasons, sm)
	}
	return m, nil
}

func seriesMeta(tv tmdb.TV, region string) metadata {
	m := metadata{
		title: tv.Name, original: tv.OriginalName, originalLang: tv.OriginalLanguage, overview: tv.Overview,
		tagline: tv.Tagline, status: tv.Status, year: yearOf(tv.FirstAirDate), votes: tv.VoteCount, rating: tv.VoteAverage,
		poster: tv.PosterPath, backdrop: tv.BackdropPath, firstAir: tv.FirstAirDate, lastAir: tv.LastAirDate,
		imdb: tv.ExternalIDs.IMDBID, tvdb: tv.ExternalIDs.TVDBID,
	}
	if len(tv.EpisodeRunTime) > 0 {
		m.runtime = tv.EpisodeRunTime[0]
	}
	if tv.NextEpisodeToAir != nil {
		m.nextAir = tv.NextEpisodeToAir.AirDate
	}
	for _, g := range tv.Genres {
		m.genres = append(m.genres, g.Name)
	}
	for _, n := range tv.Networks {
		m.networks = append(m.networks, n.Name)
	}
	for _, r := range tv.ContentRatings {
		if r.ISO31661 == region && r.Rating != "" {
			m.certification = r.Rating
		}
	}
	if m.certification == "" {
		for _, r := range tv.ContentRatings {
			if r.ISO31661 == "US" {
				m.certification = r.Rating
			}
		}
	}
	m.aliases = aliases(tv.Name, tv.OriginalName, tv.AlternativeTitles)
	m.extra = Extra{Cast: cast(tv.Credits), Trailer: trailer(tv.Videos), Type: tv.Type}
	m.extra.Providers, m.extra.ProvidersLink = providers(tv.WatchProviders, region)
	m.extra.Recommendations = suggestions(tv.Recommendations, "series")
	for _, c := range tv.Credits.Crew {
		if c.Job == "Creator" {
			m.extra.Creators = append(m.extra.Creators, c.Name)
		}
	}
	return m
}

func filmMeta(mv tmdb.Movie, region string) metadata {
	m := metadata{
		title: mv.Title, original: mv.OriginalTitle, originalLang: mv.OriginalLanguage, overview: mv.Overview,
		tagline: mv.Tagline, status: mv.Status, year: yearOf(mv.ReleaseDate), runtime: mv.Runtime, votes: mv.VoteCount,
		rating: mv.VoteAverage, poster: mv.PosterPath, backdrop: mv.BackdropPath, releaseDate: mv.ReleaseDate,
		digital: mv.DigitalRelease(region), certification: mv.Certification(region), imdb: mv.IMDBID,
	}
	if m.imdb == "" {
		m.imdb = mv.ExternalIDs.IMDBID
	}
	for _, g := range mv.Genres {
		m.genres = append(m.genres, g.Name)
	}
	for _, c := range mv.ProductionCompanies {
		m.networks = append(m.networks, c.Name)
		if len(m.networks) == 3 {
			break
		}
	}
	m.aliases = aliases(mv.Title, mv.OriginalTitle, mv.AlternativeTitles)
	m.extra = Extra{Cast: cast(mv.Credits), Trailer: trailer(mv.Videos)}
	for _, c := range mv.Credits.Crew {
		if c.Job == "Director" {
			m.extra.Creators = append(m.extra.Creators, c.Name)
		}
	}
	if mv.Collection != nil {
		m.extra.Collection = mv.Collection.Name
		m.extra.CollectionID = mv.Collection.ID
	}
	m.extra.Providers, m.extra.ProvidersLink = providers(mv.WatchProviders, region)
	m.extra.Recommendations = suggestions(mv.Recommendations, "film")
	return m
}

func aliases(title, original string, alts []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range append([]string{title, original}, alts...) {
		a = strings.TrimSpace(a)
		if a == "" || seen[strings.ToLower(a)] {
			continue
		}
		seen[strings.ToLower(a)] = true
		out = append(out, a)
		if len(out) == 12 {
			break
		}
	}
	return out
}

func cast(c tmdb.Credits) []Person {
	out := []Person{}
	for _, p := range c.Cast {
		out = append(out, Person{ID: p.ID, Name: p.Name, Character: p.Character, Picture: p.ProfilePath})
		if len(out) == 15 {
			break
		}
	}
	return out
}

func trailer(videos []tmdb.Video) string {
	best, score := "", -1
	for _, v := range videos {
		if v.Site != "YouTube" {
			continue
		}
		s := 0
		if v.Type == "Trailer" {
			s += 4
		} else if v.Type == "Teaser" {
			s += 2
		} else {
			continue
		}
		if v.Official {
			s += 2
		}
		if v.ISO6391 == "en" {
			s++
		}
		if s > score {
			best, score = v.Key, s
		}
	}
	return best
}

func providers(all map[string]tmdb.Providers, region string) ([]Provider, string) {
	p, ok := all[region]
	if !ok {
		return []Provider{}, ""
	}
	out := []Provider{}
	seen := map[int]bool{}
	for _, list := range [][]tmdb.Provider{p.Flatrate, p.Free, p.Ads} {
		for _, x := range list {
			if seen[x.ID] {
				continue
			}
			seen[x.ID] = true
			out = append(out, Provider{ID: x.ID, Name: x.Name, Logo: x.LogoPath})
		}
	}
	return out, p.Link
}

func suggestions(p tmdb.Page, kind string) []Suggestion {
	out := []Suggestion{}
	for _, r := range p.Results {
		k := r.Kind()
		if k == "" {
			k = kind
		}
		out = append(out, Suggestion{TMDBID: r.ID, Kind: k, Title: r.DisplayTitle(), Year: r.Year(), Poster: r.PosterPath, Rating: r.VoteAverage})
		if len(out) == 12 {
			break
		}
	}
	return out
}

// syncEpisodes upserts seasons and episodes. New episodes are followed when the title is and follow(season, air)
// says so; existing rows keep their following mark and file.
func (s *Service) syncEpisodes(db dbx.Builder, titleID string, m metadata, titleFollowing bool, follow func(int, string) bool) error {
	existing, err := store.Episodes(db, titleID)
	if err != nil {
		return err
	}
	byKey := map[[2]int]store.Episode{}
	for _, e := range existing {
		byKey[[2]int{e.Season, e.Number}] = e
	}
	seenSeason := map[int]bool{}
	seen := map[[2]int]bool{}
	for _, se := range m.seasons {
		seenSeason[se.Number] = true
		var seasonID string
		_ = db.NewQuery(`SELECT id FROM seasons WHERE title_id = {:t} AND number = {:n}`).Bind(dbx.Params{"t": titleID, "n": se.Number}).Row(&seasonID)
		cols := dbx.Params{"name": se.Name, "overview": se.Overview, "poster": se.Poster, "air_date": se.Air, "episode_count": se.EpisodeCount}
		if seasonID == "" {
			cols["title_id"] = titleID
			cols["number"] = se.Number
			cols["following"] = titleFollowing && se.Number > 0
			if _, err := store.Insert(db, "seasons", cols); err != nil {
				return err
			}
		} else if err := store.Update(db, "seasons", seasonID, cols); err != nil {
			return err
		}
		for _, e := range se.Episodes {
			key := [2]int{e.Season, e.Number}
			seen[key] = true
			cols := dbx.Params{"name": e.Name, "overview": e.Overview, "air_date": e.Air, "still": e.Still, "runtime": e.Runtime}
			if old, ok := byKey[key]; ok {
				if err := store.Update(db, "episodes", old.ID, cols); err != nil {
					return err
				}
				continue
			}
			cols["title_id"] = titleID
			cols["season"] = e.Season
			cols["number"] = e.Number
			cols["following"] = titleFollowing && follow(e.Season, e.Air)
			if _, err := store.Insert(db, "episodes", cols); err != nil {
				return err
			}
		}
	}
	// An episode TMDB no longer lists goes, unless a file points at it (the file stays findable).
	for key, e := range byKey {
		if !seen[key] && e.FileID == "" && seenSeason[e.Season] {
			if err := store.Exec(db, `DELETE FROM episodes WHERE id = {:id}`, dbx.Params{"id": e.ID}); err != nil {
				return err
			}
		}
	}
	return nil
}

// Refresh reads a title from TMDB again.
func (s *Service) Refresh(ctx context.Context, titleID string) error {
	t, err := store.GetTitle(s.App.DB(), titleID)
	if err != nil {
		return err
	}
	if t.TMDBID == 0 {
		return invalid("this title is not matched to TMDB yet")
	}
	m, err := s.fetch(ctx, t.Kind, t.TMDBID)
	if err != nil {
		return err
	}
	err = s.App.RunInTransaction(func(tx core.App) error {
		cols := m.columns()
		cols["refreshed_at"] = store.Now()
		if err := store.Update(tx.DB(), "titles", titleID, cols); err != nil {
			return err
		}
		if t.Kind == "series" {
			// New episodes of a followed series are followed when they have not aired.
			return s.syncEpisodes(tx.DB(), titleID, m, t.Following, followFrom("future", m))
		}
		return nil
	})
	if err == nil {
		s.prefetch(m)
	}
	return err
}

// RefreshDue refreshes the titles whose metadata is old: airing series after 12 hours, films released in the last
// 90 days (or not yet) after a week, everything else after 30 days. At most limit titles per call.
func (s *Service) RefreshDue(ctx context.Context, limit int) (int, error) {
	now := time.Now().UTC()
	h12 := store.Stamp(now.Add(-12 * time.Hour))
	week := store.Stamp(now.Add(-7 * 24 * time.Hour))
	month := store.Stamp(now.Add(-30 * 24 * time.Hour))
	recent := now.Add(-90 * 24 * time.Hour).Format(store.DateLayout)
	var ids []string
	err := s.App.DB().NewQuery(`SELECT id FROM titles WHERE tmdb_id > 0 AND (
		(kind = 'series' AND status IN ('Returning Series', 'In Production', 'Planned', 'Pilot') AND refreshed_at < {:h12}) OR
		(kind = 'film' AND (release_date = '' OR release_date >= {:recent} OR digital_release = '') AND refreshed_at < {:week}) OR
		refreshed_at < {:month})
		ORDER BY refreshed_at LIMIT {:limit}`).
		Bind(dbx.Params{"h12": h12, "week": week, "month": month, "recent": recent, "limit": limit}).Column(&ids)
	if err != nil {
		return 0, fmt.Errorf("titles due a refresh: %w", err)
	}
	done := 0
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		if err := s.Refresh(ctx, id); err != nil {
			name := id
			if t, err := store.GetTitle(s.App.DB(), id); err == nil {
				name = t.Title
			}
			logbook.Warn(logbook.Library, fmt.Sprintf("Refreshing %s from TMDB failed; Reel tries again tomorrow.", name), "error", err)
			// Try again tomorrow rather than every run.
			_ = store.Update(s.App.DB(), "titles", id, dbx.Params{"refreshed_at": store.Stamp(now.Add(-11 * time.Hour))})
			continue
		}
		done++
	}
	return done, nil
}

// sortSeasons orders seasons, specials last.
func sortSeasons(ss []store.Season) {
	sort.SliceStable(ss, func(i, j int) bool {
		a, b := ss[i].Number, ss[j].Number
		if a == 0 {
			return false
		}
		if b == 0 {
			return true
		}
		return a < b
	})
}
