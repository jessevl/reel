// @file 009_persist.go
// @description Migration 009: the `job_runs` collection (each background job's last run: start, duration, one-line
// result, failed) and the `hand_jobs` collection (the finished scans and adoptions of Import files, kept as JSON), so
// a restart loses neither the Schedules page's last runs nor the folder view of Import files.
// Used by: the migration runner, internal/jobs (job_runs), internal/library (hand_jobs). Idempotent; there is no down
// migration.
package migrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(RunPersist, nil)
}

// RunPersist applies migration 009; it is idempotent (the test runs it twice).
func RunPersist(app core.App) error {
	if _, err := app.FindCollectionByNameOrId("job_runs"); err != nil {
		c := newCollection(spec{name: "job_runs", fields: []core.Field{
			req("job_id"), text("started_at"), integer("duration_ms"), text("summary"), boolean("failed"),
		}, indexes: []index{{name: "idx_job_runs_job", columns: "job_id", unique: true}}})
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create job_runs: %w", err)
		}
	}
	if _, err := app.FindCollectionByNameOrId("hand_jobs"); err != nil {
		c := newCollection(spec{name: "hand_jobs", fields: []core.Field{
			req("job_id"), req("kind"), text("path"), text("started"), text("finished"),
			&core.JSONField{Name: "data", MaxSize: 64 << 20},
		}, indexes: []index{
			{name: "idx_hand_jobs_job", columns: "job_id", unique: true},
			{name: "idx_hand_jobs_finished", columns: "finished"},
		}})
		if err := app.Save(c); err != nil {
			return fmt.Errorf("create hand_jobs: %w", err)
		}
	}
	return nil
}
