// @file helpers_test.go
// @description Shared helpers of the server tests: a wired test server, JSON decoding, sign-in and the setup token.
package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"reel/internal/config"
	"reel/internal/server"
	"reel/internal/testutil"
)

const setupToken = "5e1f0f8b3a6c4d2e9a7b1c0d8e6f4a2b3c5d7e9f1a0b2c4d6e8f0a1b3c5d7e9f"

// cfgFrom loads a configuration from a map, development mode on so no SECRET_KEY is needed.
func cfgFrom(t testing.TB, env map[string]string) config.Config {
	t.Helper()
	if _, ok := env["SECRET_KEY"]; !ok {
		env["SECRET_KEY"] = "test-secret"
	}
	// A temporary data dir: the files marker is written under DATA_DIR/books at serve time, and the default ./data would
	// leave a folder in the source tree that the next test's instance would refuse.
	if _, ok := env["DATA_DIR"]; !ok {
		env["DATA_DIR"] = t.TempDir()
	}
	cfg, err := config.Load(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func newServer(t testing.TB, env map[string]string) *testutil.Server {
	t.Helper()
	cfg := cfgFrom(t, env)
	return testutil.NewServer(t, func(app *tests.TestApp) { server.Setup(app, cfg, "1.2.3-test") })
}

func decode(t testing.TB, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("not JSON (%d): %q", rec.Code, rec.Body.String())
	}
	return out
}

func signIn(s *testutil.Server, collection, email, password, addr string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"identity": email, "password": password})
	return s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/" + collection + "/auth-with-password", Body: string(body), RemoteAddr: addr})
}

func bearer(token string) string { return "Bearer " + token }

func contains(s, sub string) bool { return strings.Contains(s, sub) }
