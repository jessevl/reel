// @file builtin.go
// @description Reel's own jobs, in the order the Schedules page lists them: following downloads, the RSS check, the
// missing search, the library scan, the TMDB refresh, reading new files, subtitles, list sync, emptying the
// replaced-files folder and tidying playback sessions. The health checks join from internal/server.
// Used by: Scheduler (added once, before any job another package adds).
//
// The minimums are the first choice of each list: indexers are read no more than every 10 minutes, the missing
// search runs at most every 30 minutes. A job whose service is not set up does nothing and says so.
package jobs

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
)

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func (s *Scheduler) builtinSpecs() []Spec {
	var specs []Spec
	if s.Acquire != nil {
		specs = append(specs,
			Spec{
				ID: "downloads", Name: "Follow downloads",
				Description: "Reads SABnzbd's queue and history, and imports what finished: every 5 seconds while something downloads, else every minute.",
				Choices:     []Choice{{ID: "auto", Label: "Every 5 s to 1 min", Every: time.Minute, At: -1}},
				Adaptive: func(every time.Duration) time.Duration {
					if s.Acquire.Active() {
						return 5 * time.Second
					}
					return every
				},
				First: 10 * time.Second, Quiet: true,
				Run: func(ctx context.Context, _ *Run) (string, error) {
					if err := s.Acquire.Sync(ctx); err != nil {
						return "", err
					}
					var n int
					_ = s.Acquire.App.DB().NewQuery(`SELECT COUNT(*) FROM grabs WHERE state IN ('queued','downloading','importing')`).Row(&n)
					if n == 0 {
						return "Nothing downloading", nil
					}
					return plural(n, "download", "downloads") + " on the way", nil
				},
			},
			Spec{
				ID: "rss", Name: "Check indexers for new releases",
				Description: "Reads each indexer's newest releases and grabs what is wanted.",
				Choices:     []Choice{Every(10 * time.Minute), Every(15 * time.Minute), Every(20 * time.Minute), Every(30 * time.Minute), Every(time.Hour)},
				Default:     "15m", MinutesKey: "acquire.rss_minutes", First: 2 * time.Minute,
				Run: func(ctx context.Context, _ *Run) (string, error) {
					n, err := s.Acquire.RSSSync(ctx)
					if err != nil {
						return "", err
					}
					if n == 0 {
						return "Nothing new wanted", nil
					}
					return plural(n, "release", "releases") + " grabbed", nil
				},
			},
			Spec{
				ID: "missing", Name: "Search for what is missing",
				Description: "Searches wanted episodes and films, oldest first, within the daily budget.",
				Choices:     []Choice{Every(30 * time.Minute), Every(time.Hour), Every(2 * time.Hour), Every(3 * time.Hour), Every(6 * time.Hour)},
				Default:     "1h", First: 20 * time.Minute,
				Run: func(ctx context.Context, _ *Run) (string, error) {
					every := s.choice(s.mustSpec("missing")).Every
					perDay := s.Settings.Int("acquire.missing_per_day", 40)
					per := int(int64(perDay)*int64(every)/int64(24*time.Hour)) + 1
					n := s.Acquire.MissingSearch(ctx, per)
					if n == 0 {
						return "Nothing to search", nil
					}
					return plural(n, "search", "searches"), nil
				},
			},
		)
	}
	if s.Library != nil {
		specs = append(specs,
			Spec{
				ID: "scan", Name: "Scan the library",
				Description: "Finds new and gone files in both folders.",
				Choices:     []Choice{Every(6 * time.Hour), Every(12 * time.Hour), DailyAt(1), DailyAt(2), DailyAt(3), DailyAt(4), DailyAt(5)},
				Default:     "at-03", Run: s.runScan,
			},
			Spec{
				ID: "metadata", Name: "Refresh titles from TMDB",
				Description: "New episodes, dates, pictures and ratings: airing series after 12 hours, the rest less often.",
				Choices:     []Choice{Every(15 * time.Minute), Every(30 * time.Minute), Every(time.Hour), Every(3 * time.Hour), Every(6 * time.Hour)},
				Default:     "30m", First: 5 * time.Minute,
				Run: func(ctx context.Context, _ *Run) (string, error) {
					n, err := s.Library.RefreshDue(ctx, 40)
					if err != nil {
						return "", err
					}
					if n == 0 {
						return "Nothing due", nil
					}
					return plural(n, "title", "titles") + " refreshed", nil
				},
			},
			Spec{
				ID: "probe", Name: "Read new files",
				Description: "Reads the codecs, tracks and length of files that came in.",
				Choices:     []Choice{Every(2 * time.Minute)}, First: time.Minute, Quiet: true,
				Run: func(ctx context.Context, _ *Run) (string, error) {
					n := s.Library.ProbePending(ctx, 25)
					if n == 0 {
						return "Nothing new", nil
					}
					return plural(n, "file", "files") + " read", nil
				},
			},
		)
	}
	if s.Play != nil {
		specs = append(specs, Spec{
			ID: "subtitles", Name: "Look for subtitles",
			Description: "For files never searched, in the languages you want.",
			Choices:     []Choice{Every(30 * time.Minute), Every(time.Hour), Every(3 * time.Hour), Every(6 * time.Hour), Every(12 * time.Hour)},
			Default:     "30m", First: 15 * time.Minute,
			Run: func(ctx context.Context, _ *Run) (string, error) {
				if _, err := s.Play.Clients.OpenSubtitles(); err != nil {
					return "OpenSubtitles is not set up", nil
				}
				n := s.Play.SubtitlePass(ctx, 30)
				if n == 0 {
					return "None found", nil
				}
				return plural(n, "subtitle", "subtitles") + " found", nil
			},
		})
	}
	if s.Discover != nil {
		specs = append(specs, Spec{
			ID: "lists", Name: "Sync lists",
			Description: "Reads the lists the household follows and adds their titles where asked.",
			Choices:     []Choice{Every(6 * time.Hour), Every(12 * time.Hour), DailyAt(1), DailyAt(2), DailyAt(3)},
			Default:     "at-02",
			Run: func(ctx context.Context, _ *Run) (string, error) {
				var n int
				_ = s.Discover.App.DB().NewQuery(`SELECT COUNT(*) FROM lists`).Row(&n)
				if n == 0 {
					return "No lists followed", nil
				}
				s.Discover.SyncAll(ctx)
				return plural(n, "list", "lists") + " synced", nil
			},
		})
	}
	if s.Library != nil {
		specs = append(specs, Spec{
			ID: "replaced", Name: "Empty the replaced-files folder",
			Description: "Deletes replaced and removed files once they are older than the days kept in Settings › Library.",
			Choices:     []Choice{Every(6 * time.Hour), Every(12 * time.Hour), DailyAt(4), DailyAt(5), DailyAt(6)},
			Default:     "at-05",
			Run: func(context.Context, *Run) (string, error) {
				n := s.Library.PurgeReplaced()
				if n == 0 {
					return "Nothing old enough", nil
				}
				return plural(n, "day's folder", "days' folders") + " emptied", nil
			},
		})
	}
	if s.Play != nil {
		specs = append(specs, Spec{
			ID: "streams", Name: "Tidy playback sessions",
			Description: "Ends repackaged streams nobody has watched for 3 minutes.",
			Choices:     []Choice{Every(30 * time.Second)}, First: 30 * time.Second, Quiet: true,
			Run: func(context.Context, *Run) (string, error) {
				s.Play.Streams.Sweep()
				return "", nil
			},
		})
	}
	return specs
}

func (s *Scheduler) mustSpec(id string) Spec {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.find(id); j != nil {
		return j.spec
	}
	return Spec{Choices: []Choice{Every(time.Hour)}}
}

// libraryFolders counts the title folders under both roots, for the scan's progress.
func (s *Scheduler) libraryFolders() int {
	n := 0
	for _, kind := range []string{"series", "film"} {
		entries, err := os.ReadDir(s.Library.Root(kind))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !strings.HasPrefix(e.Name(), "@") {
				n++
			}
		}
	}
	return n
}

// runScan starts the library scan (or follows one already running) and reports its progress until it ends.
func (s *Scheduler) runScan(ctx context.Context, r *Run) (string, error) {
	total := s.libraryFolders()
	s.Library.StartScan()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		st := s.Library.Status()
		r.Progress(min(st.Folders, total), total)
		if !st.Running {
			if st.Error != "" {
				return "", fmt.Errorf("%s", st.Error)
			}
			parts := []string{plural(st.Folders, "folder", "folders")}
			if st.NewFiles > 0 {
				parts = append(parts, plural(st.NewFiles, "new file", "new files"))
			}
			if st.Gone > 0 {
				parts = append(parts, fmt.Sprintf("%d gone", st.Gone))
			}
			if st.NeedsMatch > 0 {
				parts = append(parts, fmt.Sprintf("%d need a match", st.NeedsMatch))
			}
			return strings.Join(parts, " · "), nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-tick.C:
		}
	}
}
