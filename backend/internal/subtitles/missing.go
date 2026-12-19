// @file missing.go
// @description The list Activity › Subtitles shows: what lacks a language the household wants, and why. Files are
// grouped per film, and per series season and state ("Black Doves · S1 E1–E6"), each group with its languages
// (missing, below the pass mark, ok), when it was last searched, when it is searched next, and one line that says
// why. Filters: missing (a language has nothing), below (sites have one, under the pass mark), problems (someone
// reported a subtitle problem; needs the problems area wired through OpenProblems).
// Used by: routes.go (GET /v1/subtitles/missing).
package subtitles

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"reel/internal/store"
)

// LangState is one language of a group.
type LangState struct {
	Lang  string `json:"lang"`
	State string `json:"state"` // missing, below, ok
}

// Group is one row of the list.
type Group struct {
	Key          string      `json:"key"`
	TitleID      string      `json:"title_id"`
	Title        string      `json:"title"`
	Kind         string      `json:"kind"`
	Poster       string      `json:"poster"`
	Season       int         `json:"season"`
	Episodes     string      `json:"episodes"` // "S2 E7", "S1 E1–E6", "S3", "" for a film
	FileIDs      []string    `json:"file_ids"`
	FileID       string      `json:"file_id"` // the first file that needs a person, for Choose…
	Lang         string      `json:"lang"`    // its first language that is not ok
	Langs        []LangState `json:"langs"`
	LastSearched string      `json:"last_searched"`
	NextSearch   string      `json:"next_search"`
	Reason       string      `json:"reason"`
	Filter       string      `json:"filter"` // missing, below, problems
}

// Missing is the answer of GET /v1/subtitles/missing.
type Missing struct {
	Counts     map[string]int `json:"counts"` // missing, below, problems
	Total      int            `json:"total"`
	NextSearch string         `json:"next_search"`
	Searching  bool           `json:"searching"`
	PassMarks  map[string]int `json:"pass_marks"`
	Groups     []Group        `json:"groups"`
}

type wantRow struct {
	Row
	Title   string `db:"t_title"`
	Kind    string `db:"t_kind"`
	Poster  string `db:"t_poster"`
	Sort    string `db:"t_sort"`
	Season  int    `db:"e_season"`
	Number  int    `db:"e_number"`
	AddedAt string `db:"f_added_at"`
}

type fileState struct {
	id, titleID     string
	season, number  int
	added           string
	rows            map[string]Row
	worst           string
	title, kind, ps string
	sort            string
}

var stateRank = map[string]int{"ok": 0, "below": 1, "missing": 2}

// MissingList builds the list; filter is missing, below or problems.
func (s *Service) MissingList(filter string) (Missing, error) {
	s.Backfill(500)
	now := s.now()
	out := Missing{Counts: map[string]int{"missing": 0, "below": 0, "problems": 0}, Groups: []Group{}, Searching: s.Searching(),
		PassMarks: map[string]int{"film": s.passMark("film"), "episode": s.passMark("episode")}}
	var list []wantRow
	err := s.App.DB().NewQuery(`SELECT w.*, t.title AS t_title, t.kind AS t_kind, t.poster AS t_poster, t.sort_title AS t_sort,
		f.added_at AS f_added_at, COALESCE(MIN(e.season), 0) AS e_season, COALESCE(MIN(e.number), 0) AS e_number
		FROM subtitle_wants w JOIN files f ON f.id = w.file_id JOIN titles t ON t.id = w.title_id
		LEFT JOIN episodes e ON e.file_id = w.file_id
		GROUP BY w.id`).All(&list)
	if err != nil {
		return out, err
	}
	wanted := map[string]bool{}
	for _, l := range s.Settings.Strings("subtitles.languages", []string{"en"}) {
		wanted[l] = true
	}
	problems := map[string]string{}
	if s.OpenProblems != nil {
		problems = s.OpenProblems()
	}
	files := map[string]*fileState{}
	var order []string
	for _, w := range list {
		if !wanted[w.Lang] {
			continue
		}
		f := files[w.FileID]
		if f == nil {
			f = &fileState{id: w.FileID, titleID: w.TitleID, season: w.Season, number: w.Number, added: w.AddedAt, rows: map[string]Row{},
				worst: "ok", title: w.Title, kind: w.Kind, ps: w.Poster, sort: w.Sort}
			files[w.FileID] = f
			order = append(order, w.FileID)
		}
		f.rows[w.Lang] = w.Row
		if stateRank[w.State] > stateRank[f.worst] {
			f.worst = w.State
		}
		if w.NextAt != "" && (out.NextSearch == "" || w.NextAt < out.NextSearch) {
			out.NextSearch = w.NextAt
		}
	}
	// Episodes on disk per season, so a group covering all of them reads "S3".
	onDisk := map[string]int{}
	for _, f := range files {
		if f.kind == "series" {
			onDisk[f.titleID+":"+strconv.Itoa(f.season)]++
		}
	}
	groups := map[string][]*fileState{}
	var keys []string
	for _, id := range order {
		f := files[id]
		cat := f.worst
		if _, ok := problems[id]; ok {
			cat = "problems"
		}
		if cat == "ok" {
			continue
		}
		key := cat + ":" + f.titleID
		if f.kind == "series" {
			key += ":" + strconv.Itoa(f.season)
		}
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], f)
	}
	for _, key := range keys {
		fs := groups[key]
		cat := key[:strings.IndexByte(key, ':')]
		out.Counts[cat]++
		if filter != "" && filter != cat {
			continue
		}
		out.Groups = append(out.Groups, s.group(key, cat, fs, onDisk, problems, now))
	}
	out.Total = out.Counts["missing"] + out.Counts["below"] + out.Counts["problems"]
	sort.SliceStable(out.Groups, func(i, j int) bool {
		a, b := out.Groups[i], out.Groups[j]
		if a.LastSearched == "" || b.LastSearched == "" {
			if (a.LastSearched == "") != (b.LastSearched == "") {
				return a.LastSearched == "" // not yet searched (new arrivals) first
			}
		}
		if a.Title != b.Title {
			return a.Title < b.Title
		}
		return a.Season < b.Season
	})
	return out, nil
}

func (s *Service) group(key, cat string, fs []*fileState, onDisk map[string]int, problems map[string]string, now time.Time) Group {
	sort.Slice(fs, func(i, j int) bool { return fs[i].number < fs[j].number })
	first := fs[0]
	g := Group{Key: key, TitleID: first.titleID, Title: first.title, Kind: first.kind, Poster: first.ps, Season: first.season, Filter: cat, Langs: []LangState{}}
	langs := s.Settings.Strings("subtitles.languages", []string{"en"})
	worst := map[string]string{}
	var newest string
	var best, sites int
	embedded := map[string]bool{}
	for _, f := range fs {
		g.FileIDs = append(g.FileIDs, f.id)
		if f.added > newest {
			newest = f.added
		}
		for _, l := range langs {
			r, ok := f.rows[l]
			if !ok {
				continue
			}
			if st, seen := worst[l]; !seen || stateRank[r.State] > stateRank[st] {
				worst[l] = r.State
			}
			if r.Have == "embedded" {
				embedded[l] = true
			}
			if g.FileID == "" && r.State != "ok" {
				g.FileID, g.Lang = f.id, l
			}
			if r.SearchedAt > g.LastSearched {
				g.LastSearched = r.SearchedAt
			}
			if r.NextAt != "" && (g.NextSearch == "" || r.NextAt < g.NextSearch) {
				g.NextSearch = r.NextAt
			}
			best = max(best, r.Best)
			sites = max(sites, r.Sites)
		}
	}
	if g.FileID == "" {
		g.FileID = first.id
		if len(langs) > 0 {
			g.Lang = langs[0]
		}
	}
	for _, l := range langs {
		if st, ok := worst[l]; ok {
			g.Langs = append(g.Langs, LangState{Lang: l, State: st})
		}
	}
	if first.kind == "series" {
		g.Episodes = episodeRange(first.season, fs, onDisk[first.titleID+":"+strconv.Itoa(first.season)])
	}
	// The line that says why.
	var parts []string
	if len(fs) > 1 {
		parts = append(parts, fmt.Sprintf("%d episodes", len(fs)))
	}
	if p, ok := problems[first.id]; ok && cat == "problems" {
		parts = append(parts, p)
	}
	added := store.ParseStamp(newest)
	fresh := !added.IsZero() && now.Sub(added) < BetterWindow
	switch {
	case g.LastSearched == "":
		if len(fs) == 1 && !added.IsZero() {
			parts = append(parts, "arrived "+ago(now.Sub(added)))
		} else if fresh {
			parts = append(parts, "new this week")
		}
		if g.NextSearch != "" {
			parts = append(parts, "first search "+in(store.ParseStamp(g.NextSearch).Sub(now)))
		}
	case best > 0:
		parts = append(parts, fmt.Sprintf("searched %s on %s: best was %d", ago(now.Sub(store.ParseStamp(g.LastSearched))), plural(sites, "site"), best))
	default:
		if len(fs) > 1 && fresh {
			parts = append(parts, "new this week")
		}
		parts = append(parts, "nothing on any site yet")
	}
	if fresh && len(fs) > 1 && g.LastSearched != "" {
		parts = append(parts, "searching every 12 hours")
	}
	for _, l := range langs {
		if embedded[l] && len(parts) < 3 {
			parts = append(parts, langName(l)+" is in the file")
		}
	}
	if len(fs) == 1 {
		// A single file's own reason when it adds something ("Dutch is in the file only as pictures…").
		for _, l := range langs {
			if r, ok := first.rows[l]; ok && r.State != "ok" && strings.Contains(r.Reason, "pictures") {
				parts = append(parts, strings.TrimSuffix(r.Reason, "."))
			}
		}
	}
	g.Reason = capital(strings.Join(parts, " · "))
	return g
}

// episodeRange is "S3" for the whole season on disk, "S1 E1–E6" for a run, "S2 E7" for one, else a short list.
func episodeRange(season int, fs []*fileState, onDisk int) string {
	nums := make([]int, 0, len(fs))
	for _, f := range fs {
		nums = append(nums, f.number)
	}
	switch {
	case len(nums) > 1 && len(nums) == onDisk:
		return fmt.Sprintf("S%d", season)
	case len(nums) == 1:
		return fmt.Sprintf("S%d E%d", season, nums[0])
	}
	run := true
	for i := 1; i < len(nums); i++ {
		if nums[i] != nums[i-1]+1 {
			run = false
		}
	}
	if run {
		return fmt.Sprintf("S%d E%d–E%d", season, nums[0], nums[len(nums)-1])
	}
	if len(nums) <= 4 {
		parts := make([]string, len(nums))
		for i, n := range nums {
			parts[i] = "E" + strconv.Itoa(n)
		}
		return fmt.Sprintf("S%d %s", season, strings.Join(parts, ", "))
	}
	return fmt.Sprintf("S%d", season)
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
	return fmt.Sprintf("%d days ago", int(d.Hours()/24))
}

func in(d time.Duration) string {
	switch {
	case d <= time.Minute:
		return "soon"
	case d < time.Hour:
		return fmt.Sprintf("in %d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("in %d h", int(d.Hours()))
	}
	return fmt.Sprintf("in %d days", int(d.Hours()/24))
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
