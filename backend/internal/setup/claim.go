// @file claim.go
// @description Yard's setup claim (docs/api/README.md, "Public"), from Frameer's Go kit
// (claim.Single): with REEL_SETUP_TOKEN set, POST /api/setup/claim creates the first user (the owner) without a usable
// password and answers with a one-hour, single-use link; GET /api/claim/{secret} and POST /api/claim/{secret}/accept
// let the person open it and choose a password.
// Used by: internal/server (routes).
package setup

import (
	kitclaim "github.com/jessevl/frameer/go/claim"
	"github.com/jessevl/frameer/go/ratelimit"

	"reel/internal/accounts"
	"reel/internal/config"
)

// Contract constants (tests).
const (
	LinkTTL        = kitclaim.Lifetime
	WrongTokensMax = kitclaim.WrongTokensMax
)

// Service is the claim.
type Service = kitclaim.Single

// HashSecret is how a link's secret is stored (tests).
func HashSecret(secret string) string { return kitclaim.HashSecret(secret) }

// New returns the claim service. failures is the server's failed sign-in budget, which dead links count against.
func New(cfg config.Config, failures *ratelimit.AuthFailures) *Service {
	return kitclaim.NewSingle(kitclaim.SingleOptions{
		Token: cfg.SetupToken, Managed: cfg.Managed(), Failures: failures,
		ValidPassword: accounts.ValidPassword,
		SetPassword:   accounts.SetPassword,
	})
}
