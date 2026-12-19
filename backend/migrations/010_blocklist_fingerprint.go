// @file 010_blocklist_fingerprint.go
// @description Migration 010: blocklist rows get `fingerprint`, the identity of a turned-down release as JSON
// (season and episodes or film year, source, resolution, codec, group, size; see decide.Fingerprint). A file Reel
// did not grab has no release name the indexers know, so the blocklist also matches what a release is, not only what
// it is called. Rows without a fingerprint keep matching by GUID and name.
// Used by: the migration runner, internal/acquire (Blocklist, blocklisted), internal/problems (Replace).
// Idempotent; there is no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunBlocklistFingerprint, nil)
}

// RunBlocklistFingerprint applies migration 010; it is idempotent (the test runs it twice).
func RunBlocklistFingerprint(app core.App) error {
	c, err := app.FindCollectionByNameOrId("blocklist")
	if err != nil {
		return fmt.Errorf("find blocklist: %w", err)
	}
	if c.Fields.GetByName("fingerprint") != nil {
		return nil
	}
	c.Fields.Add(jsonf("fingerprint"))
	if err := app.Save(c); err != nil {
		return fmt.Errorf("add blocklist.fingerprint: %w", err)
	}
	return nil
}
