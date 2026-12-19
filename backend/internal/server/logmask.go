// @file logmask.go
// @description Reel's token routes for the kit's request-log mask (frameer/go/logmask): the setup claim link's API routes and its page, whose last path segment is the secret. The log keeps each request's URL in `_logs` for days, and the claim link is a capability (only its hash is stored), so the log must not hold it either.
// Used by: server.Setup.
package server

import "github.com/jessevl/frameer/go/logmask"

var logMask = logmask.New("api/claim", "claim")

// MaskTokens is the log mask, for tests.
func MaskTokens(s string) string { return logMask.Mask(s) }
