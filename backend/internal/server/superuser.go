// @file superuser.go
// @description PocketBase's superuser only works from the home network and the tailnet: every successful superuser sign-in (password, OTP, refresh, OAuth2) and every superuser OTP request from a public address is refused.
// Used by: server.Setup. The same rule is in every suite app; the request-wide half (tokens, /_/) is in middleware.go.
//
// Reel itself never uses superuser auth over HTTP: the browser signs in as a user and jobs use app methods.
package server

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	kitmw "github.com/jessevl/frameer/go/middleware"
	"github.com/jessevl/frameer/go/netaddr"

	"reel/internal/suite"
)

func bindSuperuserHomeOnly(app core.App, managed *suite.Managed) {
	app.OnRecordAuthRequest(core.CollectionNameSuperusers).BindFunc(func(e *core.RecordAuthRequestEvent) error {
		if managed.PublicHost(e.App, e.Request) {
			return e.NotFoundError("", nil)
		}
		if !netaddr.IsPrivate(e.RealIP()) {
			return e.ForbiddenError(kitmw.AdminHomeOnly, nil)
		}
		return e.Next()
	})
	app.OnRecordRequestOTPRequest(core.CollectionNameSuperusers).BindFunc(func(e *core.RecordCreateOTPRequestEvent) error {
		if managed.PublicHost(e.App, e.Request) {
			return e.NotFoundError("", nil)
		}
		if !netaddr.IsPrivate(e.RealIP()) {
			return e.ForbiddenError(kitmw.AdminHomeOnly, nil)
		}
		return e.Next()
	})
}
