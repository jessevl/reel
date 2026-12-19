// @file static_test.go
// @description Tests the app serving: index.html at / and for app routes, the cache policy, the JSON 404 on API prefixes, 404 for a missing file with an extension, the admin UI gate, and API-only mode without a build.
package server_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"reel/internal/testutil"
)

func frontendDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(dir, "assets"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>Reel</title>"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "assets", "app-abc123.js"), []byte("console.log(1)"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "sw.js"), []byte("// sw"), 0o644))
	return dir
}

func get(s *testutil.Server, url string) (int, http.Header, string) {
	rec := s.Do(testutil.Request{Method: http.MethodGet, URL: url})
	return rec.Code, rec.Header(), rec.Body.String()
}

func TestServesTheAppWithAnIndexFallback(t *testing.T) {
	s := newServer(t, map[string]string{"FRONTEND_DIR": frontendDir(t)})
	for _, url := range []string{"/", "/feeds/3", "/claim/abc", "/listen"} {
		code, h, body := get(s, url)
		if code != 200 || !contains(body, "<title>Reel</title>") {
			t.Errorf("%s: %d %q", url, code, body)
		}
		if h.Get("Cache-Control") != cacheRevalidate {
			t.Errorf("%s: cache %q", url, h.Get("Cache-Control"))
		}
	}
	if code, h, _ := get(s, "/assets/app-abc123.js"); code != 200 || h.Get("Cache-Control") != cacheImmutable {
		t.Errorf("hashed asset: %d %q", code, h.Get("Cache-Control"))
	}
	if code, h, _ := get(s, "/sw.js"); code != 200 || h.Get("Cache-Control") != cacheRevalidate {
		t.Errorf("sw.js: %d %q", code, h.Get("Cache-Control"))
	}
	if code, _, body := get(s, "/assets/gone.js"); code != 404 || contains(body, "Reel") {
		t.Errorf("missing asset must be 404, not the app: %d %q", code, body)
	}
}

const (
	cacheImmutable  = "public, max-age=31536000, immutable"
	cacheRevalidate = "public, max-age=0, must-revalidate"
)

func TestAPIPrefixesNeverFallBackToTheApp(t *testing.T) {
	s := newServer(t, map[string]string{"FRONTEND_DIR": frontendDir(t)})
	for _, url := range []string{"/api/nope", "/stream/x", "/images/w92/nope", "/api"} {
		code, _, body := get(s, url)
		if code != 404 || contains(body, "<title>") {
			t.Errorf("%s: %d %q", url, code, body)
		}
	}
	// /v1 answers through its own group (a token is needed first).
	if code, _, body := get(s, "/v1/unknown"); code != 401 || contains(body, "<title>") {
		t.Errorf("/v1/unknown: %d %q", code, body)
	}
}

func TestAdminUIStaysClosedWithTheAppServed(t *testing.T) {
	s := newServer(t, map[string]string{"FRONTEND_DIR": frontendDir(t)})
	if code, _, body := get(s, "/_/"); code != 403 || contains(body, "<title>Reel") {
		t.Errorf("/_/: %d %q", code, body)
	}
}

func TestWithoutABuildOnlyTheAPIAnswers(t *testing.T) {
	s := newServer(t, map[string]string{"FRONTEND_DIR": t.TempDir()})
	if code, _, _ := get(s, "/"); code != 404 {
		t.Errorf("/: %d", code)
	}
}
