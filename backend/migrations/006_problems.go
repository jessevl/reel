// @file 006_problems.go
// @description Migration 006: the `problems` collection, reports of a broken file (picture, sound, subtitles, won't
// play, other) made from the player or a title page, and what happened to them (open, replacing, fixed).
// Used by: the migration runner, internal/problems (the reports), internal/acquire (a file being replaced is wanted;
// the open count in Activity). Idempotent; there is no down migration.
//
// Why these choices:
//   - file_id and episode_id are text, not relations: the importer drops the files row of a replaced file, and the
//     problem must outlive it to say "Replaced by …".
//   - The household shares problems (anyone may report and act); reporter and fixed_by only name who did it, and
//     losing the account empties them rather than the problem.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunProblems, nil)
}

// RunProblems applies migration 006; it is idempotent (the test runs it twice).
func RunProblems(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("problems"); err == nil {
		return nil
	}
	titles, err := app.FindCollectionByNameOrId("titles")
	if err != nil {
		return fmt.Errorf("find titles: %w", err)
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users: %w", err)
	}
	sel := func(name string, values ...string) *core.SelectField {
		return &core.SelectField{Name: name, Required: true, MaxSelect: 1, Values: values}
	}
	c := newCollection(spec{name: "problems", fields: []core.Field{
		rel("title_id", titles.Id, true, true), text("episode_id"), text("file_id"),
		sel("kind", "picture", "sound", "subtitles", "playback", "other"), text("detail"), text("note"),
		rel("reporter", users.Id, false, false), sel("source", "player", "title"), jsonf("context"),
		sel("action", "replace", "tell", "subtitles"), sel("state", "open", "replacing", "fixed"),
		text("resolution"), text("release_name"), text("replace_at"), rel("fixed_by", users.Id, false, false),
		text("created_at"), text("updated_at"), text("fixed_at"),
	}, indexes: []index{
		{name: "idx_problems_state", columns: "state, created_at"},
		{name: "idx_problems_file", columns: "file_id"},
		{name: "idx_problems_title", columns: "title_id"},
	}})
	if err := app.Save(c); err != nil {
		return fmt.Errorf("create collection problems: %w", err)
	}
	return nil
}
