// @file 002_setup_claims.go
// @description Migration 002: the table `setup_claims`, at most one row: the person Yard's setup claim created and the link that lets them set a password. Same columns as in Lighthouse, Drift and Harbour.
// Used by: the migration runner, internal/setup, internal/accounts (reset). Idempotent; there is no down migration.
//
// A plain table, not a collection: it holds only the SHA-256 of the link's secret, and the dashboard has no reason to
// edit it (Drift and Harbour do the same). Times are Unix milliseconds. A row, or any user, means "spent".
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunSetupClaims, nil)
}

// RunSetupClaims applies migration 002; it is idempotent (the test runs it twice).
func RunSetupClaims(app core.App) error {
	if _, err := app.DB().NewQuery(`CREATE TABLE IF NOT EXISTS setup_claims (
		id             INTEGER PRIMARY KEY CHECK (id = 1),
		token_hash     TEXT NOT NULL UNIQUE,
		user_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		person_name    TEXT NOT NULL,
		person_email   TEXT NOT NULL,
		household_name TEXT NOT NULL,
		time_zone      TEXT NOT NULL,
		expires_at     INTEGER NOT NULL,
		used_at        INTEGER,
		created_at     INTEGER NOT NULL
	)`).Execute(); err != nil {
		return fmt.Errorf("create setup_claims: %w", err)
	}
	return nil
}
