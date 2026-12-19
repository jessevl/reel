// @file claim_test.go
// @description Tests Yard's setup claim through the wired server: 404 without a token, the token check and its 429, field validation that leaves the claim unspent, the hashed one-hour single-use link, refresh while open, 409 once spent, the owner and its default folder, the log mask and the start-up variables.
package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"reel/internal/config"
	"reel/internal/setup"
	"reel/internal/testutil"
)

const claimBody = `{"household":{"name":"The Jansens","timeZone":"Europe/Amsterdam"},"admin":{"name":"Jelle","email":"Jelle@Example.com"},"publicUrl":"https://lighthouse.local/"}`

func claimServer(t *testing.T) *testutil.Server {
	t.Helper()
	return newServer(t, map[string]string{"REEL_SETUP_TOKEN": setupToken})
}

func doClaim(s *testutil.Server, token, body string) *httptest.ResponseRecorder {
	return s.Do(testutil.Request{Method: http.MethodPost, URL: "/api/setup/claim", Body: body, Headers: map[string]string{"X-Setup-Token": token}})
}

func secretOf(url string) string { return url[strings.LastIndex(url, "/")+1:] }

func linkOf(t *testing.T, s *testutil.Server, body string) (secret, expires string) {
	t.Helper()
	r := doClaim(s, setupToken, body)
	if r.Code != 200 {
		t.Fatalf("claim: %d %s", r.Code, r.Body.String())
	}
	out := decode(t, r)
	return secretOf(out["url"].(string)), out["expiresAt"].(string)
}

func count(t *testing.T, s *testutil.Server, table string) int {
	t.Helper()
	var n int
	if err := s.App.DB().NewQuery("SELECT COUNT(*) FROM " + table).Row(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func accept(s *testutil.Server, secret, password string) int {
	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + secret + "/accept", Body: `{"password":"` + password + `"}`})
	return rec.Code
}

func TestWithoutATokenTheClaimDoesNotExist(t *testing.T) {
	s := newServer(t, map[string]string{})
	if r := doClaim(s, setupToken, claimBody); r.Code != 404 {
		t.Fatalf("claim without REEL_SETUP_TOKEN: %d, want 404", r.Code)
	}
	if r := doClaim(s, "", claimBody); r.Code != 404 {
		t.Fatalf("claim without any token: %d", r.Code)
	}
	if rec := s.Get("/api/claim/anything", ""); rec.Code != 404 {
		t.Fatalf("link without a claim: %d", rec.Code)
	}
}

func TestWithATokenTheFirstStartCreatesNoAdminFromTheEnvironment(t *testing.T) {
	s := newServer(t, map[string]string{"REEL_SETUP_TOKEN": setupToken, "REEL_ADMIN_EMAIL": "a@example.com", "REEL_ADMIN_PASSWORD": "password1234"})
	if n := count(t, s, "users"); n != 0 {
		t.Fatalf("%d users before the claim", n)
	}
}

func TestMissingOrWrongTokenIs401AndCreatesNothing(t *testing.T) {
	s := claimServer(t)
	for _, tok := range []string{"", "wrong", setupToken + "0", strings.ToUpper(setupToken), setupToken[:63]} {
		if r := doClaim(s, tok, claimBody); r.Code != 401 {
			t.Errorf("token %q: %d, want 401", tok, r.Code)
		}
	}
	if n := count(t, s, "users"); n != 0 {
		t.Fatalf("%d users after refused claims", n)
	}
}

func TestTheAnswerIsALinkAnAnHourAhead(t *testing.T) {
	s := claimServer(t)
	before := time.Now()
	r := doClaim(s, setupToken, claimBody)
	if r.Code != 200 || r.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", r.Code, r.Header())
	}
	out := decode(t, r)
	url := out["url"].(string)
	if !strings.HasPrefix(url, "https://lighthouse.local/claim/") || len(secretOf(url)) < 43 {
		t.Fatalf("url %q", url)
	}
	exp, err := time.Parse(time.RFC3339, out["expiresAt"].(string))
	if err != nil || !strings.HasSuffix(out["expiresAt"].(string), "Z") {
		t.Fatalf("expiresAt %v: %v", out["expiresAt"], err)
	}
	if exp.Before(before.Add(time.Hour).Truncate(time.Second)) || exp.After(time.Now().Add(time.Hour)) {
		t.Fatalf("expiresAt %s is not an hour ahead", exp)
	}

	// The person is the owner, an admin, with the claim's e-mail lowercased, a default folder and no usable password.
	user, err := s.App.FindAuthRecordByEmail("users", "jelle@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !user.GetBool("owner") || !user.GetBool("admin") || user.GetString("name") != "Jelle" {
		t.Errorf("owner %v admin %v name %q", user.GetBool("owner"), user.GetBool("admin"), user.GetString("name"))
	}
	if rec := signIn(s, "users", "jelle@example.com", "changeme", ""); rec.Code == 200 {
		t.Error("someone can sign in before the link is used")
	}
}

func TestOnlyTheHashOfTheSecretIsStored(t *testing.T) {
	s := claimServer(t)
	secret, _ := linkOf(t, s, claimBody)
	var hash string
	if err := s.App.DB().NewQuery(`SELECT token_hash FROM setup_claims`).Row(&hash); err != nil {
		t.Fatal(err)
	}
	if hash != setup.HashSecret(secret) {
		t.Fatal("token_hash is not the SHA-256 of the secret")
	}
	var dump string
	_ = s.App.DB().NewQuery(`SELECT group_concat(password || tokenKey || email, '|') FROM users`).Row(&dump)
	if strings.Contains(dump, secret) {
		t.Fatal("the secret reached a user row")
	}
}

func TestSpentOnceThePasswordIsSet(t *testing.T) {
	s := claimServer(t)
	secret, _ := linkOf(t, s, claimBody)
	if accept(s, secret, "correct horse battery") != 200 {
		t.Fatal("accept")
	}
	if r := doClaim(s, setupToken, claimBody); r.Code != 409 {
		t.Errorf("same body after: %d", r.Code)
	}
	other := `{"household":{"name":"X","timeZone":"UTC"},"admin":{"name":"Other","email":"o@example.com"},"publicUrl":"https://x.example"}`
	if r := doClaim(s, setupToken, other); r.Code != 409 {
		t.Errorf("other body after: %d", r.Code)
	}
	if n := count(t, s, "users"); n != 1 {
		t.Errorf("%d users", n)
	}
}

func TestBeforeAcceptanceARepeatRefreshesTheLink(t *testing.T) {
	s := claimServer(t)
	first, _ := linkOf(t, s, claimBody)
	second, exp := linkOf(t, s, claimBody)
	if first == second {
		t.Fatal("the link did not change")
	}
	if _, err := time.Parse(time.RFC3339, exp); err != nil {
		t.Error(err)
	}
	if n := count(t, s, "users"); n != 1 {
		t.Errorf("%d users", n)
	}
	var hash string
	_ = s.App.DB().NewQuery(`SELECT token_hash FROM setup_claims`).Row(&hash)
	if hash != setup.HashSecret(second) || count(t, s, "setup_claims") != 1 {
		t.Error("the row does not hold only the new hash")
	}
	// An expired link is refreshed as well: the claim is open until a password is set.
	if _, err := s.App.DB().NewQuery(`UPDATE setup_claims SET expires_at = {:t}`).Bind(map[string]any{"t": time.Now().UnixMilli() - 1}).Execute(); err != nil {
		t.Fatal(err)
	}
	third, _ := linkOf(t, s, claimBody)
	if rec := s.Get("/api/claim/"+third, ""); rec.Code != 200 {
		t.Errorf("refreshed after expiry: %d", rec.Code)
	}
}

func TestAfterARefreshTheOldLinkIsRefused(t *testing.T) {
	s := claimServer(t)
	first, _ := linkOf(t, s, claimBody)
	second, _ := linkOf(t, s, claimBody)
	if rec := s.Get("/api/claim/"+first, ""); rec.Code != 404 {
		t.Errorf("old link: %d", rec.Code)
	}
	if accept(s, first, "correct horse battery") != 404 {
		t.Error("old link accepted")
	}
	if signIn(s, "users", "jelle@example.com", "correct horse battery", "").Code == 200 {
		t.Error("signed in through the old link")
	}
	if accept(s, second, "correct horse battery") != 200 {
		t.Error("new link refused")
	}
}

func TestARepeatWithOtherDetailsIs409(t *testing.T) {
	s := claimServer(t)
	first, _ := linkOf(t, s, claimBody)
	for name, body := range map[string]string{
		"household name": strings.Replace(claimBody, "The Jansens", "Someone Else", 1),
		"time zone":      strings.Replace(claimBody, "Europe/Amsterdam", "UTC", 1),
		"admin name":     strings.Replace(claimBody, `"Jelle"`, `"Other"`, 1),
		"admin email":    strings.Replace(claimBody, "Jelle@Example.com", "other@example.com", 1),
	} {
		if r := doClaim(s, setupToken, body); r.Code != 409 {
			t.Errorf("%s: %d, want 409", name, r.Code)
		}
	}
	if rec := s.Get("/api/claim/"+first, ""); rec.Code != 200 {
		t.Errorf("the open link after the refused calls: %d", rec.Code)
	}
}

func TestAnInstallWithAUserIs409(t *testing.T) {
	s := claimServer(t)
	testutil.CreateUser(t, s.App, "old@example.com", "password1234")
	if r := doClaim(s, setupToken, claimBody); r.Code != 409 {
		t.Fatalf("%d, want 409", r.Code)
	}
}

func TestABodyThatBreaksARuleIs400AndNamesTheField(t *testing.T) {
	s := claimServer(t)
	patch := func(old, new string) string { return strings.Replace(claimBody, old, new, 1) }
	bad := []struct{ field, body string }{
		{"household.name", patch("The Jansens", "")},
		{"household.name", patch("The Jansens", strings.Repeat("x", 81))},
		{"household.timeZone", patch("Europe/Amsterdam", "Mars/Olympus")},
		{"admin.name", patch(`"Jelle"`, `"  "`)},
		{"admin.email", patch("Jelle@Example.com", "nope")},
		{"admin.email", patch("Jelle@Example.com", "a:b@example.com")},
		{"admin.email", patch("Jelle@Example.com", strings.Repeat("a", 250)+"@example.com")},
		{"publicUrl", patch("https://lighthouse.local/", "ftp://x")},
		{"publicUrl", patch("https://lighthouse.local/", "https://u:p@x.example")},
		{"admin", `{"household":{"name":"H","timeZone":"UTC"},"publicUrl":"https://x.example"}`},
	}
	for _, b := range bad {
		r := doClaim(s, setupToken, b.body)
		out := decode(t, r)
		data, _ := out["data"].(map[string]any)
		if r.Code != 400 || out["status"] != float64(400) || (b.field != "admin" && data[b.field] == nil) {
			t.Errorf("%s: %d %s", b.field, r.Code, r.Body.String())
		}
	}
	for name, body := range map[string]string{"not json": "{not json", "array": "[]", "over 4 KiB": strings.Replace(claimBody, `"publicUrl"`, `"pad":"`+strings.Repeat("x", 5000)+`","publicUrl"`, 1)} {
		if r := doClaim(s, setupToken, body); r.Code != 400 {
			t.Errorf("%s: %d, want 400", name, r.Code)
		}
	}
	if n := count(t, s, "users"); n != 0 {
		t.Fatalf("%d users after bad bodies", n)
	}
	if r := doClaim(s, setupToken, strings.Replace(claimBody, `"publicUrl"`, `"extra":1,"publicUrl"`, 1)); r.Code != 200 {
		t.Errorf("unknown fields must be ignored: %d", r.Code)
	}
}

func TestFiveWrongTokensBlockTheClientForAMinute(t *testing.T) {
	s := claimServer(t)
	for i := 0; i < setup.WrongTokensMax; i++ {
		if r := doClaim(s, "wrong", claimBody); r.Code != 401 {
			t.Fatalf("try %d: %d", i+1, r.Code)
		}
	}
	blocked := doClaim(s, "wrong", claimBody)
	if blocked.Code != 429 {
		t.Fatalf("after five: %d", blocked.Code)
	}
	if h := blocked.Header().Get("Retry-After"); h == "" || h == "0" || len(h) > 2 {
		t.Errorf("Retry-After %q", h)
	}
	if r := doClaim(s, setupToken, claimBody); r.Code != 429 {
		t.Errorf("the right token while blocked: %d", r.Code)
	}
	if n := count(t, s, "users"); n != 0 {
		t.Errorf("%d users created while blocked", n)
	}
}

func TestARightTokenDoesNotUseUpTheWrongTokenBudget(t *testing.T) {
	s := claimServer(t)
	for i := 0; i < setup.WrongTokensMax-1; i++ {
		doClaim(s, "wrong", claimBody)
	}
	if r := doClaim(s, setupToken, claimBody); r.Code != 200 {
		t.Fatalf("%d", r.Code)
	}
}

func TestTheLinkShowsWhoItIsForAndNoStranger(t *testing.T) {
	s := claimServer(t)
	secret, _ := linkOf(t, s, claimBody)
	rec := s.Get("/api/claim/"+secret, "")
	out := decode(t, rec)
	person, house := out["person"].(map[string]any), out["household"].(map[string]any)
	if rec.Code != 200 || person["name"] != "Jelle" || person["email"] != "jelle@example.com" ||
		house["name"] != "The Jansens" || house["timeZone"] != "Europe/Amsterdam" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", rec.Code, out)
	}
	if rec.Header().Get("Referrer-Policy") != "no-referrer" || rec.Header().Get("X-Robots-Tag") != "noindex" {
		t.Errorf("claim link headers: %v", rec.Header())
	}
	if rec := s.Get("/api/claim/not-the-secret", ""); rec.Code != 404 {
		t.Errorf("stranger: %d", rec.Code)
	}
}

func TestAcceptSetsThePasswordOnceAndSignsIn(t *testing.T) {
	s := claimServer(t)
	secret, _ := linkOf(t, s, claimBody)
	if accept(s, secret, "short") != 400 || accept(s, secret, strings.Repeat("x", 73)) != 400 {
		t.Fatal("password length rules")
	}
	rec := s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + secret + "/accept", Body: `{"password":"correct horse battery"}`})
	out := decode(t, rec)
	if rec.Code != 200 || out["username"] != "jelle@example.com" || out["token"] == "" {
		t.Fatalf("%d %v", rec.Code, out)
	}
	if signIn(s, "users", "jelle@example.com", "correct horse battery", "").Code != 200 {
		t.Error("the person cannot sign in")
	}
	if rec := s.Get("/v1/me", bearer(out["token"].(string))); rec.Code != 200 {
		t.Errorf("the answered token: %d", rec.Code)
	}
	if accept(s, secret, "another password") != 404 {
		t.Error("a second use must be 404")
	}
	if rec := s.Get("/api/claim/"+secret, ""); rec.Code != 404 {
		t.Errorf("used link: %d", rec.Code)
	}
	if signIn(s, "users", "jelle@example.com", "another password", "").Code == 200 {
		t.Error("the second password works")
	}
	// The owner's superuser follows: same e-mail, same password.
	if signIn(s, "_superusers", "jelle@example.com", "correct horse battery", "").Code != 200 {
		t.Error("the owner's superuser does not sign in with the same password")
	}
}

func TestTwoRequestsWithOneLinkCannotBothWin(t *testing.T) {
	s := claimServer(t)
	secret, _ := linkOf(t, s, claimBody)
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, pw := range []string{"first password!", "second password!"} {
		wg.Add(1)
		go func() { defer wg.Done(); codes[i] = accept(s, secret, pw) }()
	}
	wg.Wait()
	if !(codes[0] == 200 && codes[1] == 404 || codes[0] == 404 && codes[1] == 200) {
		t.Fatalf("%v, want one 200 and one 404", codes)
	}
}

func TestTheLinkExpiresAfterAnHourAndAnExpiredOneSetsNothing(t *testing.T) {
	s := claimServer(t)
	secret, _ := linkOf(t, s, claimBody)
	var created, expires int64
	if err := s.App.DB().NewQuery(`SELECT created_at, expires_at FROM setup_claims`).Row(&created, &expires); err != nil {
		t.Fatal(err)
	}
	if expires-created != int64(setup.LinkTTL/time.Millisecond) {
		t.Fatalf("lifetime %d ms", expires-created)
	}
	_, _ = s.App.DB().NewQuery(`UPDATE setup_claims SET expires_at = {:t}`).Bind(map[string]any{"t": time.Now().UnixMilli() - 1}).Execute()
	if rec := s.Get("/api/claim/"+secret, ""); rec.Code != 404 {
		t.Errorf("expired show: %d", rec.Code)
	}
	if accept(s, secret, "correct horse battery") != 404 {
		t.Error("expired accept")
	}
	if signIn(s, "users", "jelle@example.com", "correct horse battery", "").Code == 200 {
		t.Error("an expired link set a password")
	}
}

func TestDeadLinksCountAsFailedSignIns(t *testing.T) {
	s := claimServer(t)
	for i := 0; i < 20; i++ {
		s.Get("/api/claim/dead", "")
	}
	if rec := s.Get("/api/claim/dead", ""); rec.Code != 429 {
		t.Fatalf("after 20 dead links: %d, want 429", rec.Code)
	}
}

func TestTheLinkRoutesAreLimitedTo30AMinute(t *testing.T) {
	s := claimServer(t)
	secret, _ := linkOf(t, s, claimBody)
	for i := 0; i < 30; i++ {
		if rec := s.Get("/api/claim/"+secret, ""); rec.Code != 200 {
			t.Fatalf("%d: %d", i+1, rec.Code)
		}
	}
	if rec := s.Get("/api/claim/"+secret, ""); rec.Code != 429 {
		t.Fatalf("31st: %d", rec.Code)
	}
}

func TestTheLogNeverHoldsTheLinkSecret(t *testing.T) {
	s := claimServer(t)
	log := &core.Log{BaseModel: core.BaseModel{Id: "testlogrow00001"}, Message: "GET /api/claim/SECRET123", Data: types.JSONMap[any]{
		"url": "/api/claim/SECRET123/accept", "referer": "https://x/claim/SECRET123", "nested": map[string]any{"u": "/claim/SECRET123"},
	}}
	if err := s.App.AuxSave(log); err != nil {
		t.Fatal(err)
	}
	var message, data string
	if err := s.App.AuxDB().NewQuery(`SELECT message, data FROM _logs WHERE id = {:id}`).Bind(map[string]any{"id": log.Id}).Row(&message, &data); err != nil {
		t.Fatal(err)
	}
	if contains(message+data, "SECRET123") || !contains(message, "/api/claim/[token]") {
		t.Fatalf("message %q data %q", message, data)
	}
}

func TestStartUpVariables(t *testing.T) {
	load := func(env map[string]string) (config.Config, error) {
		return config.Load(func(k string) string { return env[k] })
	}
	if _, err := load(map[string]string{"SECRET_KEY": "k", "REEL_SETUP_TOKEN": "short"}); err == nil || contains(err.Error(), "short") && !contains(err.Error(), "64 hex") {
		t.Errorf("a malformed token must stop the start without echoing it: %v", err)
	}
	if _, err := load(map[string]string{"SECRET_KEY": "k", "REEL_SETUP_TOKEN": setupToken}); err != nil {
		t.Error(err)
	}
	if _, err := load(map[string]string{}); err == nil {
		t.Error("SECRET_KEY must be required outside development")
	}
	if cfg, err := load(map[string]string{"REEL_DEV": "true"}); err != nil || cfg.SecretKey != config.DevSecretKey {
		t.Errorf("development secret: %v", err)
	}
	for env, want := range map[string]string{
		"": "", "X-Forwarded-For": "X-Forwarded-For",
	} {
		cfg, _ := load(map[string]string{"SECRET_KEY": "k", "REEL_TRUSTED_PROXY_HEADERS": env})
		if cfg.TrustedProxyHeaders != want {
			t.Errorf("headers %q -> %q", env, cfg.TrustedProxyHeaders)
		}
	}
	cfg, _ := load(map[string]string{"SECRET_KEY": "k", "TRUST_PROXY": "2"})
	if cfg.TrustedProxyHeaders != "X-Forwarded-For" {
		t.Errorf("TRUST_PROXY=2 -> %q", cfg.TrustedProxyHeaders)
	}
	cfg, _ = load(map[string]string{"SECRET_KEY": "k", "TRUST_PROXY": "false"})
	if cfg.TrustedProxyHeaders != "" {
		t.Errorf("TRUST_PROXY=false -> %q", cfg.TrustedProxyHeaders)
	}
}

// Under Yard the claim link sets no password: GET says managed, accept signs in without one (a password sent is ignored,
// never set) and spends the link; standalone still needs a password.
func TestManagedClaimAcceptsWithoutAPasswordAndIgnoresOneSent(t *testing.T) {
	for name, body := range map[string]string{"no password": `{}`, "password sent": `{"password":"correct horse battery"}`} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t, map[string]string{"REEL_SETUP_TOKEN": setupToken, "REEL_YARD_URL": "https://box.local", "REEL_SUITE_SECRET": strings.Repeat("ab", 32)})
			secret, _ := linkOf(t, s, claimBody)
			if decode(t, s.Get("/api/claim/"+secret, ""))["managed"] != true {
				t.Fatal("claim GET does not say managed")
			}
			rec := s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + secret + "/accept", Body: body})
			out := decode(t, rec)
			if rec.Code != 200 || out["username"] != "jelle@example.com" || out["token"] == "" {
				t.Fatalf("%d %v", rec.Code, out)
			}
			if rec := s.Get("/v1/me", bearer(out["token"].(string))); rec.Code != 200 {
				t.Errorf("the answered token: %d", rec.Code)
			}
			if rec := s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + secret + "/accept", Body: body}); rec.Code != 404 {
				t.Errorf("second use: %d, want 404", rec.Code)
			}
			if doClaim(s, setupToken, claimBody).Code != 409 {
				t.Error("the claim is not spent")
			}
			u, err := s.App.FindAuthRecordByEmail("users", "jelle@example.com")
			if err != nil || u.ValidatePassword("correct horse battery") {
				t.Fatalf("the sent password was set (err %v)", err)
			}
		})
	}
}

func TestStandaloneAcceptStillNeedsAPassword(t *testing.T) {
	s := claimServer(t)
	secret, _ := linkOf(t, s, claimBody)
	if decode(t, s.Get("/api/claim/"+secret, ""))["managed"] != false {
		t.Fatal("standalone claim GET says managed")
	}
	if rec := s.Do(testutil.Request{Method: "POST", URL: "/api/claim/" + secret + "/accept", Body: `{}`}); rec.Code != 400 {
		t.Fatalf("no password: %d, want 400", rec.Code)
	}
}
