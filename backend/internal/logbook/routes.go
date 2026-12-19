// @file routes.go
// @description The /v1/logs routes, admins only: GET /v1/logs (newest first; level, area, q, before, after, limit),
// GET /v1/logs/download?day=YYYY-MM-DD (a day as plain text; today when no day is given).
// Used by: internal/server (registers them on the /v1 group).
//
// Live is a cheap poll: the app asks with after=<newest id> every few seconds and gets only what is new.
package logbook

import (
	"net/http"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/jessevl/frameer/go/apierr"
)

// Routes serves a book.
type Routes struct {
	Book *Book
}

// Register adds the routes to the /v1 group.
func (r *Routes) Register(g *router.RouterGroup[*core.RequestEvent]) {
	g.GET("/logs", r.list)
	g.GET("/logs/download", r.download)
}

func adminOnly(e *core.RequestEvent) bool { return e.Auth != nil && e.Auth.GetBool("admin") }

func cursor(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func (r *Routes) list(e *core.RequestEvent) error {
	if !adminOnly(e) {
		return apierr.Forbidden(e, "Only an admin can read the log.")
	}
	q := e.Request.URL.Query()
	f := Filter{Q: q.Get("q"), Before: cursor(q.Get("before")), After: cursor(q.Get("after"))}
	switch Level(q.Get("level")) {
	case LevelWarn:
		f.Level = LevelWarn
	case LevelError:
		f.Level = LevelError
	}
	if a := Area(q.Get("area")); a != "" {
		for _, known := range Areas {
			if known == a {
				f.Area = a
			}
		}
		if f.Area == "" {
			return apierr.BadRequest(e, "Unknown area: "+string(a))
		}
	}
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	page := r.Book.Query(f)
	return e.JSON(http.StatusOK, map[string]any{
		"entries": page.Entries, "more": page.More, "today": r.Book.Today(), "kept_days": keepDays, "areas": Areas,
	})
}

func (r *Routes) download(e *core.RequestEvent) error {
	if !adminOnly(e) {
		return apierr.Forbidden(e, "Only an admin can read the log.")
	}
	day := e.Request.URL.Query().Get("day")
	if day == "" {
		day = dayOf(time.Now())
	}
	text, ok := r.Book.DayText(day)
	if !ok {
		return apierr.NotFound(e, "There is no log for "+day+".")
	}
	h := e.Response.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="reel-`+day+`.log"`)
	h.Set("Cache-Control", "no-store")
	return e.String(http.StatusOK, text)
}
