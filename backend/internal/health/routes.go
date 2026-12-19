// @file routes.go
// @description The /v1/health routes, admins only: GET /v1/health/checks (the summary and the rows by group, from the
// last run) and POST /v1/health/checks/run (Check now: every check at once, then the same answer).
// Used by: internal/server (registers them on the /v1 group). The public GET /health stays in internal/server.
package health

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// Routes serves an engine.
type Routes struct {
	Engine *Engine
}

// Register adds the routes to the /v1 group.
func (r *Routes) Register(g *router.RouterGroup[*core.RequestEvent]) {
	g.GET("/health/checks", r.get)
	g.POST("/health/checks/run", r.run)
}

func forbidden(e *core.RequestEvent) error {
	return e.JSON(http.StatusForbidden, map[string]string{"error_message": "Only an admin can see Reel's health."})
}

func (r *Routes) get(e *core.RequestEvent) error {
	if e.Auth == nil || !e.Auth.GetBool("admin") {
		return forbidden(e)
	}
	return e.JSON(http.StatusOK, r.Engine.Report())
}

func (r *Routes) run(e *core.RequestEvent) error {
	if e.Auth == nil || !e.Auth.GetBool("admin") {
		return forbidden(e)
	}
	r.Engine.Run(e.Request.Context())
	return e.JSON(http.StatusOK, r.Engine.Report())
}
