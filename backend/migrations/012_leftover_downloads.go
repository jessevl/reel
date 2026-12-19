// @file 012_leftover_downloads.go
// @description Migration 012: `grabs.leftover`, the files of a finished download that Reel could not place in the library (JSON list of path, reason, size). The download's folder is kept on disk while the list is not empty; Activity shows it under "Left in downloads" until a person matches it by hand, retries the import or deletes it.
// Used by: internal/acquire (downloads.go, leftovers.go). Idempotent; there is no down migration.
package migrations

import (
	"fmt"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func init() {
	m.Register(RunLeftoverDownloads, nil)
}

// RunLeftoverDownloads applies migration 012; it is idempotent (the test runs it twice).
func RunLeftoverDownloads(app core.App) error {
	grabs, err := app.FindCollectionByNameOrId("grabs")
	if err != nil {
		return fmt.Errorf("find grabs: %w", err)
	}
	if grabs.Fields.GetByName("leftover") == nil {
		grabs.Fields.Add(jsonf("leftover"))
		if err := app.Save(grabs); err != nil {
			return fmt.Errorf("add grabs.leftover: %w", err)
		}
	}
	// Downloads whose import failed before this migration kept their files but have no list: give each one entry,
	// the whole folder with the reason Reel gave then, so Activity shows them too (Leftovers skips folders that are
	// gone from the disk).
	if _, err := app.DB().NewQuery(`UPDATE grabs SET leftover = json_array(json_object(
			'path', storage,
			'reason', CASE WHEN error LIKE 'Not imported: %' THEN substr(error, 15) WHEN error != '' THEN error ELSE 'Reel could not import it.' END,
			'size', 0))
		WHERE storage != '' AND state IN ('failed', 'removed') AND IFNULL(leftover, '') IN ('', 'null')`).Execute(); err != nil {
		return fmt.Errorf("fill grabs.leftover: %w", err)
	}
	return nil
}
