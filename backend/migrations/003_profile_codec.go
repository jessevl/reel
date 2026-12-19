// @file 003_profile_codec.go
// @description Migration 003: profiles get `codec`, the video codec preference ("any", or "efficient": among releases
// of the same quality prefer H.265 or AV1, still taking H.264). Profiles that exist when it runs are set to
// "efficient", the household's choice when it was added; a later run leaves them as they are.
// Used by: the migration runner, internal/acquire (ProfileRow), internal/decide (Profile.Codec). Idempotent; there is
// no down migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunProfileCodec, nil)
}

// RunProfileCodec applies migration 003; it is idempotent (the test runs it twice).
func RunProfileCodec(app core.App) error {
	c, err := app.FindCollectionByNameOrId("profiles")
	if err != nil {
		return fmt.Errorf("find profiles: %w", err)
	}
	if c.Fields.GetByName("codec") != nil {
		return nil
	}
	c.Fields.Add(text("codec"))
	if err := app.Save(c); err != nil {
		return fmt.Errorf("add profiles.codec: %w", err)
	}
	if _, err := app.DB().NewQuery(`UPDATE profiles SET codec = 'efficient'`).Execute(); err != nil {
		return fmt.Errorf("set profiles.codec: %w", err)
	}
	return nil
}
