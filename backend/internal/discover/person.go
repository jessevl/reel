// @file person.go
// @description A person's page (GET /v1/discover/person/{id}): TMDB's details (portrait, what they are known for,
// born, biography), every film and series they worked on as one line per title with their roles and departments and
// its state in the library, the titles they are known for, and the people they often work with (two or more shared
// titles among their best known and the household's).
// Used by: discover.go (Register), the app's person page.
//
// Talk shows, news and reality appearances ("Self") are left out: they swamp the filmography and say nothing about
// the work. The page without the per-person marks is kept an hour; library states and the watchlist are added on
// every request.
package discover

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/tmdb"
)

// PersonCredit is one title in a person's filmography.
type PersonCredit struct {
	Item
	// Roles are the characters played and the jobs done ("Mark Scout", "Executive Producer").
	Roles []string `json:"roles"`
	// Departments are TMDB's ("Acting", "Directing", "Writing", "Production", ...), for the role filter.
	Departments []string `json:"departments"`
	Episodes    int      `json:"episodes"`
	Popularity  float64  `json:"popularity"`
}

// Colleague is someone the person often works with.
type Colleague struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	Picture string   `json:"picture"`
	Titles  []string `json:"titles"`
}

// PersonPage is the person page.
type PersonPage struct {
	ID         int            `json:"id"`
	Name       string         `json:"name"`
	KnownFor   string         `json:"known_for"`
	Birthday   string         `json:"birthday"`
	Deathday   string         `json:"deathday"`
	Place      string         `json:"place_of_birth"`
	Biography  string         `json:"biography"`
	Picture    string         `json:"picture"`
	IMDBID     string         `json:"imdb_id"`
	Homepage   string         `json:"homepage"`
	Credits    []PersonCredit `json:"credits"`
	KnownTitle []Item         `json:"known_for_titles"`
	Often      []Colleague    `json:"often_with"`
}

// selfGenres are talk shows, news and reality television.
var selfGenres = map[int]bool{10767: true, 10763: true, 10764: true}

func appearance(c tmdb.Credit) bool {
	for _, g := range c.GenreIDs {
		if selfGenres[g] {
			return true
		}
	}
	ch := strings.ToLower(c.Character)
	return c.MediaType == "tv" && (ch == "self" || ch == "himself" || ch == "herself" || strings.HasPrefix(ch, "self ") || strings.HasPrefix(ch, "self -"))
}

func (s *Service) person(e *core.RequestEvent) error {
	c, err := s.Clients.TMDB()
	if err != nil {
		return fail(e, err)
	}
	id, _ := strconv.Atoi(e.Request.PathValue("id"))
	if id <= 0 {
		return apierr.NotFound(e, "Not found")
	}
	ctx := e.Request.Context()
	v, err := s.cached("person|"+strconv.Itoa(id), time.Hour, func() (any, error) { return s.buildPerson(ctx, c, id) })
	if err != nil {
		return fail(e, err)
	}
	p := *v.(*PersonPage)
	// Marks per person, on a copy: the kept page is shared.
	items := make([]Item, len(p.Credits))
	for i, cr := range p.Credits {
		items[i] = cr.Item
		items[i].Poster = "keep" // annotate drops titles without a poster; the filmography keeps them
	}
	marked := s.annotate(e.Auth.Id, items)
	byKey := map[string]Item{}
	for _, it := range marked {
		byKey[it.Kind+strconv.Itoa(it.TMDBID)] = it
	}
	credits := make([]PersonCredit, len(p.Credits))
	for i, cr := range p.Credits {
		if m, ok := byKey[cr.Kind+strconv.Itoa(cr.TMDBID)]; ok {
			cr.Library, cr.Watchlist = m.Library, m.Watchlist
		}
		credits[i] = cr
	}
	p.Credits = credits
	p.KnownTitle = s.annotate(e.Auth.Id, append([]Item(nil), p.KnownTitle...))
	return e.JSON(http.StatusOK, p)
}

// buildPerson reads the person and their credits and works out what they are known for and who they work with.
func (s *Service) buildPerson(ctx context.Context, c *tmdb.Client, id int) (*PersonPage, error) {
	tp, err := c.Person(ctx, id)
	if err != nil {
		return nil, err
	}
	p := &PersonPage{ID: tp.ID, Name: tp.Name, KnownFor: tp.KnownForDepartment, Birthday: tp.Birthday, Deathday: tp.Deathday,
		Place: tp.PlaceOfBirth, Biography: tp.Biography, Picture: tp.ProfilePath, IMDBID: tp.IMDBID, Homepage: tp.Homepage}
	p.Credits = mergeCredits(tp.Credits)
	p.KnownTitle = knownFor(p.Credits, tp.KnownForDepartment)
	p.Often = s.oftenWith(ctx, c, id, p.Credits)
	return p, nil
}

// mergeCredits folds cast and crew lines into one per title, newest first (titles without a date first: announced).
func mergeCredits(cc tmdb.CombinedCredits) []PersonCredit {
	byKey := map[string]*PersonCredit{}
	var order []string
	add := func(c tmdb.Credit, role, dept string) {
		k := c.Kind()
		if k == "" || appearance(c) {
			return
		}
		key := k + strconv.Itoa(c.ID)
		pc := byKey[key]
		if pc == nil {
			date := c.Date()
			pc = &PersonCredit{Item: Item{TMDBID: c.ID, Kind: k, Title: c.DisplayTitle(), Year: yearOf(date), Date: date, Poster: c.PosterPath,
				Backdrop: c.BackdropPath, Rating: c.VoteAverage, Votes: c.VoteCount}, Roles: []string{}, Departments: []string{}, Popularity: c.Popularity}
			byKey[key] = pc
			order = append(order, key)
		}
		if role != "" && !contains(pc.Roles, role) {
			pc.Roles = append(pc.Roles, role)
		}
		if !contains(pc.Departments, dept) {
			pc.Departments = append(pc.Departments, dept)
		}
		pc.Episodes = max(pc.Episodes, c.EpisodeCount)
	}
	for _, c := range cc.Cast {
		add(c, c.Character, "Acting")
	}
	for _, c := range cc.Crew {
		dept := c.Department
		if dept == "" {
			dept = "Crew"
		}
		add(c, c.Job, dept)
	}
	out := make([]PersonCredit, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].Date, out[j].Date
		if (a == "") != (b == "") {
			return a == ""
		}
		return a > b
	})
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// knownFor is the person's most voted-on titles in the department they are known for (any, when that gives few).
func knownFor(credits []PersonCredit, dept string) []Item {
	pick := func(only string) []PersonCredit {
		var list []PersonCredit
		for _, c := range credits {
			if c.Poster != "" && (only == "" || contains(c.Departments, only)) {
				list = append(list, c)
			}
		}
		sort.SliceStable(list, func(i, j int) bool {
			return float64(list[i].Votes)+list[i].Popularity*10 > float64(list[j].Votes)+list[j].Popularity*10
		})
		return list
	}
	list := pick(dept)
	if len(list) < 6 {
		list = pick("")
	}
	out := []Item{}
	for _, c := range list {
		it := c.Item
		if len(c.Roles) > 0 {
			it.Reason = c.Roles[0]
		}
		out = append(out, it)
		if len(out) == 14 {
			break
		}
	}
	return out
}

// oftenWith counts the people who share titles with this person among their ten best known and those in the
// library (cast billed in the first 25, and the creators, directors, writers and producers), keeping those with two or
// more shared titles, most first. TMDB's title details are cached, so this costs little after the first time.
func (s *Service) oftenWith(ctx context.Context, c *tmdb.Client, id int, credits []PersonCredit) []Colleague {
	var picks []PersonCredit
	seen := map[string]bool{}
	pick := func(cr PersonCredit) {
		key := cr.Kind + strconv.Itoa(cr.TMDBID)
		if !seen[key] && len(picks) < 14 {
			seen[key] = true
			picks = append(picks, cr)
		}
	}
	byKind := map[string][]int{}
	for _, cr := range credits {
		byKind[cr.Kind] = append(byKind[cr.Kind], cr.TMDBID)
	}
	inLibrary := map[string]bool{}
	for k, ids := range byKind {
		for tid := range s.Library.StatesFor(k, ids) {
			inLibrary[k+strconv.Itoa(tid)] = true
		}
	}
	for _, cr := range credits {
		if inLibrary[cr.Kind+strconv.Itoa(cr.TMDBID)] {
			pick(cr)
		}
	}
	ranked := append([]PersonCredit(nil), credits...)
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].Votes > ranked[j].Votes })
	for _, cr := range ranked {
		if len(picks) >= 10+len(inLibrary) {
			break
		}
		pick(cr)
	}

	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	type person struct {
		name, pic string
		titles    []string
		lib       bool
	}
	var mu sync.Mutex
	people := map[int]*person{}
	note := func(pid int, name, pic, title string, lib bool) {
		if pid == id || pid <= 0 {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		p := people[pid]
		if p == nil {
			p = &person{name: name, pic: pic}
			people[pid] = p
		}
		if !contains(p.titles, title) {
			p.titles = append(p.titles, title)
		}
		p.lib = p.lib || lib
	}
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, cr := range picks {
		wg.Add(1)
		go func(cr PersonCredit) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			lib := inLibrary[cr.Kind+strconv.Itoa(cr.TMDBID)]
			var credits tmdb.Credits
			if cr.Kind == "film" {
				m, err := c.Movie(ctx, cr.TMDBID)
				if err != nil {
					return
				}
				credits = m.Credits
			} else {
				t, err := c.TV(ctx, cr.TMDBID)
				if err != nil {
					return
				}
				credits = t.Credits
				for _, x := range t.CreatedBy {
					note(x.ID, x.Name, x.ProfilePath, cr.Title, lib)
				}
			}
			for i, x := range credits.Cast {
				if i == 25 {
					break
				}
				note(x.ID, x.Name, x.ProfilePath, cr.Title, lib)
			}
			for _, x := range credits.Crew {
				if _, ok := crewJobs[x.Job]; ok {
					note(x.ID, x.Name, x.ProfilePath, cr.Title, lib)
				}
			}
		}(cr)
	}
	wg.Wait()
	var out []Colleague
	libOf := map[int]bool{}
	for pid, p := range people {
		if len(p.titles) >= 2 {
			out = append(out, Colleague{ID: pid, Name: p.name, Picture: p.pic, Titles: p.titles})
			libOf[pid] = p.lib
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if len(a.Titles) != len(b.Titles) {
			return len(a.Titles) > len(b.Titles)
		}
		if libOf[a.ID] != libOf[b.ID] {
			return libOf[a.ID]
		}
		return a.Name < b.Name
	})
	if len(out) > 6 {
		out = out[:6]
	}
	if out == nil {
		out = []Colleague{}
	}
	return out
}
