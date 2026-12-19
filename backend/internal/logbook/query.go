// @file query.go
// @description Reading the log: newest first, filtered by level, area and words, paged by the id cursor (before=), or
// only the lines after a cursor (after=, for Live). The ring answers first; older lines come from the day files.
// Used by: routes.go, tests.
package logbook

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Filter says which lines to read.
type Filter struct {
	// Level: "" every line, "warn" warnings and errors, "error" errors only.
	Level Level
	// Area: "" every area.
	Area Area
	// Q: words that must appear in the message or a detail (case ignored).
	Q string
	// Before and After are id cursors (0: none).
	Before, After int64
	// Limit: at most this many lines (default 100, at most 500).
	Limit int
}

func (f Filter) limit() int {
	switch {
	case f.Limit <= 0:
		return 100
	case f.Limit > 500:
		return 500
	}
	return f.Limit
}

func (f Filter) match(e Entry) bool {
	if f.Before > 0 && e.ID >= f.Before {
		return false
	}
	if f.After > 0 && e.ID <= f.After {
		return false
	}
	switch f.Level {
	case LevelWarn:
		if e.Level != LevelWarn && e.Level != LevelError {
			return false
		}
	case LevelError:
		if e.Level != LevelError {
			return false
		}
	}
	if f.Area != "" && e.Area != f.Area {
		return false
	}
	if q := strings.TrimSpace(strings.ToLower(f.Q)); q != "" {
		hay := strings.ToLower(e.Message)
		for _, d := range e.Details {
			hay += "\n" + strings.ToLower(d.Key+" "+d.Value)
		}
		for _, w := range strings.Fields(q) {
			if !strings.Contains(hay, w) {
				return false
			}
		}
	}
	return true
}

// Page is a page of lines, newest first. More says older lines may follow (ask again with Before = the last id).
type Page struct {
	Entries []Entry `json:"entries"`
	More    bool    `json:"more"`
}

// Query reads lines newest first.
func (b *Book) Query(f Filter) Page {
	limit := f.limit()
	out := make([]Entry, 0, min(limit, 64))

	b.mu.Lock()
	n := b.next
	if b.full {
		n = len(b.ring)
	}
	oldest := int64(0)
	for i := 0; i < n; i++ {
		e := b.ring[(b.next-1-i+len(b.ring))%len(b.ring)]
		oldest = e.ID
		if len(out) < limit && f.match(e) {
			out = append(out, e)
		}
		if len(out) >= limit {
			break
		}
	}
	dir := b.dir
	b.mu.Unlock()

	if len(out) >= limit {
		return Page{Entries: out, More: true}
	}
	// Live only wants what is newer than its cursor: the ring always holds the newest lines.
	if f.After > 0 || dir == "" {
		return Page{Entries: out}
	}
	// Older lines from the files: everything below the ring's oldest line (or the cursor, if lower).
	cut := f
	if oldest > 0 && (cut.Before == 0 || oldest < cut.Before) {
		cut.Before = oldest
	}
	for _, day := range listDays(dir) {
		if cut.Before > 0 && day > dayOf(time.UnixMicro(cut.Before)) {
			continue
		}
		lines := readDay(filepath.Join(dir, fileName(day)))
		for i := len(lines) - 1; i >= 0; i-- {
			if cut.match(lines[i]) {
				out = append(out, lines[i])
				if len(out) >= limit {
					return Page{Entries: out, More: true}
				}
			}
		}
	}
	return Page{Entries: out}
}

// readDay parses a day file; broken lines are skipped.
func readDay(path string) []Entry {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.ID > 0 {
			out = append(out, e)
		}
	}
	return out
}

// DayText renders a day's file as plain lines for a person to read or attach to a bug report:
// "2026-11-16 14:02:12  warn   Indexers   Indexer A answered 429.  | status=429". ok is false when there is no file.
func (b *Book) DayText(day string) (text string, ok bool) {
	if _, err := time.Parse("2006-01-02", day); err != nil {
		return "", false
	}
	b.mu.Lock()
	dir := b.dir
	b.mu.Unlock()
	if dir == "" {
		return "", false
	}
	path := filepath.Join(dir, fileName(day))
	if _, err := os.Stat(path); err != nil {
		return "", false
	}
	var sb strings.Builder
	for _, e := range readDay(path) {
		fmt.Fprintf(&sb, "%s  %-5s  %-9s  %s", e.Time.Local().Format("2006-01-02 15:04:05"), e.Level, e.Area, e.Message)
		if len(e.Details) > 0 {
			sb.WriteString("  |")
			for _, d := range e.Details {
				fmt.Fprintf(&sb, " %s=%q", d.Key, d.Value)
			}
		}
		sb.WriteByte('\n')
	}
	return sb.String(), true
}
