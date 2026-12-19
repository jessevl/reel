// @file 008_ratings.go
// @description Migration 008: the `ratings` collection, OMDb's scores per IMDb id (IMDb rating and votes, Rotten
// Tomatoes critics, Metacritic), kept a week so a title page does not spend one of the key's 1,000 daily calls every
// time it opens. `found` is false for an id OMDb does not know, so that answer is kept too.
// Used by: the migration runner, internal/ratings. Idempotent; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunRatings, nil)
}

// RunRatings applies migration 008; it is idempotent (the test runs it twice).
func RunRatings(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("ratings"); err == nil {
		return nil
	}
	c := newCollection(spec{name: "ratings", fields: []core.Field{
		req("imdb_id"), real("imdb_rating"), integer("imdb_votes"), integer("rotten_tomatoes"), integer("metacritic"),
		boolean("found"), text("fetched_at"),
	}, indexes: []index{{name: "idx_ratings_imdb", columns: "imdb_id", unique: true}}})
	if err := app.Save(c); err != nil {
		return fmt.Errorf("create ratings: %w", err)
	}
	return nil
}
