// @file app.go
// @description Test helpers: Reel's binding of Frameer's testkit (a temporary PocketBase app with the Reel schema, migrated once per test binary and copied per test; a Server that builds the real router; request helpers).
// Used by: tests in every backend package.
//
// NewServer registers what the test passes in (usually server.Setup) and builds the router as at start. Tests create
// users on s.App afterwards, so the hooks run for them.
package testutil

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"github.com/jessevl/frameer/go/testkit"

	// Registers Reel's migrations; the kit applies them to the template database.
	_ "reel/migrations"
)

// harness: requests come from 192.168.1.10 by default (the database admin is refused from public addresses).
var harness = &testkit.Harness{Name: "reel", RemoteAddr: "192.168.1.10:40000"}

type (
	// Server is a test app plus its fully built HTTP router (PocketBase's API and everything bound to OnServe).
	Server = testkit.Server
	// Request describes one HTTP call. Token is sent as the Authorization header; Body is JSON.
	Request = testkit.Request
)

// NewApp creates a temporary PocketBase app with the full schema applied and removes it when the test ends.
func NewApp(t testing.TB) *tests.TestApp { return harness.NewApp(t) }

// NewServer creates a test app, lets setup register hooks and OnServe routes, then builds the router.
func NewServer(t testing.TB, setup func(app *tests.TestApp)) *Server {
	return harness.NewServer(t, setup)
}

// CreateUser saves a verified user. Hooks registered on app (the owner mirror) run as usual.
func CreateUser(t testing.TB, app core.App, email, password string) *core.Record {
	return testkit.CreateUser(t, app, email, password)
}

// Token returns an auth token for the user, for the Authorization header in API tests.
func Token(t testing.TB, user *core.Record) string { return testkit.Token(t, user) }
