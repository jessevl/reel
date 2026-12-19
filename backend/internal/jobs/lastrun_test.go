// @file lastrun_test.go
// @description A job's last run survives a restart (a second Scheduler on the same database shows it), a missed daily
// job is caught up once with spaced delays, a job that never ran and one that ran in time are not, and "late" counts
// from the stored last run.
package jobs

import (
	"context"
	"testing"
	"time"

	"reel/internal/settings"
	"reel/internal/testutil"
)

func persistent(t *testing.T) (*Scheduler, func() *Scheduler) {
	app := testutil.NewApp(t)
	mk := func() *Scheduler { return &Scheduler{App: app, Settings: settings.New(app, "test-secret")} }
	return mk(), mk
}

func daily(id string) Spec {
	return Spec{ID: id, Name: id, Choices: []Choice{Every(6 * time.Hour), DailyAt(3)}, Default: "at-03",
		Run: func(context.Context, *Run) (string, error) { return "3 folders", nil }}
}

func TestLastRunSurvivesARestart(t *testing.T) {
	s, restart := persistent(t)
	s.Add(daily("scan"))
	s.Add(Spec{ID: "bad", Name: "bad", Choices: []Choice{Every(time.Hour)}, Run: func(context.Context, *Run) (string, error) {
		return "", context.DeadlineExceeded
	}})
	s.runOnce(context.Background(), s.find("scan"))
	s.runOnce(context.Background(), s.find("bad"))

	s2 := restart()
	s2.Add(daily("scan"))
	s2.Add(Spec{ID: "bad", Name: "bad", Choices: []Choice{Every(time.Hour)}})
	got := map[string]Status{}
	for _, st := range s2.Statuses() {
		got[st.ID] = st
	}
	if l := got["scan"].Last; l == nil || l.Summary != "3 folders" || l.Failed || l.StartedAt.IsZero() {
		t.Errorf("scan after a restart: %+v", l)
	}
	if l := got["bad"].Last; l == nil || !l.Failed || l.Summary == "" {
		t.Errorf("failed run after a restart: %+v", l)
	}
	// Running again replaces the row, it does not add one.
	s2.runOnce(context.Background(), s2.find("scan"))
	var n int
	_ = s2.App.DB().NewQuery(`SELECT COUNT(*) FROM job_runs WHERE job_id = 'scan'`).Row(&n)
	if n != 1 {
		t.Errorf("rows for scan = %d", n)
	}
}

func TestMissedDailyJobIsCaughtUpOnceAndSpaced(t *testing.T) {
	s, restart := persistent(t)
	for _, id := range []string{"scan", "lists"} {
		s.Add(daily(id))
		s.runOnce(context.Background(), s.find(id))
	}
	// Reel was off for two nights.
	s2 := restart()
	s2.Now = func() time.Time { return time.Now().Add(50 * time.Hour) }
	var delays []time.Duration
	start := s2.now()
	for _, id := range []string{"scan", "lists"} {
		s2.Add(daily(id))
		j := s2.find(id)
		s2.loadLast(j)
		at, ok := s2.catchUp(j, start)
		if !ok {
			t.Fatalf("%s: not caught up", id)
		}
		delays = append(delays, at.Sub(start))
	}
	if delays[0] != catchUpFirst || delays[1] != catchUpFirst+catchUpStep {
		t.Errorf("delays %v", delays)
	}

	// Reel restarted within the day: nothing was missed. A job that never ran is not caught up either.
	s3 := restart()
	s3.Add(daily("scan"))
	j := s3.find("scan")
	s3.loadLast(j)
	if _, ok := s3.catchUp(j, time.Now().Add(time.Minute)); ok {
		t.Error("a job that ran an instant ago was caught up")
	}
	s3.Add(daily("never"))
	if _, ok := s3.catchUp(s3.find("never"), time.Now()); ok {
		t.Error("a job that never ran was caught up")
	}
}

func TestLateCountsFromTheStoredLastRun(t *testing.T) {
	s, restart := persistent(t)
	s.Add(Spec{ID: "rss", Name: "rss", Choices: []Choice{Every(15 * time.Minute)}, First: time.Hour, Run: func(context.Context, *Run) (string, error) { return "ok", nil }})
	s.runOnce(context.Background(), s.find("rss"))

	s2 := restart()
	s2.Add(Spec{ID: "rss", Name: "rss", Choices: []Choice{Every(15 * time.Minute)}, First: time.Hour})
	s2.running = true
	s2.started = time.Now().Add(-time.Minute)
	s2.Now = func() time.Time { return time.Now().Add(3 * time.Hour) }
	// Within the start-up grace a restart is not the job's fault.
	s2.started = s2.now().Add(-time.Minute)
	if st := s2.Statuses()[0]; st.Late {
		t.Error("late during the start-up grace")
	}
	s2.started = s2.now().Add(-time.Hour)
	if st := s2.Statuses()[0]; !st.Late {
		t.Errorf("not late three hours after the last run: %+v", st)
	}
}
