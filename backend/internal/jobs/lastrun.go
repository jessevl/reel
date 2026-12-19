// @file lastrun.go
// @description A job's last run kept in the database (collection job_runs, one row per job), so Schedules shows the
// real last run after a restart, "late" counts from it, and a daily job whose hour passed while Reel was off runs once
// shortly after start-up.
// Used by: Scheduler (runOnce saves, loop and Statuses load).
//
// Catch-up: a daily job (scan, lists, replaced) with a stored last run whose next slot has passed before the start
// runs once, after a delay that grows with each job caught up (2 minutes, then 1 minute more each), so the jobs never
// start together and indexers are not asked at once. A job that never ran is not caught up: nothing says it missed
// anything.
package jobs

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/store"
)

const (
	// catchUpFirst and catchUpStep space the catch-up runs after start-up.
	catchUpFirst = 2 * time.Minute
	catchUpStep  = time.Minute
	// quietSaveEvery throttles the saves of quiet jobs that succeed (downloads run every 5 seconds).
	quietSaveEvery = 10 * time.Minute
	// startGrace is how long after start-up the stored last run does not make a job late.
	startGrace = 5 * time.Minute
)

type runRow struct {
	JobID      string `db:"job_id"`
	StartedAt  string `db:"started_at"`
	DurationMS int64  `db:"duration_ms"`
	Summary    string `db:"summary"`
	Failed     bool   `db:"failed"`
}

// loadLast reads a job's stored last run once, unless it already has one from this process.
func (s *Scheduler) loadLast(j *job) {
	s.mu.Lock()
	if j.loaded || s.App == nil {
		s.mu.Unlock()
		return
	}
	j.loaded = true
	s.mu.Unlock()
	var row runRow
	if err := s.App.DB().Select("job_id", "started_at", "duration_ms", "summary", "failed").From("job_runs").
		Where(dbx.HashExp{"job_id": j.spec.ID}).One(&row); err != nil {
		return
	}
	at := store.ParseStamp(row.StartedAt)
	if at.IsZero() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if j.last == nil {
		j.last = &LastRun{StartedAt: at, DurationMS: row.DurationMS, Summary: row.Summary, Failed: row.Failed}
		j.savedAt = s.now()
	}
}

// saveLast stores a job's last run. A failure to store is only logged: the run itself is done.
func (s *Scheduler) saveLast(j *job, l LastRun) {
	if s.App == nil {
		return
	}
	s.mu.Lock()
	if j.spec.Quiet && !l.Failed && s.now().Sub(j.savedAt) < quietSaveEvery {
		s.mu.Unlock()
		return
	}
	j.savedAt = s.now()
	s.mu.Unlock()
	db := s.App.DB()
	if db == nil { // the app is not (or no longer) running: a job finished after shutdown
		return
	}
	_, err := db.NewQuery(`INSERT INTO job_runs (id, job_id, started_at, duration_ms, summary, failed)
		VALUES ({:id}, {:job}, {:at}, {:ms}, {:summary}, {:failed})
		ON CONFLICT(job_id) DO UPDATE SET started_at = excluded.started_at, duration_ms = excluded.duration_ms,
		summary = excluded.summary, failed = excluded.failed`).
		Bind(dbx.Params{"id": store.NewID(), "job": j.spec.ID, "at": store.Stamp(l.StartedAt), "ms": l.DurationMS, "summary": l.Summary, "failed": l.Failed}).Execute()
	if err != nil && s.Log != nil {
		s.Log.Warn("job: could not keep the last run", "job", j.spec.ID, "error", err)
	}
}

// catchUp says when a daily job that missed its slot while Reel was off runs: after a delay, one job at a time.
// ok is false when nothing was missed.
func (s *Scheduler) catchUp(j *job, start time.Time) (time.Time, bool) {
	if s.choice(j.spec).At < 0 {
		return time.Time{}, false
	}
	s.mu.Lock()
	last := j.last
	s.mu.Unlock()
	if last == nil || s.plan(j.spec, last.StartedAt).After(start) {
		return time.Time{}, false
	}
	s.mu.Lock()
	delay := catchUpFirst + time.Duration(s.caught)*catchUpStep
	s.caught++
	s.mu.Unlock()
	return start.Add(delay), true
}
