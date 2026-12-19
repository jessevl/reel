// @file managed_start_test.go
// @description Tests the managed start: leftover superusers go, only dbadmin stays, no installer superuser or link, OTP and OAuth2 are off on users; standalone keeps its superuser.
package server_test

import (
	"net/http"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"reel/internal/accounts"
	"reel/internal/server"
	"reel/internal/testutil"
)

func addSuperuser(t *testing.T, app core.App, email string) {
	t.Helper()
	col, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	r := core.NewRecord(col)
	r.SetEmail(email)
	r.SetPassword("a long enough password")
	if err := app.Save(r); err != nil {
		t.Fatal(err)
	}
}

func superuserEmails(t *testing.T, app core.App) []string {
	t.Helper()
	all, err := app.FindAllRecords(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range all {
		out = append(out, r.Email())
	}
	return out
}

// serverWatchingInstaller starts a server and records the InstallerFunc PocketBase would be left with after OnServe.
func serverWatchingInstaller(t *testing.T, env map[string]string, seen *func(core.App, *core.Record, string) error) *testutil.Server {
	t.Helper()
	cfg := cfgFrom(t, env)
	return testutil.NewServer(t, func(app *tests.TestApp) {
		// What PocketBase's serve command sets before the OnServe hooks run.
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			se.InstallerFunc = func(core.App, *core.Record, string) error { return nil }
			return se.Next()
		})
		server.Setup(app, cfg, "1.2.3-test")
		app.OnServe().BindFunc(func(se *core.ServeEvent) error {
			err := se.Next()
			*seen = se.InstallerFunc
			return err
		})
	})
}

func TestManagedStartRemovesEveryOtherSuperuser(t *testing.T) {
	var installer func(core.App, *core.Record, string) error
	s := serverWatchingInstaller(t, managedEnv(nil), &installer)
	if installer != nil {
		t.Error("a managed start leaves PocketBase's installer func set: it would make __pbinstaller@example.com and print a /_/ link")
	}
	addSuperuser(t, s.App, "jelle@example.com") // the owner's mirror from a standalone first run
	addSuperuser(t, s.App, core.DefaultInstallerEmail)
	if err := s.Build(); err != nil {
		t.Fatal(err)
	}
	if got := superuserEmails(t, s.App); len(got) != 0 {
		t.Fatalf("superusers after a managed start: %v, want none", got)
	}

	if _, err := accounts.SetDBAdmin(s.App, "a long enough password"); err != nil {
		t.Fatal(err)
	}
	addSuperuser(t, s.App, "jelle@example.com")
	if err := s.Build(); err != nil {
		t.Fatal(err)
	}
	if got := superuserEmails(t, s.App); len(got) != 1 || got[0] != accounts.DBAdminEmail {
		t.Fatalf("superusers after a managed start with dbadmin on: %v, want only %s", got, accounts.DBAdminEmail)
	}
}

func TestStandaloneStartKeepsItsSuperuser(t *testing.T) {
	var installer func(core.App, *core.Record, string) error
	s := serverWatchingInstaller(t, map[string]string{}, &installer)
	if installer == nil {
		t.Error("standalone lost PocketBase's installer")
	}
	addSuperuser(t, s.App, "jelle@example.com")
	if err := s.Build(); err != nil {
		t.Fatal(err)
	}
	if got := superuserEmails(t, s.App); len(got) != 1 || got[0] != "jelle@example.com" {
		t.Fatalf("standalone superusers: %v, want the owner's", got)
	}
}

func TestManagedStartTurnsOffOTPAndOAuth2(t *testing.T) {
	s := newServer(t, managedEnv(nil))
	col, err := s.App.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	col.OTP.Enabled = true
	col.OAuth2.Enabled = true
	if err := s.App.Save(col); err != nil {
		t.Fatal(err)
	}
	if err := s.Build(); err != nil {
		t.Fatal(err)
	}
	col, _ = s.App.FindCollectionByNameOrId("users")
	if col.OTP.Enabled || col.OAuth2.Enabled {
		t.Fatalf("after a managed start: otp %v, oauth2 %v, want both off", col.OTP.Enabled, col.OAuth2.Enabled)
	}
	for _, url := range []string{"/api/collections/users/request-otp", "/api/collections/users/auth-with-otp", "/api/collections/users/auth-with-oauth2"} {
		rec := s.Do(testutil.Request{Method: http.MethodPost, URL: url, Body: `{"email":"jelle@example.com","otpId":"x","password":"x","provider":"google","code":"x","codeVerifier":"x","redirectURL":"https://a.b"}`, RemoteAddr: "198.51.100.2:1"})
		if rec.Code == http.StatusOK || rec.Code == http.StatusNoContent {
			t.Errorf("%s: %d, want a refusal", url, rec.Code)
		}
	}
}
