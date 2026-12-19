// @file healthchecks.go
// @description Reel's built-in health checks and the job that runs them: the library folders (there, not empty,
// writable), free space on each library filesystem (library.keep_free_gb, bad below; library.warn_free_gb, warn
// below), SABnzbd (answering, version, speed, queue), each indexer (resting, calls and grabs against its limits),
// TMDB, the OpenSubtitles key, the background jobs (late or not running) and the database.
// Used by: server.Setup.
//
// Checks of other parts go in registerMoreChecks (bottom of this file) or are registered by their own package with
// health.Register; the order of registration is the order within a group.
package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"reel/internal/acquire"
	"reel/internal/health"
	"reel/internal/jobs"
	"reel/internal/logbook"
	"reel/internal/newznab"
	"reel/internal/opensubs"
	"reel/internal/ratings"
	"reel/internal/tmdb"
)

// humanBytes says a size the way the Health page does: "412 GB", "8.5 GB", "86 MB".
func humanBytes(n uint64) string {
	const gb, mb = 1 << 30, 1 << 20
	switch {
	case n >= 10*gb:
		return fmt.Sprintf("%d GB", n/gb)
	case n >= gb:
		return fmt.Sprintf("%.1f GB", float64(n)/gb)
	case n >= mb:
		return fmt.Sprintf("%d MB", n/mb)
	}
	return fmt.Sprintf("%d KB", n/1024)
}

// ago says how long ago t was: "4 seconds ago", "2 min ago", "3 hours ago".
func ago(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < 5*time.Second:
		return "just now"
	case d < time.Minute:
		return fmt.Sprintf("%d seconds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		if h := int(d.Hours()); h == 1 {
			return "an hour ago"
		} else {
			return fmt.Sprintf("%d hours ago", h)
		}
	}
	return fmt.Sprintf("%d days ago", int(d.Hours()/24))
}

func thousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// registerHealthChecks registers the built-in checks on the default engine and adds the job that runs them.
func registerHealthChecks(app core.App, s *Services) {
	eng := health.Default()
	// A new set of services starts with no memory of earlier runs (tests build several in one process).
	eng.Reset()
	svc, clients, lib, acq := s.Settings, s.Clients, s.Library, s.Acquire

	roots := func() [][2]string {
		return [][2]string{{"Series", lib.Root("series")}, {"Films", lib.Root("film")}}
	}

	health.Register("folders", health.Storage, "Library folders", func(context.Context) health.Result {
		var problems []health.Result
		for _, r := range roots() {
			name, dir := r[0], r[1]
			f := health.LookAt(dir)
			kind := "series"
			if name == "Films" {
				kind = "film"
			}
			var files int
			_ = app.DB().NewQuery(`SELECT COUNT(*) FROM titles WHERE kind = {:k} AND folder != ''`).Bind(map[string]any{"k": kind}).Row(&files)
			switch {
			case !f.Exists:
				problems = append(problems, health.Result{State: health.Bad, Sentence: fmt.Sprintf("The %s folder %s is not there. Is the drive mounted?", name, dir), Short: "the " + name + " folder is missing"})
			case f.Empty && files > 0:
				problems = append(problems, health.Result{State: health.Bad, Sentence: fmt.Sprintf("The %s folder %s is empty, though the library has titles there. Is the drive mounted?", name, dir), Short: "the " + name + " folder is empty"})
			case !f.Writable:
				problems = append(problems, health.Result{State: health.Bad, Sentence: fmt.Sprintf("Reel cannot write in the %s folder %s, so imports will fail. Check its owner and permissions.", name, dir), Short: "the " + name + " folder is read-only"})
			}
		}
		if len(problems) > 0 {
			r := problems[0]
			for _, p := range problems[1:] {
				r.Sentence += " " + p.Sentence
				r.Short += " and " + p.Short
			}
			r.Fix = "library"
			return r
		}
		rs := roots()
		return health.Result{State: health.OK, Sentence: "Series and Films are mounted and writable.", Right: commonDir(rs[0][1], rs[1][1])}
	})

	health.RegisterSet("space", health.Storage, func(context.Context) []health.Item {
		keep := uint64(max(svc.Int("library.keep_free_gb", 20), 0))
		warn := uint64(max(svc.Int("library.warn_free_gb", 100), 0))
		type fs struct {
			names []string
			dir   string
			free  uint64
		}
		var list []*fs
		byDev := map[uint64]*fs{}
		for _, r := range roots() {
			free, ok := health.FreeBytes(r[1])
			if !ok {
				continue
			}
			dev := deviceOf(r[1])
			if f, seen := byDev[dev]; seen && dev != 0 {
				f.names = append(f.names, r[0])
				continue
			}
			f := &fs{names: []string{r[0]}, dir: r[1], free: free}
			byDev[dev] = f
			list = append(list, f)
		}
		items := make([]health.Item, 0, len(list))
		for i, f := range list {
			where := strings.Join(f.names, " and ")
			rule := fmt.Sprintf("Reel stops importing below %d GB and warns below %d GB.", keep, warn)
			res := health.Result{State: health.OK, Sentence: fmt.Sprintf("%s free on %s, where %s live. %s", humanBytes(f.free), f.dir, where, rule), Fix: "library"}
			switch gb := f.free >> 30; {
			case gb < keep:
				res.State, res.Short = health.Bad, fmt.Sprintf("only %s is free for %s", humanBytes(f.free), where)
				res.Sentence = fmt.Sprintf("Only %s free on %s, where %s live: imports wait until there is %d GB. Free some space or change the margin.", humanBytes(f.free), f.dir, where, keep)
			case gb < warn:
				res.State, res.Short = health.Warn, fmt.Sprintf("space is running low for %s", where)
				res.Sentence = fmt.Sprintf("%s free on %s, where %s live. Reel warns below %d GB and stops importing below %d GB.", humanBytes(f.free), f.dir, where, warn, keep)
			}
			items = append(items, health.Item{Key: fmt.Sprint(i), Name: "Free space", Result: res})
		}
		return items
	})

	health.Register("sabnzbd", health.Downloads, "SABnzbd", func(ctx context.Context) health.Result {
		c, err := clients.SAB()
		if err != nil {
			return health.Result{State: health.Warn, Sentence: "SABnzbd is not set up yet, so nothing can be downloaded.", Fix: "downloads", Short: "SABnzbd is not set up"}
		}
		version, err := c.Version(ctx)
		if err == nil {
			_, err = c.Queue(ctx)
		}
		if err != nil {
			return health.Result{State: health.Bad, Sentence: "SABnzbd did not answer: " + newznab.Redact(err.Error()), Fix: "downloads", Short: "SABnzbd is not answering"}
		}
		q, _ := c.Queue(ctx)
		parts := []string{"Answering", "version " + version}
		switch {
		case q.Paused:
			parts = append(parts, "paused")
		case q.SpeedBytes > 0:
			parts = append(parts, fmt.Sprintf("%s/s", humanBytes(uint64(q.SpeedBytes))))
		}
		right := "Queue empty"
		if n := len(q.Slots); n > 0 {
			right = fmt.Sprintf("%d in the queue", n)
		}
		return health.Result{State: health.OK, Sentence: strings.Join(parts, " · "), Right: right}
	})

	health.RegisterSet("indexers", health.Indexers, func(context.Context) []health.Item {
		list, err := acq.IndexerHealth()
		if err != nil {
			return []health.Item{{Key: "error", Name: "Indexers", Result: health.Result{State: health.Warn, Sentence: "The indexers could not be read."}}}
		}
		now := time.Now()
		var items []health.Item
		for _, ix := range list {
			if !ix.Enabled {
				continue
			}
			items = append(items, health.Item{Key: ix.ID, Name: ix.Name, Result: indexerResult(ix, now)})
		}
		if len(items) == 0 {
			return []health.Item{{Key: "none", Name: "Indexers", Result: health.Result{State: health.Warn, Sentence: "No indexer is set up, so Reel cannot find releases.", Fix: "indexers", Short: "no indexer is set up"}}}
		}
		return items
	})

	health.Register("tmdb", health.Services, "TMDB", func(ctx context.Context) health.Result {
		c, err := clients.TMDB()
		if err != nil {
			return health.Result{State: health.Warn, Sentence: "There is no TMDB key yet, so titles and pictures cannot be found.", Fix: "services", Short: "TMDB is not set up"}
		}
		if err := c.Check(ctx); err != nil {
			if errors.Is(err, tmdb.ErrAuth) {
				return health.Result{State: health.Bad, Sentence: "TMDB refused the key. Titles and pictures stop updating until it is fixed.", Fix: "services", Short: "TMDB refused its key"}
			}
			return health.Result{State: health.Bad, Sentence: "TMDB did not answer: " + err.Error(), Fix: "services", Short: "TMDB is not answering"}
		}
		bytes, count := s.Images.Size()
		return health.Result{State: health.OK, Sentence: fmt.Sprintf("Answering · pictures cached: %s (%s)", humanBytes(uint64(max(bytes, 0))), map[bool]string{true: "1 picture", false: thousands(count) + " pictures"}[count == 1])}
	})

	osubs := &keyCheck{}
	health.Register("opensubtitles", health.Services, "OpenSubtitles", func(ctx context.Context) health.Result {
		c, err := clients.OpenSubtitles()
		if err != nil {
			return health.Skip()
		}
		return osubs.check(ctx, c)
	})

	health.Register("jobs", health.Reel, "Background jobs", func(context.Context) health.Result {
		return jobsResult(s.Scheduler)
	})

	health.Register("database", health.Reel, "Database", func(context.Context) health.Result {
		path := filepath.Join(app.DataDir(), "data.db")
		st, err := os.Stat(path)
		if err != nil {
			return health.Result{State: health.Warn, Sentence: "The database file cannot be read: " + err.Error()}
		}
		written := st.ModTime()
		if wal, err := os.Stat(path + "-wal"); err == nil && wal.ModTime().After(written) {
			written = wal.ModTime()
		}
		return health.Result{State: health.OK, Sentence: fmt.Sprintf("%s · written %s", humanBytes(uint64(st.Size())), ago(written, time.Now()))}
	})

	registerMoreChecks(s)

	eng.Every = func() time.Duration { return everyOf(s.Scheduler, "health", 5*time.Minute) }
	var lastNeeds = -1
	var mu sync.Mutex
	s.Scheduler.Add(jobs.Spec{
		ID: "health", Name: "Health checks",
		Description: "Storage, SABnzbd, indexers, services and jobs.",
		Choices:     []jobs.Choice{jobs.Every(5 * time.Minute), jobs.Every(10 * time.Minute), jobs.Every(15 * time.Minute), jobs.Every(30 * time.Minute)},
		Default:     "5m", First: time.Minute,
		Run: func(ctx context.Context, r *jobs.Run) (string, error) {
			sum := eng.Run(ctx)
			mu.Lock()
			changed := sum.NeedsYou != lastNeeds
			lastNeeds = sum.NeedsYou
			mu.Unlock()
			if !changed {
				r.Quiet()
			}
			if sum.NeedsYou == 0 {
				return "All fine", nil
			}
			return fmt.Sprintf("%d need you (%s)", sum.NeedsYou, strings.TrimSuffix(sum.Sentence, ". Everything else is fine.")), nil
		},
	})
}

// commonDir is the longest folder two paths share ("/data/media" for /data/media/tv and /data/media/movies).
func commonDir(a, b string) string {
	pa, pb := strings.Split(filepath.Clean(a), "/"), strings.Split(filepath.Clean(b), "/")
	var out []string
	for i := 0; i < len(pa) && i < len(pb) && pa[i] == pb[i]; i++ {
		out = append(out, pa[i])
	}
	if dir := strings.Join(out, "/"); dir != "" {
		return dir
	}
	return "/"
}

// deviceOf is the filesystem a path is on (0 when unknown), so two roots on one disk make one free-space row.
func deviceOf(path string) uint64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		return uint64(sys.Dev)
	}
	return 0
}

func indexerResult(ix acquire.IndexerHealth, now time.Time) health.Result {
	calls := fmt.Sprintf("%s calls today", thousands(ix.APIUsed))
	if ix.APILimit > 0 {
		calls = fmt.Sprintf("%s of %s calls today", thousands(ix.APIUsed), thousands(ix.APILimit))
	}
	if !ix.RestingUntil.IsZero() {
		why := strings.TrimSuffix(ix.LastError, ".")
		if why == "" {
			why = "it did not answer"
		}
		return health.Result{
			State: health.Warn, Fix: "indexers", Right: calls,
			Sentence: fmt.Sprintf("Resting until %s: %s.", ix.RestingUntil.Local().Format("15:04"), lowerFirst(why)),
			Short:    ix.Name + " is resting",
		}
	}
	use := func(used, limit int) int {
		if limit <= 0 {
			return 0
		}
		return used * 100 / limit
	}
	apiPct, grabPct := use(ix.APIUsed, ix.APILimit), use(ix.GrabsUsed, ix.GrabLimit)
	switch {
	case apiPct >= 100 || grabPct >= 100:
		what := "calls"
		if grabPct >= 100 {
			what = "grabs"
		}
		return health.Result{State: health.Warn, Fix: "indexers", Right: calls, Sentence: fmt.Sprintf("All of today's %s are used; Reel waits for tomorrow.", what), Short: ix.Name + " is at its daily limit"}
	case apiPct >= 80 || grabPct >= 80:
		pct, what := apiPct, "calls"
		if grabPct > apiPct {
			pct, what = grabPct, "grabs"
		}
		return health.Result{State: health.Warn, Fix: "indexers", Right: calls, Sentence: fmt.Sprintf("%d %% of today's %s are used.", pct, what), Short: ix.Name + " is near its daily limit"}
	}
	sentence := calls
	if !ix.LastAnswer.IsZero() {
		sentence += " · last answer " + ago(ix.LastAnswer, now)
	}
	return health.Result{State: health.OK, Sentence: sentence}
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// keyCheck asks OpenSubtitles about its key at most every 30 minutes while it is accepted (each client is a key:
// outside builds a new one when the key changes), and on every run while it is refused, so a fix shows quickly.
type keyCheck struct {
	mu     sync.Mutex
	client *opensubs.Client
	at     time.Time
	last   health.Result
}

func (k *keyCheck) check(ctx context.Context, c *opensubs.Client) health.Result {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.client == c && time.Since(k.at) < 30*time.Minute && k.last.State == health.OK {
		return k.last
	}
	err := c.CheckKey(ctx)
	switch {
	case errors.Is(err, opensubs.ErrAuth):
		k.last = health.Result{State: health.Bad, Sentence: "The key was refused (401). Subtitles are paused until it is fixed.", Fix: "subtitles", Short: "OpenSubtitles refused its key"}
		logbook.Error(logbook.Subtitles, "OpenSubtitles refused the key (401). Subtitles are paused until it is fixed in Settings › Subtitles.", "error", err)
	case err != nil:
		k.last = health.Result{State: health.Warn, Sentence: "OpenSubtitles did not answer: " + err.Error(), Fix: "subtitles", Short: "OpenSubtitles is not answering"}
	default:
		k.last = health.Result{State: health.OK, Sentence: "The key is accepted."}
	}
	k.client, k.at = c, time.Now()
	return k.last
}

// everyOf is a job's interval, or def when the job is unknown.
func everyOf(sched *jobs.Scheduler, id string, def time.Duration) time.Duration {
	for _, st := range sched.Statuses() {
		if st.ID == id && st.IntervalSeconds > 0 {
			return time.Duration(st.IntervalSeconds) * time.Second
		}
	}
	return def
}

// jobsResult: bad when the jobs do not run, warn when one is late, else the next job that says something.
func jobsResult(sched *jobs.Scheduler) health.Result {
	if !sched.Running() {
		return health.Result{State: health.Bad, Sentence: "The background jobs are not running: nothing is downloaded, refreshed or scanned. Restart Reel.", Short: "the background jobs are not running", Fix: "/settings/logs?tab=schedules", FixLabel: "Schedules"}
	}
	var late []string
	var next *jobs.Status
	now := time.Now()
	statuses := sched.Statuses()
	for i := range statuses {
		st := &statuses[i]
		if st.Late {
			late = append(late, st.Name)
		}
		if st.Quiet || st.Running || st.NextAt == "" {
			continue
		}
		if next == nil || st.NextAt < next.NextAt {
			next = st
		}
	}
	fix, label := "/settings/logs?tab=schedules", "Schedules"
	if len(late) > 0 {
		return health.Result{State: health.Warn, Fix: fix, FixLabel: label, Sentence: fmt.Sprintf("Running late: %s.", strings.Join(late, ", ")), Short: strings.ToLower(late[0][:1]) + late[0][1:] + " is running late"}
	}
	sentence := "All ran on time."
	if next != nil {
		if t, err := time.Parse(time.RFC3339, next.NextAt); err == nil {
			sentence += fmt.Sprintf(" Next: %s %s.", lowerFirst(next.Name), inWords(t.Sub(now)))
		}
	}
	return health.Result{State: health.OK, Sentence: sentence, Fix: fix, FixLabel: label}
}

// inWords: "in 9 minutes", "in 2 hours", "in a moment".
func inWords(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "in a moment"
	case d < 2*time.Minute:
		return "in a minute"
	case d < time.Hour:
		return fmt.Sprintf("in %d minutes", int(d.Minutes()))
	case d < 2*time.Hour:
		return "in an hour"
	}
	return fmt.Sprintf("in %d hours", int(d.Hours()))
}

// registerMoreChecks is where checks of other parts join, in the group they belong to:
//   - Downloads › "stalled": downloads that have not moved for hours (acquire, stream A).
//   - Services › "omdb": the OMDb key and today's calls, when a key is set (stream F).
//
// Each is health.Register(id, group, name, fn) (or health.RegisterSet for several rows); a check with nothing to say
// returns health.Skip(). Rows sort within their group in registration order, so a check registered here comes after
// the built-in ones of its group.
func registerMoreChecks(s *Services) {
	health.Register("stalled", health.Downloads, "Stalled downloads", func(context.Context) health.Result { return stalledCheck(s.Acquire, time.Now()) })
	health.Register("omdb", health.Services, "OMDb ratings", func(context.Context) health.Result { return omdbCheck(s.Ratings) })
}

// omdbCheck shows the optional OMDb key's state from what the ratings service already knows (it never calls OMDb):
// no row without a key, a warning near or at the daily limit, a problem when the key is refused.
func omdbCheck(r *ratings.Service) health.Result {
	if r == nil {
		return health.Skip()
	}
	_, state, line := r.Health()
	switch state {
	case "off":
		return health.Skip()
	case "bad":
		return health.Result{State: health.Bad, Sentence: line, Fix: "services", Short: "OMDb refused its key"}
	case "warn":
		return health.Result{State: health.Warn, Sentence: line, Fix: "services", Short: "OMDb's daily limit is near"}
	}
	return health.Result{State: health.OK, Sentence: line}
}

// stalledCheck reports downloads without progress for StallAfter (6 hours) or more; nothing to say when none.
func stalledCheck(a *acquire.Service, now time.Time) health.Result {
	if a == nil {
		return health.Skip()
	}
	grabs, err := a.StalledGrabs()
	if err != nil || len(grabs) == 0 {
		return health.Skip()
	}
	hours := func(g acquire.GrabView) int {
		at, err := time.Parse("2006-01-02 15:04:05", g.StalledSince)
		if err != nil {
			return int(acquire.StallAfter.Hours())
		}
		return int(now.Sub(at).Hours())
	}
	giveUp := int(acquire.StallGiveUp.Hours())
	if len(grabs) == 1 {
		g := grabs[0]
		return health.Result{
			State:    health.Warn,
			Sentence: fmt.Sprintf("%s has not moved for %d hours. At %d hours Reel removes it and tries another release.", g.Title, hours(g), giveUp),
			Fix:      "/activity", FixLabel: "Open in Activity",
			Short: fmt.Sprintf("%s has not moved for %d hours", g.Title, hours(g)),
		}
	}
	names := make([]string, 0, len(grabs))
	for i, g := range grabs {
		if i == 3 {
			names = append(names, fmt.Sprintf("%d more", len(grabs)-3))
			break
		}
		names = append(names, fmt.Sprintf("%s (%d h)", g.Title, hours(g)))
	}
	return health.Result{
		State:    health.Warn,
		Sentence: fmt.Sprintf("%d downloads have not moved for hours: %s. At %d hours Reel removes each and tries another release.", len(grabs), strings.Join(names, ", "), giveUp),
		Fix:      "/activity", FixLabel: "Open in Activity",
		Short: fmt.Sprintf("%d downloads are stalled", len(grabs)),
	}
}
