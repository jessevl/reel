// @file health_test.go
// @description The engine: the flap guard (a problem counts on its second run in a row, an ok at once), the summary's
// words, set checks, skipped checks, replacing a check by id, a panicking check, and the folder facts.
package health

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFlapGuardAndSummary(t *testing.T) {
	e := NewEngine()
	sab := Result{State: OK, Sentence: "Answering"}
	e.Register("sab", Downloads, "SABnzbd", func(context.Context) Result { return sab })
	e.Register("osubs", Services, "OpenSubtitles", func(context.Context) Result {
		return Result{State: Bad, Sentence: "The key was refused (401).", Fix: "subtitles", Short: "OpenSubtitles refused its key"}
	})
	e.Register("omdb", Services, "OMDb", func(context.Context) Result { return Skip() })
	e.RegisterSet("ix", Indexers, func(context.Context) []Item {
		return []Item{{Key: "a", Name: "Indexer A", Result: Result{Sentence: "412 of 1,000 calls today"}}, {Key: "b", Name: "Off", Result: Skip()}}
	})

	if s := e.Report().Summary; s.CheckedAt != "" || s.Title != "Not checked yet" {
		t.Errorf("before a run: %+v", s)
	}

	s := e.Run(context.Background())
	if s.NeedsYou != 0 || s.State != OK {
		t.Fatalf("one failed run counted: %+v", s)
	}
	rep := e.Report()
	if len(rep.Groups) != 3 || rep.Groups[0].Name != Downloads || rep.Groups[1].Name != Indexers || rep.Groups[2].Rows[0].ID != "osubs" || !rep.Groups[2].Rows[0].Pending {
		t.Fatalf("groups: %+v", rep.Groups)
	}
	if rep.Groups[1].Rows[0].ID != "ix:a" || rep.Groups[1].Rows[0].State != OK || len(rep.Groups[1].Rows) != 1 {
		t.Errorf("set rows: %+v", rep.Groups[1].Rows)
	}

	s = e.Run(context.Background())
	if s.NeedsYou != 1 || s.State != Bad || s.Title != "One thing needs you" || s.Sentence != "OpenSubtitles refused its key. Everything else is fine." || s.First == nil || s.First.Fix != "subtitles" {
		t.Fatalf("second run: %+v", s)
	}

	// Two problems, and an ok that shows at once.
	sab = Result{State: Warn, Sentence: "Not answering"}
	e.Run(context.Background())
	s = e.Run(context.Background())
	if s.NeedsYou != 2 || s.Title != "Two things need you" || s.Sentence != "SABnzbd needs a look and OpenSubtitles refused its key. Everything else is fine." || s.First.ID != "osubs" {
		t.Errorf("two problems: %+v", s)
	}
	sab = Result{State: OK, Sentence: "Answering"}
	if s = e.Run(context.Background()); s.NeedsYou != 1 {
		t.Errorf("an ok did not show at once: %+v", s)
	}

	// Same id replaces; the order stays.
	e.Register("osubs", Services, "OpenSubtitles", func(context.Context) Result { return Result{State: OK, Sentence: "Answering"} })
	if s = e.Run(context.Background()); s.NeedsYou != 0 || s.Title != "Everything works" || s.Sentence != "All 3 checks passed." {
		t.Errorf("replaced: %+v", s)
	}
}

func TestPanickingCheck(t *testing.T) {
	e := NewEngine()
	e.Register("boom", Reel, "Boom", func(context.Context) Result { panic("oops") })
	e.Run(context.Background())
	rows := e.Report().Groups[0].Rows
	if len(rows) != 1 || rows[0].State != Bad || !rows[0].Pending {
		t.Errorf("rows: %+v", rows)
	}
}

func TestLookAt(t *testing.T) {
	dir := t.TempDir()
	if f := LookAt(filepath.Join(dir, "missing")); f.Exists {
		t.Error("missing folder exists")
	}
	if f := LookAt(dir); !f.Exists || !f.Empty || !f.Writable {
		t.Errorf("empty folder: %+v", f)
	}
	if err := os.Mkdir(filepath.Join(dir, "Show (2020)"), 0o755); err != nil {
		t.Fatal(err)
	}
	if f := LookAt(dir); f.Empty {
		t.Error("folder with a title reads as empty")
	}
	if _, err := os.Stat(filepath.Join(dir, probeName)); !os.IsNotExist(err) {
		t.Error("the probe file was left behind")
	}
	if free, ok := FreeBytes(dir); !ok || free == 0 {
		t.Errorf("free: %d %v", free, ok)
	}
}
