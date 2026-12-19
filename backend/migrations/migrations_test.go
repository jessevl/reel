// @file migrations_test.go
// @description Tests the schema migrations: every collection exists with its rules closed, the unique indexes hold, and every migration can run a second time.
package migrations_test

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"reel/internal/testutil"
	"reel/migrations"
)

var wantCollections = []string{
	"users", "settings", "profiles", "titles", "seasons", "files", "episodes", "indexers", "indexer_usage", "grabs",
	"blocklist", "history", "progress", "watchlist", "dismissed", "lists", "problems", "never_add", "ratings",
	"subtitle_wants",        // 007
	"job_runs", "hand_jobs", // 009
}

func TestEveryCollectionHasClosedRules(t *testing.T) {
	app := testutil.NewApp(t)
	for _, name := range wantCollections {
		c, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			t.Fatalf("collection %s: %v", name, err)
		}
		if name == "users" {
			if c.AuthRule == nil || *c.AuthRule != "" {
				t.Errorf("users authRule %v, want empty (anyone with an account may sign in)", c.AuthRule)
			}
			if c.CreateRule != nil || c.ListRule != nil || c.ViewRule != nil || c.UpdateRule != nil || c.DeleteRule != nil || c.ManageRule != nil {
				t.Errorf("users has an open rule")
			}
			if f := c.Fields.GetByName("owner"); f == nil || !f.GetHidden() {
				t.Error("users.owner must exist and be hidden")
			}
			continue
		}
		if c.ListRule != nil || c.ViewRule != nil || c.CreateRule != nil || c.UpdateRule != nil || c.DeleteRule != nil {
			t.Errorf("%s has an open rule", name)
		}
	}
	var n int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM setup_claims`).Row(&n); err != nil {
		t.Errorf("setup_claims table: %v", err)
	}
}

func save(t *testing.T, app core.App, col string, kv map[string]any) (*core.Record, error) {
	t.Helper()
	c, err := app.FindCollectionByNameOrId(col)
	if err != nil {
		t.Fatal(err)
	}
	r := core.NewRecord(c)
	for k, v := range kv {
		r.Set(k, v)
	}
	return r, app.Save(r)
}

func TestTitleIdentityAndEpisodeNumbersAreUnique(t *testing.T) {
	app := testutil.NewApp(t)
	show, err := save(t, app, "titles", map[string]any{"kind": "series", "tmdb_id": 95480, "title": "Slow Horses"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := save(t, app, "titles", map[string]any{"kind": "series", "tmdb_id": 95480, "title": "Again"}); err == nil {
		t.Error("duplicate (kind, tmdb_id) allowed")
	}
	if _, err := save(t, app, "titles", map[string]any{"kind": "film", "tmdb_id": 95480, "title": "A film with the same number"}); err != nil {
		t.Errorf("a film may share a series' TMDB number: %v", err)
	}
	ep := map[string]any{"title_id": show.Id, "season": 4, "number": 3, "name": "Bad Tradecraft"}
	if _, err := save(t, app, "episodes", ep); err != nil {
		t.Fatal(err)
	}
	if _, err := save(t, app, "episodes", ep); err == nil {
		t.Error("duplicate (title_id, season, number) allowed")
	}
	// Deleting the title takes its episodes with it.
	if err := app.Delete(show); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = app.DB().NewQuery(`SELECT COUNT(*) FROM episodes`).Row(&n)
	if n != 0 {
		t.Errorf("%d episodes outlived their title", n)
	}
}

func TestSettingsAreUniquePerScopeAndKey(t *testing.T) {
	app := testutil.NewApp(t)
	if _, err := save(t, app, "settings", map[string]any{"scope": "system", "key": "a.b"}); err != nil {
		t.Fatal(err)
	}
	if _, err := save(t, app, "settings", map[string]any{"scope": "user:1", "key": "a.b"}); err != nil {
		t.Errorf("the same key in another scope was refused: %v", err)
	}
	if _, err := save(t, app, "settings", map[string]any{"scope": "system", "key": "a.b"}); err == nil {
		t.Error("a duplicate (scope, key) was allowed")
	}
}

func TestMigrationsRunTwice(t *testing.T) {
	app := testutil.NewApp(t)
	for name, run := range map[string]func(core.App) error{"schema": migrations.RunSchema, "claims": migrations.RunSetupClaims, "codec": migrations.RunProfileCodec, "problems": migrations.RunProblems, "release safety": migrations.RunReleaseSafety, "ratings": migrations.RunRatings, "persist": migrations.RunPersist} {
		if err := run(app); err != nil {
			t.Errorf("second run of %s: %v", name, err)
		}
	}
	for _, name := range wantCollections {
		if _, err := app.FindCollectionByNameOrId(name); err != nil {
			t.Errorf("%s gone after the rerun: %v", name, err)
		}
	}
}

func TestProfileCodecKeepsAChoiceOnARerun(t *testing.T) {
	app := testutil.NewApp(t)
	r, err := save(t, app, "profiles", map[string]any{"name": "Mine", "codec": "any"})
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.RunProfileCodec(app); err != nil {
		t.Fatal(err)
	}
	got, err := app.FindRecordById("profiles", r.Id)
	if err != nil {
		t.Fatal(err)
	}
	if c := got.GetString("codec"); c != "any" {
		t.Errorf("codec after a rerun = %q, want the choice kept (any)", c)
	}
}

func TestReleaseSafetyAddsTheGrabFieldsAndTheNeverAddList(t *testing.T) {
	app := testutil.NewApp(t)
	grabs, err := app.FindCollectionByNameOrId("grabs")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"missed", "missed_since", "progress_best", "progress_at", "needs_space"} {
		if grabs.Fields.GetByName(name) == nil {
			t.Errorf("grabs.%s is missing", name)
		}
	}
	if _, err := save(t, app, "never_add", map[string]any{"kind": "film", "tmdb_id": 693134, "title": "Dune: Part Two"}); err != nil {
		t.Fatal(err)
	}
	if _, err := save(t, app, "never_add", map[string]any{"kind": "film", "tmdb_id": 693134, "title": "Again"}); err == nil {
		t.Error("a duplicate (kind, tmdb_id) was allowed")
	}
}

// Migration 007 (subtitle_wants) runs a second time without harm.
func TestSubtitleWantsRunsTwice(t *testing.T) {
	app := testutil.NewApp(t)
	if err := migrations.RunSubtitleWants(app); err != nil {
		t.Fatalf("second run of subtitle_wants: %v", err)
	}
	if _, err := app.FindCollectionByNameOrId("subtitle_wants"); err != nil {
		t.Fatal(err)
	}
}

// Migration 010 adds blocklist.fingerprint and runs a second time without harm.
func TestBlocklistFingerprintRunsTwice(t *testing.T) {
	app := testutil.NewApp(t)
	if err := migrations.RunBlocklistFingerprint(app); err != nil {
		t.Fatalf("second run: %v", err)
	}
	c, err := app.FindCollectionByNameOrId("blocklist")
	if err != nil || c.Fields.GetByName("fingerprint") == nil {
		t.Fatalf("blocklist.fingerprint is missing: %v", err)
	}
}

// Migration 012 adds grabs.leftover and runs a second time without harm.
func TestLeftoverDownloadsRunsTwice(t *testing.T) {
	app := testutil.NewApp(t)
	if err := migrations.RunLeftoverDownloads(app); err != nil {
		t.Fatalf("second run: %v", err)
	}
	grabs, err := app.FindCollectionByNameOrId("grabs")
	if err != nil || grabs.Fields.GetByName("leftover") == nil {
		t.Fatal("grabs.leftover is missing")
	}
}

func TestLeftoverDownloadsFillsEarlierFailedImports(t *testing.T) {
	app := testutil.NewApp(t)
	for _, q := range []string{
		`INSERT INTO grabs (id, state, storage, error) VALUES ('failedimport001', 'failed', '/data/complete/A', 'Not imported: a.mkv: its name does not say which episode it is')`,
		`INSERT INTO grabs (id, state, storage, error) VALUES ('importedgrab001', 'imported', '/data/complete/B', '')`,
		`INSERT INTO grabs (id, state, storage, error) VALUES ('faileddownl0001', 'failed', '', 'Repair failed')`,
	} {
		if _, err := app.DB().NewQuery(q).Execute(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := app.DB().NewQuery(`UPDATE grabs SET leftover = NULL`).Execute(); err != nil {
		t.Fatal(err)
	}
	if err := migrations.RunLeftoverDownloads(app); err != nil {
		t.Fatal(err)
	}
	get := func(id string) string {
		var s string
		_ = app.DB().NewQuery(`SELECT IFNULL(leftover, '') FROM grabs WHERE id = {:id}`).Bind(map[string]any{"id": id}).Row(&s)
		return s
	}
	if got := get("failedimport001"); got != `[{"path":"/data/complete/A","reason":"a.mkv: its name does not say which episode it is","size":0}]` {
		t.Errorf("failed import: %s", got)
	}
	for _, id := range []string{"importedgrab001", "faileddownl0001"} {
		if got := get(id); got != "" && got != "null" {
			t.Errorf("%s got a leftover list: %s", id, got)
		}
	}
}
