// @file superuser_test.go
// @description The database admin (PocketBase's superuser and /_/) answers only home, loopback and tailnet clients.
package server_test

import (
	"strings"
	"testing"

	"reel/internal/testutil"
)

const adminMsg = "The database admin is only available from your home network."

func TestSuperuserOnlyFromHome(t *testing.T) {
	s := newServer(t, map[string]string{"REEL_ALLOW_ADMIN_UI": "true", "REEL_TRUSTED_PROXY_HEADERS": "X-Forwarded-For"})
	user := testutil.CreateUser(t, s.App, "jelle@example.com", goodPassword)

	// Sign-in: refused from public addresses, by name and by collection id; allowed at home, on loopback and the tailnet.
	for _, c := range []struct {
		addr string
		want int
	}{{"203.0.113.9:1", 403}, {"[2001:db8::1]:1", 403}, {"192.168.1.9:1", 200}, {"127.0.0.1:1", 200}, {"100.101.102.103:1", 200}} {
		if rec := signIn(s, "_superusers", "jelle@example.com", goodPassword, c.addr); rec.Code != c.want {
			t.Errorf("superuser sign-in from %s: %d, want %d", c.addr, rec.Code, c.want)
		}
	}
	if rec := signIn(s, "pbc_3142635823", "jelle@example.com", goodPassword, "203.0.113.9:1"); rec.Code == 200 {
		t.Errorf("superuser sign-in by collection id from outside: %d", rec.Code)
	}

	// OTP request is refused from outside too.
	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/collections/_superusers/request-otp", Body: `{"email":"jelle@example.com"}`, RemoteAddr: "203.0.113.9:1"})
	if rec.Code != 403 {
		t.Errorf("superuser OTP from outside: %d", rec.Code)
	}

	// A superuser token minted at home does not work from outside; at home it is accepted by PocketBase.
	tok := bearer(superuserToken(t, s))
	pub := s.Do(testutil.Request{Method: "GET", URL: "/api/collections", Token: tok, RemoteAddr: "203.0.113.9:1"})
	if pub.Code != 403 || decode(t, pub)["message"] != adminMsg {
		t.Errorf("superuser token from outside: %d %s", pub.Code, pub.Body)
	}
	if rec := s.Do(testutil.Request{Method: "GET", URL: "/api/collections", Token: tok, RemoteAddr: "192.168.1.9:1"}); rec.Code != 200 {
		t.Errorf("superuser token at home: %d", rec.Code)
	}

	// The dashboard, even with REEL_ALLOW_ADMIN_UI.
	if rec := s.Do(testutil.Request{Method: "GET", URL: "/_/", RemoteAddr: "203.0.113.9:1"}); rec.Code != 403 {
		t.Errorf("/_/ from outside: %d", rec.Code)
	}
	if rec := s.Do(testutil.Request{Method: "GET", URL: "/_/", RemoteAddr: "192.168.1.9:1"}); rec.Code == 403 {
		t.Errorf("/_/ at home: %d", rec.Code)
	}

	// Normal users are unaffected from anywhere.
	if rec := signIn(s, "users", "jelle@example.com", goodPassword, "203.0.113.9:1"); rec.Code != 200 {
		t.Errorf("user sign-in from outside: %d", rec.Code)
	}
	if rec := s.Do(testutil.Request{Method: "GET", URL: "/v1/me", Token: bearer(testutil.Token(t, user)), RemoteAddr: "203.0.113.9:1"}); rec.Code != 200 {
		t.Errorf("user token from outside: %d", rec.Code)
	}

	// Trusted proxy header: a public client behind the proxy is refused, a home client behind it is not.
	hdr := func(xff string) int {
		return s.Do(testutil.Request{Method: "GET", URL: "/api/collections", Token: tok, RemoteAddr: "127.0.0.1:1", Headers: map[string]string{"X-Forwarded-For": xff}}).Code
	}
	if c := hdr("203.0.113.9"); c != 403 {
		t.Errorf("superuser token via proxy, public client: %d", c)
	}
	if c := hdr("192.168.1.9"); c != 200 {
		t.Errorf("superuser token via proxy, home client: %d", c)
	}
}

func TestWithoutProxyHeadersForwardedForIsIgnored(t *testing.T) {
	s := newServer(t, map[string]string{})
	testutil.CreateUser(t, s.App, "jelle@example.com", goodPassword)
	tok := bearer(superuserToken(t, s))
	rec := s.Do(testutil.Request{Method: "GET", URL: "/api/collections", Token: tok, RemoteAddr: "203.0.113.9:1", Headers: map[string]string{"X-Forwarded-For": "192.168.1.9"}})
	if rec.Code != 403 {
		t.Errorf("forged X-Forwarded-For from a public peer: %d", rec.Code)
	}
}

func TestContentSecurityPolicyOnPagesOnly(t *testing.T) {
	s := newServer(t, map[string]string{})
	csp := s.Get("/", "").Header().Get("Content-Security-Policy")
	for _, want := range []string{"script-src 'self' https://www.gstatic.com;", "object-src 'none'", "base-uri 'self'", "frame-ancestors 'self'", "form-action 'self'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP lacks %q: %s", want, csp)
		}
	}
	if strings.Contains(csp, "unsafe-eval") || strings.Contains(strings.SplitN(csp, "style-src", 2)[0], "unsafe-inline") {
		t.Errorf("scripts must not be unsafe: %s", csp)
	}
	if got := s.Get("/v1/me", "").Header().Get("Content-Security-Policy"); got != "" {
		t.Errorf("JSON carries a CSP: %s", got)
	}
}
