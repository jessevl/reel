// @file score.go
// @description Scores a subtitle candidate 0–100 for one video and says why in one sentence. Points come from what
// the candidate was made for compared with the file: the title (or the site found it by the title's id), the year,
// season and episode, then the release (group, source, resolution, codec, audio, edition), whether it is without
// hearing-impaired cues, a trusted uploader, and timing (a correction or the same frame rate). A hash match means it
// was made for this exact file. Machine translation and a different frame rate cost points; a forced (foreign parts
// only) subtitle or one made for another title, year or episode is refused. Pass marks: 70 for a film, 90 for an
// episode; below it Reel does not take a subtitle by itself.
// Used by: search.go (automatic search, look for better, the chooser).
//
// Adapted from HolyArrs (AGPL-3.0), app/backend/internal/subtitles/score.go: the weights per part (each column sums
// to 100) and the refusals; the hash match, penalties and reason sentences are Reel's.
package subtitles

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"reel/internal/parse"
	"reel/internal/subsites"
)

// Pass marks, from 0 to 100 (the settings subtitles.pass_mark_film and subtitles.pass_mark_episode override them).
const (
	PassFilm    = 70
	PassEpisode = 90
)

// Video is what a candidate is scored against.
type Video struct {
	Kind        string // "film" or "episode"
	Titles      []string
	Year        int
	Season      int
	Episode     int
	ReleaseName string // the file's release name, or its file name
	FPS         float64
}

// Candidate is one subtitle a site offers, from any site.
type Candidate struct {
	Site            string   `json:"site"` // opensubtitles, podnapisi, gestdown
	ID              string   `json:"id"`   // the site's own id
	Language        string   `json:"lang"`
	Release         string   `json:"release"` // the name shown: the first release name, or the file name
	Releases        []string `json:"-"`
	Title           string   `json:"-"`
	Year            int      `json:"-"`
	Season          int      `json:"-"`
	Episode         int      `json:"-"`
	MatchedByID     bool     `json:"-"`
	HashMatch       bool     `json:"hash_match"`
	HearingImpaired bool     `json:"hearing_impaired"`
	Forced          bool     `json:"forced"`
	Machine         bool     `json:"machine_translated"`
	FPS             float64  `json:"fps,omitempty"`
	Corrected       bool     `json:"-"`
	Trusted         bool     `json:"-"`
	Downloads       int      `json:"downloads"`
	FileName        string   `json:"-"`
	Link            string   `json:"-"`
}

// Scored is a candidate with its score, the reason and its tags.
type Scored struct {
	Candidate
	Score   int      `json:"score"`
	Pass    bool     `json:"pass"`
	Refused bool     `json:"refused"`
	Reason  string   `json:"reason"`
	Tags    []string `json:"tags"`
}

// weights holds the points for each part as {episode, film}. Each column sums to 100.
var weights = map[string][2]int{
	"name": {46, 34}, "year": {22, 16}, "season": {10, 0}, "episode": {10, 0},
	"group": {4, 20}, "source": {2, 10}, "resolution": {1, 5}, "codec": {1, 4}, "audio": {0, 3}, "edition": {0, 2},
	"as_wished": {2, 3}, "trusted": {1, 2}, "sync": {1, 1},
}

var releaseParts = []string{"group", "source", "resolution", "codec", "audio", "edition"}

// Penalties.
const (
	machinePenalty = 20
	fpsPenalty     = 10
)

func weight(kind, part string) int {
	if kind == "episode" {
		return weights[part][0]
	}
	return weights[part][1]
}

// PassMark is the pass mark for a kind ("film" or "episode") with the household's settings, when given.
func PassMark(kind string, film, episode int) int {
	if kind == "episode" {
		if episode > 0 {
			return episode
		}
		return PassEpisode
	}
	if film > 0 {
		return film
	}
	return PassFilm
}

// Score scores c for v; pass is the pass mark for v's kind.
func Score(v Video, c Candidate, pass int) Scored {
	s := Scored{Candidate: c, Tags: tags(c)}
	refuse := func(why string) Scored {
		s.Refused, s.Score, s.Reason = true, 0, why
		return s
	}
	if c.Forced {
		return refuse("Only the foreign parts (forced); not a full subtitle.")
	}
	episode := v.Kind == "episode"
	vr := parse.Parse(stripExt(v.ReleaseName))
	matched := map[string]bool{}

	// The candidate's release name that shares the most with the file's.
	var best parse.Release
	bestN, exact := -1, false
	for _, name := range c.Releases[:min(len(c.Releases), 50)] {
		name = stripExt(name)
		if name == "" || len(name) > 512 {
			continue
		}
		if subsites.SameName(name, stripExt(v.ReleaseName)) {
			exact = true
		}
		r := parse.Parse(name)
		if n := len(releaseMatches(vr, r)); n > bestN {
			best, bestN = r, n
		}
	}

	if c.HashMatch {
		for p := range weights {
			matched[p] = true
		}
	} else {
		// Title.
		name := c.Title
		if name == "" && bestN >= 0 {
			name = best.Title
		}
		switch {
		case c.MatchedByID:
			matched["name"] = true
		case name != "":
			if !sameTitle(name, v.Titles) {
				return refuse(fmt.Sprintf("Made for another title (%s).", name))
			}
			matched["name"] = true
		}
		// Year.
		year := c.Year
		if year == 0 && bestN >= 0 {
			year = best.Year
		}
		switch {
		case year != 0 && v.Year != 0 && year != v.Year && !c.MatchedByID && !episode:
			return refuse(fmt.Sprintf("Made for another year (%d).", year))
		case c.MatchedByID, year != 0 && year == v.Year:
			matched["year"] = true
		}
		// Season and episode.
		if episode {
			se, ep := c.Season, c.Episode
			if se == 0 && bestN >= 0 {
				se = best.Season
			}
			if ep == 0 && bestN >= 0 && len(best.Episodes) > 0 {
				ep = best.Episodes[0]
				if slices.Contains(best.Episodes, v.Episode) {
					ep = v.Episode
				}
			}
			if (se != 0 && se != v.Season) || (ep != 0 && ep != v.Episode) {
				return refuse(fmt.Sprintf("Made for another episode (S%02dE%02d).", se, ep))
			}
			matched["season"], matched["episode"] = se != 0, ep != 0
		}
		// Release.
		if exact {
			for _, p := range releaseParts {
				matched[p] = true
			}
		} else if bestN >= 0 {
			for _, p := range releaseMatches(vr, best) {
				matched[p] = true
			}
		}
		matched["as_wished"] = !c.HearingImpaired
		matched["trusted"] = c.Trusted
		matched["sync"] = c.Corrected || (c.FPS > 0 && v.FPS > 0 && math.Abs(c.FPS-v.FPS) < 0.01)
	}
	if c.HashMatch {
		matched["as_wished"] = !c.HearingImpaired
	}
	for p := range weights {
		if matched[p] {
			s.Score += weight(v.Kind, p)
		}
	}
	otherFPS := !c.HashMatch && c.FPS > 0 && v.FPS > 0 && math.Abs(c.FPS-v.FPS) >= 0.01
	if c.Machine {
		s.Score -= machinePenalty
	}
	if otherFPS {
		s.Score -= fpsPenalty
	}
	s.Score = max(0, min(100, s.Score))
	s.Pass = s.Score >= pass
	s.Reason = reason(c, matched, exact, bestN >= 0, otherFPS)
	if !s.Pass {
		s.Reason += " Below the pass mark: Reel will not take it by itself."
	}
	return s
}

func tags(c Candidate) []string {
	out := []string{}
	if c.HearingImpaired {
		out = append(out, "Hearing impaired")
	}
	if c.Machine {
		out = append(out, "Machine translated")
	}
	if c.Forced {
		out = append(out, "Forced")
	}
	return out
}

// reason is the one sentence that says what the score rests on.
func reason(c Candidate, m map[string]bool, exact, named, otherFPS bool) string {
	fps := fmt.Sprintf("%g", c.FPS)
	switch {
	case c.HashMatch:
		return "Made for this exact file (hash match)."
	case exact && otherFPS:
		return "Made for this release, but for another frame rate (" + fps + ")."
	case exact:
		return "Made for this exact release."
	}
	var r string
	switch {
	case m["group"] && m["source"]:
		r = "Same release group and source."
	case m["group"]:
		r = "Same release group."
	case m["source"]:
		r = "Same source, another release; may need a timing fix."
	case !named:
		r = "No release named; may need a timing fix."
	default:
		if otherFPS {
			return "Different release and frame rate (" + fps + ")."
		}
		r = "Different release; may need a timing fix."
	}
	if otherFPS {
		r += " Different frame rate (" + fps + ")."
	}
	return r
}

// releaseMatches lists the release parts two parsed names share.
func releaseMatches(v, c parse.Release) []string {
	var out []string
	if v.Group != "" && strings.EqualFold(v.Group, c.Group) {
		out = append(out, "group")
	}
	if v.Source != "" && v.Source == c.Source {
		out = append(out, "source")
	}
	if v.Resolution != 0 && v.Resolution == c.Resolution {
		out = append(out, "resolution")
	}
	if v.Codec != "" && strings.EqualFold(v.Codec, c.Codec) {
		out = append(out, "codec")
	}
	if v.Audio != "" && strings.EqualFold(v.Audio, c.Audio) {
		out = append(out, "audio")
	}
	// No edition on either side is a match too: a regular cut.
	if strings.EqualFold(v.Edition, c.Edition) && (v.Group != "" || v.Edition != "") {
		out = append(out, "edition")
	}
	return out
}

func sameTitle(name string, titles []string) bool {
	n := subsites.Fold(name)
	if n == "" {
		return false
	}
	for _, t := range titles {
		if subsites.Fold(t) == n {
			return true
		}
	}
	return false
}

// stripExt drops a subtitle or video extension from a name.
func stripExt(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return name
	}
	switch strings.ToLower(name[i:]) {
	case ".srt", ".sub", ".ass", ".ssa", ".vtt", ".mkv", ".mp4", ".avi", ".m4v", ".ts", ".zip":
		return name[:i]
	}
	return name
}
