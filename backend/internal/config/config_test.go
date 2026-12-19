// @file config_test.go
// @description Tests the environment mapping: required SECRET_KEY, the development default, PORT and HOST, the data directories, the proxy switches, the retired ADMIN_* variables having no effect, and Secrets opening a stored value.
package config

import (
	"strings"
	"testing"
)

func load(t *testing.T, env map[string]string) Config {
	t.Helper()
	c, err := Load(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSecretKeyIsRequiredOutsideDevelopment(t *testing.T) {
	if _, err := Load(func(string) string { return "" }); err == nil {
		t.Error("no SECRET_KEY must stop the start")
	}
	for _, env := range []map[string]string{{"REEL_DEV": "true"}, {"NODE_ENV": "development"}} {
		if c := load(t, env); c.SecretKey != DevSecretKey || !c.Dev {
			t.Errorf("%v: %+v", env, c)
		}
	}
	if c := load(t, map[string]string{"REEL_DEV": "true", "SECRET_KEY": "mine"}); c.SecretKey != "mine" {
		t.Error("a given key must win in development")
	}
	if _, err := Load(func(k string) string { return map[string]string{"NODE_ENV": "production"}[k] }); err == nil {
		t.Error("production without SECRET_KEY must stop")
	}
}

func TestAddressAndDirectories(t *testing.T) {
	c := load(t, map[string]string{"SECRET_KEY": "k"})
	if c.Addr() != "0.0.0.0:3014" || c.DataDir != "./data" || c.PocketBaseDir() != "data/pb_data" {
		t.Errorf("defaults: %s %s %s", c.Addr(), c.DataDir, c.PocketBaseDir())
	}
	c = load(t, map[string]string{"SECRET_KEY": "k", "PORT": "8080", "HOST": "127.0.0.1", "DATA_DIR": "/d"})
	if c.Addr() != "127.0.0.1:8080" || c.PocketBaseDir() != "/d/pb_data" {
		t.Errorf("set: %s %s", c.Addr(), c.PocketBaseDir())
	}
	if _, err := Load(func(k string) string { return map[string]string{"SECRET_KEY": "k", "PORT": "x"}[k] }); err == nil {
		t.Error("a bad PORT must stop the start")
	}
}

func TestSwitchesAndRetiredVariables(t *testing.T) {
	c := load(t, map[string]string{"SECRET_KEY": "k", "REEL_SABNZBD_URL": "http://sabnzbd:8080", "REEL_ALLOW_ADMIN_UI": "1",
		"REEL_PUBLIC_URL": "https://l.example/", "ADMIN_USERNAME": "admin", "ADMIN_PASSWORD": "changeme"})
	if c.SABnzbdURL != "http://sabnzbd:8080" || !c.AllowAdminUI || c.PublicURL != "https://l.example" {
		t.Errorf("%+v", c)
	}
	if c.AdminEmail != "" || c.AdminPassword != "" {
		t.Error("ADMIN_USERNAME and ADMIN_PASSWORD are retired and must not create an account")
	}
	if c := load(t, map[string]string{"SECRET_KEY": "k", "REEL_TRUSTED_PROXY_HEADERS": "X-Real-IP, X-Forwarded-For"}); len(c.ProxyHeaders()) != 2 {
		t.Errorf("%v", c.ProxyHeaders())
	}
}

func TestYardMisconfigurationRefusesToStart(t *testing.T) {
	good := strings.Repeat("ab", 32)
	for name, env := range map[string]map[string]string{
		"url without secret": {"REEL_DEV": "true", "REEL_YARD_URL": "https://box.local"},
		"short secret":       {"REEL_DEV": "true", "REEL_YARD_URL": "https://box.local", "REEL_SUITE_SECRET": "abcd"},
		"non-hex secret":     {"REEL_DEV": "true", "REEL_YARD_URL": "https://box.local", "REEL_SUITE_SECRET": strings.Repeat("zz", 32)},
		"secret alone, bad":  {"REEL_DEV": "true", "REEL_SUITE_SECRET": "abcd"},
	} {
		if _, err := Load(func(k string) string { return env[k] }); err == nil {
			t.Errorf("%s: Load accepted it, the app would fall back to password sign-in", name)
		}
	}
	if c := load(t, map[string]string{"REEL_DEV": "true", "REEL_YARD_URL": "https://box.local", "REEL_SUITE_SECRET": good}); !c.Managed() {
		t.Error("a valid pair must be managed")
	}
}

func TestSecretsOpenStoredValues(t *testing.T) {
	// A value sealed under the label "lido settings secret v1": changing the label would make stored secrets unreadable.
	const sealed = "DrVz139v8T6WwG5mSdoMc7ygSbl265qTHRBtyWlskDR2802oKq5G2Q=="
	if got, err := Secrets.Open(sealed, "reel-test-secret-key"); err != nil || got != "nrc-password" {
		t.Fatalf("got %q, %v", got, err)
	}
}
