package server

import "testing"

func TestIsPublicPath(t *testing.T) {
	for p, want := range map[string]bool{
		"/api/claim/abc": true, "/api/claim/abc/accept": true, "/api/claimx": false,
		"/api/collections/users/auth-with-password": true, "/api/collections/users/auth-refresh": false,
		"/api/collections/users/records": false, "/api/collections/users/records/auth-methods": false, "/api/v1/me": false,
	} {
		if got := isPublicPath(p); got != want {
			t.Errorf("isPublicPath(%q) = %v, want %v", p, got, want)
		}
	}
}
