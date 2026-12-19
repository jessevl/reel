// @file suite_accounts_test.go
// @description Suite accounts under Yard through the wired server: the push routes and their keys, standalone 404s, upsert, disabling (sessions, API, signed stream links), removal, an owner never made by being first, every negative id-token case, password sign-in for the owner only, and what a managed server closes (adding people, name and password changes).
// Used by: make check (go test ./internal/server).
package server_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"reel/internal/play"
	"reel/internal/stream"
	"reel/internal/testutil"
)

const (
	suiteSecret = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	suiteYard   = "https://box.local"
)

func suiteKey(label string) []byte {
	raw, _ := hex.DecodeString(suiteSecret)
	mac := hmac.New(sha256.New, raw)
	mac.Write([]byte(label))
	return mac.Sum(nil)
}

func pushHeader() map[string]string {
	return map[string]string{"Authorization": "Suite " + hex.EncodeToString(suiteKey("yard-suite-push-v1"))}
}

func managedEnv(extra map[string]string) map[string]string {
	env := map[string]string{"REEL_YARD_URL": suiteYard, "REEL_SUITE_SECRET": suiteSecret}
	for k, v := range extra {
		env[k] = v
	}
	return env
}

// managedServer is a managed Reel whose claim is spent: the owner Jelle.
func managedServer(t *testing.T) *testutil.Server {
	t.Helper()
	s := newServer(t, managedEnv(map[string]string{"REEL_SETUP_TOKEN": setupToken}))
	secret, _ := linkOf(t, s, claimBody)
	if accept(s, secret, "correct horse battery") != 200 {
		t.Fatal("accept the claim")
	}
	return s
}

func ownerless(t *testing.T) *testutil.Server {
	t.Helper()
	return newServer(t, managedEnv(nil))
}

type suiteRec struct{ *httptest.ResponseRecorder }

func put(t *testing.T, s *testutil.Server, sub, body string) *suiteRec {
	t.Helper()
	return &suiteRec{s.Do(testutil.Request{Method: http.MethodPut, URL: "/api/suite/people/" + sub, Body: body, Headers: pushHeader()})}
}

func userToken(t *testing.T, s *testutil.Server, email string) string {
	t.Helper()
	u, err := s.App.FindAuthRecordByEmail("users", email)
	if err != nil {
		t.Fatal(err)
	}
	return bearer(testutil.Token(t, u))
}

type idClaims struct {
	Iss   string `json:"iss"`
	Aud   string `json:"aud"`
	Sub   string `json:"sub"`
	Iat   int64  `json:"iat"`
	Exp   int64  `json:"exp"`
	Nonce string `json:"nonce"`
	Jti   string `json:"jti"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

var jtiCounter int

func goodClaims() idClaims {
	jtiCounter++
	now := time.Now().Unix()
	return idClaims{Iss: suiteYard, Aud: "reel", Sub: "sanne1", Iat: now, Exp: now + 120, Nonce: "n-1", Jti: fmt.Sprintf("jti-%d", jtiCounter), Name: "Sanne", Email: "sanne@example.com", Role: "member"}
}

func mint(c idClaims, alg string, key []byte) string {
	enc := base64.RawURLEncoding
	head, _ := json.Marshal(map[string]string{"alg": alg, "typ": "JWT"})
	body, _ := json.Marshal(c)
	signing := enc.EncodeToString(head) + "." + enc.EncodeToString(body)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(signing))
	return signing + "." + enc.EncodeToString(mac.Sum(nil))
}

var signinCalls int

func suiteSignin(s *testutil.Server, token, nonce string) int {
	signinCalls++
	body, _ := json.Marshal(map[string]string{"idToken": token, "nonce": nonce})
	return s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/suite/signin", Body: string(body), RemoteAddr: fmt.Sprintf("198.51.100.%d:1", signinCalls%250+1)}).Code
}

func TestSuiteInfoAndStandaloneRoutes(t *testing.T) {
	s := newServer(t, map[string]string{})
	if out := decode(t, s.Get("/api/suite/info", "")); out["managed"] != false || len(out) != 1 {
		t.Fatalf("standalone info = %v", out)
	}
	for _, c := range []struct{ method, url string }{
		{"GET", "/api/suite/roles"}, {"GET", "/api/suite/people"}, {"GET", "/api/suite/dbadmin"}, {"PUT", "/api/suite/people/x"}, {"DELETE", "/api/suite/people/x"}, {"POST", "/api/suite/signin"},
	} {
		rec := s.Do(testutil.Request{Method: c.method, URL: c.url, Body: `{}`, Headers: pushHeader()})
		if rec.Code != http.StatusNotFound {
			t.Errorf("standalone %s %s = %d, want 404", c.method, c.url, rec.Code)
		}
	}
	out := decode(t, managedServer(t).Get("/api/suite/info", ""))
	if out["managed"] != true || out["yardUrl"] != suiteYard || out["clientId"] != "reel" {
		t.Fatalf("managed info = %v", out)
	}
}

func TestOnlyASecretStaysStandalone(t *testing.T) {
	s := newServer(t, map[string]string{"REEL_SUITE_SECRET": suiteSecret})
	if decode(t, s.Get("/api/suite/info", ""))["managed"] != false {
		t.Error("a secret alone made Reel managed")
	}
}

func TestSuitePushRoutesNeedTheKey(t *testing.T) {
	s := managedServer(t)
	good := hex.EncodeToString(suiteKey("yard-suite-push-v1"))
	wrong := strings.Repeat("a", 64)
	signinKeyAsPush := hex.EncodeToString(suiteKey("yard-suite-signin-v1"))
	for _, h := range []string{"", "Suite " + wrong, "Suite " + signinKeyAsPush, "Bearer " + good, good, "Suite", "Suite  " + good} {
		for _, c := range []struct{ method, url string }{{"GET", "/api/suite/roles"}, {"GET", "/api/suite/people"}, {"GET", "/api/suite/dbadmin"}, {"PUT", "/api/suite/dbadmin"}, {"DELETE", "/api/suite/dbadmin"}, {"PUT", "/api/suite/people/x"}, {"DELETE", "/api/suite/people/x"}} {
			rec := s.Do(testutil.Request{Method: c.method, URL: c.url, Body: `{}`, Headers: map[string]string{"Authorization": h}})
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s with %q = %d, want 401", c.method, c.url, h, rec.Code)
			}
		}
	}
	rec := s.Do(testutil.Request{Method: "GET", URL: "/api/suite/roles", Headers: pushHeader()})
	if rec.Code != 200 {
		t.Fatalf("roles with the key: %d %s", rec.Code, rec.Body)
	}
	roles := decode(t, rec)["roles"].(map[string]any)
	for _, k := range []string{"admin", "member"} {
		d, _ := roles[k].(string)
		if d == "" || len([]rune(d)) > 80 {
			t.Errorf("role %s description %q must be 1 to 80 characters", k, d)
		}
	}
}

func TestSuitePutCreatesUpdatesAndDisables(t *testing.T) {
	s := managedServer(t)
	rec := put(t, s, "sanne1", `{"name":"Sanne","email":"sanne@example.com","role":"member","enabled":true}`)
	if rec.Code != 200 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if got := decode(t, rec.ResponseRecorder); got["sub"] != "sanne1" || got["role"] != "member" || got["enabled"] != true {
		t.Fatalf("answer = %v", got)
	}
	u, _ := s.App.FindAuthRecordByEmail("users", "sanne@example.com")
	if u.GetBool("owner") || u.GetBool("admin") {
		t.Error("a pushed member is owner or admin")
	}
	put(t, s, "sanne1", `{"name":"Sanne V","email":"sanne@example.com","role":"admin","enabled":true}`)
	if u, _ = s.App.FindAuthRecordByEmail("users", "sanne@example.com"); !u.GetBool("admin") || u.GetString("name") != "Sanne V" {
		t.Error("the role and name did not follow")
	}
	token := userToken(t, s, "sanne@example.com")
	if c := s.Get("/v1/me", token).Code; c != 200 {
		t.Fatalf("enabled person /v1/me = %d", c)
	}
	if rec := put(t, s, "sanne1", `{"name":"Sanne V","email":"sanne@example.com","role":"member","enabled":false}`); rec.Code != 200 || decode(t, rec.ResponseRecorder)["enabled"] != false {
		t.Fatalf("disable: %d %s", rec.Code, rec.Body)
	}
	if c := s.Get("/v1/me", token).Code; c != http.StatusUnauthorized {
		t.Errorf("the old session after disabling = %d, want 401", c)
	}
	if c := s.Get("/v1/me", userToken(t, s, "sanne@example.com")).Code; c != http.StatusUnauthorized {
		t.Errorf("a fresh token of a disabled person = %d, want 401", c)
	}
	list := s.Do(testutil.Request{Method: "GET", URL: "/api/suite/people", Headers: pushHeader()}).Body.String()
	if !strings.Contains(list, `"sub":"sanne1"`) || !strings.Contains(list, `"enabled":false`) {
		t.Errorf("people must list the linked disabled person: %s", list)
	}
}

func TestSuitePutRejectsBadInput(t *testing.T) {
	s := managedServer(t)
	for name, c := range map[string]struct{ sub, body string }{
		"unknown role": {"a1", `{"name":"A","email":"a@example.com","role":"boss"}`},
		"bad e-mail":   {"a1", `{"name":"A","email":"not-an-email","role":"member"}`},
		"no name":      {"a1", `{"name":"","email":"a@example.com","role":"member"}`},
		"long name":    {"a1", `{"name":"` + strings.Repeat("x", 81) + `","email":"a@example.com","role":"member"}`},
		"bad sub":      {"a%20b", `{"name":"A","email":"a@example.com","role":"member"}`},
		"not json":     {"a1", `nope`},
	} {
		if rec := put(t, s, c.sub, c.body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", name, rec.Code, rec.Body)
		}
	}
	put(t, s, "a1", `{"name":"A","email":"a@example.com","role":"member"}`)
	rec := put(t, s, "b2", `{"name":"B","email":"A@example.com","role":"member"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"email"`) {
		t.Errorf("e-mail in use: %d %s, want 409 with data.email", rec.Code, rec.Body)
	}
}

func TestSuiteOwnerLinkingAndASecondOwner(t *testing.T) {
	s := managedServer(t)
	rec := put(t, s, "jelle1", `{"name":"Jelle V","email":"jelle@yard.example","role":"owner","enabled":false}`)
	if rec.Code != 200 || decode(t, rec.ResponseRecorder)["role"] != "owner" || decode(t, rec.ResponseRecorder)["enabled"] != true {
		t.Fatalf("link owner: %d %s", rec.Code, rec.Body)
	}
	if n := count(t, s, "users"); n != 1 {
		t.Fatalf("%d users: the owner must be linked, not copied", n)
	}
	// Yard's e-mail wins (the owner has no password sign-in under Yard, and no superuser to follow it).
	if o, err := s.App.FindAuthRecordByEmail("users", "jelle@yard.example"); err != nil || !o.GetBool("owner") {
		t.Error("the owner does not have the e-mail Yard pushed")
	}
	if rec := put(t, s, "other", `{"name":"Other","email":"other@example.com","role":"owner"}`); rec.Code != http.StatusConflict {
		t.Errorf("second owner: %d, want 409", rec.Code)
	}
	if put(t, s, "jelle1", `{"name":"Jelle","email":"jelle@yard.example","role":"member"}`).Code != http.StatusConflict {
		t.Error("the owner lost the owner role")
	}
	if c := s.Do(testutil.Request{Method: "DELETE", URL: "/api/suite/people/jelle1", Headers: pushHeader()}).Code; c != http.StatusConflict {
		t.Errorf("delete owner: %d, want 409", c)
	}
}

func TestSuiteDeleteKeepAndDeleteBothRemoveTheAccountAndItsOwnRows(t *testing.T) {
	s := managedServer(t)
	for _, sub := range []string{"p1", "p2"} {
		put(t, s, sub, fmt.Sprintf(`{"name":"%s","email":"%s@example.com","role":"member"}`, sub, sub))
	}
	p1, _ := s.App.FindAuthRecordByEmail("users", "p1@example.com")
	if _, err := s.App.DB().NewQuery(`INSERT INTO watchlist (id, user_id, kind, tmdb_id, title) VALUES ('w1', {:u}, 'film', 1, 'A film')`).Bind(map[string]any{"u": p1.Id}).Execute(); err != nil {
		t.Fatal(err)
	}
	del := func(sub, q string) int {
		return s.Do(testutil.Request{Method: "DELETE", URL: "/api/suite/people/" + sub + q, Headers: pushHeader()}).Code
	}
	if c := del("nobody", ""); c != 204 {
		t.Errorf("unknown sub: %d, want 204", c)
	}
	if c := del("p1", "?data=bogus"); c != 400 {
		t.Errorf("bad data: %d, want 400", c)
	}
	if c := del("p1", "?data=delete"); c != 204 {
		t.Fatalf("delete: %d", c)
	}
	if _, err := s.App.FindAuthRecordByEmail("users", "p1@example.com"); err == nil {
		t.Error("data=delete left the account")
	}
	if n := count(t, s, "watchlist"); n != 0 {
		t.Errorf("%d watchlist rows left", n)
	}
	if c := del("p2", ""); c != 204 {
		t.Fatalf("keep: %d", c)
	}
	if _, err := s.App.FindAuthRecordByEmail("users", "p2@example.com"); err == nil {
		t.Error("data=keep left the account")
	}
}

// Keep hands nothing to the owner in Reel, so it needs no owner: 204 on an ownerless server.
func TestSuiteRemoveWithoutAnOwnerIs204(t *testing.T) {
	s := ownerless(t)
	put(t, s, "m1", `{"name":"Mia","email":"mia@example.com","role":"member"}`)
	if c := s.Do(testutil.Request{Method: "DELETE", URL: "/api/suite/people/m1?data=keep", Headers: pushHeader()}).Code; c != http.StatusNoContent {
		t.Errorf("remove without owner: %d, want 204", c)
	}
}

// A pushed account never becomes the owner by being first: only role owner makes one.
func TestSuitePushedMemberNeverBecomesOwner(t *testing.T) {
	s := ownerless(t)
	if rec := put(t, s, "m1", `{"name":"Mia","email":"mia@example.com","role":"member"}`); rec.Code != 200 || decode(t, rec.ResponseRecorder)["role"] != "member" {
		t.Fatalf("push member: %d %s", rec.Code, rec.Body)
	}
	if u, _ := s.App.FindAuthRecordByEmail("users", "mia@example.com"); u.GetBool("owner") {
		t.Fatal("the first pushed member became the owner")
	}
	if rec := put(t, s, "m1", `{"name":"Mia","email":"mia@example.com","role":"member","enabled":false}`); rec.Code != 200 {
		t.Fatalf("update member: %d %s", rec.Code, rec.Body)
	}
	if rec := put(t, s, "o1", `{"name":"Jelle","email":"jelle@example.com","role":"owner"}`); rec.Code != 200 || decode(t, rec.ResponseRecorder)["role"] != "owner" {
		t.Fatalf("push owner: %d %s", rec.Code, rec.Body)
	}
	if u, _ := s.App.FindAuthRecordByEmail("users", "jelle@example.com"); !u.GetBool("owner") || !u.GetBool("admin") {
		t.Error("the owner role did not make an owner admin")
	}
}

func TestSuiteSignInAcceptsAGoodTokenAndRefusesEveryBadOne(t *testing.T) {
	s := managedServer(t)
	signKey, pushKey := suiteKey("yard-suite-signin-v1"), suiteKey("yard-suite-push-v1")
	good := goodClaims()
	body, _ := json.Marshal(map[string]string{"idToken": mint(good, "HS256", signKey), "nonce": good.Nonce})
	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/suite/signin", Body: string(body)})
	if rec.Code != 200 {
		t.Fatalf("good token: %d %s", rec.Code, rec.Body)
	}
	out := decode(t, rec)
	tok, _ := out["token"].(string)
	if tok == "" || out["record"].(map[string]any)["email"] != "sanne@example.com" {
		t.Fatalf("not the normal session response: %v", out)
	}
	if c := s.Get("/v1/me", bearer(tok)).Code; c != 200 {
		t.Errorf("the session token does not open /v1/me: %d", c)
	}
	if c := suiteSignin(s, mint(good, "HS256", signKey), good.Nonce); c != 401 {
		t.Errorf("replayed jti: %d, want 401", c)
	}
	with := func(edit func(*idClaims)) string { c := goodClaims(); edit(&c); return mint(c, "HS256", signKey) }
	now := time.Now().Unix()
	cases := map[string]string{
		"alg none":     mint(goodClaims(), "none", nil),
		"alg HS384":    mint(goodClaims(), "HS384", signKey),
		"alg RS256":    mint(goodClaims(), "RS256", signKey),
		"wrong aud":    with(func(c *idClaims) { c.Aud = "harbour" }),
		"wrong iss":    with(func(c *idClaims) { c.Iss = "https://evil.example" }),
		"expired":      with(func(c *idClaims) { c.Exp = now - 5 }),
		"iat ahead":    with(func(c *idClaims) { c.Iat = now + 15*60; c.Exp = now + 20*60 }),
		"wrong nonce":  with(func(c *idClaims) { c.Nonce = "other" }),
		"wrong key":    mint(goodClaims(), "HS256", []byte("0123456789abcdef0123456789abcdef")),
		"the push key": mint(goodClaims(), "HS256", pushKey),
		"no jti":       with(func(c *idClaims) { c.Jti = "" }),
	}
	for name, tok := range cases {
		if c := suiteSignin(s, tok, "n-1"); c != 401 {
			t.Errorf("%s: %d, want 401", name, c)
		}
	}
	for name, tok := range map[string]string{"garbage": "not.a.jwt!", "one part": "abc", "empty": ""} {
		if c := suiteSignin(s, tok, "n-1"); c != 400 {
			t.Errorf("%s: %d, want 400", name, c)
		}
	}
	if c := suiteSignin(s, with(func(c *idClaims) { c.Iat = now + 60 }), "n-1"); c != 200 {
		t.Errorf("iat 1 minute ahead: %d, want 200", c)
	}
	put(t, s, "sanne1", `{"name":"Sanne","email":"sanne@example.com","role":"member","enabled":false}`)
	if c := suiteSignin(s, with(func(c *idClaims) {}), "n-1"); c != 403 {
		t.Errorf("disabled: %d, want 403", c)
	}
	if u, _ := s.App.FindAuthRecordByEmail("users", "sanne@example.com"); !u.GetBool("disabled") {
		t.Error("a sign-in attempt re-enabled a disabled person")
	}
}

func TestSuiteSignInHealsAMissedPushAndIsRateLimited(t *testing.T) {
	s := managedServer(t)
	c := goodClaims()
	c.Role = "admin"
	if code := suiteSignin(s, mint(c, "HS256", suiteKey("yard-suite-signin-v1")), c.Nonce); code != 200 {
		t.Fatalf("sign-in: %d", code)
	}
	if u, _ := s.App.FindAuthRecordByEmail("users", "sanne@example.com"); !u.GetBool("admin") {
		t.Error("the token's role did not reach the account")
	}
	limited := false
	for i := 0; i < 25 && !limited; i++ {
		body, _ := json.Marshal(map[string]string{"idToken": "x.y.z", "nonce": "n"})
		limited = s.Do(testutil.Request{Method: "POST", URL: "/api/suite/signin", Body: string(body), RemoteAddr: "203.0.113.9:1"}).Code == 429
	}
	if !limited {
		t.Error("/api/suite/signin is not rate limited")
	}
}

func TestSuiteSignInIgnoresAStaleSessionToken(t *testing.T) {
	s := managedServer(t)
	c := goodClaims()
	body, _ := json.Marshal(map[string]string{"idToken": mint(c, "HS256", suiteKey("yard-suite-signin-v1")), "nonce": c.Nonce})
	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/suite/signin", Body: string(body), Headers: map[string]string{"Authorization": "Bearer stale.token.here"}})
	if rec.Code != 200 {
		t.Errorf("sign in with a stale token in the browser: %d %s", rec.Code, rec.Body)
	}
}

func TestManagedHasNoPasswordSignInForAnyone(t *testing.T) {
	s := managedServer(t)
	put(t, s, "sanne1", `{"name":"Sanne","email":"sanne@example.com","role":"member"}`)
	u, _ := s.App.FindAuthRecordByEmail("users", "sanne@example.com")
	u.SetPassword("a long enough password")
	if err := s.App.Save(u); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{"sanne@example.com", "a long enough password"}, {"jelle@example.com", "correct horse battery"}} {
		for _, addr := range []string{"192.168.1.2:1", "100.64.1.2:1", "198.51.100.2:1"} {
			rec := signIn(s, "users", c[0], c[1], addr)
			if rec.Code != 403 || !strings.Contains(rec.Body.String(), "Sign in with Yard.") {
				t.Errorf("%s password sign-in from %s: %d %s, want 403 Sign in with Yard.", c[0], addr, rec.Code, rec.Body)
			}
		}
	}
}

func TestManagedPasswordChangeIsRefusedAndYardStaysPublic(t *testing.T) {
	s := managedServer(t)
	owner, _ := s.App.FindAuthRecordByEmail("users", "jelle@example.com")
	tok := testutil.Token(t, owner)
	for _, addr := range []string{"198.51.100.3:1", "192.168.1.3:1"} {
		if c := s.Do(testutil.Request{Method: "PUT", URL: "/v1/me/password", Token: tok, RemoteAddr: addr, Body: `{"current_password":"correct horse battery","new_password":"another long password"}`}).Code; c != 403 {
			t.Errorf("password change from %s under Yard: %d, want 403", addr, c)
		}
	}
	if c := s.Do(testutil.Request{Method: "GET", URL: "/api/suite/info", RemoteAddr: "198.51.100.4:1"}).Code; c != 200 {
		t.Errorf("suite info from public: %d, want 200", c)
	}
}

func superuserCount(t *testing.T, s *testutil.Server) int {
	t.Helper()
	n, err := s.App.CountRecords("_superusers")
	if err != nil {
		t.Fatal(err)
	}
	return int(n)
}

func dbadmin(s *testutil.Server, method, body string, h map[string]string) *httptest.ResponseRecorder {
	return s.Do(testutil.Request{Method: method, URL: "/api/suite/dbadmin", Body: body, Headers: h})
}

func superuserSignIn(s *testutil.Server, email, password, addr string) int {
	body, _ := json.Marshal(map[string]string{"identity": email, "password": password})
	return s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/collections/_superusers/auth-with-password", Body: string(body), RemoteAddr: addr}).Code
}

func TestManagedClaimMakesNoSuperuser(t *testing.T) {
	s := managedServer(t)
	if n := superuserCount(t, s); n != 0 {
		t.Fatalf("%d superusers after the managed claim, want none", n)
	}
	if code := superuserSignIn(s, "jelle@example.com", "correct horse battery", "192.168.1.2:1"); code == http.StatusOK {
		t.Error("the owner's password opens the database admin under Yard")
	}
}

func TestSuiteDBAdminRoutes(t *testing.T) {
	s := managedServer(t)
	const email, pw = "dbadmin@reel.yard.local", "a long enough password"
	for _, h := range []map[string]string{nil, {"Authorization": "Suite " + strings.Repeat("a", 64)}, {"Authorization": "Bearer " + strings.Repeat("a", 64)}} {
		for _, m := range []string{"GET", "PUT", "DELETE"} {
			if rec := dbadmin(s, m, `{"password":"`+pw+`"}`, h); rec.Code != http.StatusUnauthorized {
				t.Errorf("%s dbadmin with %v: %d, want 401", m, h, rec.Code)
			}
		}
	}
	if superuserCount(t, s) != 0 {
		t.Fatal("a refused call made a superuser")
	}
	if got := decode(t, dbadmin(s, "GET", "", pushHeader())); got["enabled"] != false || got["email"] != email {
		t.Errorf("GET before: %v", got)
	}
	if rec := dbadmin(s, "PUT", `{"password":"short"}`, pushHeader()); rec.Code != 400 {
		t.Errorf("short password: %d, want 400", rec.Code)
	}
	rec := dbadmin(s, "PUT", `{"password":"`+pw+`"}`, pushHeader())
	if rec.Code != 200 || decode(t, rec)["email"] != email {
		t.Fatalf("PUT: %d %s", rec.Code, rec.Body)
	}
	if got := decode(t, dbadmin(s, "GET", "", pushHeader())); got["enabled"] != true {
		t.Errorf("GET after: %v", got)
	}
	if c := superuserSignIn(s, email, pw, "192.168.1.2:1"); c != 200 {
		t.Errorf("database admin sign-in at home: %d", c)
	}
	if c := superuserSignIn(s, email, pw, "198.51.100.2:1"); c != 403 {
		t.Errorf("database admin sign-in from a public address: %d, want 403", c)
	}
	if rec := dbadmin(s, "PUT", `{"password":"another long password"}`, pushHeader()); rec.Code != 200 {
		t.Fatalf("PUT again: %d", rec.Code)
	}
	if superuserSignIn(s, email, pw, "192.168.1.2:1") == 200 || superuserSignIn(s, email, "another long password", "192.168.1.2:1") != 200 {
		t.Error("the second PUT did not replace the password")
	}
	for i := 0; i < 2; i++ {
		if rec := dbadmin(s, "DELETE", "", pushHeader()); rec.Code != 204 {
			t.Errorf("DELETE %d: %d, want 204", i, rec.Code)
		}
	}
	if superuserCount(t, s) != 0 {
		t.Error("DELETE left the superuser")
	}
}

func TestStandaloneDBAdminRoutesAreAbsent(t *testing.T) {
	s := newServer(t, map[string]string{})
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		if rec := dbadmin(s, m, `{"password":"a long enough password"}`, pushHeader()); rec.Code != http.StatusNotFound {
			t.Errorf("standalone %s dbadmin: %d, want 404", m, rec.Code)
		}
	}
}

func TestStandaloneOwnerPasswordIsUnchangedFromAPublicAddress(t *testing.T) {
	s := newServer(t, map[string]string{"REEL_SETUP_TOKEN": setupToken})
	secret, _ := linkOf(t, s, claimBody)
	if accept(s, secret, "correct horse battery") != 200 {
		t.Fatal("accept the claim")
	}
	if rec := signIn(s, "users", "jelle@example.com", "correct horse battery", "198.51.100.2:1"); rec.Code != 200 {
		t.Errorf("standalone owner from a public address: %d %s, want 200", rec.Code, rec.Body)
	}
}

func TestManagedServerClosesPeopleManagementInReel(t *testing.T) {
	s := managedServer(t)
	put(t, s, "ad", `{"name":"Ad","email":"ad@example.com","role":"admin"}`)
	put(t, s, "me", `{"name":"Me","email":"me@example.com","role":"member"}`)
	admin, member := userToken(t, s, "ad@example.com"), userToken(t, s, "me@example.com")
	me, _ := s.App.FindAuthRecordByEmail("users", "me@example.com")
	for name, c := range map[string]struct{ method, url, body, token string }{
		"add a person":        {"POST", "/v1/people", `{"name":"X","email":"x@example.com","password":"password1234"}`, admin},
		"edit a person":       {"PATCH", "/v1/people/" + me.Id, `{"admin":true}`, admin},
		"remove a person":     {"DELETE", "/v1/people/" + me.Id, ``, admin},
		"own name":            {"PATCH", "/v1/me", `{"name":"New"}`, member},
		"a member's password": {"PUT", "/v1/me/password", `{"current_password":"x","new_password":"password1234"}`, member},
	} {
		rec := s.Do(testutil.Request{Method: c.method, URL: c.url, Body: c.body, Token: strings.TrimPrefix(c.token, "Bearer ")})
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d %s, want 403", name, rec.Code, rec.Body)
		}
	}
	if c := s.Do(testutil.Request{Method: "GET", URL: "/v1/people", Token: strings.TrimPrefix(admin, "Bearer ")}).Code; c != 200 {
		t.Errorf("an admin lists people: %d", c)
	}
	// A preference stays the person's own.
	if c := s.Do(testutil.Request{Method: "PATCH", URL: "/v1/me", Body: `{"preferences":{"player.subtitles":"off"}}`, Token: strings.TrimPrefix(member, "Bearer ")}).Code; c != 200 {
		t.Errorf("a member's own preferences: %d", c)
	}
}

// The admin-set service keys are server-wide: a member uses everything that relies on them and never reads them.
func TestAMemberFromYardNeverSeesTheServiceKeys(t *testing.T) {
	s := managedServer(t)
	put(t, s, "ad", `{"name":"Ad","email":"ad@example.com","role":"admin"}`)
	put(t, s, "me", `{"name":"Me","email":"me@example.com","role":"member"}`)
	tok := func(e string) string { return strings.TrimPrefix(userToken(t, s, e), "Bearer ") }
	rec := s.Do(testutil.Request{Method: "PUT", URL: "/v1/settings", Body: `{"tmdb.api_key": "abc-very-secret", "sabnzbd.api_key": "sab-secret"}`, Token: tok("ad@example.com")})
	if rec.Code != 200 {
		t.Fatalf("admin sets keys: %d %s", rec.Code, rec.Body)
	}
	if c := s.Do(testutil.Request{Method: "PUT", URL: "/v1/settings", Body: `{"tmdb.api_key": "x"}`, Token: tok("me@example.com")}).Code; c != 403 {
		t.Errorf("a member sets a service key: %d, want 403", c)
	}
	for _, u := range []string{"/v1/settings", "/v1/settings/tmdb.api_key"} {
		body := s.Do(testutil.Request{Method: "GET", URL: u, Token: tok("me@example.com")}).Body.String()
		if strings.Contains(body, "abc-very-secret") || strings.Contains(body, "sab-secret") {
			t.Errorf("%s leaks a service key to a member: %s", u, body)
		}
	}
	// What relies on the keys is open to a member: discovering titles goes through the shared TMDB key.
	if c := s.Do(testutil.Request{Method: "GET", URL: "/v1/titles", Token: tok("me@example.com")}).Code; c != 200 {
		t.Errorf("a member reads the library: %d", c)
	}
}

// A disabled person's signed stream links stop; other people's keep working.
func TestRevokedPersonStreamLinksStop(t *testing.T) {
	signer := stream.Signer{Key: []byte("k")}
	now := time.Now()
	a, b := stream.TagFor("userA"), stream.TagFor("userB")
	ta, tb := signer.SignFor("file:f1", a, play.TokenTTL, now), signer.SignFor("file:f1", b, play.TokenTTL, now)
	svc := &play.Service{Signer: signer}
	svc.Revoke("userA")
	for tok, want := range map[string]bool{ta: true, tb: false} {
		tag, err := signer.VerifyTag(tok, "file:f1", now)
		if err != nil || svc.IsRevoked(tag) != want {
			t.Errorf("token revoked = %v (err %v), want %v", svc.IsRevoked(tag), err, want)
		}
	}
	svc.Restore("userA")
	if tag, _ := signer.VerifyTag(ta, "file:f1", now); svc.IsRevoked(tag) {
		t.Error("restore did not lift the revoke")
	}
}
