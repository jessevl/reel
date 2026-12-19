// @file deadtoken.go
// @description Drops a stale sign-in token from requests to the routes a person reaches without a session.
// Since PocketBase v0.42, rejectUnknownToken answers 401 to any request whose Authorization header loads no account. A
// browser that still holds a token from before a reinstall (or a password change, or a removed account) sends it
// along, so the setup claim link, signing in and the routes below failed with "Missing or invalid authentication"
// before they ran. None of them reads the token, so for them it goes. A token that does load an account is kept.
// Used by: internal/server (Setup binds it on the router).
package server

import (
	"path"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// publicPathPrefixes are the routes (a trailing / means "and below") that need no session.
var publicPathPrefixes = []string{"/api/claim/", "/health", "/api/health", "/api/suite/info", "/api/suite/signin"}

// publicAuthActions are the account endpoints, under /api/collections/{collection}/, that need no session.
var publicAuthActions = map[string]bool{
	"auth-with-password": true, "auth-with-oauth2": true, "auth-methods": true, "request-otp": true, "auth-with-otp": true,
	"request-verification": true, "confirm-verification": true, "request-password-reset": true,
	"confirm-password-reset": true, "confirm-email-change": true,
}

// isPublicPath reports whether p is a route that needs no session.
func isPublicPath(p string) bool {
	for _, r := range publicPathPrefixes {
		if p == r || strings.HasSuffix(r, "/") && strings.HasPrefix(p, r) {
			return true
		}
	}
	if rest, ok := strings.CutPrefix(p, "/api/collections/"); ok {
		parts := strings.Split(rest, "/")
		return len(parts) == 2 && publicAuthActions[parts[1]]
	}
	return false
}

// forgetDeadTokenMiddleware runs right after PocketBase loads the token and before it rejects an unknown one.
func forgetDeadTokenMiddleware() *hook.Handler[*core.RequestEvent] {
	return &hook.Handler[*core.RequestEvent]{
		Id:       "reelForgetDeadToken",
		Priority: apis.DefaultLoadAuthTokenMiddlewarePriority + 1,
		Func: func(e *core.RequestEvent) error {
			if e.Auth == nil && e.Request.Header.Get("Authorization") != "" && isPublicPath(path.Clean(e.Request.URL.Path)) {
				e.Request.Header.Del("Authorization")
			}
			return e.Next()
		},
	}
}
