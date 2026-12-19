// @file 007_subtitle_wants.go
// @description Migration 007: `subtitle_wants`, one row per file and wanted subtitle language: whether it is there
// (ok), below the pass mark (a subtitle exists on a site but scores too low to take alone) or missing; what Reel has
// (embedded, disk, fetched, chosen), its score and site, the best score a search saw, when it was last searched and
// when it is searched next, and until when Reel looks for a better one.
// Used by: the migration runner, internal/subtitles. Idempotent; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunSubtitleWants, nil)
}

// RunSubtitleWants applies migration 007; it is idempotent (the test runs it twice).
func RunSubtitleWants(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("subtitle_wants"); err == nil {
		return nil
	}
	files, err := app.FindCollectionByNameOrId("files")
	if err != nil {
		return fmt.Errorf("find files: %w", err)
	}
	titles, err := app.FindCollectionByNameOrId("titles")
	if err != nil {
		return fmt.Errorf("find titles: %w", err)
	}
	c := newCollection(spec{
		name: "subtitle_wants",
		fields: []core.Field{
			rel("file_id", files.Id, true, true), rel("title_id", titles.Id, true, true), req("lang"),
			&core.SelectField{Name: "state", Required: true, MaxSelect: 1, Values: []string{"missing", "below", "ok"}},
			// have: where the subtitle comes from (embedded, disk, fetched, chosen; empty when there is none).
			text("have"), integer("score"), integer("best"), text("site"), text("site_id"), text("path"), text("reason"),
			integer("sites"), text("searched_at"), text("next_at"), text("better_until"), text("taken_at"),
		},
		indexes: []index{
			{name: "idx_subtitle_wants_file_lang", columns: "file_id, lang", unique: true},
			{name: "idx_subtitle_wants_next", columns: "next_at"},
			{name: "idx_subtitle_wants_state", columns: "state"},
		},
	})
	if err := app.Save(c); err != nil {
		return fmt.Errorf("create subtitle_wants: %w", err)
	}
	return nil
}
