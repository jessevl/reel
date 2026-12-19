// @file check.go
// @description A cheap check of the API key alone (GET /infos/formats), for the health checks: no login, no download
// counted. A refused key is ErrAuth.
// Used by: internal/server (healthchecks.go).
package opensubs

import (
	"context"
	"net/http"
)

// CheckKey asks the API for its subtitle formats with the key; it answers ErrAuth when the key is refused.
func (c *Client) CheckKey(ctx context.Context) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	status, b, err := c.call(ctx, http.MethodGet, c.baseURL()+"/infos/formats", "", nil, "check")
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return statusErr(status, b, "check")
	}
	return nil
}
