// @file 004_release_safety.go
// @description Migration 004: what following SABnzbd more patiently needs, and the never-add list.
//   - grabs get `missed` and `missed_since` (reads in a row SABnzbd did not list the job, and since when: a grab
//     counts as gone only after three misses and ten minutes), `progress_best` and `progress_at` (the highest
//     progress seen and when it last rose: no new high for 6 hours is stalled, 24 hours is given up), and
//     `needs_space` (a finished download waiting for free space on the library's disk).
//   - `never_add` holds titles removed from the library, so a list's nightly sync does not add them again.
//
// Used by: the migration runner, internal/acquire (downloads.go), internal/library (Remove), internal/discover
// (SyncList and the never-add routes). Idempotent; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunReleaseSafety, nil)
}

// RunReleaseSafety applies migration 004; it is idempotent (the test runs it twice).
func RunReleaseSafety(app core.App) error {
	grabs, err := app.FindCollectionByNameOrId("grabs")
	if err != nil {
		return fmt.Errorf("find grabs: %w", err)
	}
	changed := false
	for _, f := range []core.Field{integer("missed"), text("missed_since"), real("progress_best"), text("progress_at"), boolean("needs_space")} {
		if grabs.Fields.GetByName(f.GetName()) == nil {
			grabs.Fields.Add(f)
			changed = true
		}
	}
	if changed {
		if err := app.Save(grabs); err != nil {
			return fmt.Errorf("add the grabs fields: %w", err)
		}
	}
	if _, err := app.FindCollectionByNameOrId("never_add"); err == nil {
		return nil
	}
	c := newCollection(spec{name: "never_add", fields: []core.Field{
		&core.SelectField{Name: "kind", Required: true, MaxSelect: 1, Values: []string{"series", "film"}},
		integer("tmdb_id"), text("title"), integer("year"), text("reason"), text("added_at"),
	}, indexes: []index{{name: "idx_never_add_item", columns: "kind, tmdb_id", unique: true}}})
	if err := app.Save(c); err != nil {
		return fmt.Errorf("create never_add: %w", err)
	}
	return nil
}
