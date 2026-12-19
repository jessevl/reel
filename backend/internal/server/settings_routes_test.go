// @file settings_routes_test.go
// @description Tests /v1/settings, /v1/people and /v1/profiles through the real router: nested reads with the person's own scope, admin gating of system keys, masked secrets, household accounts and the seeded quality profiles (with their codec preference).
package server_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"reel/internal/server"
	"reel/internal/testutil"
)

type actors struct {
	s           *testutil.Server
	admin, user string // Authorization headers
	adminRec    *core.Record
	userRec     *core.Record
	dataDir     string
	services    *server.Services
}

func newActors(t *testing.T, opts ...server.Option) *actors {
	t.Helper()
	dir := t.TempDir()
	cfg := cfgFrom(t, map[string]string{"DATA_DIR": dir})
	a := &actors{dataDir: dir}
	a.s = testutil.NewServer(t, func(app *tests.TestApp) { a.services = server.Setup(app, cfg, "1.2.3-test", opts...) })
	a.adminRec = testutil.CreateUser(t, a.s.App, "admin@example.com", goodPassword)
	a.adminRec.Set("admin", true)
	if err := a.s.App.Save(a.adminRec); err != nil {
		t.Fatal(err)
	}
	a.userRec = testutil.CreateUser(t, a.s.App, "user@example.com", goodPassword)
	a.admin = bearer(testutil.Token(t, a.adminRec))
	a.user = bearer(testutil.Token(t, a.userRec))
	return a
}

func (a *actors) do(method, url, token, body string) *httptest.ResponseRecorder {
	return a.s.Do(testutil.Request{Method: method, URL: url, Token: token, Body: body})
}

func TestGetSettingsReturnsNestedSettings(t *testing.T) {
	a := newActors(t)
	rec := a.do("GET", "/v1/settings", a.user, "")
	if rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	body := decode(t, rec)
	if body["library"].(map[string]any)["series_root"] != "/data/media/tv" {
		t.Fatalf("library = %v", body["library"])
	}
	if body["user"].(map[string]any) == nil {
		t.Fatal("missing user scope")
	}
}

func TestSystemKeysNeedAnAdmin(t *testing.T) {
	a := newActors(t)
	if rec := a.do("PUT", "/v1/settings", a.user, `{"acquire.rss_minutes": 30}`); rec.Code != 403 {
		t.Fatalf("a person without admin changed a system key: %d", rec.Code)
	}
	if rec := a.do("PUT", "/v1/settings", a.admin, `{"acquire.rss_minutes": 30}`); rec.Code != 200 {
		t.Fatalf("admin: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do("PUT", "/v1/settings", a.user, `{"user.player.audio_lang": "nl"}`); rec.Code != 200 {
		t.Fatalf("own scope: %d %s", rec.Code, rec.Body)
	}
}

func TestSecretsAreMaskedEverywhere(t *testing.T) {
	a := newActors(t)
	if rec := a.do("PUT", "/v1/settings", a.admin, `{"tmdb.api_key": "abc-very-secret", "sabnzbd.api_key": "sab-secret"}`); rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	for _, url := range []string{"/v1/settings", "/v1/settings/tmdb.api_key"} {
		rec := a.do("GET", url, a.admin, "")
		if strings.Contains(rec.Body.String(), "abc-very-secret") || strings.Contains(rec.Body.String(), "sab-secret") {
			t.Errorf("%s shows a secret: %s", url, rec.Body)
		}
	}
	var stored string
	_ = a.s.App.DB().NewQuery(`SELECT value FROM settings WHERE key = 'tmdb.api_key'`).Row(&stored)
	if strings.Contains(stored, "abc-very-secret") {
		t.Error("the key is stored in clear")
	}
}

func TestHouseholdAccountsAreForAdmins(t *testing.T) {
	a := newActors(t)
	if rec := a.do("GET", "/v1/people", a.user, ""); rec.Code != 403 {
		t.Fatalf("people for a non-admin: %d", rec.Code)
	}
	rec := a.do("POST", "/v1/people", a.admin, `{"name":"Nina","email":"Nina@Example.com","password":"long enough"}`)
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if decode(t, rec)["email"] != "nina@example.com" {
		t.Errorf("e-mail not lowercased: %s", rec.Body)
	}
	if signIn(a.s, "users", "nina@example.com", "long enough", "").Code != 200 {
		t.Error("the new person cannot sign in")
	}
	if rec := a.do("POST", "/v1/people", a.admin, `{"email":"nina@example.com","password":"long enough"}`); rec.Code != 400 {
		t.Errorf("duplicate e-mail: %d", rec.Code)
	}
	if rec := a.do("DELETE", "/v1/people/"+a.adminRec.Id, a.admin, ""); rec.Code != 400 {
		t.Errorf("removed oneself: %d", rec.Code)
	}
}

func TestDefaultProfilesAreSeeded(t *testing.T) {
	a := newActors(t)
	rec := a.do("GET", "/v1/profiles", a.user, "")
	body := decode(t, rec)
	list, _ := body["profiles"].([]any)
	if len(list) != 4 {
		t.Fatalf("profiles: %s", rec.Body)
	}
	first := list[0].(map[string]any)
	if first["is_default"] != true || first["name"] != "HD-1080p" {
		t.Errorf("default profile: %v", first)
	}
	if rec := a.do("POST", "/v1/profiles", a.admin, `{"name":"Bad","qualities":["Nope"]}`); rec.Code != 400 {
		t.Errorf("unknown quality accepted: %d", rec.Code)
	}
	if first["codec"] != "efficient" {
		t.Errorf("seeded codec preference = %v, want efficient", first["codec"])
	}
	id, _ := first["id"].(string)
	rec = a.do("PATCH", "/v1/profiles/"+id, a.admin, `{"codec":"any"}`)
	if got := decode(t, rec); rec.Code != 200 || got["codec"] != "any" {
		t.Errorf("codec any: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do("PATCH", "/v1/profiles/"+id, a.admin, `{"codec":"h266"}`); rec.Code != 400 {
		t.Errorf("unknown codec preference accepted: %d", rec.Code)
	}
}

func TestLibraryNeedsTMDBBeforeAdding(t *testing.T) {
	a := newActors(t)
	rec := a.do("POST", "/v1/titles", a.user, `{"kind":"series","tmdb_id":95480}`)
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "Settings") {
		t.Fatalf("add without TMDB: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do("GET", "/v1/titles", a.user, ""); rec.Code != 200 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do("GET", "/v1/activity", a.user, ""); rec.Code != 200 {
		t.Fatalf("activity: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do("GET", "/v1/tonight", a.user, ""); rec.Code != 200 {
		t.Fatalf("tonight: %d %s", rec.Code, rec.Body)
	}
}
