// @file downloads_test.go
// @description Unit tests of the download rules that need no server: the failure sentence read from SABnzbd's fail
// message or stage log (fixtures in internal/sabnzbd/testdata), when a download counts as stalled, and which columns a
// sync writes.
package acquire

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"reel/internal/sabnzbd"
	"reel/internal/store"
)

func historyFixture(t *testing.T, name string) []sabnzbd.HistorySlot {
	t.Helper()
	body, err := os.ReadFile("../sabnzbd/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	slots, err := sabnzbd.New(srv.URL, "0123456789abcdef0123456789abcdef").History(context.Background(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	return slots
}

func TestFailReasonReadsTheStageLog(t *testing.T) {
	want := map[string]string{
		"SABnzbd_nzo_repair01": "The download could not be repaired.",
		"SABnzbd_nzo_crc00002": "The download is damaged (a checksum failed).",
		"SABnzbd_nzo_full0003": "SABnzbd's disk is full.",
		"SABnzbd_nzo_miss0004": "Parts of the download are missing from Usenet.",
		"SABnzbd_nzo_prog0005": "The download holds a program or another file type that is not video.",
		"SABnzbd_nzo_none0006": "SABnzbd marked the download as failed.",
		"SABnzbd_nzo_encr0007": "The download is protected by a password.",
	}
	slots := historyFixture(t, "history_failures.json")
	if len(slots) != len(want) {
		t.Fatalf("%d slots", len(slots))
	}
	for _, h := range slots {
		if got := failReason(h); got != want[h.NzoID] {
			t.Errorf("%s: %q, want %q", h.NzoID, got, want[h.NzoID])
		}
	}
	// The older fixture: a specific fail message wins over the log.
	for _, h := range historyFixture(t, "history.json") {
		if h.NzoID == "SABnzbd_nzo_pw0rd123" && failReason(h) != "The download is protected by a password." {
			t.Errorf("password: %q", failReason(h))
		}
	}
}

func TestFailReasonKeepsAnUnknownLineWithoutLinks(t *testing.T) {
	h := sabnzbd.HistorySlot{Status: "Failed", StageLog: []sabnzbd.Stage{{Name: "Unpack", Actions: []string{
		"[Show] Unpacking error: something new - https://indexer.example/api?apikey=SECRET",
	}}}}
	got := failReason(h)
	if strings.Contains(got, "SECRET") || strings.Contains(got, "http") || got != "The download could not be unpacked." {
		t.Errorf("got %q", got)
	}
	h.StageLog[0].Actions[0] = "[Show] Script error: post-processing script exited with 2"
	if got := failReason(h); got != "Script error: post-processing script exited with 2" {
		t.Errorf("unknown line: %q", got)
	}
}

func TestStalledSince(t *testing.T) {
	now := time.Date(2026, 11, 16, 20, 0, 0, 0, time.UTC)
	at := func(d time.Duration) string { return store.Stamp(now.Add(-d)) }
	for _, c := range []struct {
		state    string
		progress float64
		since    string
		stalled  bool
	}{
		{"downloading", 64, at(7 * time.Hour), true},
		{"downloading", 64, at(5 * time.Hour), false},
		{"downloading", 100, at(30 * time.Hour), false},
		{"queued", 0, at(30 * time.Hour), false},
		{"downloading", 64, "", false},
	} {
		got := stalledSince(c.state, c.progress, c.since, now)
		if (got != "") != c.stalled || (c.stalled && got != c.since) {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

func TestChangedLeavesSmallTimeLeftChangesOut(t *testing.T) {
	g := grabRow{State: "downloading", Progress: 40, Size: 100, ETA: 600}
	if cols := changed(g, "downloading", 40, 100, 590); len(cols) != 0 {
		t.Errorf("10 s less left: %v", cols)
	}
	if cols := changed(g, "downloading", 40, 100, 540); len(cols) != 1 || cols["eta_seconds"] != 540 {
		t.Errorf("a minute less left: %v", cols)
	}
	if cols := changed(g, "downloading", 41, 100, 600); len(cols) != 1 || cols["progress"] != 41.0 {
		t.Errorf("progress: %v", cols)
	}
	if cols := changed(g, "downloading", 40, 100, 0); cols["eta_seconds"] != 0 {
		t.Errorf("done: %v", cols)
	}
}
