// @file stats_test.go
// @description Tests the download statistics: 14 UTC days oldest first with empty days as zeros, finished and failed
// downloads and their bytes counted by the day they finished, older ones left out, and each indexer's calls per day.
// Used by: go test.
package acquire

import (
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/store"
	"reel/internal/testutil"
)

func TestStatsCountsDownloadsAndIndexerUsePerDay(t *testing.T) {
	app := testutil.NewApp(t)
	s := New(app, nil, nil, nil, "k")
	now := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	db := app.DB()
	grab := func(state, finished string, size int64) {
		t.Helper()
		if _, err := store.Insert(db, "grabs", dbx.Params{"title_id": "t1", "release_name": "R", "state": state, "finished_at": finished, "size": size}); err != nil {
			t.Fatal(err)
		}
	}
	grab("imported", "2026-12-16 09:00:00", 3<<30)
	grab("imported", "2026-12-16 10:00:00", 1<<30)
	grab("failed", "2026-12-15 10:00:00", 5<<30)
	grab("imported", "2026-11-01 10:00:00", 1<<30) // before the 14 days
	grab("downloading", "", 0)
	ix, err := store.Insert(db, "indexers", dbx.Params{"name": "Indexer A", "url": "https://x", "api_path": "/api", "priority": 1, "enabled": true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Insert(db, "indexer_usage", dbx.Params{"indexer_id": ix, "day": "2026-12-14", "api": 40, "grabs": 2}); err != nil {
		t.Fatal(err)
	}

	got, err := s.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Days) != 14 || got.Days[0].Day != "2026-12-03" || got.Days[13].Day != "2026-12-16" {
		t.Fatalf("days: %+v", got.Days)
	}
	if d := got.Days[13]; d.Finished != 2 || d.Failed != 0 || d.Bytes != 4<<30 {
		t.Errorf("today: %+v", d)
	}
	if d := got.Days[12]; d.Finished != 0 || d.Failed != 1 || d.Bytes != 0 {
		t.Errorf("yesterday: %+v", d)
	}
	total := 0
	for _, d := range got.Days {
		total += d.Finished
	}
	if total != 2 {
		t.Errorf("finished in 14 days: %d", total)
	}
	if len(got.Indexers) != 1 || got.Indexers[0].Name != "Indexer A" || len(got.Indexers[0].Days) != 14 {
		t.Fatalf("indexers: %+v", got.Indexers)
	}
	if d := got.Indexers[0].Days[11]; d.Day != "2026-12-14" || d.API != 40 || d.Grabs != 2 {
		t.Errorf("indexer day: %+v", d)
	}
}
