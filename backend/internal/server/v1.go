// @file v1.go
// @description The /v1 foundation: the group every route hangs on, its middleware (2000 requests a minute per client, Bearer token of a users record, {error_message} errors) and the error helper.
// Used by: server.Setup; every later slice registers its /v1 routes on the group returned by registerV1.
//
// The app signs in with users/auth-with-password and sends the token as `Authorization: Bearer`. Superuser tokens
// are not app users and are refused.
package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/jessevl/frameer/go/ratelimit"
)

const (
	apiRequestsPerMinute = 2000
)

// Error writes the error body {"error_message": message}.
func Error(e *core.RequestEvent, status int, message string) error {
	return e.JSON(status, map[string]string{"error_message": message})
}

// tooMany answers 429 with Retry-After.
func tooMany(e *core.RequestEvent, wait time.Duration) error {
	return ratelimit.TooMany(e, wait, "Too many requests. Please try again later.")
}

// registerV1 creates the /v1 group with its middleware and a {error_message} 404 for unknown paths.
func registerV1(r *router.Router[*core.RequestEvent]) *router.RouterGroup[*core.RequestEvent] {
	limiter := ratelimit.NewFixed(apiRequestsPerMinute, time.Minute)
	g := r.Group("/v1")
	// Errors first (outermost), so every failure below, PocketBase's included, has the Miniflux shape.
	g.BindFunc(jsonErrors)
	g.BindFunc(func(e *core.RequestEvent) error {
		ok, remaining, wait := limiter.Check("api:" + e.RealIP())
		h := e.Response.Header()
		h.Set("X-RateLimit-Limit", strconv.Itoa(apiRequestsPerMinute))
		h.Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		if !ok {
			return tooMany(e, wait)
		}
		return e.Next()
	})
	g.BindFunc(requireUser)
	g.Any("/{path...}", func(e *core.RequestEvent) error { return Error(e, http.StatusNotFound, "Not Found") })
	return g
}

// jsonErrors turns any error returned below it into {error_message}.
func jsonErrors(e *core.RequestEvent) error {
	err := e.Next()
	if err == nil {
		return nil
	}
	var apiErr *router.ApiError
	if errors.As(err, &apiErr) {
		msg := apiErr.Message
		if msg == "" {
			msg = http.StatusText(apiErr.Status)
		}
		return Error(e, apiErr.Status, msg)
	}
	e.App.Logger().Error("v1 request failed", "method", e.Request.Method, "path", e.Request.URL.Path, "error", err)
	return Error(e, http.StatusInternalServerError, "Internal Server Error")
}

// requireUser admits a signed-in app user (a users record); everything else is 401.
func requireUser(e *core.RequestEvent) error {
	if e.Auth == nil || e.Auth.Collection().Name != "users" {
		return Error(e, http.StatusUnauthorized, "Access Unauthorized")
	}
	if e.Auth.GetBool("disabled") {
		return Error(e, http.StatusUnauthorized, "Access Unauthorized")
	}
	touchLastLogin(e.App, e.Auth)
	return e.Next()
}

// touchLastLogin records a sign-in at most every five minutes.
func touchLastLogin(app core.App, user *core.Record) {
	now := time.Now().UTC()
	if prev, err := time.Parse("2006-01-02 15:04:05", user.GetString("last_login_at")); err == nil && now.Sub(prev) < 5*time.Minute {
		return
	}
	_, _ = app.DB().NewQuery(`UPDATE users SET last_login_at = {:t} WHERE id = {:id}`).
		Bind(map[string]any{"t": now.Format("2006-01-02 15:04:05"), "id": user.Id}).Execute()
}
