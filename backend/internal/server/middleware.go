// @file middleware.go
// @description Global middleware: the admin UI gate and the home-only database admin, a Content-Security-Policy on pages, 404 for PocketBase's e-mail password reset, the failed sign-in budget on auth-with-password, no-store headers on the claim link, and security headers.
// Used by: server.Setup. The shared pieces (the admin UI path, the reset rule, the superuser guard, the security headers) are Frameer's go/middleware (kitmw).
//
// The Content-Security-Policy goes on every page response (not on /v1, /api, /stream or /images, nor on PocketBase's own
// dashboard, which needs inline scripts and is refused from public addresses anyway).
package server

import (
	"errors"
	"net/http"
	"path"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	kitmw "github.com/jessevl/frameer/go/middleware"
	"github.com/jessevl/frameer/go/ratelimit"

	"reel/internal/config"
	"reel/internal/suite"
)

const permissionsPolicy = "camera=(), microphone=(self), geolocation=(), interest-cohort=()"

// contentSecurityPolicy: the built app has no inline script, so scripts are Reel's own plus Google's Cast sender SDK
// (cast-sdk.ts, which loads its framework from the same host). The only frame is YouTube's privacy-enhanced trailer
// embed. Pictures and media stay broad: TMDB pictures arrive through /images, but HLS and Cast use blob: and https:.
// Inline styles are allowed because React sets style attributes and Frameer injects style rules.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self' https://www.gstatic.com; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob: https:; " +
	"media-src 'self' blob: https:; " +
	"font-src 'self' data:; " +
	"connect-src 'self' blob: data:; " +
	"frame-src https://www.youtube-nocookie.com https://www.youtube.com; " +
	"worker-src 'self' blob:; manifest-src 'self'; " +
	"object-src 'none'; base-uri 'self'; frame-ancestors 'self'; form-action 'self'"

// isPagePath is true for the paths that answer with the app or a claim page, as opposed to JSON, media and the dashboard.
func isPagePath(p string) bool {
	if kitmw.IsAdminUIPath(p) {
		return false
	}
	for _, prefix := range apiPrefixes {
		if strings.HasPrefix(p+"/", prefix) {
			return false
		}
	}
	return true
}

// isPasswordSignIn matches POST /api/collections/{collection}/auth-with-password for every auth collection, and
// POST /api/suite/signin: signing in with Yard is limited like password sign-in.
func isPasswordSignIn(method, p string) bool {
	if method == http.MethodPost && p == "/api/suite/signin" {
		return true
	}
	return method == http.MethodPost && strings.HasPrefix(p, "/api/collections/") && path.Base(p) == "auth-with-password"
}

func isClaimPath(p string) bool {
	return strings.HasPrefix(p, "/claim/") || strings.HasPrefix(p, "/api/claim/")
}

// securityMiddleware applies, in order: the admin UI gate, the reset 404, the sign-in budget and the headers.
func securityMiddleware(app core.App, cfg config.Config, failures *ratelimit.AuthFailures, managed *suite.Managed) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		p := e.Request.URL.Path
		adminUI := kitmw.IsAdminUIPath(p)
		// On a public name (Yard's gate) the dashboard and superuser tokens do not exist, for every client
		// address; a token minted at home must not work outside, and the dashboard is never shown to a public address.
		if err := kitmw.GuardSuperuser(e, adminUI, func(r *http.Request) bool { return managed.PublicHost(app, r) }); err != nil {
			return err
		}
		if adminUI && !cfg.AllowAdminUI && !app.IsDev() {
			return e.ForbiddenError("The admin UI is disabled. Set REEL_ALLOW_ADMIN_UI=true to enable it.", nil)
		}
		// PocketBase's reset by e-mail: a self-hosted install has no mail server, so passwords are reset by Yard or by
		// REEL_RESET_ADMIN_PASSWORD only.
		if kitmw.IsPasswordResetPath(e.Request.Method, p) {
			return e.NotFoundError("", nil)
		}

		h := e.Response.Header()
		kitmw.SecurityHeaders(h, permissionsPolicy)
		if isPagePath(p) {
			h.Set("Content-Security-Policy", contentSecurityPolicy)
		}
		if isClaimPath(p) {
			// The link is a credential in the address bar: never cached, never sent on as a referrer, never indexed.
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("X-Robots-Tag", "noindex")
			h.Set("Cache-Control", "no-store")
		}

		if !isPasswordSignIn(e.Request.Method, p) {
			return e.Next()
		}
		// Past its failed sign-ins a client is refused before the password is even checked; only wrong ones count.
		client := e.RealIP()
		if wait := failures.Wait(client); wait > 0 {
			return tooMany(e, wait)
		}
		err := e.Next()
		var apiErr *router.ApiError
		if errors.As(err, &apiErr) && (apiErr.Status == http.StatusBadRequest || apiErr.Status == http.StatusUnauthorized) {
			failures.Record(client)
		}
		return err
	}
}
