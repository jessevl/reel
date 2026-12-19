package server_test

import (
	"net/http"
	"testing"

	"reel/internal/testutil"
)

// staleToken is shaped like a PocketBase token but loads no account, like the one a browser keeps after a reinstall.
const staleToken = "eyJhbGciOiJIUzI1NiJ9.eyJpZCI6IngiLCJ0eXBlIjoiYXV0aCJ9.x"

// A stale token must not turn the claim link and sign-in into 401s; a route that needs a session still answers 401.
func TestStaleTokenOnPublicRoutes(t *testing.T) {
	s := claimServer(t)
	secret, _ := linkOf(t, s, claimBody)
	auth := map[string]string{"Authorization": staleToken}

	rec := s.Do(testutil.Request{Method: http.MethodGet, URL: "/api/claim/" + secret, Headers: auth})
	if rec.Code != http.StatusOK {
		t.Fatalf("claim link with a stale token: %d %s, want 200", rec.Code, rec.Body.String())
	}
	rec = s.Do(testutil.Request{Method: http.MethodGet, URL: "/api/claim/unknown-link", Headers: auth})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown claim link with a stale token: %d, want 404", rec.Code)
	}
	rec = s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-with-password", Body: `{"identity":"nobody@example.com","password":"wrong-password"}`, Headers: auth})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("sign-in with a stale token: %d %s, want 400 (wrong password, not 401)", rec.Code, rec.Body.String())
	}
	rec = s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/users/auth-refresh", Headers: auth})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("auth-refresh with a stale token: %d, want 401", rec.Code)
	}
}
