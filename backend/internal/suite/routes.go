// @file routes.go
// @description The suite account routes from Frameer's Go kit (`suite.RegisterAccountRoutes`) bound to Reel: GET /api/suite/info (public) and POST /api/suite/signin (public, rate limited with password sign-in), and Yard's push routes (push key; Yard's proxy refuses them on public names) GET /api/suite/roles, GET /api/suite/people, PUT and DELETE /api/suite/people/{sub}, GET, PUT and DELETE /api/suite/dbadmin (the database admin), GET and PUT /api/suite/config (the gate's public names). Standalone, all but info answer 404. The app switcher list (GET /api/suite/apps) stays in internal/server.
// Used by: internal/server (Setup). Contract: docs/api/README.md, "Suite accounts".
//
// The people Yard pushes are the kit's `suite.People`: upsert by `sub` (also used by sign-in, so a missed push heals),
// list and delete. A person gets Reel's normal account, linked by `users.yardSub`; an admin and the owner get
// `users.admin`; disabling ends sessions and keeps the data. Reel hands nothing to the owner on removal: the library
// (titles, lists, problems) is shared and stays, and the person's own rows (progress, watchlist, dismissed titles,
// preferences) go with the account, so data=keep and data=delete are the same here. A person's
// signed stream links and TV playback stop as soon as their access ends (disabled or removed: Managed.AccessChanged).
package suite

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	kitsuite "github.com/jessevl/frameer/go/suite"

	"reel/internal/accounts"
)

// Roles are the descriptions Yard shows in its access matrix (80 characters at most each).
var Roles = map[string]string{
	"admin":  "Settings: services, indexers, downloads, library and TVs",
	"member": "Watches, adds and follows titles; own history and watchlist",
}

// RegisterRoutes binds the account routes (m is nil when standalone: info says so, the rest answer as if absent).
func RegisterRoutes(r *router.Router[*core.RequestEvent], m *Managed) {
	kitsuite.RegisterAccountRoutes(r, m, kitsuite.AccountRoutes{
		People:       &kitsuite.People{Name: "Reel", OwnerIsAdmin: true, AccessChanged: m.AccessChanged},
		Roles:        Roles,
		DBAdminEmail: accounts.DBAdminEmail,
	})
}
