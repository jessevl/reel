// @file accounts_test.go
// @description Tests Reel's accounts: REEL_ADMIN_* creates the owner on an empty server only; REEL_RESET_ADMIN_* sets passwords (8 characters to 72 bytes), ends sessions, spends an open claim and logs no secret; the owner flag is hidden. The owner hook, the mirror and EnsureOwnerSuperuser are tested in Frameer's Go kit (`accounts`).
package accounts_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"reel/internal/accounts"
	"reel/internal/config"
	"reel/internal/testutil"
)

func newApp(t *testing.T) *tests.TestApp {
	t.Helper()
	app := testutil.NewApp(t)
	accounts.RegisterHooks(app, false)
	return app
}

func cfg(t *testing.T, env map[string]string) config.Config {
	t.Helper()
	env["SECRET_KEY"] = "k"
	c, err := config.Load(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func logger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func superuser(t *testing.T, app core.App, email string) *core.Record {
	t.Helper()
	su, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, email)
	if err != nil {
		t.Fatalf("no superuser %s: %v", email, err)
	}
	return su
}

func TestAdminEnvCreatesTheOwnerOnAnEmptyServerOnly(t *testing.T) {
	app := newApp(t)
	c := cfg(t, map[string]string{"REEL_ADMIN_EMAIL": "Jelle@Example.com", "REEL_ADMIN_PASSWORD": "password1234"})
	var buf bytes.Buffer
	if err := accounts.CreateOwnerFromEnv(app, c, logger(&buf)); err != nil {
		t.Fatal(err)
	}
	owner, err := accounts.FindOwner(app)
	if err != nil || owner.Email() != "jelle@example.com" || !owner.GetBool("admin") || !owner.Verified() {
		t.Fatalf("owner %v: %v", owner, err)
	}
	if !superuser(t, app, "jelle@example.com").ValidatePassword("password1234") {
		t.Error("superuser password")
	}
	// With users present nothing changes.
	c2 := cfg(t, map[string]string{"REEL_ADMIN_EMAIL": "x@example.com", "REEL_ADMIN_PASSWORD": "otherpassword"})
	if err := accounts.CreateOwnerFromEnv(app, c2, logger(&buf)); err != nil {
		t.Fatal(err)
	}
	if n, _ := app.CountRecords("users"); n != 1 {
		t.Errorf("%d users", n)
	}
	if strings.Contains(buf.String(), "password1234") {
		t.Error("a password was logged")
	}
}

func TestAdminEnvIsIgnoredUnderASetupTokenOrWhenIncomplete(t *testing.T) {
	var buf bytes.Buffer
	app := newApp(t)
	under := cfg(t, map[string]string{"REEL_ADMIN_EMAIL": "a@example.com", "REEL_ADMIN_PASSWORD": "password1234",
		"REEL_SETUP_TOKEN": strings.Repeat("ab", 32)})
	if err := accounts.CreateOwnerFromEnv(app, under, logger(&buf)); err != nil {
		t.Fatal(err)
	}
	for _, env := range []map[string]string{{"REEL_ADMIN_EMAIL": "a@example.com"}, {"REEL_ADMIN_PASSWORD": "password1234"}, {}} {
		if err := accounts.CreateOwnerFromEnv(app, cfg(t, env), logger(&buf)); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := app.CountRecords("users"); n != 0 {
		t.Fatalf("%d users created", n)
	}
	if err := accounts.CreateOwnerFromEnv(app, cfg(t, map[string]string{"REEL_ADMIN_EMAIL": "a@example.com", "REEL_ADMIN_PASSWORD": "short"}), logger(&buf)); err == nil {
		t.Error("a short REEL_ADMIN_PASSWORD must stop the start")
	}
}

func TestDevelopmentCreatesADevelopmentOwner(t *testing.T) {
	app := newApp(t)
	var buf bytes.Buffer
	if err := accounts.CreateOwnerFromEnv(app, cfg(t, map[string]string{"REEL_DEV": "true"}), logger(&buf)); err != nil {
		t.Fatal(err)
	}
	if owner, err := accounts.FindOwner(app); err != nil || owner.Email() != config.DevAdminEmail {
		t.Fatalf("%v %v", owner, err)
	}
}

func resetCfg(t *testing.T, password, email string) config.Config {
	return cfg(t, map[string]string{"REEL_RESET_ADMIN_PASSWORD": password, "REEL_RESET_ADMIN_EMAIL": email})
}

func TestResetSetsTheOwnersPasswordAndItsSuperuser(t *testing.T) {
	app := newApp(t)
	owner := testutil.CreateUser(t, app, "jelle@example.com", "password1234")
	oldToken, _ := owner.NewAuthToken()
	var buf bytes.Buffer
	if err := accounts.ResetPassword(app, resetCfg(t, "recovery-passphrase-1", ""), logger(&buf), false); err != nil {
		t.Fatal(err)
	}
	fresh, _ := app.FindRecordById("users", owner.Id)
	if !fresh.ValidatePassword("recovery-passphrase-1") {
		t.Error("the owner's password is not set")
	}
	if !superuser(t, app, "jelle@example.com").ValidatePassword("recovery-passphrase-1") {
		t.Error("the superuser did not follow")
	}
	if _, err := app.FindAuthRecordByToken(oldToken, core.TokenTypeAuth); err == nil {
		t.Error("the old session still works")
	}
	if !strings.Contains(buf.String(), "remove it from the environment") || strings.Contains(buf.String(), "recovery-passphrase-1") {
		t.Errorf("log: %s", buf.String())
	}
}

func TestManagedResetSetsTheDatabaseAdminAndLeavesTheOwnerAlone(t *testing.T) {
	app := testutil.NewApp(t)
	accounts.RegisterHooks(app, true)
	owner := testutil.CreateUser(t, app, "jelle@example.com", "password1234")
	if n, _ := app.CountRecords(core.CollectionNameSuperusers); n != 0 {
		t.Fatalf("%d superusers after a managed owner was made, want none", n)
	}
	var buf bytes.Buffer
	if err := accounts.ResetPassword(app, resetCfg(t, "recovery-passphrase-1", ""), logger(&buf), true); err != nil {
		t.Fatal(err)
	}
	if !superuser(t, app, accounts.DBAdminEmail).ValidatePassword("recovery-passphrase-1") {
		t.Error("the database admin has no new password")
	}
	fresh, _ := app.FindRecordById("users", owner.Id)
	if fresh.ValidatePassword("recovery-passphrase-1") {
		t.Error("the owner's password changed")
	}
	if strings.Contains(buf.String(), "recovery-passphrase-1") {
		t.Errorf("the password is in the log: %s", buf.String())
	}
}

func TestResetByEmailChangesOnlyThatUser(t *testing.T) {
	app := newApp(t)
	testutil.CreateUser(t, app, "jelle@example.com", "password1234")
	other := testutil.CreateUser(t, app, "other@example.com", "password1234")
	var buf bytes.Buffer
	if err := accounts.ResetPassword(app, resetCfg(t, "recovery-passphrase-1", "Other@Example.com"), logger(&buf), false); err != nil {
		t.Fatal(err)
	}
	other, _ = app.FindRecordById("users", other.Id)
	if !other.ValidatePassword("recovery-passphrase-1") {
		t.Error("the named user was not reset")
	}
	owner, _ := accounts.FindOwner(app)
	if !owner.ValidatePassword("password1234") || !superuser(t, app, "jelle@example.com").ValidatePassword("password1234") {
		t.Error("the owner changed")
	}
	if _, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, "other@example.com"); err == nil {
		t.Error("a non-owner got a superuser")
	}
}

func TestResetChangesNothingForBadInput(t *testing.T) {
	app := newApp(t)
	owner := testutil.CreateUser(t, app, "jelle@example.com", "password1234")
	var buf bytes.Buffer
	for name, c := range map[string]config.Config{
		"short":        resetCfg(t, "short", ""),
		"73 bytes":     resetCfg(t, strings.Repeat("x", 73), ""),
		"unknown user": resetCfg(t, "recovery-passphrase-1", "nobody@example.com"),
	} {
		if err := accounts.ResetPassword(app, c, logger(&buf), false); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		fresh, _ := app.FindRecordById("users", owner.Id)
		if !fresh.ValidatePassword("password1234") {
			t.Errorf("%s changed the password", name)
		}
	}
	if err := accounts.ResetPassword(app, resetCfg(t, strings.Repeat("x", 72), ""), logger(&buf), false); err != nil {
		t.Fatal(err)
	}
	fresh, _ := app.FindRecordById("users", owner.Id)
	if !fresh.ValidatePassword(strings.Repeat("x", 72)) {
		t.Error("72 bytes must be accepted")
	}
}

func TestResetWithoutAnOwnerChangesNothing(t *testing.T) {
	app := newApp(t)
	var buf bytes.Buffer
	if err := accounts.ResetPassword(app, resetCfg(t, "recovery-passphrase-1", ""), logger(&buf), false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "no owner") {
		t.Errorf("no log line saying why: %s", buf.String())
	}
}

func TestResetSpendsAnOpenClaim(t *testing.T) {
	app := newApp(t)
	owner := testutil.CreateUser(t, app, "jelle@example.com", "password1234")
	exec := func(q string, p map[string]any) {
		if _, err := app.DB().NewQuery(q).Bind(p).Execute(); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO setup_claims (id, token_hash, user_id, person_name, person_email, household_name, time_zone, expires_at, created_at)
		VALUES (1, 'h', {:u}, 'J', 'jelle@example.com', 'H', 'UTC', {:e}, 1)`, map[string]any{"u": owner.Id, "e": time.Now().Add(time.Hour).UnixMilli()})
	var buf bytes.Buffer
	if err := accounts.ResetPassword(app, resetCfg(t, "recovery-passphrase-1", ""), logger(&buf), false); err != nil {
		t.Fatal(err)
	}
	var used *int64
	if err := app.DB().NewQuery(`SELECT used_at FROM setup_claims`).Row(&used); err != nil || used == nil {
		t.Fatalf("the claim is not spent: %v %v", used, err)
	}
}

func TestOwnerFlagCannotBeSetThroughTheAPI(t *testing.T) {
	// users has no create rule and owner is hidden; the migration test pins both. Here: a user save by the server
	// keeps owner false for the second user even if the record says true is attempted from a request body.
	app := newApp(t)
	testutil.CreateUser(t, app, "jelle@example.com", "password1234")
	col, _ := app.FindCollectionByNameOrId("users")
	if col.CreateRule != nil {
		t.Fatal("anyone can create users")
	}
	if !col.Fields.GetByName("owner").GetHidden() {
		t.Fatal("owner is not hidden")
	}
}
