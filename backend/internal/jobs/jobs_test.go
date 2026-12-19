// @file jobs_test.go
// @description The scheduler's registry: choices and their labels, the next run of interval and daily jobs, a stored
// choice (and a minutes setting raised to its floor), SetEvery refusing what is not a choice, Run now with progress,
// its result and its log line, a running job refusing a second Run now, and late jobs.
package jobs

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"reel/internal/logbook"
	"reel/internal/settings"
	"reel/internal/testutil"
)

func TestChoices(t *testing.T) {
	cases := map[Choice][2]string{
		Every(30 * time.Second):   {"30s", "Every 30 seconds"},
		Every(time.Minute):        {"1m", "Every minute"},
		Every(15 * time.Minute):   {"15m", "Every 15 minutes"},
		Every(time.Hour):          {"1h", "Every hour"},
		Every(6 * time.Hour):      {"6h", "Every 6 hours"},
		Every(7 * 24 * time.Hour): {"7d", "Every week"},
		DailyAt(3):                {"at-03", "Every night at 03:00"},
		DailyAt(14):               {"at-14", "Every day at 14:00"},
	}
	for c, want := range cases {
		if c.ID != want[0] || c.Label != want[1] {
			t.Errorf("%+v: want %v", c, want)
		}
	}
}

func newScheduler(t *testing.T) *Scheduler {
	app := testutil.NewApp(t)
	return &Scheduler{Settings: settings.New(app, "test-secret")}
}

func TestPlanAndStoredChoice(t *testing.T) {
	s := newScheduler(t)
	daily := Spec{ID: "scan", Choices: []Choice{Every(6 * time.Hour), DailyAt(3)}, Default: "at-03"}
	from := time.Date(2026, 11, 16, 2, 30, 0, 0, time.Local)
	if got := s.plan(daily, from); !got.Equal(time.Date(2026, 11, 16, 3, 0, 0, 0, time.Local)) {
		t.Errorf("before 03:00: %v", got)
	}
	from = time.Date(2026, 11, 16, 3, 0, 0, 0, time.Local)
	if got := s.plan(daily, from); !got.Equal(time.Date(2026, 11, 17, 3, 0, 0, 0, time.Local)) {
		t.Errorf("at 03:00: %v", got)
	}

	s.Add(daily)
	if err := s.SetEvery("scan", "6h"); err != nil {
		t.Fatal(err)
	}
	if got := s.plan(daily, from); !got.Equal(from.Add(6 * time.Hour)) {
		t.Errorf("after choosing 6h: %v", got)
	}
	if err := s.SetEvery("scan", "1m"); !errors.Is(err, ErrChoice) {
		t.Errorf("a choice not offered: %v", err)
	}
	if err := s.SetEvery("nope", "6h"); !errors.Is(err, ErrUnknown) {
		t.Errorf("unknown job: %v", err)
	}

	// A minutes setting below the floor is raised to it; a value off the list shows as itself.
	rss := Spec{ID: "rss", Choices: []Choice{Every(10 * time.Minute), Every(15 * time.Minute)}, Default: "15m", MinutesKey: "acquire.rss_minutes"}
	s.Add(rss)
	if c := s.choice(rss); c.ID != "15m" {
		t.Errorf("default: %+v", c)
	}
	_ = s.Settings.Update(map[string]any{"acquire.rss_minutes": 3}, settings.SystemScope)
	if c := s.choice(rss); c.ID != "10m" {
		t.Errorf("below the floor: %+v", c)
	}
	_ = s.Settings.Update(map[string]any{"acquire.rss_minutes": 25}, settings.SystemScope)
	if c := s.choice(rss); c.ID != "25m" || c.Label != "Every 25 minutes" {
		t.Errorf("off the list: %+v", c)
	}
	if err := s.SetEvery("rss", "10m"); err != nil || s.Settings.Int("acquire.rss_minutes", 0) != 10 {
		t.Errorf("stored as minutes: %v %d", err, s.Settings.Int("acquire.rss_minutes", 0))
	}
	var st Status
	for _, x := range s.Statuses() {
		if x.ID == "rss" {
			st = x
		}
	}
	if st.Every != "10m" || len(st.Choices) != 2 || st.Fixed {
		t.Errorf("status: %+v", st)
	}
}

func TestRunNowProgressAndLog(t *testing.T) {
	s := newScheduler(t)
	release := make(chan struct{})
	started := make(chan struct{})
	s.Add(Spec{ID: "work", Name: "Do the work", Choices: []Choice{Every(time.Hour)}, Run: func(ctx context.Context, r *Run) (string, error) {
		r.Progress(3, 10)
		close(started)
		<-release
		return "7 things done", nil
	}})
	if err := s.RunNow("work"); err != nil {
		t.Fatal(err)
	}
	<-started
	st := s.Statuses()[0]
	if !st.Running || st.Progress == nil || st.Progress.Done != 3 || st.Progress.Total != 10 || !st.Fixed {
		t.Errorf("running: %+v", st)
	}
	if err := s.RunNow("work"); !errors.Is(err, ErrRunning) {
		t.Errorf("second run now: %v", err)
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for s.Statuses()[0].Running && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	st = s.Statuses()[0]
	if st.Running || st.Last == nil || st.Last.Summary != "7 things done" || st.Last.Failed {
		t.Fatalf("after: %+v", st)
	}
	page := logbook.Default().Query(logbook.Filter{Area: logbook.Jobs, Q: "do the work"})
	if len(page.Entries) == 0 || page.Entries[0].Message != "Do the work: 7 things done." {
		t.Errorf("log: %+v", page.Entries)
	}
}

func TestFailuresLoggedOnce(t *testing.T) {
	s := newScheduler(t)
	s.Add(Spec{ID: "flaky", Name: "Flaky job", Choices: []Choice{Every(time.Minute)}, Run: func(context.Context, *Run) (string, error) {
		return "", errors.New("SABnzbd did not answer")
	}})
	for i := 0; i < 3; i++ {
		s.runOnce(context.Background(), s.find("flaky"))
	}
	page := logbook.Default().Query(logbook.Filter{Area: logbook.Jobs, Q: "flaky job failed"})
	if len(page.Entries) != 1 || !strings.Contains(page.Entries[0].Message, "SABnzbd did not answer.") {
		t.Errorf("logged %d times: %+v", len(page.Entries), page.Entries)
	}
	if st := s.Statuses()[0]; !st.Last.Failed || st.Last.Summary != "SABnzbd did not answer." {
		t.Errorf("last: %+v", st.Last)
	}
}

func TestLate(t *testing.T) {
	s := newScheduler(t)
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.Local)
	s.Now = func() time.Time { return now }
	s.Add(Spec{ID: "rss", Name: "RSS", Choices: []Choice{Every(15 * time.Minute)}, Run: func(context.Context, *Run) (string, error) { return "", nil }})
	j := s.find("rss")
	j.next = now.Add(-20 * time.Minute)
	if s.Statuses()[0].Late {
		t.Error("late after 20 minutes of a 15-minute job")
	}
	j.next = now.Add(-31 * time.Minute)
	if !s.Statuses()[0].Late {
		t.Error("not late after twice its interval")
	}
}
