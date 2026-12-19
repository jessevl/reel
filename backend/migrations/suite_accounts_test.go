// @file suite_accounts_test.go
// @description Migration 011: the hidden suite fields exist after it runs twice, yardSub is unique only when set.
package migrations_test

import (
	"testing"

	"reel/internal/testutil"
	"reel/migrations"
)

func TestSuiteAccountsMigration(t *testing.T) {
	app := testutil.NewApp(t)
	for i := 0; i < 2; i++ {
		if err := migrations.RunSuiteAccounts(app); err != nil {
			t.Fatal(err)
		}
	}
	col, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"yardSub", "disabled"} {
		if field := col.Fields.GetByName(f); field == nil || !field.GetHidden() {
			t.Errorf("users.%s missing or not hidden", f)
		}
	}
	a, b, c := testutil.CreateUser(t, app, "a@example.com", "password-1"), testutil.CreateUser(t, app, "b@example.com", "password-1"), testutil.CreateUser(t, app, "c@example.com", "password-1")
	a.Set("yardSub", "same")
	if err := app.Save(a); err != nil {
		t.Fatal(err)
	}
	b.Set("yardSub", "same")
	if err := app.Save(b); err == nil {
		t.Error("two accounts share one Yard id")
	}
	if err := app.Save(c); err != nil {
		t.Errorf("an unlinked account was refused: %v", err)
	}
}
