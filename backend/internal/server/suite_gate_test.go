// @file suite_gate_test.go
// @description The Yard gate in Reel: PUT, GET and clear of /api/suite/config, the wrong key, standalone 404, validation, /api/suite/info answered by the Host the browser used, and the superuser and /_/ refused (404) on a public name.
// Used by: make check (go test ./internal/server).
package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jessevl/frameer/go/netaddr"

	"reel/internal/testutil"
)

const gateBody = `{"publicOrigins":["https://reel.example.net"],"signinUrl":"https://signin.example.net"}`

func putConfig(s *testutil.Server, body string, h map[string]string) int {
	return s.Do(testutil.Request{Method: http.MethodPut, URL: "/api/suite/config", Body: body, Headers: h}).Code
}

func TestSuiteConfigPutGetClear(t *testing.T) {
	s := managedServer(t)
	if code := putConfig(s, gateBody, nil); code != http.StatusUnauthorized {
		t.Errorf("no key: %d, want 401", code)
	}
	if code := putConfig(s, gateBody, map[string]string{"Authorization": "Suite " + "a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0"}); code != http.StatusUnauthorized {
		t.Errorf("wrong key: %d, want 401", code)
	}
	for _, bad := range []string{`{"publicOrigins":["http://reel.example.net"]}`, `{"publicOrigins":"x"}`, `{"publicOrigins":["https://d.example.net/path"]}`, `{"publicOrigins":[],"signinUrl":"nonsense"}`, `{"publicOrigins":[],"signinUrl":"http://s.example.net"}`, `[]`, `not json`} {
		if code := putConfig(s, bad, pushHeader()); code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", bad, code)
		}
	}
	if code := putConfig(s, gateBody, pushHeader()); code != http.StatusNoContent {
		t.Fatalf("PUT: %d, want 204", code)
	}
	got := decode(t, s.Do(testutil.Request{Method: http.MethodGet, URL: "/api/suite/config", Headers: pushHeader()}))
	if got["signinUrl"] != "https://signin.example.net" || len(got["publicOrigins"].([]any)) != 1 {
		t.Fatalf("GET = %v", got)
	}
	if code := putConfig(s, `{"publicOrigins":[],"signinUrl":""}`, pushHeader()); code != http.StatusNoContent {
		t.Fatalf("clear: %d", code)
	}
	got = decode(t, s.Do(testutil.Request{Method: http.MethodGet, URL: "/api/suite/config", Headers: pushHeader()}))
	if got["signinUrl"] != "" || len(got["publicOrigins"].([]any)) != 0 {
		t.Fatalf("GET after clear = %v", got)
	}
}

func TestSuiteConfigIsAbsentWhenStandalone(t *testing.T) {
	s := newServer(t, map[string]string{})
	for _, m := range []string{"GET", "PUT"} {
		if rec := s.Do(testutil.Request{Method: m, URL: "/api/suite/config", Body: gateBody, Headers: pushHeader()}); rec.Code != http.StatusNotFound {
			t.Errorf("standalone %s config: %d, want 404", m, rec.Code)
		}
	}
}

func TestSuiteInfoFollowsTheHost(t *testing.T) {
	s := managedServer(t)
	if code := putConfig(s, gateBody, pushHeader()); code != http.StatusNoContent {
		t.Fatalf("PUT: %d", code)
	}
	info := func(url string, h map[string]string, remote string) map[string]any {
		return decode(t, s.Do(testutil.Request{Method: http.MethodGet, URL: url, Headers: h, RemoteAddr: remote}))
	}
	pub := info("https://reel.example.net/api/suite/info", nil, "")
	if pub["yardUrl"] != "https://signin.example.net" || pub["public"] != true {
		t.Errorf("public host: %v", pub)
	}
	if got := info("https://Reel.Example.Net:443/api/suite/info", nil, ""); got["public"] != true {
		t.Errorf("host case and :443: %v", got)
	}
	home := info("/api/suite/info", nil, "")
	if home["yardUrl"] != suiteYard || home["public"] != false {
		t.Errorf("home host: %v", home)
	}
	if got := info("/api/suite/info", map[string]string{"X-Forwarded-Host": "reel.example.net"}, "127.0.0.1:5000"); got["public"] != true {
		t.Errorf("X-Forwarded-Host from loopback: %v", got)
	}
	if got := info("/api/suite/info", map[string]string{"X-Forwarded-Host": "reel.example.net"}, "198.51.100.2:5000"); got["public"] != false {
		t.Errorf("X-Forwarded-Host from a stranger counted: %v", got)
	}
	if code := putConfig(s, `{"publicOrigins":[],"signinUrl":""}`, pushHeader()); code != http.StatusNoContent {
		t.Fatal("clear")
	}
	if got := info("https://reel.example.net/api/suite/info", nil, ""); got["public"] != false || got["yardUrl"] != suiteYard {
		t.Errorf("after clear: %v", got)
	}
}

func TestSuiteSuperuserIs404OnAPublicName(t *testing.T) {
	s := managedServer(t)
	putConfig(s, gateBody, pushHeader())
	if rec := dbadmin(s, "PUT", `{"password":"a long enough password"}`, pushHeader()); rec.Code != 200 {
		t.Fatalf("dbadmin PUT: %d", rec.Code)
	}
	// From a home address, on the public name: 404 for the dashboard and the superuser sign-in.
	for _, c := range []struct{ method, url string }{
		{"GET", "https://reel.example.net/_/"},
		{"POST", "https://reel.example.net/api/collections/_superusers/auth-with-password"},
	} {
		if rec := s.Do(testutil.Request{Method: c.method, URL: c.url, Body: `{"identity":"dbadmin@reel.yard.local","password":"a long enough password"}`}); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s from home: %d, want 404", c.method, c.url, rec.Code)
		}
	}
	// On the home name the existing rule stands: refused from a public address, not found-by-name.
	if rec := s.Do(testutil.Request{Method: "GET", URL: "/_/", RemoteAddr: "198.51.100.2:1"}); rec.Code != http.StatusForbidden {
		t.Errorf("/_/ from a public address on the home name: %d, want 403", rec.Code)
	}
}

func TestSuiteHomeNets(t *testing.T) {
	s := managedServer(t)
	t.Cleanup(func() { netaddr.SetHomeNets(nil) })
	h := pushHeader()
	cfg := func(method, body string) *httptest.ResponseRecorder {
		return s.Do(testutil.Request{Method: method, URL: "/api/suite/config", Body: body, Headers: h})
	}
	for _, bad := range []string{
		`{"homeNets":["2001:db8::/32"]}`, `{"homeNets":["2001:db8:50::5/128"]}`, `{"homeNets":["2001:db8:50::1/64"]}`,
		`{"homeNets":["fd12:3456:789a::/48"]}`, `{"homeNets":["192.168.1.0/24"]}`, `{"homeNets":["10.0.0.0/8"]}`, `{"homeNets":["nonsense"]}`,
		`{"homeNets":"2001:db8:50::/64"}`,
		`{"homeNets":["` + strings.Repeat(`2001:db8:50::/64","`, 16) + `2001:db8:50::/64"]}`,
	} {
		if rec := cfg("PUT", bad); rec.Code != http.StatusBadRequest {
			t.Errorf("%.60s: %d, want 400", bad, rec.Code)
		}
	}
	nets := func() []string {
		var got struct {
			HomeNets []string `json:"homeNets"`
		}
		if err := json.Unmarshal(cfg("GET", "").Body.Bytes(), &got); err != nil || got.HomeNets == nil {
			t.Fatalf("GET config: %v, homeNets %v", err, got.HomeNets)
		}
		return got.HomeNets
	}
	good := `{"publicOrigins":["https://reel.example.net"],"signinUrl":"https://signin.example.net","homeNets":["2001:db8:50::/64","2001:db8:1::/48"]}`
	if rec := cfg("PUT", good); rec.Code != http.StatusNoContent {
		t.Fatalf("PUT: %d", rec.Code)
	}
	if got := nets(); len(got) != 2 || got[0] != "2001:db8:50::/64" {
		t.Fatalf("GET homeNets = %v", got)
	}
	sixteen := `{"homeNets":["` + strings.Repeat(`2001:db8:50::/64","`, 15) + `2001:db8:50::/64"]}`
	if rec := cfg("PUT", sixteen); rec.Code != http.StatusNoContent {
		t.Fatalf("16 entries: %d, want 204", rec.Code)
	}
	if rec := cfg("PUT", `{"homeNets":["2001:db8:50::/64"]}`); rec.Code != http.StatusNoContent {
		t.Fatalf("PUT: %d", rec.Code)
	}

	if rec := dbadmin(s, "PUT", `{"password":"a long enough password"}`, h); rec.Code != http.StatusOK {
		t.Fatalf("dbadmin PUT: %d", rec.Code)
	}
	signIn := func(url, addr string) int {
		return s.Do(testutil.Request{Method: http.MethodPost, URL: url, Body: `{"identity":"dbadmin@reel.yard.local","password":"a long enough password"}`, RemoteAddr: addr}).Code
	}
	const path = "/api/collections/_superusers/auth-with-password"
	if code := signIn(path, "[2001:db8:50::5]:1"); code != http.StatusOK {
		t.Errorf("superuser from the home prefix: %d, want 200", code)
	}
	for _, addr := range []string{"[2001:db8:51::5]:1", "[2001:db8:1::5]:1", "198.51.100.2:1"} {
		if code := signIn(path, addr); code != http.StatusForbidden {
			t.Errorf("superuser from %s: %d, want 403", addr, code)
		}
	}
	// The public name stays 404 by Host, even for an address inside the prefix.
	if rec := cfg("PUT", `{"publicOrigins":["https://reel.example.net"],"signinUrl":"https://signin.example.net","homeNets":["2001:db8:50::/64"]}`); rec.Code != http.StatusNoContent {
		t.Fatalf("PUT: %d", rec.Code)
	}
	if code := signIn("https://reel.example.net"+path, "[2001:db8:50::5]:1"); code != http.StatusNotFound {
		t.Errorf("superuser on a public name from the prefix: %d, want 404", code)
	}
	// An empty body clears everything, the prefixes included.
	if rec := cfg("PUT", `{}`); rec.Code != http.StatusNoContent {
		t.Fatalf("clear: %d", rec.Code)
	}
	if got := nets(); len(got) != 0 {
		t.Errorf("homeNets after clear = %v", got)
	}
	if code := signIn(path, "[2001:db8:50::5]:1"); code != http.StatusForbidden {
		t.Errorf("superuser from the former prefix after clear: %d, want 403", code)
	}
}
