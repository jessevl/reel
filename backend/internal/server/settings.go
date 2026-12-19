// @file settings.go
// @description Points PocketBase's application URL at REEL_PUBLIC_URL, its trusted proxy headers at REEL_TRUSTED_PROXY_HEADERS, and names the application.
// Used by: server.Setup.
package server

import (
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"reel/internal/config"
)

// applySettings saves only on a change.
func applySettings(app core.App, cfg config.Config) error {
	s := app.Settings()
	changed := false
	if cfg.PublicURL != "" && s.Meta.AppURL != cfg.PublicURL {
		s.Meta.AppURL, changed = cfg.PublicURL, true
	}
	if headers := cfg.ProxyHeaders(); len(headers) > 0 && !slices.Equal(s.TrustedProxy.Headers, headers) {
		s.TrustedProxy.Headers, changed = headers, true
	}
	if s.Meta.AppName != "Reel" {
		s.Meta.AppName, changed = "Reel", true
	}
	if !changed {
		return nil
	}
	return app.Save(s)
}
