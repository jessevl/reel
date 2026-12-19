// @file env.go
// @description Start-time account work from the environment: REEL_ADMIN_* creates the owner on an empty server, REEL_RESET_ADMIN_* sets a password; plus the default "Feeds" folder every first account gets.
// Used by: internal/server (OnServe, after the import), internal/setup.
package accounts

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"reel/internal/config"
)

// Password limits: the users collection's own rule, and bcrypt's 72 bytes (it ignores the rest).
const (
	MinPasswordChars = 8
	MaxPasswordBytes = 72
)

// ValidPassword reports whether a password is 8 characters to 72 bytes.
func ValidPassword(p string) bool {
	return utf8.RuneCountInString(p) >= MinPasswordChars && len(p) <= MaxPasswordBytes
}

// SetPassword sets a password that ValidPassword accepted. PocketBase's own field check stops at 71 characters, one
// short of bcrypt's 72 bytes the contract allows, so the hash is made now and the plain value dropped, as
// PocketBase does for random passwords. The token key is refreshed, which ends the account's sessions.
func SetPassword(user *core.Record, plain string) {
	user.SetPassword(plain)
	user.RefreshTokenKey()
	if raw, ok := user.GetRaw(core.FieldNamePassword).(*core.PasswordFieldValue); ok {
		raw.Plain = ""
	}
}

// CreateOwnerFromEnv creates the owner when REEL_ADMIN_EMAIL and
// REEL_ADMIN_PASSWORD are both set, the database has no users and no setup token is set (under Yard the claim
// creates the owner). In development the same happens with a development account. The mirror hook creates the
// superuser. On a database with users it does nothing.
func CreateOwnerFromEnv(app core.App, cfg config.Config, log *slog.Logger) error {
	email, password := cfg.AdminEmail, cfg.AdminPassword
	if cfg.Dev && (email == "" || password == "") {
		email, password = config.DevAdminEmail, config.DevAdminPassword
	}
	var one int
	if app.DB().NewQuery(`SELECT 1 FROM users LIMIT 1`).Row(&one) == nil {
		return nil
	}
	if cfg.SetupToken != "" {
		if cfg.AdminEmail != "" || cfg.AdminPassword != "" {
			log.Info("REEL_ADMIN_EMAIL and REEL_ADMIN_PASSWORD are ignored: REEL_SETUP_TOKEN is set, so Yard's setup creates the owner")
		}
		return nil
	}
	if email == "" || password == "" {
		log.Warn("this server has no users: set REEL_ADMIN_EMAIL and REEL_ADMIN_PASSWORD (or REEL_SETUP_TOKEN under Yard) and restart")
		return nil
	}
	if !ValidPassword(password) {
		return fmt.Errorf("REEL_ADMIN_PASSWORD must be %d characters to %d bytes", MinPasswordChars, MaxPasswordBytes)
	}
	col, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users collection: %w", err)
	}
	return app.RunInTransaction(func(tx core.App) error {
		user := core.NewRecord(col)
		user.SetEmail(email)
		SetPassword(user, password)
		user.SetVerified(true)
		name, _, _ := strings.Cut(email, "@")
		user.Set("name", name)
		user.Set("admin", true)
		if err := tx.Save(user); err != nil {
			return fmt.Errorf("create owner %s: %w", email, err)
		}
		log.Info("Created the owner", "email", email)
		return nil
	})
}

// ResetPassword sets the password of the user REEL_RESET_ADMIN_EMAIL names, or of the owner, when
// REEL_RESET_ADMIN_PASSWORD is set. The save ends the account's sessions and the mirror hook moves the
// superuser. Managed by Yard it sets the password of the database admin instead (creating that superuser)
// and nobody's app password. An open setup claim of that user counts as spent. It works with or without a setup token. The password
// is never logged.
func ResetPassword(app core.App, cfg config.Config, log *slog.Logger, managed bool) error {
	if cfg.ResetAdminPassword == "" {
		return nil
	}
	if !ValidPassword(cfg.ResetAdminPassword) {
		log.Error("REEL_RESET_ADMIN_PASSWORD must be 8 characters to 72 bytes; no password was changed")
		return nil
	}
	if managed {
		email, err := SetDBAdmin(app, cfg.ResetAdminPassword)
		if errors.Is(err, ErrDBAdminPassword) {
			log.Error("REEL_RESET_ADMIN_PASSWORD must be 8 characters to 71 bytes for the database admin; no password was changed")
			return nil
		} else if err != nil {
			return fmt.Errorf("reset database admin password: %w", err)
		}
		log.Warn(fmt.Sprintf("REEL_RESET_ADMIN_PASSWORD set the password of the database admin %s; remove it from the environment now", email))
		return nil
	}
	var user *core.Record
	var err error
	if cfg.ResetAdminEmail != "" {
		user, err = app.FindAuthRecordByEmail("users", cfg.ResetAdminEmail)
		if err != nil {
			log.Error("REEL_RESET_ADMIN_PASSWORD changed nothing: no user has the e-mail of REEL_RESET_ADMIN_EMAIL", "email", cfg.ResetAdminEmail)
			return nil
		}
	} else if user, err = FindOwner(app); err != nil {
		log.Error("REEL_RESET_ADMIN_PASSWORD changed nothing: this server has no owner yet")
		return nil
	}
	SetPassword(user, cfg.ResetAdminPassword)
	if err := app.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(user); err != nil {
			return fmt.Errorf("save password: %w", err)
		}
		_, err := tx.DB().NewQuery(`UPDATE setup_claims SET used_at = {:t} WHERE user_id = {:u} AND used_at IS NULL`).
			Bind(dbx.Params{"t": time.Now().UnixMilli(), "u": user.Id}).Execute()
		return err
	}); err != nil {
		return fmt.Errorf("reset password of %s: %w", user.Email(), err)
	}
	log.Warn(fmt.Sprintf("REEL_RESET_ADMIN_PASSWORD set the password of %s; remove it from the environment now", user.Email()))
	return nil
}
