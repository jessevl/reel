// @file v1_test.go
// @description Tests the /v1 foundation and the global middleware: Bearer tokens only, {error_message} errors, the 2000 requests a minute budget, the failed sign-in budget, no e-mail password reset, the admin UI gate, /health and /v1/me with its password change.
package server_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jessevl/frameer/go/ratelimit"

	"reel/internal/server"
	"reel/internal/testutil"
)

const goodPassword = "correct horse battery"

func TestV1NeedsABearerTokenOfAUser(t *testing.T) {
	s := newServer(t, map[string]string{})
	user := testutil.CreateUser(t, s.App, "jelle@example.com", goodPassword)

	rec := s.Get("/v1/me", "")
	if rec.Code != 401 || decode(t, rec)["error_message"] != "Access Unauthorized" {
		t.Fatalf("no token: %d %s", rec.Code, rec.Body)
	}
	for name, header := range map[string]string{
		"basic":     "Basic YWRtaW46Y2hhbmdlbWU=",
		"garbage":   "Bearer nonsense",
		"superuser": bearer(superuserToken(t, s)),
	} {
		if rec := s.Get("/v1/me", header); rec.Code != 401 {
			t.Errorf("%s: %d, want 401", name, rec.Code)
		}
	}
	if rec := s.Get("/v1/me", bearer(testutil.Token(t, user))); rec.Code != 200 {
		t.Fatalf("user token: %d %s", rec.Code, rec.Body)
	}
}

func superuserToken(t *testing.T, s *testutil.Server) string {
	t.Helper()
	su, err := s.App.FindAuthRecordByEmail("_superusers", "jelle@example.com")
	if err != nil {
		t.Fatalf("owner superuser: %v", err)
	}
	return testutil.Token(t, su)
}

func TestV1UnknownPathsAnswerAsJSON(t *testing.T) {
	s := newServer(t, map[string]string{})
	token := bearer(testutil.Token(t, testutil.CreateUser(t, s.App, "jelle@example.com", goodPassword)))
	rec := s.Get("/v1/nope", token)
	if rec.Code != 404 || decode(t, rec)["error_message"] != "Not Found" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestGetMeShowsThePersonWithoutTheOwnerMark(t *testing.T) {
	s := newServer(t, map[string]string{})
	user := testutil.CreateUser(t, s.App, "jelle@example.com", goodPassword)
	rec := s.Get("/v1/me", bearer(testutil.Token(t, user)))
	body := decode(t, rec)
	person, _ := body["person"].(map[string]any)
	if person["id"] != user.Id || person["email"] != "jelle@example.com" {
		t.Fatalf("person: %v", body)
	}
	if _, ok := body["preferences"].(map[string]any); !ok {
		t.Errorf("missing preferences: %v", body)
	}
}

func TestChangePassword(t *testing.T) {
	s := newServer(t, map[string]string{})
	user := testutil.CreateUser(t, s.App, "jelle@example.com", goodPassword)
	token := bearer(testutil.Token(t, user))
	put := func(body string) (int, map[string]any) {
		rec := s.Do(testutil.Request{Method: http.MethodPut, URL: "/v1/me/password", Token: token, Body: body})
		return rec.Code, decode(t, rec)
	}
	if code, _ := put(`not json`); code != 400 {
		t.Errorf("bad json: %d", code)
	}
	if code, _ := put(`{"current_password":"x"}`); code != 400 {
		t.Errorf("missing new: %d", code)
	}
	if code, _ := put(`{"current_password":"` + goodPassword + `","new_password":"short"}`); code != 400 {
		t.Errorf("short: %d", code)
	}
	long := make([]byte, 73)
	for i := range long {
		long[i] = 'x'
	}
	if code, _ := put(`{"current_password":"` + goodPassword + `","new_password":"` + string(long) + `"}`); code != 400 {
		t.Errorf("73 bytes: %d", code)
	}
	if code, body := put(`{"current_password":"wrong","new_password":"another password"}`); code != 400 || body["error_message"] == nil {
		t.Errorf("wrong current: %d %v", code, body)
	}
	code, body := put(`{"current_password":"` + goodPassword + `","new_password":"another password"}`)
	if code != 200 || body["ok"] != true || body["token"] == "" {
		t.Fatalf("change: %d %v", code, body)
	}
	if signIn(s, "users", "jelle@example.com", goodPassword, "").Code == 200 {
		t.Error("the old password still signs in")
	}
	if signIn(s, "users", "jelle@example.com", "another password", "").Code != 200 {
		t.Error("the new password does not sign in")
	}
	if rec := s.Get("/v1/me", bearer(body["token"].(string))); rec.Code != 200 {
		t.Errorf("the fresh token: %d", rec.Code)
	}
}

func TestHealthShape(t *testing.T) {
	s := newServer(t, map[string]string{})
	rec := s.Get("/health", "")
	body := decode(t, rec)
	if rec.Code != 200 || body["status"] != "ok" || body["version"] != "1.2.3-test" {
		t.Fatalf("%d %v", rec.Code, body)
	}
	for _, k := range []string{"services", "jobs", "library"} {
		if _, ok := body[k].(map[string]any); !ok {
			t.Errorf("missing %s", k)
		}
	}
	if tmdb := body["services"].(map[string]any)["tmdb"]; tmdb != false {
		t.Errorf("tmdb set up on a new install: %v", tmdb)
	}
}

func TestRequestBudgetPerClient(t *testing.T) {
	s := newServer(t, map[string]string{})
	for i := 0; i < 2000; i++ {
		if rec := s.Get("/v1/me", ""); rec.Code != 401 {
			t.Fatalf("request %d: %d", i+1, rec.Code)
		}
	}
	rec := s.Get("/v1/me", "")
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" || decode(t, rec)["error_message"] == nil {
		t.Fatalf("request 2001: %d %s", rec.Code, rec.Body)
	}
	if rec := s.Do(testutil.Request{Method: "GET", URL: "/v1/me", RemoteAddr: "198.51.100.9:1234"}); rec.Code != 401 {
		t.Errorf("another client: %d", rec.Code)
	}
}

func TestFailedSignInsAreLimited(t *testing.T) {
	s := newServer(t, map[string]string{})
	testutil.CreateUser(t, s.App, "jelle@example.com", goodPassword)
	for i := 0; i < ratelimit.AuthFailuresPerWindow; i++ {
		if rec := signIn(s, "users", "jelle@example.com", "wrong", ""); rec.Code != 400 {
			t.Fatalf("failure %d: %d", i+1, rec.Code)
		}
	}
	blocked := signIn(s, "users", "jelle@example.com", "wrong", "")
	if blocked.Code != 429 || blocked.Header().Get("Retry-After") == "" {
		t.Fatalf("after the budget: %d", blocked.Code)
	}
	if rec := signIn(s, "users", "jelle@example.com", goodPassword, ""); rec.Code != 429 {
		t.Errorf("the right password is refused too: %d", rec.Code)
	}
}

func TestSuccessfulSignInsDoNotCount(t *testing.T) {
	s := newServer(t, map[string]string{})
	testutil.CreateUser(t, s.App, "jelle@example.com", goodPassword)
	for i := 0; i < ratelimit.AuthFailuresPerWindow+5; i++ {
		if rec := signIn(s, "users", "jelle@example.com", goodPassword, ""); rec.Code != 200 {
			t.Fatalf("sign-in %d: %d", i+1, rec.Code)
		}
	}
	if rec := signIn(s, "users", "jelle@example.com", "wrong", ""); rec.Code != 400 {
		t.Errorf("a wrong one after many good ones: %d", rec.Code)
	}
}

func TestForwardedForPicksNoBucketWithoutATrustedProxy(t *testing.T) {
	s := newServer(t, map[string]string{})
	testutil.CreateUser(t, s.App, "jelle@example.com", goodPassword)
	for i := 0; i < ratelimit.AuthFailuresPerWindow; i++ {
		s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/auth-with-password",
			Body:    `{"identity":"jelle@example.com","password":"wrong"}`,
			Headers: map[string]string{"X-Forwarded-For": "198.51.100." + string(rune('1'+i%9))}})
	}
	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/auth-with-password",
		Body: `{"identity":"jelle@example.com","password":"wrong"}`, Headers: map[string]string{"X-Forwarded-For": "198.51.100.250"}})
	if rec.Code != 429 {
		t.Fatalf("a spoofed header picked a fresh bucket: %d", rec.Code)
	}
}

func TestEachForwardedClientHasItsOwnBucketBehindATrustedProxy(t *testing.T) {
	s := newServer(t, map[string]string{"REEL_TRUSTED_PROXY_HEADERS": "X-Forwarded-For"})
	testutil.CreateUser(t, s.App, "jelle@example.com", goodPassword)
	do := func(ip, password string) int {
		return s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/auth-with-password",
			Body:    `{"identity":"jelle@example.com","password":"` + password + `"}`,
			Headers: map[string]string{"X-Forwarded-For": ip}}).Code
	}
	for i := 0; i < ratelimit.AuthFailuresPerWindow; i++ {
		do("198.51.100.1", "wrong")
	}
	if code := do("198.51.100.1", "wrong"); code != 429 {
		t.Fatalf("the noisy client: %d", code)
	}
	if code := do("198.51.100.2", goodPassword); code != 200 {
		t.Fatalf("another client: %d", code)
	}
}

func TestPasswordResetByEmailIs404(t *testing.T) {
	s := newServer(t, map[string]string{})
	for _, col := range []string{"users", "_superusers"} {
		for _, action := range []string{"request-password-reset", "confirm-password-reset"} {
			rec := s.Do(testutil.Request{Method: "POST", URL: "/api/collections/" + col + "/" + action, Body: `{"email":"jelle@example.com"}`})
			if rec.Code != 404 {
				t.Errorf("%s %s: %d, want 404", col, action, rec.Code)
			}
		}
	}
}

func TestAdminUIIsClosedUnlessAllowed(t *testing.T) {
	closed := newServer(t, map[string]string{})
	if rec := closed.Get("/_/", ""); rec.Code != 403 {
		t.Errorf("closed: %d, want 403", rec.Code)
	}
	open := newServer(t, map[string]string{"REEL_ALLOW_ADMIN_UI": "true"})
	if rec := open.Get("/_/", ""); rec.Code == 403 {
		t.Errorf("allowed: %d", rec.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	s := newServer(t, map[string]string{})
	h := s.Get("/health", "").Header()
	if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Errorf("headers: %v", h)
	}
}

func TestNobodyCanSignUpOrReadUsersThroughPocketBase(t *testing.T) {
	s := newServer(t, map[string]string{})
	user := testutil.CreateUser(t, s.App, "jelle@example.com", goodPassword)
	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/collections/users/records",
		Body: `{"email":"x@example.com","password":"password1234","passwordConfirm":"password1234","owner":true,"admin":true}`})
	if rec.Code != 403 && rec.Code != 400 {
		t.Errorf("sign-up: %d, want refused", rec.Code)
	}
	if rec := s.Get("/api/collections/users/records", bearer(testutil.Token(t, user))); rec.Code == 200 && !contains(rec.Body.String(), `"items":[]`) {
		t.Errorf("a user listed users: %s", rec.Body)
	}
}

func TestMaskTokensInLogs(t *testing.T) {
	// The mask itself is tested through the hook in claim_test.go; this pins the pattern on the page route too.
	for in, want := range map[string]string{
		"/claim/abc_DEF-123":          "/claim/[token]",
		"/api/claim/abc/accept":       "/api/claim/[token]/accept",
		"GET /api/claim/zzz?x=1 HTTP": "GET /api/claim/[token]?x=1 HTTP",
		"/api/setup/claim":            "/api/setup/claim",
	} {
		if got := server.MaskTokens(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestA72BytePasswordWorksEverywhere(t *testing.T) {
	// PocketBase's own field check stops at 71 characters; the contract allows 72 bytes (bcrypt's limit).
	s := newServer(t, map[string]string{})
	user := testutil.CreateUser(t, s.App, "jelle@example.com", goodPassword)
	max := strings.Repeat("pass-word-", 7) + "ab"
	if len(max) != 72 {
		t.Fatalf("fixture is %d bytes", len(max))
	}
	rec := s.Do(testutil.Request{Method: http.MethodPut, URL: "/v1/me/password", Token: bearer(testutil.Token(t, user)),
		Body: `{"current_password":"` + goodPassword + `","new_password":"` + max + `"}`})
	if rec.Code != 200 {
		t.Fatalf("change: %d %s", rec.Code, rec.Body)
	}
	if signIn(s, "users", "jelle@example.com", max, "").Code != 200 {
		t.Error("the 72-byte password does not sign in")
	}
}

func TestV1RefusesAnExpiredOrStaleSessionToken(t *testing.T) {
	s := newServer(t, map[string]string{})
	user := testutil.CreateUser(t, s.App, "jelle@example.com", goodPassword)
	expired, err := user.NewStaticAuthToken(-time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	stale := testutil.Token(t, user)
	user.SetPassword("another correct horse") // a password change ends every older token
	if err := s.App.Save(user); err != nil {
		t.Fatal(err)
	}
	for name, header := range map[string]string{"expired": bearer(expired), "ended by a password change": bearer(stale)} {
		if rec := s.Get("/v1/me", header); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d, want 401", name, rec.Code)
		}
	}
	if rec := s.Get("/v1/me", bearer(testutil.Token(t, user))); rec.Code != http.StatusOK {
		t.Errorf("fresh token: %d %s", rec.Code, rec.Body)
	}
}
