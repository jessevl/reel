// @file suiteapps.go
// @description GET /api/suite/apps: the other suite apps this household has installed, for the rail's app switcher. Yard writes REEL_SUITE_APPS ("Name=https://address" pairs, comma-separated); the answer is {"apps":[{"id","name","url"}]}, empty when the variable is unset. Signed-in people only.
// Used by: server.Setup.
package server

import (
	"net/http"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// SuiteApp is one installed suite app.
type SuiteApp struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// ParseSuiteApps reads "Name=https://address" pairs separated by commas. Malformed pairs and addresses that are not
// http(s) are skipped; the id is the lowercased name.
func ParseSuiteApps(raw string) []SuiteApp {
	apps := []SuiteApp{}
	for _, pair := range strings.Split(raw, ",") {
		name, addr, ok := strings.Cut(pair, "=")
		name, addr = strings.TrimSpace(name), strings.TrimSpace(addr)
		if !ok || name == "" || addr == "" {
			continue
		}
		u, err := url.Parse(addr)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			continue
		}
		apps = append(apps, SuiteApp{ID: strings.ToLower(name), Name: name, URL: addr})
	}
	return apps
}

// registerSuiteApps serves the list at /api/suite/apps to signed-in people.
func registerSuiteApps(r *router.Router[*core.RequestEvent], raw string) {
	apps := ParseSuiteApps(raw)
	r.GET("/api/suite/apps", func(e *core.RequestEvent) error {
		return e.JSON(http.StatusOK, map[string]any{"apps": apps})
	}).BindFunc(requireUser)
}
