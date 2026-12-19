// @file shelves.go
// @description Discover's rows beyond TMDB's lists, and their order: Returning soon (library series with an episode in
// the next 60 days, soonest first), For you, Finish the collection (TMDB collections the library has part of), Popular
// in your household (what others here watched or added in 30 days, with who), Hidden gems (rated 7.5 or more by few
// voters, in the genres this person watches), By decade (tiles opening the best rated of each decade), then the rest.
// A poster row of these shows only with at least 4 titles; the collection cards show with one.
// Used by: discover.go (shelves, list).
//
// Returning soon and Popular in your household read the library and are built on every request; the others ask TMDB
// and are kept a few hours (TMDB's answers are cached as well). Library states are added per request.
package discover

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/store"
	"reel/internal/tmdb"
)

// CollectionCard is a TMDB film collection the library has some parts of.
type CollectionCard struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Poster   string `json:"poster"`
	Backdrop string `json:"backdrop"`
	Parts    []Item `json:"parts"`
	Have     int    `json:"have"`
}

// DecadeTile opens the best rated titles of a decade (the list decade-<year>).
type DecadeTile struct {
	Year     int    `json:"year"`
	Label    string `json:"label"`
	Backdrop string `json:"backdrop"`
}

const (
	returningDays = 60
	householdDays = 30
	gemsMinRating = 7.5
)

var decadeYears = []int{1970, 1980, 1990, 2000, 2010, 2020}

// minItems is how many titles a row needs to show: the new rows hide below 4, TMDB's lists show from 1.
func minItems(id string) int {
	switch id {
	case "returning", "household", "gems":
		return 4
	}
	return 1
}

// arrange puts the rows in Discover's order around the TMDB shelves (For you, Because you watched, the lists).
func (s *Service) arrange(ctx context.Context, c *tmdb.Client, user, kind string, base []Shelf) []Shelf {
	var forYou, because, rest []Shelf
	for _, sh := range base {
		switch {
		case sh.ID == "for-you":
			forYou = append(forYou, sh)
		case strings.HasPrefix(sh.ID, "because-"):
			because = append(because, sh)
		default:
			rest = append(rest, sh)
		}
	}
	var collections, gems, decades *Shelf
	var wg sync.WaitGroup
	if kind != "series" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if sh, err := s.collectionShelf(ctx, c); err == nil {
				collections = &sh
			}
		}()
	}
	wg.Add(2)
	go func() {
		defer wg.Done()
		if sh, err := s.gemsShelf(ctx, c, user, kind); err == nil {
			gems = &sh
		}
	}()
	go func() {
		defer wg.Done()
		sh := s.decadeShelf(ctx, c, kind)
		decades = &sh
	}()
	wg.Wait()

	out := []Shelf{}
	if kind != "film" {
		out = append(out, s.returningShelf())
	}
	out = append(out, forYou...)
	if collections != nil {
		out = append(out, *collections)
	}
	out = append(out, s.householdShelf(user, kind))
	if gems != nil {
		out = append(out, *gems)
	}
	if decades != nil {
		out = append(out, *decades)
	}
	out = append(out, because...)
	return append(out, rest...)
}

// returningShelf lists library series with an episode airing in the next 60 days, soonest first.
func (s *Service) returningShelf() Shelf {
	today := store.Today()
	until := time.Now().UTC().AddDate(0, 0, returningDays).Format(store.DateLayout)
	var rows []struct {
		TMDBID   int     `db:"tmdb_id"`
		Title    string  `db:"title"`
		Original string  `db:"original_title"`
		Year     int     `db:"year"`
		Poster   string  `db:"poster"`
		Backdrop string  `db:"backdrop"`
		Overview string  `db:"overview"`
		Rating   float64 `db:"rating"`
		Votes    int     `db:"votes"`
		Season   int     `db:"season"`
		Number   int     `db:"number"`
		AirDate  string  `db:"air_date"`
	}
	_ = s.App.DB().NewQuery(`SELECT t.tmdb_id, t.title, t.original_title, t.year, t.poster, t.backdrop, t.overview, t.rating, t.votes,
			e.season, e.number, e.air_date
		FROM titles t JOIN episodes e ON e.title_id = t.id
		WHERE t.kind = 'series' AND t.tmdb_id > 0 AND e.season > 0 AND e.air_date >= {:today} AND e.air_date <= {:until}
			AND e.air_date = (SELECT MIN(e2.air_date) FROM episodes e2 WHERE e2.title_id = t.id AND e2.season > 0 AND e2.air_date >= {:today})
		ORDER BY e.air_date, t.sort_title, e.season, e.number`).Bind(dbx.Params{"today": today, "until": until}).All(&rows)
	sh := Shelf{ID: "returning", Title: "Returning soon", Reason: "Series in your library with new episodes in the next 60 days", Items: []Item{}}
	seen := map[int]bool{}
	for _, r := range rows {
		if seen[r.TMDBID] {
			continue
		}
		seen[r.TMDBID] = true
		note := fmt.Sprintf("S%d E%d", r.Season, r.Number)
		if r.Number == 1 {
			note = "Season " + strconv.Itoa(r.Season)
		}
		sh.Items = append(sh.Items, Item{TMDBID: r.TMDBID, Kind: "series", Title: r.Title, Original: r.Original, Year: r.Year, Poster: r.Poster,
			Backdrop: r.Backdrop, Overview: r.Overview, Rating: r.Rating, Votes: r.Votes, When: r.AirDate, Note: note})
	}
	return sh
}

// householdShelf lists what others in the household watched or added in the last 30 days, with who, leaving out what
// this person watched or added themselves. Titles more people touched come first, then the most recent.
func (s *Service) householdShelf(user, kind string) Shelf {
	since := store.Stamp(time.Now().AddDate(0, 0, -householdDays))
	var acts []struct {
		TitleID string `db:"title_id"`
		UserID  string `db:"user_id"`
		At      string `db:"at"`
	}
	_ = s.App.DB().NewQuery(`SELECT title_id, user_id, MAX(at) AS at FROM (
			SELECT title_id, user_id, updated_at AS at FROM progress WHERE updated_at >= {:since} AND user_id != {:u}
			UNION ALL
			SELECT id AS title_id, added_by AS user_id, added_at AS at FROM titles WHERE added_at >= {:since} AND added_by != '' AND added_by != {:u}
		) GROUP BY title_id, user_id ORDER BY at DESC`).Bind(dbx.Params{"since": since, "u": user}).All(&acts)
	sh := Shelf{ID: "household", Title: "Popular in your household", Reason: "Watched or added by others here in the last 30 days", Items: []Item{}}
	if len(acts) == 0 {
		return sh
	}
	var own []string
	_ = s.App.DB().NewQuery(`SELECT title_id FROM progress WHERE user_id = {:u} UNION SELECT id FROM titles WHERE added_by = {:u}`).
		Bind(dbx.Params{"u": user}).Column(&own)
	mine := map[string]bool{}
	for _, id := range own {
		mine[id] = true
	}
	names := s.userNames()
	type group struct {
		who  []string
		last string
	}
	groups := map[string]*group{}
	var order []string
	for _, a := range acts {
		if mine[a.TitleID] {
			continue
		}
		g := groups[a.TitleID]
		if g == nil {
			g = &group{last: a.At}
			groups[a.TitleID] = g
			order = append(order, a.TitleID)
		}
		if n := names[a.UserID]; n != "" {
			g.who = append(g.who, n)
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := groups[order[i]], groups[order[j]]
		if len(a.who) != len(b.who) {
			return len(a.who) > len(b.who)
		}
		return a.last > b.last
	})
	for _, id := range order {
		t, err := store.GetTitle(s.App.DB(), id)
		if err != nil || t.TMDBID <= 0 || (kind != "" && kind != "all" && t.Kind != kind) {
			continue
		}
		sh.Items = append(sh.Items, Item{TMDBID: t.TMDBID, Kind: t.Kind, Title: t.Title, Original: t.OriginalTitle, Year: t.Year, Poster: t.Poster,
			Backdrop: t.Backdrop, Overview: t.Overview, Rating: t.Rating, Votes: t.Votes, Who: groups[id].who})
		if len(sh.Items) == 30 {
			break
		}
	}
	return sh
}

// userNames maps account ids to the name people go by (the part before @ without a name).
func (s *Service) userNames() map[string]string {
	var users []struct {
		ID    string `db:"id"`
		Name  string `db:"name"`
		Email string `db:"email"`
	}
	_ = s.App.DB().NewQuery(`SELECT id, name, email FROM users`).All(&users)
	out := map[string]string{}
	for _, u := range users {
		n := strings.TrimSpace(u.Name)
		if n == "" {
			n = u.Email
		}
		if local, _, ok := strings.Cut(n, "@"); ok {
			n = local
		}
		out[u.ID] = n
	}
	return out
}

// collectionShelf finds the TMDB collections the library has films of. A film whose collection Reel does not know
// yet (added before it was kept) is looked up, at most 25 per build, and remembered in its extra.
func (s *Service) collectionShelf(ctx context.Context, c *tmdb.Client) (Shelf, error) {
	v, err := s.cached("collections", 6*time.Hour, func() (any, error) {
		var films []struct {
			ID     string `db:"id"`
			TMDBID int    `db:"tmdb_id"`
			CID    int    `db:"cid"`
		}
		err := s.App.DB().NewQuery(`SELECT id, tmdb_id, IFNULL(json_extract(CASE WHEN json_valid(extra) THEN extra ELSE '{}' END, '$.collection_id'), -1) AS cid
			FROM titles WHERE kind = 'film' AND tmdb_id > 0`).All(&films)
		if err != nil {
			return nil, err
		}
		looked := 0
		count := map[int]int{}
		for _, f := range films {
			cid := f.CID
			if cid < 0 && looked < 25 {
				looked++
				m, err := c.Movie(ctx, f.TMDBID)
				if err != nil {
					continue
				}
				cid, name := 0, ""
				if m.Collection != nil {
					cid, name = m.Collection.ID, m.Collection.Name
				}
				_ = store.Exec(s.App.DB(), `UPDATE titles SET extra = json_set(CASE WHEN json_valid(extra) THEN extra ELSE '{}' END,
					'$.collection_id', {:cid}, '$.collection', {:name}) WHERE id = {:id}`, dbx.Params{"cid": cid, "name": name, "id": f.ID})
				if cid > 0 {
					count[cid]++
				}
				continue
			}
			if cid > 0 {
				count[cid]++
			}
		}
		ids := make([]int, 0, len(count))
		for id := range count {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool {
			if count[ids[i]] != count[ids[j]] {
				return count[ids[i]] > count[ids[j]]
			}
			return ids[i] < ids[j]
		})
		cards := []CollectionCard{}
		for _, id := range ids {
			col, err := c.Collection(ctx, id)
			if err != nil {
				continue
			}
			card := CollectionCard{ID: col.ID, Name: col.Name, Poster: col.PosterPath, Backdrop: col.BackdropPath}
			for _, p := range col.Parts {
				// A part without a date is only rumoured; it cannot be wanted yet.
				if p.ReleaseDate == "" {
					continue
				}
				card.Parts = append(card.Parts, fromResult(p, "film"))
			}
			if len(card.Parts) > 1 {
				cards = append(cards, card)
			}
			if len(cards) == 12 {
				break
			}
		}
		return cards, nil
	})
	if err != nil {
		return Shelf{}, err
	}
	return Shelf{ID: "collections", Title: "Finish the collection", Reason: "You have part of these", Type: "collections", Items: []Item{}, Collections: v.([]CollectionCard)}, nil
}

// annotateCollections adds library states to the parts and keeps the collections the library has some but not all of,
// those with most parts in the library first.
func (s *Service) annotateCollections(user string, cards []CollectionCard) []CollectionCard {
	var ids []int
	for _, c := range cards {
		for _, p := range c.Parts {
			ids = append(ids, p.TMDBID)
		}
	}
	states := s.Library.StatesFor("film", ids)
	wl := s.watchlistSet(user)
	out := []CollectionCard{}
	for _, c := range cards {
		c.Parts = append([]Item(nil), c.Parts...)
		c.Have = 0
		for i := range c.Parts {
			if st, ok := states[c.Parts[i].TMDBID]; ok {
				st := st
				c.Parts[i].Library = &st
				c.Have++
			}
			c.Parts[i].Watchlist = wl["film"+strconv.Itoa(c.Parts[i].TMDBID)]
		}
		if c.Have > 0 && c.Have < len(c.Parts) {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Have > out[j].Have })
	return out
}

// outsideLibrary drops titles already in the library (Hidden gems are for finding new ones).
func outsideLibrary(items []Item) []Item {
	out := items[:0:0]
	for _, it := range items {
		if it.Library == nil {
			out = append(out, it)
		}
	}
	return out
}

// watchedGenres are the genre names of what this person watched, most watched first; without any, the library's.
func (s *Service) watchedGenres(user string) []string {
	var lists []string
	_ = s.App.DB().NewQuery(`SELECT t.genres FROM titles t WHERE t.id IN (SELECT title_id FROM progress WHERE user_id = {:u})`).
		Bind(dbx.Params{"u": user}).Column(&lists)
	if len(lists) == 0 {
		_ = s.App.DB().NewQuery(`SELECT genres FROM titles WHERE tmdb_id > 0`).Column(&lists)
	}
	count := map[string]int{}
	for _, l := range lists {
		var names []string
		store.Decode([]byte(l), &names)
		for _, n := range names {
			count[n]++
		}
	}
	names := make([]string, 0, len(count))
	for n := range count {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if count[names[i]] != count[names[j]] {
			return count[names[i]] > count[names[j]]
		}
		return names[i] < names[j]
	})
	return names
}

// gemsShelf asks TMDB for titles rated 7.5 or more by a modest number of voters, in the three genres this person
// watches most.
func (s *Service) gemsShelf(ctx context.Context, c *tmdb.Client, user, kind string) (Shelf, error) {
	genres := s.watchedGenres(user)
	if len(genres) == 0 {
		return Shelf{}, fmt.Errorf("no genres yet")
	}
	key := "gems|" + kind + "|" + strings.Join(genres[:min(3, len(genres))], ",")
	v, err := s.cached(key, 6*time.Hour, func() (any, error) {
		var lists [][]Item
		for _, mt := range []string{"tv", "movie"} {
			k := kindOf(mt)
			if kind != "" && kind != "all" && kind != k {
				continue
			}
			ids := genreIDs(ctx, c, mt, genres, 3)
			if ids == "" {
				continue
			}
			p := tmdb.DiscoverParams{"with_genres": ids, "vote_average.gte": strconv.FormatFloat(gemsMinRating, 'f', 1, 64),
				// Among the modestly voted, the most voted first: obscure enough to be news, known enough to trust.
				"sort_by": "vote_count.desc"}
			var page tmdb.Page
			var err error
			if mt == "movie" {
				p["vote_count.gte"], p["vote_count.lte"] = "200", "2500"
				p["primary_release_date.lte"] = store.Today()
				page, err = c.DiscoverMovie(ctx, p, 1)
			} else {
				p["vote_count.gte"], p["vote_count.lte"] = "100", "800"
				p["first_air_date.lte"] = store.Today()
				p["without_genres"] = "10763|10764|10767"
				page, err = c.DiscoverTV(ctx, p, 1)
			}
			if err != nil {
				return nil, err
			}
			items := make([]Item, 0, len(page.Results))
			for _, r := range page.Results {
				items = append(items, fromResult(r, k))
			}
			lists = append(lists, items)
		}
		return interleave(lists), nil
	})
	if err != nil {
		return Shelf{}, err
	}
	return Shelf{ID: "gems", Title: "Hidden gems", Reason: "Rated highly, seen by few, in genres you watch", Items: v.([]Item)}, nil
}

// genreIDs maps genre names (as the library keeps them, in TMDB's language) to TMDB's ids for one media type, "|"
// joined (any of them), at most n.
func genreIDs(ctx context.Context, c *tmdb.Client, mt string, names []string, n int) string {
	list, err := c.Genres(ctx, mt)
	if err != nil {
		return ""
	}
	byName := map[string]int{}
	for _, g := range list {
		byName[strings.ToLower(g.Name)] = g.ID
	}
	var ids []string
	for _, name := range names {
		if id, ok := byName[strings.ToLower(name)]; ok {
			ids = append(ids, strconv.Itoa(id))
			if len(ids) == n {
				break
			}
		}
	}
	return strings.Join(ids, "|")
}

func interleave(lists [][]Item) []Item {
	out := []Item{}
	longest := 0
	for _, l := range lists {
		longest = max(longest, len(l))
	}
	for i := 0; i < longest; i++ {
		for _, l := range lists {
			if i < len(l) {
				out = append(out, l[i])
			}
		}
	}
	return out
}

// decadeShelf is the row of decade tiles, each with the backdrop of its best rated film (or series).
func (s *Service) decadeShelf(ctx context.Context, c *tmdb.Client, kind string) Shelf {
	k := "film"
	if kind == "series" {
		k = "series"
	}
	v, _ := s.cached("decades|"+k, 24*time.Hour, func() (any, error) {
		tiles := make([]DecadeTile, 0, len(decadeYears))
		for _, y := range decadeYears {
			t := DecadeTile{Year: y, Label: strconv.Itoa(y) + "s"}
			p, _ := decadeParams(strconv.Itoa(y), k)
			var page tmdb.Page
			var err error
			if k == "film" {
				page, err = c.DiscoverMovie(ctx, p, 1)
			} else {
				page, err = c.DiscoverTV(ctx, p, 1)
			}
			if err == nil {
				for _, r := range page.Results {
					if r.BackdropPath != "" {
						t.Backdrop = r.BackdropPath
						break
					}
				}
			}
			tiles = append(tiles, t)
		}
		return tiles, nil
	})
	tiles, _ := v.([]DecadeTile)
	return Shelf{ID: "decades", Title: "By decade", Reason: "The best rated of each decade", Type: "decades", Items: []Item{}, Decades: tiles}
}

// decadeParams are TMDB discover filters for the best rated titles of the decade starting in year.
func decadeParams(year, kind string) (tmdb.DiscoverParams, bool) {
	y, err := strconv.Atoi(year)
	if err != nil || y < 1900 || y > 2090 || y%10 != 0 {
		return nil, false
	}
	from, to := fmt.Sprintf("%d-01-01", y), fmt.Sprintf("%d-12-31", y+9)
	if kind == "film" {
		return tmdb.DiscoverParams{"primary_release_date.gte": from, "primary_release_date.lte": to, "sort_by": "vote_average.desc", "vote_count.gte": "1500"}, true
	}
	return tmdb.DiscoverParams{"first_air_date.gte": from, "first_air_date.lte": to, "sort_by": "vote_average.desc", "vote_count.gte": "300", "without_genres": "10763|10764|10767"}, true
}
