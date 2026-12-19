// @file managed.go
// @description Managed mode in Reel: Frameer's Go kit `suite` (managed mode, the push key, Yard's id token, sign-in, the hooks and the Yard gate) bound to Reel's client id, name and REEL_YARD_URL and REEL_SUITE_SECRET.
// Used by: internal/server (routes, hooks, superuser refusal), routes.go. Contract: docs/api/README.md, "Suite accounts".
package suite

import (
	"log/slog"

	kitsuite "github.com/jessevl/frameer/go/suite"

	"reel/internal/config"
)

// ClientID is Reel's id in Yard: the `aud` of its tokens and the `client_id` of its sign-in.
const ClientID = "reel"

// Managed is the managed-mode state. A nil *Managed is a standalone Reel. Its OnAccess stops a person's signed
// stream links and TV playback when their access ends.
type Managed = kitsuite.Managed

// New returns the managed state, or nil for a standalone Reel. One variable alone, or a secret that is not 64 hex
// characters, is logged once (never the secret) and leaves Reel standalone.
func New(cfg config.Config, log *slog.Logger) *Managed {
	return kitsuite.New(kitsuite.Options{ClientID: ClientID, Name: "Reel", EnvPrefix: "REEL"}, cfg.YardURL, cfg.SuiteSecret, log)
}
