// @file service_test.go
// @description Tests Reel's binding of the kit's settings store: Reel's defaults are seeded, Reel's secret keys are sealed at rest with config.Secrets and masked. The store itself is tested in Frameer's Go kit (`settings`).
package settings_test

import (
	"strings"
	"testing"

	"reel/internal/settings"
	"reel/internal/testutil"
)

func newService(t *testing.T) *settings.Service {
	t.Helper()
	app := testutil.NewApp(t)
	svc := settings.New(app, "test-secret")
	if err := svc.Seed(); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestGetSeededSetting(t *testing.T) {
	svc := newService(t)
	if v, ok := svc.Get("acquire.rss_minutes", settings.SystemScope); !ok || v != float64(15) {
		t.Fatalf("got %v %v", v, ok)
	}
	if svc.Int("acquire.rss_minutes", 0) != 15 {
		t.Fatal("Int")
	}
	if _, ok := svc.Get("nonexistent.key", settings.SystemScope); ok {
		t.Fatal("found a key that does not exist")
	}
	if !svc.Bool("library.write_nfo", false) {
		t.Fatal("write_nfo default")
	}
}

func TestSecretIsSealedAtRestMaskedInReadsAndOpenedForTheServer(t *testing.T) {
	app := testutil.NewApp(t)
	svc := settings.New(app, "test-secret")
	svc.Seed()
	if got := svc.All(settings.SystemScope)["opensubtitles.password"]; got != "" {
		t.Fatalf("unset secret reads %v, want empty", got)
	}
	if err := svc.Update(map[string]any{"opensubtitles.password": "hunter2"}, settings.SystemScope); err != nil {
		t.Fatal(err)
	}
	var raw string
	app.DB().NewQuery(`SELECT value FROM settings WHERE key = 'opensubtitles.password'`).Row(&raw)
	if strings.Contains(raw, "hunter2") {
		t.Fatalf("stored in clear: %s", raw)
	}
	if got := svc.All(settings.SystemScope)["opensubtitles.password"]; got != settings.Mask {
		t.Fatalf("read = %v, want the mask", got)
	}
	if svc.String("opensubtitles.password") != "hunter2" {
		t.Fatal("the server cannot read its own secret")
	}
	// Clearing stores an empty string, which is not sealed and reads as unset.
	svc.Update(map[string]any{"opensubtitles.password": ""}, settings.SystemScope)
	if svc.String("opensubtitles.password") != "" || svc.All(settings.SystemScope)["opensubtitles.password"] != "" {
		t.Fatal("clear failed")
	}
}

func TestReelSecretKeys(t *testing.T) {
	svc := newService(t)
	for _, key := range []string{"tmdb.api_key", "sabnzbd.api_key", "opensubtitles.api_key", "opensubtitles.password", "trakt.client_id", "omdb.api_key", "tv.devices"} {
		if !settings.IsSecret(key) || !svc.IsSecret(key) {
			t.Errorf("%s is not a secret", key)
		}
	}
	if settings.IsSecret("tmdb.language") || svc.IsSecret("tmdb.language") {
		t.Error("tmdb.language is a secret")
	}
}
