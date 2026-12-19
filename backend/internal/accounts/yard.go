// @file yard.go
// @description Reel's accounts contract from Frameer's Go kit `accounts`: the owner hook and the owner's superuser mirror (standalone), and under Yard the database admin, fixed at dbadmin@reel.yard.local, and the managed start that leaves it the only superuser.
// Used by: internal/server (RegisterHooks, ManagedStart, EnsureOwnerSuperuser, FindOwner), internal/suite (DBAdminEmail for the kit's dbadmin push routes), env.go (REEL_RESET_ADMIN_PASSWORD under Yard).
package accounts

import (
	"log/slog"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	kitaccounts "github.com/jessevl/frameer/go/accounts"
)

// DBAdminEmail is the superuser's fixed e-mail address under Yard. It never changes.
const DBAdminEmail = "dbadmin@reel.yard.local"

// ErrDBAdminPassword is a password that is too short or too long for PocketBase.
var ErrDBAdminPassword = kitaccounts.ErrDBAdminPassword

// RegisterHooks binds the owner hooks: the first account is the owner (never a person Yard pushed) and, standalone,
// every save of the owner mirrors it into the superuser. Managed by Yard nothing mirrors.
func RegisterHooks(app core.App, managed bool) { kitaccounts.RegisterHooks(app, managed) }

// FindOwner returns the owner, or an error when the server has none yet.
func FindOwner(app core.App) (*core.Record, error) { return kitaccounts.FindOwner(app) }

// EnsureOwnerSuperuser creates the owner's superuser at start when none has the owner's e-mail; it never changes one.
func EnsureOwnerSuperuser(app core.App, log *slog.Logger) error {
	return kitaccounts.EnsureOwnerSuperuser(app, log)
}

// SetDBAdmin creates the database admin, or sets its password (which ends its sessions), and returns its e-mail.
func SetDBAdmin(app core.App, password string) (string, error) {
	return kitaccounts.SetDBAdmin(app, DBAdminEmail, password)
}

// ManagedStart runs at every managed start, before the server answers: only the database admin stays a superuser,
// and the users collection signs in with neither OTP nor OAuth2.
func ManagedStart(app core.App, log *slog.Logger) error {
	return kitaccounts.ManagedStart(app, DBAdminEmail, log)
}
