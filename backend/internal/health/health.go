// @file health.go
// @description Health checks: a registry of checks (each says ok, warn or bad in one sentence, with a short text on
// the right and where it is fixed), run every 5 minutes as a job and on demand, with a guard against flapping: a
// problem only counts after two failed runs in a row, while an ok shows at once.
// Used by: internal/server (registers the built-in checks, the job and the routes), any package that adds a check.
// Adapted from HolyArrs (AGPL-3.0), app/backend/internal/health/health.go (checks every 5 minutes, the flap guard).
//
// This package imports nothing of Reel's, so every package may register a check without an import cycle:
//
//	health.Register("omdb", health.Services, "OMDb ratings", func(ctx context.Context) health.Result { ... })
//
// A check that names several things (each indexer, each library folder) registers with RegisterSet and returns one
// Item per thing. A check that has nothing to say (a service that is not set up) returns health.Skip().
package health

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// State is a check's answer.
type State string

const (
	OK   State = "ok"
	Warn State = "warn"
	Bad  State = "bad"
)

// Groups, in the order the Health page shows them.
const (
	Storage   = "Storage"
	Downloads = "Downloads"
	Indexers  = "Indexers"
	Services  = "Services"
	Reel      = "Reel"
)

var groupOrder = []string{Storage, Downloads, Indexers, Services, Reel}

// Result is what a check found.
type Result struct {
	State State `json:"state"`
	// Sentence says what was found, in words ("412 GB free on /media ...").
	Sentence string `json:"sentence"`
	// Right is a short text at the row's right ("2 in the queue", "/media").
	Right string `json:"right,omitempty"`
	// Fix is where it is fixed: a Settings section id ("subtitles") or an app route ("/activity").
	Fix string `json:"fix,omitempty"`
	// FixLabel names a route fix ("Open in Activity"); a section's name is the app's to say.
	FixLabel string `json:"fix_label,omitempty"`
	// Short is the problem as a clause for the summary and Tonight ("OpenSubtitles refused its key").
	Short string `json:"short,omitempty"`

	skip bool
}

// Skip is the answer of a check with nothing to say (its service is not set up): no row is shown.
func Skip() Result { return Result{skip: true} }

// Item is one thing a set check names.
type Item struct {
	Key  string // unique within the set ("indexer_a-id")
	Name string // the row's name ("Indexer A")
	Result
}

type check struct {
	id, group, name string
	order           int
	one             func(ctx context.Context) Result
	set             func(ctx context.Context) []Item
}

// Row is a check's row as shown.
type Row struct {
	ID    string `json:"id"`
	Group string `json:"group"`
	Name  string `json:"name"`
	Result
	// Pending: a problem seen once; it counts when the next run sees it too.
	Pending bool `json:"pending"`
	// Since is when the row's state began (RFC 3339).
	Since string `json:"since"`
}

type memory struct {
	fails int
	since time.Time
	state State
}

// Engine holds the checks and their last results.
type Engine struct {
	// Every is how often the checks run (for the summary's line); the job decides.
	Every func() time.Duration
	Now   func() time.Time
	// OnRun is told the summary after every run (the job's log line).
	OnRun func(Summary)

	mu      sync.Mutex
	checks  map[string]*check
	seq     int
	rows    []Row
	mem     map[string]*memory
	checked time.Time
	runMu   sync.Mutex
}

// NewEngine returns an empty engine.
func NewEngine() *Engine {
	return &Engine{checks: map[string]*check{}, mem: map[string]*memory{}}
}

var std = NewEngine()

// Default is the engine Register adds to and the server runs.
func Default() *Engine { return std }

// Register adds a check to the default engine; a second call with the same id replaces the first.
func Register(id, group, name string, fn func(ctx context.Context) Result) {
	std.Register(id, group, name, fn)
}

// RegisterSet adds a check that names several things to the default engine.
func RegisterSet(id, group string, fn func(ctx context.Context) []Item) {
	std.RegisterSet(id, group, fn)
}

// Reset forgets the last results and the flap guard's memory (the checks stay registered).
func (e *Engine) Reset() {
	e.mu.Lock()
	e.rows, e.mem, e.checked = nil, map[string]*memory{}, time.Time{}
	e.mu.Unlock()
}

// Register adds a check; a second call with the same id replaces the first.
func (e *Engine) Register(id, group, name string, fn func(ctx context.Context) Result) {
	e.add(&check{id: id, group: group, name: name, one: fn})
}

// RegisterSet adds a check that names several things (rows "<id>:<item key>").
func (e *Engine) RegisterSet(id, group string, fn func(ctx context.Context) []Item) {
	e.add(&check{id: id, group: group, set: fn})
}

func (e *Engine) add(c *check) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if old, ok := e.checks[c.id]; ok {
		c.order = old.order
	} else {
		e.seq++
		c.order = e.seq
	}
	e.checks[c.id] = c
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// perCheck bounds one check, so one slow service cannot hold up the page.
const perCheck = 20 * time.Second

// Run runs every check once (one run at a time), applies the flap guard and returns the summary.
func (e *Engine) Run(ctx context.Context) Summary {
	e.runMu.Lock()
	defer e.runMu.Unlock()

	e.mu.Lock()
	checks := make([]*check, 0, len(e.checks))
	for _, c := range e.checks {
		checks = append(checks, c)
	}
	e.mu.Unlock()
	sort.Slice(checks, func(i, j int) bool { return checks[i].order < checks[j].order })

	type found struct {
		rows []Row
	}
	results := make([]found, len(checks))
	var wg sync.WaitGroup
	for i, c := range checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = found{rows: runCheck(ctx, c)}
		}()
	}
	wg.Wait()

	now := e.now()
	e.mu.Lock()
	seen := map[string]bool{}
	var rows []Row
	for _, f := range results {
		for _, r := range f.rows {
			seen[r.ID] = true
			rows = append(rows, e.guard(r, now))
		}
	}
	for id := range e.mem {
		if !seen[id] {
			delete(e.mem, id)
		}
	}
	e.rows, e.checked = rows, now
	sum := e.summaryLocked()
	onRun := e.OnRun
	e.mu.Unlock()
	if onRun != nil {
		onRun(sum)
	}
	return sum
}

// runCheck runs one check under its time limit; a panic or a timeout is the check's own bad answer.
func runCheck(ctx context.Context, c *check) (rows []Row) {
	ctx, cancel := context.WithTimeout(ctx, perCheck)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			rows = []Row{{ID: c.id, Group: c.group, Name: c.name, Result: Result{State: Bad, Sentence: fmt.Sprintf("The check itself failed: %v.", r)}}}
		}
	}()
	if c.set != nil {
		for _, it := range c.set(ctx) {
			if it.skip {
				continue
			}
			if it.State == "" {
				it.State = OK
			}
			rows = append(rows, Row{ID: c.id + ":" + it.Key, Group: c.group, Name: it.Name, Result: it.Result})
		}
		return rows
	}
	res := c.one(ctx)
	if res.skip {
		return nil
	}
	if res.State == "" {
		res.State = OK
	}
	if ctx.Err() != nil && res.State == OK {
		res = Result{State: Warn, Sentence: "The check took longer than 20 seconds."}
	}
	return []Row{{ID: c.id, Group: c.group, Name: c.name, Result: res}}
}

// guard applies the flap guard to a fresh row. e.mu is held.
func (e *Engine) guard(r Row, now time.Time) Row {
	m := e.mem[r.ID]
	if m == nil {
		m = &memory{}
		e.mem[r.ID] = m
	}
	if r.State == OK {
		m.fails = 0
	} else {
		m.fails++
		r.Pending = m.fails < 2
	}
	shownState := r.State
	if r.Pending {
		shownState = OK
	}
	if m.state != shownState || m.since.IsZero() {
		m.state, m.since = shownState, now
	}
	r.Since = m.since.UTC().Format(time.RFC3339)
	return r
}

// Summary is the state of things in one line.
type Summary struct {
	State     State  `json:"state"`
	NeedsYou  int    `json:"needs_you"`
	Title     string `json:"title"`
	Sentence  string `json:"sentence"`
	CheckedAt string `json:"checked_at"`
	// EveryMinutes is how often the checks run.
	EveryMinutes int `json:"every_minutes"`
	// First is the first problem, for Tonight's line (nil when all is well).
	First *Row `json:"first,omitempty"`
}

var numberWords = []string{"No", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten"}

func countWord(n int) string {
	if n < len(numberWords) {
		return numberWords[n]
	}
	return fmt.Sprint(n)
}

// joinWords joins clauses as "a, b and c".
func joinWords(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (e *Engine) summaryLocked() Summary {
	s := Summary{State: OK}
	if e.Every != nil {
		s.EveryMinutes = int(e.Every() / time.Minute)
	}
	if e.checked.IsZero() {
		s.Title, s.Sentence = "Not checked yet", "The first checks run a minute after Reel starts."
		return s
	}
	s.CheckedAt = e.checked.UTC().Format(time.RFC3339)
	var shorts []string
	for i := range e.rows {
		r := e.rows[i]
		if r.State == OK || r.Pending {
			continue
		}
		s.NeedsYou++
		if r.State == Bad || s.State == OK {
			s.State = r.State
		}
		if s.First == nil || (r.State == Bad && s.First.State != Bad) {
			first := r
			s.First = &first
		}
		short := r.Short
		if short == "" {
			short = r.Name + " needs a look"
		}
		shorts = append(shorts, short)
	}
	switch s.NeedsYou {
	case 0:
		s.Title = "Everything works"
		s.Sentence = fmt.Sprintf("All %d checks passed.", len(e.rows))
	case 1:
		s.Title = "One thing needs you"
		s.Sentence = capitalize(shorts[0]) + ". Everything else is fine."
	default:
		s.Title = countWord(s.NeedsYou) + " things need you"
		s.Sentence = capitalize(joinWords(shorts)) + ". Everything else is fine."
	}
	return s
}

// Group is a group of rows as shown.
type Group struct {
	Name string `json:"name"`
	Rows []Row  `json:"rows"`
}

// Report is the Health page: the summary and the rows by group.
type Report struct {
	Summary Summary `json:"summary"`
	Groups  []Group `json:"groups"`
}

// Report returns the last run's results.
func (e *Engine) Report() Report {
	e.mu.Lock()
	defer e.mu.Unlock()
	rep := Report{Summary: e.summaryLocked(), Groups: []Group{}}
	byGroup := map[string][]Row{}
	var extra []string
	for _, r := range e.rows {
		if _, ok := byGroup[r.Group]; !ok && !contains(groupOrder, r.Group) {
			extra = append(extra, r.Group)
		}
		byGroup[r.Group] = append(byGroup[r.Group], r)
	}
	for _, g := range append(append([]string{}, groupOrder...), extra...) {
		if rows := byGroup[g]; len(rows) > 0 {
			rep.Groups = append(rep.Groups, Group{Name: g, Rows: rows})
		}
	}
	return rep
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
