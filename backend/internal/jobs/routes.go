// @file routes.go
// @description The /v1/jobs routes, admins only: GET /v1/jobs (every job with its schedule, last and next run, and
// progress), POST /v1/jobs/{id}/run (Run now; 409 while it runs), PATCH /v1/jobs/{id} {"every": "<choice id>"}
// (one of the job's own choices, so the minimums hold).
// Used by: internal/server (registers them on the /v1 group).
package jobs

import (
	"encoding/json"
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/jessevl/frameer/go/apierr"
)

// Register adds the routes to the /v1 group.
func (s *Scheduler) Register(g *router.RouterGroup[*core.RequestEvent]) {
	g.GET("/jobs", s.admin(s.list))
	g.POST("/jobs/{id}/run", s.admin(s.runNow))
	g.PATCH("/jobs/{id}", s.admin(s.patch))
}

func (s *Scheduler) admin(next func(*core.RequestEvent) error) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		if e.Auth == nil || !e.Auth.GetBool("admin") {
			return apierr.Forbidden(e, "Only an admin can see Reel's jobs.")
		}
		return next(e)
	}
}

func (s *Scheduler) list(e *core.RequestEvent) error {
	return e.JSON(http.StatusOK, map[string]any{"jobs": s.Statuses(), "running": s.Running()})
}

func (s *Scheduler) status(id string) (Status, bool) {
	for _, st := range s.Statuses() {
		if st.ID == id {
			return st, true
		}
	}
	return Status{}, false
}

func (s *Scheduler) runNow(e *core.RequestEvent) error {
	id := e.Request.PathValue("id")
	switch err := s.RunNow(id); {
	case errors.Is(err, ErrUnknown):
		return apierr.NotFound(e, "There is no such job.")
	case errors.Is(err, ErrRunning):
		return apierr.Write(e, http.StatusConflict, "It is running already.")
	case err != nil:
		return apierr.Internal(e, err)
	}
	st, _ := s.status(id)
	return e.JSON(http.StatusAccepted, st)
}

func (s *Scheduler) patch(e *core.RequestEvent) error {
	id := e.Request.PathValue("id")
	var body struct {
		Every string `json:"every"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 4096)).Decode(&body); err != nil || body.Every == "" {
		return apierr.BadRequest(e, `Send {"every": "<choice>"}.`)
	}
	switch err := s.SetEvery(id, body.Every); {
	case errors.Is(err, ErrUnknown):
		return apierr.NotFound(e, "There is no such job.")
	case errors.Is(err, ErrChoice):
		return apierr.BadRequest(e, "That is not one of this job's choices.")
	case err != nil:
		return apierr.Internal(e, err)
	}
	st, _ := s.status(id)
	return e.JSON(http.StatusOK, st)
}
