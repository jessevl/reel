// @file jobs.go
// @description The scheduler: the background work that keeps Reel current, as a registry of jobs. Each job has a
// name and one line in plain words, how often it runs (a choice from its own short list, kept in the settings store,
// so the safe minimums are the list's floor), its last run (start, duration, the one-line result it returns), its next
// run, whether it runs now and how far it is, and Run now. The built-in jobs are in builtin.go.
// Used by: cmd/reel (Start on serve, Stop on terminate), internal/server (wiring, the health job, routes). Tests never
// Start it; they call RunNow, which runs a job once in the background.
//
// Each job runs in its own goroutine and never overlaps itself. A failed run is logged under Jobs (once per distinct
// error an hour, so a job failing every few seconds does not flood the log) and waits for its next turn. Successful
// runs are logged with their result, except quiet jobs (downloads, playback sessions, reading new files) and runs
// that ask not to be (Run.Quiet).
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"reel/internal/acquire"
	"reel/internal/discover"
	"reel/internal/library"
	"reel/internal/logbook"
	"reel/internal/outside"
	"reel/internal/play"
	"reel/internal/settings"
)

// Choice is one "how often" a job offers: every so long, or every day at an hour (local time).
type Choice struct {
	ID    string        `json:"id"`
	Label string        `json:"label"`
	Every time.Duration `json:"-"`
	// At is the hour of day (0-23) for a daily job, -1 for an interval.
	At int `json:"-"`
}

// interval is how long a turn lasts, for "late" and the summary.
func (c Choice) interval() time.Duration {
	if c.At >= 0 {
		return 24 * time.Hour
	}
	return c.Every
}

// Every is the choice "every d" ("Every 15 minutes", "Every hour", "Every 6 hours").
func Every(d time.Duration) Choice {
	c := Choice{Every: d, At: -1}
	switch {
	case d < time.Minute:
		c.ID, c.Label = fmt.Sprintf("%ds", int(d.Seconds())), fmt.Sprintf("Every %d seconds", int(d.Seconds()))
	case d < time.Hour:
		m := int(d.Minutes())
		c.ID, c.Label = fmt.Sprintf("%dm", m), fmt.Sprintf("Every %d minutes", m)
		if m == 1 {
			c.Label = "Every minute"
		}
	case d < 7*24*time.Hour:
		h := int(d.Hours())
		c.ID, c.Label = fmt.Sprintf("%dh", h), fmt.Sprintf("Every %d hours", h)
		if h == 1 {
			c.Label = "Every hour"
		}
	default:
		c.ID, c.Label = "7d", "Every week"
	}
	return c
}

// DailyAt is the choice "every day at hour:00" ("Every night at 03:00" before six in the morning).
func DailyAt(hour int) Choice {
	word := "day"
	if hour < 6 {
		word = "night"
	}
	return Choice{ID: fmt.Sprintf("at-%02d", hour), Label: fmt.Sprintf("Every %s at %02d:00", word, hour), At: hour}
}

// Spec describes a job.
type Spec struct {
	ID          string
	Name        string
	Description string
	// Choices are the "how often" a person may pick; the first is the most frequent allowed. One choice: fixed.
	Choices []Choice
	// Default is the choice id used until a person picks one.
	Default string
	// MinutesKey keeps the choice in an existing whole-minutes setting (RSS: acquire.rss_minutes) instead of
	// jobs.<id>.every; a stored value below the first choice is raised to it.
	MinutesKey string
	// Adaptive, when set, turns the chosen interval into the wait after a run (downloads: 5 s while something downloads).
	Adaptive func(every time.Duration) time.Duration
	// First is the wait before the first run after start (interval choices; daily ones wait for their hour).
	First time.Duration
	// Quiet jobs log only their failures.
	Quiet bool
	// Run does the work and returns one line on what it did ("2 grabbed"); "" says nothing.
	Run func(ctx context.Context, r *Run) (string, error)
}

// Run is a job's run in progress: it reports how far it is.
type Run struct {
	mu          sync.Mutex
	done, total int
	quiet       bool
}

// Progress says n of m are done.
func (r *Run) Progress(n, m int) {
	r.mu.Lock()
	r.done, r.total = n, m
	r.mu.Unlock()
}

// Quiet asks that this run's result is not logged (nothing changed).
func (r *Run) Quiet() {
	r.mu.Lock()
	r.quiet = true
	r.mu.Unlock()
}

// LastRun is what a job's last run did.
type LastRun struct {
	StartedAt  time.Time `json:"started_at"`
	DurationMS int64     `json:"duration_ms"`
	Summary    string    `json:"summary"`
	Failed     bool      `json:"failed"`
}

type job struct {
	spec Spec
	kick chan struct{}
	wake chan struct{}

	running   bool
	started   time.Time
	run       *Run
	last      *LastRun
	next      time.Time
	loggedErr string
	loggedAt  time.Time
	loaded    bool      // the stored last run was read
	savedAt   time.Time // when the last run was stored
}

// Scheduler runs the jobs.
type Scheduler struct {
	Acquire  *acquire.Service
	Library  *library.Service
	Play     *play.Service
	Discover *discover.Service
	Settings *settings.Service
	Log      *slog.Logger
	// App keeps each job's last run in the database (nil: in memory only, as in most tests).
	App core.App
	// Now is the clock (nil: time.Now).
	Now func() time.Time

	mu      sync.Mutex
	jobs    []*job
	builtin bool
	running bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	ctx     context.Context
	started time.Time
	caught  int // jobs caught up since start, for spacing them
}

func (s *Scheduler) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// ErrUnknown, ErrRunning and ErrChoice are the refusals of RunNow and SetEvery.
var (
	ErrUnknown = errors.New("no such job")
	ErrRunning = errors.New("the job is running")
	ErrChoice  = errors.New("not one of the job's choices")
)

// Add registers a job; a job with the same id is replaced. Jobs added after Start start at once.
func (s *Scheduler) Add(spec Spec) {
	s.mu.Lock()
	s.addBuiltinLocked()
	j := &job{spec: spec, kick: make(chan struct{}, 1), wake: make(chan struct{}, 1)}
	replaced := false
	for i, old := range s.jobs {
		if old.spec.ID == spec.ID {
			s.jobs[i], replaced = j, true
		}
	}
	if !replaced {
		s.jobs = append(s.jobs, j)
	}
	running, ctx := s.running, s.ctx
	s.mu.Unlock()
	if running && !replaced {
		s.wg.Add(1)
		go s.loop(ctx, j)
	}
}

// addBuiltinLocked adds the built-in jobs once, first in the list. s.mu is held.
func (s *Scheduler) addBuiltinLocked() {
	if s.builtin {
		return
	}
	s.builtin = true
	var own []*job
	for _, spec := range s.builtinSpecs() {
		own = append(own, &job{spec: spec, kick: make(chan struct{}, 1), wake: make(chan struct{}, 1)})
	}
	s.jobs = append(own, s.jobs...)
}

func (s *Scheduler) find(id string) *job {
	for _, j := range s.jobs {
		if j.spec.ID == id {
			return j
		}
	}
	return nil
}

// Start starts every job.
func (s *Scheduler) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return
	}
	s.addBuiltinLocked()
	s.running = true
	s.started = s.now()
	ctx, cancel := context.WithCancel(context.Background())
	s.ctx, s.cancel = ctx, cancel
	for _, j := range s.jobs {
		s.wg.Add(1)
		go s.loop(ctx, j)
	}
}

// Running reports whether the jobs run.
func (s *Scheduler) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Stop stops the jobs and waits for the running ones.
func (s *Scheduler) Stop() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	s.running = false
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
	if s.Play != nil {
		s.Play.Streams.Shutdown()
	}
}

// choice is the job's current choice.
func (s *Scheduler) choice(spec Spec) Choice {
	def := spec.Choices[0]
	for _, c := range spec.Choices {
		if c.ID == spec.Default {
			def = c
		}
	}
	if s.Settings == nil || len(spec.Choices) == 1 {
		return def
	}
	if spec.MinutesKey != "" {
		m := s.Settings.Int(spec.MinutesKey, int(def.Every/time.Minute))
		d := time.Duration(m) * time.Minute
		if floor := spec.Choices[0].Every; d < floor {
			d = floor
		}
		for _, c := range spec.Choices {
			if c.At < 0 && c.Every == d {
				return c
			}
		}
		return Every(d)
	}
	id := s.Settings.String("jobs." + spec.ID + ".every")
	for _, c := range spec.Choices {
		if c.ID == id {
			return c
		}
	}
	return def
}

// plan is when a job runs next after from.
func (s *Scheduler) plan(spec Spec, from time.Time) time.Time {
	c := s.choice(spec)
	if c.At >= 0 {
		l := from.Local()
		at := time.Date(l.Year(), l.Month(), l.Day(), c.At, 0, 0, 0, time.Local)
		if !at.After(from) {
			at = time.Date(l.Year(), l.Month(), l.Day()+1, c.At, 0, 0, 0, time.Local)
		}
		return at
	}
	every := c.Every
	if spec.Adaptive != nil {
		every = spec.Adaptive(every)
	}
	return from.Add(every)
}

func (s *Scheduler) setNext(j *job, t time.Time) {
	s.mu.Lock()
	j.next = t
	s.mu.Unlock()
}

func (s *Scheduler) loop(ctx context.Context, j *job) {
	defer s.wg.Done()
	start := s.now()
	s.loadLast(j)
	next := start.Add(j.spec.First)
	if c := s.choice(j.spec); c.At >= 0 || j.spec.First == 0 {
		next = s.plan(j.spec, start)
	}
	if at, ok := s.catchUp(j, start); ok {
		next = at
	}
	for {
		s.setNext(j, next)
		wait := time.Until(next)
		if wait < 0 {
			wait = 0
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-j.wake:
			timer.Stop()
			base := start
			s.mu.Lock()
			if j.last != nil {
				base = j.last.StartedAt.Add(time.Duration(j.last.DurationMS) * time.Millisecond)
			}
			s.mu.Unlock()
			next = s.plan(j.spec, base)
			if now := s.now(); next.Before(now) {
				next = now.Add(time.Second)
			}
			continue
		case <-j.kick:
			timer.Stop()
		case <-timer.C:
		}
		s.runOnce(ctx, j)
		if ctx.Err() != nil {
			return
		}
		next = s.plan(j.spec, s.now())
	}
}

// runOnce runs a job now, marking it running; false when it already runs.
func (s *Scheduler) runOnce(ctx context.Context, j *job) bool {
	s.mu.Lock()
	if j.running {
		s.mu.Unlock()
		return false
	}
	r := &Run{}
	j.running, j.started, j.run = true, s.now(), r
	started := j.started
	s.mu.Unlock()

	runCtx, cancel := context.WithTimeout(ctx, 6*time.Hour)
	var (
		summary string
		err     error
	)
	func() {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("it stopped unexpectedly: %v", p)
				if s.Log != nil {
					s.Log.Error("job panicked", "job", j.spec.ID, "panic", p)
				}
			}
		}()
		summary, err = j.spec.Run(runCtx, r)
	}()
	cancel()
	took := s.now().Sub(started)
	if ctx.Err() != nil && err != nil {
		// Stopping, not failing.
		err = nil
	}
	if outside.IsNotSetUp(err) {
		// A service that is not set up is not a failure: the job says so and waits (Health asks for the set-up).
		summary, err = err.Error(), nil
	}

	s.mu.Lock()
	j.running, j.run = false, nil
	j.last = &LastRun{StartedAt: started, DurationMS: took.Milliseconds(), Summary: summary, Failed: err != nil}
	if err != nil {
		j.last.Summary = sentence(err.Error())
	}
	saved := *j.last
	stopping := ctx.Err() != nil
	logErr := false
	if err != nil {
		msg := err.Error()
		logErr = msg != j.loggedErr || s.now().Sub(j.loggedAt) >= time.Hour
		if logErr {
			j.loggedErr, j.loggedAt = msg, s.now()
		}
	} else {
		j.loggedErr = ""
	}
	r.mu.Lock()
	quiet := r.quiet
	r.mu.Unlock()
	s.mu.Unlock()
	if !stopping {
		s.saveLast(j, saved)
	}

	switch {
	case err != nil && logErr:
		logbook.Warn(logbook.Jobs, fmt.Sprintf("%s failed: %s", j.spec.Name, sentence(err.Error())), "duration", took)
	case err == nil && summary != "" && !j.spec.Quiet && !quiet:
		logbook.Info(logbook.Jobs, fmt.Sprintf("%s: %s", j.spec.Name, sentence(summary)), "duration", took)
	}
	return true
}

// sentence ends a line with a full stop.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasSuffix(s, ".") {
		return s
	}
	return s + "."
}

// RunNow starts a job at once (in the background). Without a running scheduler (tests) the run happens on its own.
func (s *Scheduler) RunNow(id string) error {
	s.mu.Lock()
	s.addBuiltinLocked()
	j := s.find(id)
	if j == nil {
		s.mu.Unlock()
		return ErrUnknown
	}
	if j.running {
		s.mu.Unlock()
		return ErrRunning
	}
	running := s.running
	s.mu.Unlock()
	if running {
		select {
		case j.kick <- struct{}{}:
		default:
		}
		return nil
	}
	go s.runOnce(context.Background(), j)
	return nil
}

// SetEvery stores a job's new choice and reschedules it.
func (s *Scheduler) SetEvery(id, choiceID string) error {
	s.mu.Lock()
	s.addBuiltinLocked()
	j := s.find(id)
	s.mu.Unlock()
	if j == nil {
		return ErrUnknown
	}
	var picked *Choice
	for _, c := range j.spec.Choices {
		if c.ID == choiceID {
			picked = &c
		}
	}
	if picked == nil || len(j.spec.Choices) == 1 {
		return ErrChoice
	}
	var err error
	if j.spec.MinutesKey != "" {
		err = s.Settings.Update(map[string]any{j.spec.MinutesKey: int(picked.Every / time.Minute)}, settings.SystemScope)
	} else {
		err = s.Settings.Update(map[string]any{"jobs." + id + ".every": picked.ID}, settings.SystemScope)
	}
	if err != nil {
		return err
	}
	select {
	case j.wake <- struct{}{}:
	default:
	}
	return nil
}

// Progress is how far a running job is.
type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// Status is a job as the Schedules page shows it.
type Status struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Every       string    `json:"every"`
	EveryLabel  string    `json:"every_label"`
	Choices     []Choice  `json:"choices"`
	Fixed       bool      `json:"fixed"`
	Running     bool      `json:"running"`
	StartedAt   string    `json:"started_at,omitempty"`
	Progress    *Progress `json:"progress,omitempty"`
	Last        *LastRun  `json:"last"`
	NextAt      string    `json:"next_at,omitempty"`
	// Late: the job missed its slot, or has run for more than twice its interval.
	Late  bool `json:"late"`
	Quiet bool `json:"quiet"`
	// IntervalSeconds is how long a turn lasts (a day for daily jobs).
	IntervalSeconds int64 `json:"interval_seconds"`
}

// lateAfter is how far past its slot a job may be before it is late: twice its interval, at least two minutes.
func lateAfter(interval time.Duration) time.Duration {
	return max(2*interval, 2*time.Minute)
}

// Statuses lists every job in order.
func (s *Scheduler) Statuses() []Status {
	s.mu.Lock()
	s.addBuiltinLocked()
	jobs := slices.Clone(s.jobs)
	s.mu.Unlock()
	now := s.now()
	out := make([]Status, 0, len(jobs))
	for _, j := range jobs {
		s.loadLast(j)
		c := s.choice(j.spec)
		choices := slices.Clone(j.spec.Choices)
		if !slices.ContainsFunc(choices, func(x Choice) bool { return x.ID == c.ID }) {
			choices = append(choices, c)
		}
		st := Status{
			ID: j.spec.ID, Name: j.spec.Name, Description: j.spec.Description, Every: c.ID, EveryLabel: c.Label,
			Choices: choices, Fixed: len(j.spec.Choices) == 1, Quiet: j.spec.Quiet, IntervalSeconds: int64(c.interval() / time.Second),
		}
		s.mu.Lock()
		st.Running = j.running
		if j.running {
			st.StartedAt = j.started.UTC().Format(time.RFC3339)
			j.run.mu.Lock()
			if j.run.total > 0 {
				st.Progress = &Progress{Done: j.run.done, Total: j.run.total}
			}
			j.run.mu.Unlock()
			st.Late = now.Sub(j.started) > lateAfter(c.interval())
		} else if !j.next.IsZero() {
			st.NextAt = j.next.UTC().Format(time.RFC3339)
			st.Late = now.Sub(j.next) > lateAfter(c.interval())
		}
		if j.last != nil {
			last := *j.last
			st.Last = &last
			// Late counts from the stored last run, not from the start: a job that should have run since then is
			// late, once Reel has been up a few minutes (a restart is not a job's fault).
			if !j.running && s.running && now.Sub(s.started) > startGrace {
				base := last.StartedAt.Add(time.Duration(last.DurationMS) * time.Millisecond)
				if now.Sub(s.plan(j.spec, base)) > lateAfter(c.interval()) {
					st.Late = true
				}
			}
		}
		s.mu.Unlock()
		out = append(out, st)
	}
	return out
}
