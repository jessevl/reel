// @file health.go
// @description GET /health, public: status, version, whether the outside services are set up and the jobs run, and the library's size. Yard's health check and the app's status chip read it.
// Used by: server.Setup.
package server

import (
	"net/http"
	"os"
	"path/filepath"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"reel/internal/settings"
)

func publicHealth(app core.App, version string, svc *settings.Service, running func() bool) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		count := func(q string) int {
			var n int
			_ = app.DB().NewQuery(q).Row(&n)
			return n
		}
		var sizeMB float64
		if st, err := os.Stat(filepath.Join(app.DataDir(), "data.db")); err == nil {
			sizeMB = float64(int(float64(st.Size())/1024/1024*10)) / 10
		}
		return e.JSON(http.StatusOK, map[string]any{
			"status":  "ok",
			"version": version,
			"services": map[string]bool{
				"tmdb":          svc.String("tmdb.api_key") != "",
				"sabnzbd":       svc.String("sabnzbd.url") != "" && svc.String("sabnzbd.api_key") != "",
				"opensubtitles": svc.String("opensubtitles.api_key") != "",
				"indexers":      count(`SELECT COUNT(*) FROM indexers WHERE enabled = 1`) > 0,
			},
			"jobs": map[string]bool{"running": running()},
			"library": map[string]any{
				"series":  count(`SELECT COUNT(*) FROM titles WHERE kind = 'series'`),
				"films":   count(`SELECT COUNT(*) FROM titles WHERE kind = 'film'`),
				"files":   count(`SELECT COUNT(*) FROM files`),
				"size_mb": sizeMB,
			},
		})
	}
}
