// @file logbook.go
// @description Reel's own log, for people: each line has a level (info, warn, error), an area (Downloads, Indexers,
// Library, Playback, Subtitles, Lists, Jobs, Reel), one plain sentence and optional details (request, status,
// duration, a body excerpt). Lines go to DATA_DIR/logs/reel-YYYY-MM-DD.jsonl (local days, kept 14 days, older files
// removed when the day turns), to a ring in memory for quick reads, and to stdout.
// Used by: every package that tells the household what happened (logbook.Info/Warn/Error), the /v1/logs routes,
// internal/server (Open at start, the secret sources).
//
// Rules: every message and detail passes the masker (mask.go) before it is kept anywhere, stdout included; a line's
// id is its time in microseconds, made strictly increasing, so it is the cursor for paging (before=) and Live (after=).
// Writing never fails the caller: a file that cannot be written leaves the line in memory and on stdout.
package logbook

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Level is how much a line matters.
type Level string

const (
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
)

// Area is the part of Reel a line is about.
type Area string

const (
	Downloads Area = "Downloads"
	Indexers  Area = "Indexers"
	Library   Area = "Library"
	Playback  Area = "Playback"
	Subtitles Area = "Subtitles"
	Lists     Area = "Lists"
	Jobs      Area = "Jobs"
	Reel      Area = "Reel"
)

// Areas lists every area, in the order the Logs page offers them.
var Areas = []Area{Downloads, Indexers, Library, Playback, Subtitles, Lists, Jobs, Reel}

// Detail is one key and value behind a line.
type Detail struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Entry is one line.
type Entry struct {
	ID      int64     `json:"id"`
	Time    time.Time `json:"time"`
	Level   Level     `json:"level"`
	Area    Area      `json:"area"`
	Message string    `json:"message"`
	Details []Detail  `json:"details,omitempty"`
}

const (
	ringSize = 3000
	keepDays = 14
	// maxValue caps a detail's value (a body excerpt, say).
	maxValue = 2000
)

// Book holds the log. The zero value is not usable; use New (or the package's default through Info and friends).
type Book struct {
	mu      sync.Mutex
	dir     string
	ring    []Entry
	next    int  // where the next entry goes in ring
	full    bool // the ring has wrapped
	last    int64
	day     string
	file    *os.File
	today   int // lines written today (file and memory)
	now     func() time.Time
	out     *slog.Logger
	secrets map[string]func() []string
}

// New returns a book that keeps lines in memory only until Open gives it a folder.
func New() *Book {
	return &Book{ring: make([]Entry, ringSize), now: time.Now, out: slog.New(slog.NewTextHandler(os.Stdout, nil))}
}

var std = New()

// Default is the book Info, Warn and Error write to.
func Default() *Book { return std }

// Info, Warn and Error add a line to the default book. details are key, value pairs as in log/slog:
// logbook.Warn(logbook.Indexers, "Indexer A answered 429 Too many requests. Resting until 14:20.", "status", 429).
func Info(area Area, msg string, details ...any)  { std.Add(LevelInfo, area, msg, details...) }
func Warn(area Area, msg string, details ...any)  { std.Add(LevelWarn, area, msg, details...) }
func Error(area Area, msg string, details ...any) { std.Add(LevelError, area, msg, details...) }

// SetClock replaces the clock (tests).
func (b *Book) SetClock(now func() time.Time) {
	b.mu.Lock()
	b.now = now
	b.mu.Unlock()
}

// SetOutput replaces the stdout mirror (nil: none).
func (b *Book) SetOutput(l *slog.Logger) {
	b.mu.Lock()
	b.out = l
	b.mu.Unlock()
}

// SetSecrets names a source of literal secrets (keys, passwords) to mask wherever they appear; a source of the same
// name is replaced.
func (b *Book) SetSecrets(name string, src func() []string) {
	b.mu.Lock()
	if b.secrets == nil {
		b.secrets = map[string]func() []string{}
	}
	b.secrets[name] = src
	b.mu.Unlock()
}

// Open points the book at a folder: today's file is appended to, files older than 14 days are removed. Lines added
// before Open stay in memory only.
func (b *Book) Open(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("log folder: %w", err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.file != nil {
		_ = b.file.Close()
		b.file = nil
	}
	b.dir, b.day, b.today = dir, "", 0
	b.rotate(b.now())
	return nil
}

// Close closes today's file.
func (b *Book) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.file != nil {
		_ = b.file.Close()
		b.file = nil
	}
}

func dayOf(t time.Time) string { return t.Local().Format("2006-01-02") }

func fileName(day string) string { return "reel-" + day + ".jsonl" }

// rotate opens the file of t's day when the day changed, and prunes old files. b.mu is held.
func (b *Book) rotate(t time.Time) {
	day := dayOf(t)
	if b.dir == "" || day == b.day {
		return
	}
	if b.file != nil {
		_ = b.file.Close()
		b.file = nil
	}
	b.day = day
	path := filepath.Join(b.dir, fileName(day))
	b.today = countLines(path)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		b.file = f
	}
	b.prune(t)
}

// prune removes day files older than keepDays. Only files named reel-YYYY-MM-DD.jsonl are touched.
func (b *Book) prune(t time.Time) {
	cutoff := t.Local().AddDate(0, 0, -keepDays).Format("2006-01-02")
	for _, day := range listDays(b.dir) {
		if day < cutoff {
			_ = os.Remove(filepath.Join(b.dir, fileName(day)))
		}
	}
}

// listDays returns the days that have a file, newest first.
func listDays(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var days []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "reel-") || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		day := strings.TrimSuffix(strings.TrimPrefix(name, "reel-"), ".jsonl")
		if _, err := time.Parse("2006-01-02", day); err == nil {
			days = append(days, day)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(days)))
	return days
}

func countLines(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		n++
	}
	return n
}

// formatValue renders a detail's value: durations rounded for people, errors by their text.
func formatValue(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case time.Duration:
		switch {
		case x < time.Millisecond:
			return x.String()
		case x < time.Second:
			return x.Round(time.Millisecond).String()
		default:
			return x.Round(100 * time.Millisecond).String()
		}
	case time.Time:
		return x.Local().Format("2006-01-02 15:04:05")
	case error:
		return x.Error()
	case fmt.Stringer:
		return x.String()
	}
	return fmt.Sprint(v)
}

func pairs(details []any) []Detail {
	if len(details) == 0 {
		return nil
	}
	out := make([]Detail, 0, (len(details)+1)/2)
	for i := 0; i < len(details); i += 2 {
		if i+1 >= len(details) {
			out = append(out, Detail{Key: "detail", Value: formatValue(details[i])})
			break
		}
		key, ok := details[i].(string)
		if !ok {
			key = fmt.Sprint(details[i])
		}
		out = append(out, Detail{Key: key, Value: formatValue(details[i+1])})
	}
	return out
}

func (b *Book) literals() []string {
	b.mu.Lock()
	srcs := make([]func() []string, 0, len(b.secrets))
	for _, src := range b.secrets {
		srcs = append(srcs, src)
	}
	b.mu.Unlock()
	var all []string
	for _, src := range srcs {
		all = append(all, src()...)
	}
	return all
}

// Add masks and keeps a line, and returns it as kept.
func (b *Book) Add(level Level, area Area, msg string, details ...any) Entry {
	lits := b.literals()
	e := Entry{Level: level, Area: area, Message: maskWith(strings.TrimSpace(msg), lits)}
	for _, d := range pairs(details) {
		if d.Value != "" && secretKey(d.Key) {
			d.Value = Mask
		} else {
			d.Value = maskWith(d.Value, lits)
		}
		if len(d.Value) > maxValue {
			d.Value = d.Value[:maxValue] + "…"
		}
		e.Details = append(e.Details, d)
	}

	b.mu.Lock()
	e.Time = b.now()
	id := e.Time.UnixMicro()
	if id <= b.last {
		id = b.last + 1
	}
	b.last, e.ID = id, id
	b.ring[b.next] = e
	b.next = (b.next + 1) % len(b.ring)
	if b.next == 0 {
		b.full = true
	}
	b.rotate(e.Time)
	if b.file != nil {
		if line, err := json.Marshal(e); err == nil {
			_, _ = b.file.Write(append(line, '\n'))
		}
	}
	b.today++
	out := b.out
	b.mu.Unlock()

	if out != nil {
		attrs := []slog.Attr{slog.String("area", string(area))}
		for _, d := range e.Details {
			attrs = append(attrs, slog.String(d.Key, d.Value))
		}
		lvl := slog.LevelInfo
		switch level {
		case LevelWarn:
			lvl = slog.LevelWarn
		case LevelError:
			lvl = slog.LevelError
		}
		out.LogAttrs(context.Background(), lvl, e.Message, attrs...)
	}
	return e
}

// Today is how many lines were written today.
func (b *Book) Today() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.dir != "" && dayOf(b.now()) != b.day {
		return 0
	}
	return b.today
}
