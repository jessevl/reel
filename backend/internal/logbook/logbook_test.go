// @file logbook_test.go
// @description The log: masking of every secret shape, files per day and their pruning, paging newest first across the
// ring and the files, Live's after= cursor, filters and the plain-text download.
package logbook

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func quiet() *Book {
	b := New()
	b.SetOutput(nil)
	return b
}

func TestMasking(t *testing.T) {
	b := quiet()
	b.SetSecrets("test", func() []string { return []string{"sekrit-key-123", "abc"} })
	cases := map[string]string{
		"GET https://nzb.example/api?t=search&apikey=0123456789abcdef&q=x": "0123456789abcdef",
		"https://nzb.example/getnzb?id=1&r=deadbeefcafe":                   "deadbeefcafe",
		"password=hunter22 user=sam":                                       "hunter22",
		`{"api_key":"k-998877","name":"x"}`:                                "k-998877",
		"Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig":           "eyJhbGciOiJIUzI1NiJ9",
		"Api-Key: os-key-55555 User-Agent: Reel":                           "os-key-55555",
		"the key sekrit-key-123 was echoed back":                           "sekrit-key-123",
	}
	for in, secret := range cases {
		e := b.Add(LevelInfo, Reel, in)
		if strings.Contains(e.Message, secret) {
			t.Errorf("%q kept %q: %q", in, secret, e.Message)
		}
	}
	// Short literals are left alone: they would mangle ordinary words.
	if e := b.Add(LevelInfo, Reel, "abc def"); e.Message != "abc def" {
		t.Errorf("short literal masked: %q", e.Message)
	}
	e := b.Add(LevelWarn, Indexers, "Indexer A answered 401.", "password", "pw", "request", "GET /api?apikey=zzz999zzz", "status", 401, "took", 212*time.Millisecond, "error", errors.New("boom"))
	got := map[string]string{}
	for _, d := range e.Details {
		got[d.Key] = d.Value
	}
	if got["password"] != Mask || strings.Contains(got["request"], "zzz999zzz") || got["status"] != "401" || got["took"] != "212ms" || got["error"] != "boom" {
		t.Errorf("details: %#v", got)
	}
}

func TestFilesPagingAndLive(t *testing.T) {
	dir := t.TempDir()
	// An old file to prune and a file within the 14 days.
	if err := os.WriteFile(filepath.Join(dir, "reel-2026-10-01.jsonl"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 11, 15, 12, 0, 0, 0, time.Local)
	b := quiet()
	b.SetClock(func() time.Time { return clock })
	if err := b.Open(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "reel-2026-10-01.jsonl")); !os.IsNotExist(err) {
		t.Errorf("old file kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Errorf("unrelated file touched: %v", err)
	}
	for i := 0; i < 5; i++ {
		clock = clock.Add(time.Minute)
		b.Add(LevelInfo, Downloads, "yesterday line")
	}
	// The day turns: a new file.
	clock = time.Date(2026, 11, 16, 9, 0, 0, 0, time.Local)
	b.Add(LevelWarn, Indexers, "Indexer A is resting.")
	b.Add(LevelError, Subtitles, "OpenSubtitles refused the key.")
	if b.Today() != 2 {
		t.Errorf("today = %d", b.Today())
	}
	for _, day := range []string{"2026-11-15", "2026-11-16"} {
		if _, err := os.Stat(filepath.Join(dir, "reel-"+day+".jsonl")); err != nil {
			t.Errorf("file of %s: %v", day, err)
		}
	}

	// A fresh book (a restart) reads everything from the files.
	b.Close()
	r := quiet()
	r.SetClock(func() time.Time { return clock })
	if err := r.Open(dir); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(time.Minute)
	newest := r.Add(LevelInfo, Jobs, "Health checks: all fine.")

	page := r.Query(Filter{Limit: 3})
	if len(page.Entries) != 3 || !page.More || page.Entries[0].ID != newest.ID || page.Entries[1].Area != Subtitles || page.Entries[2].Area != Indexers {
		t.Fatalf("first page: %+v", page)
	}
	page2 := r.Query(Filter{Limit: 10, Before: page.Entries[2].ID})
	if len(page2.Entries) != 5 || page2.More || page2.Entries[0].Message != "yesterday line" {
		t.Fatalf("second page: %+v", page2)
	}
	for i := 1; i < len(page2.Entries); i++ {
		if page2.Entries[i].ID >= page2.Entries[i-1].ID {
			t.Fatal("not newest first")
		}
	}
	if p := r.Query(Filter{Level: LevelWarn}); len(p.Entries) != 2 {
		t.Errorf("warnings and errors: %d", len(p.Entries))
	}
	if p := r.Query(Filter{Level: LevelError, Area: Subtitles, Q: "refused KEY"}); len(p.Entries) != 1 {
		t.Errorf("error filter: %d", len(p.Entries))
	}
	if p := r.Query(Filter{Area: Lists}); len(p.Entries) != 0 {
		t.Errorf("area filter: %d", len(p.Entries))
	}

	// Live: only what came after the cursor.
	clock = clock.Add(time.Second)
	r.Add(LevelInfo, Library, "Imported Shrinking S3 E3.")
	live := r.Query(Filter{After: newest.ID})
	if len(live.Entries) != 1 || live.Entries[0].Area != Library {
		t.Errorf("live: %+v", live)
	}

	text, ok := r.DayText("2026-11-16")
	if !ok || !strings.Contains(text, "warn   Indexers   Indexer A is resting.") || strings.Count(text, "\n") != 4 {
		t.Errorf("day text: %q", text)
	}
	if _, ok := r.DayText("../etc/passwd"); ok {
		t.Error("a path was accepted as a day")
	}
}

func TestRingWithoutFolder(t *testing.T) {
	b := quiet()
	for i := 0; i < ringSize+10; i++ {
		b.Add(LevelInfo, Reel, "line")
	}
	p := b.Query(Filter{Limit: 500})
	if len(p.Entries) != 500 || !p.More {
		t.Errorf("ring page: %d %v", len(p.Entries), p.More)
	}
	all := 0
	var before int64
	for {
		p := b.Query(Filter{Limit: 500, Before: before})
		all += len(p.Entries)
		if !p.More || len(p.Entries) == 0 {
			break
		}
		before = p.Entries[len(p.Entries)-1].ID
	}
	if all != ringSize {
		t.Errorf("ring holds %d lines, want %d", all, ringSize)
	}
}
