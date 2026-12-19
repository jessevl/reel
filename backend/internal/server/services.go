// @file services.go
// @description The /v1/settings routes (Reel's settings store) plus the checks of the outside services a person sets up in Settings: TMDB, OpenSubtitles, Trakt and OMDb answer whether the key works.
// Used by: server.Setup.
package server

import (
	"net/http"
	"os"
	"path/filepath"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/images"
	"reel/internal/outside"
	"reel/internal/ratings"
	"reel/internal/settings"
)

type settingsRoutes struct {
	Settings *settings.Service
	Clients  *outside.Clients
	Images   *images.Cache
	Ratings  *ratings.Service
}

func (r *settingsRoutes) Register(g *router.RouterGroup[*core.RequestEvent]) {
	(&settings.Routes{Svc: r.Settings}).Register(g)
	g.POST("/services/{name}/test", r.test)
	g.GET("/storage", r.storage)
}

func (r *settingsRoutes) test(e *core.RequestEvent) error {
	if !e.Auth.GetBool("admin") {
		return apierr.Forbidden(e, "Only an admin can change this.")
	}
	ctx := e.Request.Context()
	switch e.Request.PathValue("name") {
	case "tmdb":
		c, err := r.Clients.TMDB()
		if err != nil {
			return apierr.Write(e, http.StatusConflict, err.Error())
		}
		if err := c.Check(ctx); err != nil {
			return apierr.BadRequest(e, "TMDB did not accept the key.")
		}
	case "opensubtitles":
		c, err := r.Clients.OpenSubtitles()
		if err != nil {
			return apierr.Write(e, http.StatusConflict, err.Error())
		}
		if err := c.Login(ctx); err != nil {
			return apierr.BadRequest(e, "OpenSubtitles did not accept the key or account.")
		}
	case "omdb":
		if _, err := r.Clients.OMDb(); err != nil {
			return apierr.Write(e, http.StatusConflict, err.Error())
		}
		if err := r.Ratings.Test(ctx); err != nil {
			return apierr.BadRequest(e, "OMDb did not accept the key.")
		}
	case "trakt":
		// Trakt has no cheap key check; the first list a person adds shows whether the client id works.
		if _, err := r.Clients.Trakt(); err != nil {
			return apierr.Write(e, http.StatusConflict, err.Error())
		}
	default:
		return apierr.NotFound(e, "Unknown service")
	}
	return e.JSON(http.StatusOK, map[string]any{"ok": true})
}

func (r *settingsRoutes) storage(e *core.RequestEvent) error {
	pictures, count := r.Images.Size()
	var db int64
	if st, err := os.Stat(filepath.Join(e.App.DataDir(), "data.db")); err == nil {
		db = st.Size()
	}
	return e.JSON(http.StatusOK, map[string]any{"pictures_bytes": pictures, "pictures": count, "database_bytes": db})
}
