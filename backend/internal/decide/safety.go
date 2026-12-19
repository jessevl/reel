// @file safety.go
// @description The safety checks on a release, independent of the quality profile: passworded posts, a program in
// the post (a name ending in .exe and the like), a post made well before the episode aired or the film came out (a
// fake), and a size far too small for the runtime. And the hold: a release whose size or posting date the indexer
// does not give yet is held instead of grabbed blind, and decided on again at the next RSS sync or search.
// Used by: decide.go (reject, Evaluate).
//
// Adapted from HolyArrs (AGPL-3.0), app/backend/internal/mediafiles/judge_early.go and judge.go: the 24-hour grace
// for time zones, the 1 MB a minute floor, holding when the size or date is unknown.
package decide

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// earlyGrace allows for time zones and early streaming drops before a post counts as made before the air time.
	earlyGrace = 24 * time.Hour
	// minPerMinute is the least a real video takes per minute of runtime, far below any real copy.
	minPerMinute = 1 << 20
	// minVideo is the floor for a video of unknown length.
	minVideo = 20 << 20
	// defaultRecheck is how soon a held release is looked at again when the Want does not say.
	defaultRecheck = 15 * time.Minute
)

// programExt finds an executable extension at the end of a name or before a closing quote, bracket or space, so
// "Show.S01E01.1080p.mkv.exe" and `"Show.S01E01.mkv.exe" yEnc` both count; "The.Batman" does not.
var programExt = regexp.MustCompile(`(?i)\.(exe|scr|bat|cmd|pif|vbs|msi|lnk|ps1|jar|apk)(["'\s\])]|$)`)

// safetyReason is the first safety check a release fails, or "".
func safetyReason(w Want, c Candidate) string {
	if c.Password {
		return "Skipped: the indexer marks it passworded."
	}
	if m := programExt.FindStringSubmatch(c.Release.Raw); m != nil {
		return fmt.Sprintf("Skipped: the post holds a program (.%s), not only video.", strings.ToLower(m[1]))
	}
	if reason := earlyReason(w, c); reason != "" {
		return reason
	}
	return tinyReason(w, c)
}

// earlyReason refuses a release posted more than a day before what it holds aired (or before a film comes out).
func earlyReason(w Want, c Candidate) string {
	if c.PublishedAt.IsZero() {
		return ""
	}
	out, what := outAt(w, c)
	if out.IsZero() {
		return ""
	}
	before := out.Sub(c.PublishedAt)
	if before <= earlyGrace {
		return ""
	}
	return fmt.Sprintf("Skipped: posted %s before %s. Most likely a fake.", span(before), what)
}

// outAt is when what the release holds came out, with the phrase for it; zero when it is not known.
func outAt(w Want, c Candidate) (time.Time, string) {
	r := c.Release
	if w.Kind == "film" {
		// Only a film that is not out anywhere yet: an old film's dates say nothing about when a copy can exist.
		if !w.ReleasedAt.IsZero() && w.ReleasedAt.Sub(w.Now) > earlyGrace {
			return w.ReleasedAt, "the film comes out"
		}
		return time.Time{}, ""
	}
	if r.AirDate != "" {
		t, err := time.Parse("2006-01-02", r.AirDate)
		if err != nil {
			return time.Time{}, ""
		}
		return t, "the episode aired"
	}
	latest := func(numbers []int) time.Time {
		var last time.Time
		for _, n := range numbers {
			if t, ok := w.AirTimes[n]; ok && t.After(last) {
				last = t
			}
		}
		return last
	}
	if r.FullSeason || r.MultiSeason || r.Season < 0 {
		all := make([]int, 0, len(w.AirTimes))
		for n := range w.AirTimes {
			all = append(all, n)
		}
		if t := latest(all); !t.IsZero() {
			if len(all) == 1 {
				return t, "the episode aired"
			}
			return t, "the last episode aired"
		}
		return time.Time{}, ""
	}
	t := latest(r.Episodes)
	if len(r.Episodes) > 1 {
		return t, "the last episode aired"
	}
	return t, "the episode aired"
}

// tinyReason refuses a release under 1 MB a minute of runtime: no real video is that small.
func tinyReason(w Want, c Candidate) string {
	if c.Size <= 0 {
		return ""
	}
	r := c.Release
	film := w.Kind == "film"
	count := 1
	switch {
	case film || r.AirDate != "":
	case r.MultiSeason:
		return "" // the episodes of other seasons are not known
	case r.FullSeason:
		count = max(len(w.Episodes), 1)
	case r.Season < 0:
		count = max(len(r.Absolute), 1)
	default:
		count = max(len(r.Episodes), 1)
	}
	noun := "episode"
	if film {
		noun = "film"
	}
	var least int64
	var what string
	if minutes := w.RuntimeMinutes; minutes > 0 {
		least = int64(minutes*count) * minPerMinute
		what = fmt.Sprintf("a %d minute %s", minutes, noun)
		if count > 1 {
			what = fmt.Sprintf("%d episodes of %d minutes", count, minutes)
		}
	} else {
		least = int64(count) * minVideo
		what = "an " + noun
		if film {
			what = "a film"
		}
		if count > 1 {
			what = fmt.Sprintf("%d episodes", count)
		}
	}
	if c.Size >= least {
		return ""
	}
	return fmt.Sprintf("Skipped: %s is far too small for %s.", formatSize(float64(c.Size), 1), what)
}

// holdReason holds a release whose size or posting date is not known, so the safety checks could not run.
func holdReason(w Want, c Candidate) string {
	again := w.Recheck
	if again <= 0 {
		again = defaultRecheck
	}
	switch {
	case c.Size <= 0:
		return "Held: the indexer has no size yet. Reel looks again in " + inWords(again) + "."
	case c.PublishedAt.IsZero():
		return "Held: the indexer has no posting date yet. Reel looks again in " + inWords(again) + "."
	}
	return ""
}

// span says how long before: "8 hours", "3 days".
func span(d time.Duration) string {
	if d < 48*time.Hour {
		return plural(int(d.Hours()), "hour")
	}
	return plural(int(d.Hours()/24), "day")
}

// inWords says a wait in words: "15 minutes", "1 hour".
func inWords(d time.Duration) string {
	if d < time.Hour {
		return plural(max(int(d.Minutes()), 1), "minute")
	}
	return plural(int(d.Hours()), "hour")
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}
