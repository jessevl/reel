// @file people.go
// @description The household's accounts: GET /v1/me (who is signed in, with their player preferences), and for admins the list of people, adding one, making someone an admin, resetting a password and removing an account. Everyone has the same rights in the library; admin only means Settings.
// Used by: internal/server.
//
// The owner (Yard's first account) cannot be removed or lose admin here; Yard resets its password. A person's own
// progress, watchlist and dismissed titles go with their account (cascade).
package people

import (
	"encoding/json"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/accounts"
	"reel/internal/settings"
)

// Routes holds what the handlers need.
type Routes struct {
	Settings *settings.Service
	// Managed: Yard holds names, e-mails, roles and passwords; adding and removing people happens there.
	Managed bool
	YardURL string
}

func (r *Routes) managedRefusal(e *core.RequestEvent) error {
	return apierr.Forbidden(e, "People are managed in Yard. Change this at "+r.YardURL+"/people.")
}

// Register adds the routes.
func (r *Routes) Register(g *router.RouterGroup[*core.RequestEvent]) {
	g.GET("/me", r.me)
	g.PATCH("/me", r.patchMe)
	g.PUT("/me/password", r.password)
	g.GET("/people", r.admin(r.list))
	g.POST("/people", r.admin(r.create))
	g.PATCH("/people/{id}", r.admin(r.patch))
	g.DELETE("/people/{id}", r.admin(r.remove))
}

func (r *Routes) admin(h func(*core.RequestEvent) error) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		if !e.Auth.GetBool("admin") {
			return apierr.Forbidden(e, "Only an admin can manage the household's accounts.")
		}
		return h(e)
	}
}

// Person is an account as the app shows it.
type Person struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Admin     bool   `json:"admin"`
	Owner     bool   `json:"owner"`
	LastLogin string `json:"last_login_at"`
}

func personOf(u *core.Record) Person {
	return Person{ID: u.Id, Name: u.GetString("name"), Email: u.Email(), Admin: u.GetBool("admin"), Owner: u.GetBool("owner"), LastLogin: u.GetString("last_login_at")}
}

// userKeys are the preferences a person may store in their own scope.
var userKeys = []string{"player.audio_lang", "player.subtitle_lang", "player.subtitles", "player.autoplay_next", "player.skip_intro"}

func (r *Routes) me(e *core.RequestEvent) error {
	prefs := map[string]any{}
	all := r.Settings.All(settings.UserScope(e.Auth.Id))
	for _, k := range userKeys {
		if v, ok := all[k]; ok {
			prefs[k] = v
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"person": personOf(e.Auth), "preferences": prefs})
}

func (r *Routes) patchMe(e *core.RequestEvent) error {
	var b struct {
		Name        *string        `json:"name"`
		Preferences map[string]any `json:"preferences"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 32<<10)).Decode(&b); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	if b.Name != nil && r.Managed {
		return apierr.Forbidden(e, "Your name is managed in Yard. Change it at "+r.YardURL+"/account.")
	}
	if b.Name != nil {
		u, err := e.App.FindRecordById("users", e.Auth.Id)
		if err != nil {
			return apierr.NotFound(e, "Not found")
		}
		u.Set("name", strings.TrimSpace(*b.Name))
		if err := e.App.Save(u); err != nil {
			return apierr.Internal(e, err)
		}
		e.Auth = u
	}
	if len(b.Preferences) > 0 {
		allowed := map[string]bool{}
		for _, k := range userKeys {
			allowed[k] = true
		}
		for k := range b.Preferences {
			if !allowed[k] {
				return apierr.BadRequest(e, "Unknown preference: "+k)
			}
		}
		if err := r.Settings.Update(b.Preferences, settings.UserScope(e.Auth.Id)); err != nil {
			return apierr.BadRequest(e, err.Error())
		}
	}
	return r.me(e)
}

func (r *Routes) password(e *core.RequestEvent) error {
	// Under Yard nobody has a password sign-in, the owner included.
	if r.Managed {
		return apierr.Forbidden(e, "Your password is managed in Yard. Change it at "+r.YardURL+"/account.")
	}
	var b struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 8<<10)).Decode(&b); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	if !accounts.ValidPassword(b.New) {
		return apierr.BadRequest(e, "The new password must be 8 characters to 72 bytes.")
	}
	u, err := e.App.FindRecordById("users", e.Auth.Id)
	if err != nil {
		return apierr.NotFound(e, "Not found")
	}
	if !u.ValidatePassword(b.Current) {
		// 400, not 401: the app reads a 401 as "signed out".
		return apierr.BadRequest(e, "The current password is not right.")
	}
	accounts.SetPassword(u, b.New)
	if err := e.App.Save(u); err != nil {
		return apierr.Internal(e, err)
	}
	token, err := u.NewAuthToken()
	if err != nil {
		return apierr.Internal(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"ok": true, "token": token})
}

func (r *Routes) list(e *core.RequestEvent) error {
	users, err := e.App.FindAllRecords("users")
	if err != nil {
		return apierr.Internal(e, err)
	}
	out := make([]Person, 0, len(users))
	for _, u := range users {
		out = append(out, personOf(u))
	}
	return e.JSON(http.StatusOK, map[string]any{"people": out})
}

func (r *Routes) create(e *core.RequestEvent) error {
	if r.Managed {
		return r.managedRefusal(e)
	}
	var b struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Admin    bool   `json:"admin"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 8<<10)).Decode(&b); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	email := strings.ToLower(strings.TrimSpace(b.Email))
	if email == "" || !strings.Contains(email, "@") {
		return apierr.BadRequest(e, "An e-mail address is needed to sign in.")
	}
	if !accounts.ValidPassword(b.Password) {
		return apierr.BadRequest(e, "The password must be 8 characters to 72 bytes.")
	}
	if existing, _ := e.App.FindAuthRecordByEmail("users", email); existing != nil {
		return apierr.BadRequest(e, "Someone already uses this e-mail address.")
	}
	col, err := e.App.FindCollectionByNameOrId("users")
	if err != nil {
		return apierr.Internal(e, err)
	}
	u := core.NewRecord(col)
	u.SetEmail(email)
	u.SetVerified(true)
	u.Set("name", strings.TrimSpace(b.Name))
	u.Set("admin", b.Admin)
	accounts.SetPassword(u, b.Password)
	if err := e.App.Save(u); err != nil {
		return apierr.BadRequest(e, "The account could not be made: "+err.Error())
	}
	return e.JSON(http.StatusCreated, personOf(u))
}

func (r *Routes) patch(e *core.RequestEvent) error {
	if r.Managed {
		return r.managedRefusal(e)
	}
	u, err := e.App.FindRecordById("users", e.Request.PathValue("id"))
	if err != nil {
		return apierr.NotFound(e, "Not found")
	}
	var b struct {
		Name     *string `json:"name"`
		Email    *string `json:"email"`
		Admin    *bool   `json:"admin"`
		Password *string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 8<<10)).Decode(&b); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	if b.Name != nil {
		u.Set("name", strings.TrimSpace(*b.Name))
	}
	if b.Email != nil {
		email := strings.ToLower(strings.TrimSpace(*b.Email))
		if email == "" || !strings.Contains(email, "@") {
			return apierr.BadRequest(e, "An e-mail address is needed to sign in.")
		}
		if other, _ := e.App.FindAuthRecordByEmail("users", email); other != nil && other.Id != u.Id {
			return apierr.BadRequest(e, "Someone already uses this e-mail address.")
		}
		u.SetEmail(email)
	}
	if b.Admin != nil {
		if u.GetBool("owner") && !*b.Admin {
			return apierr.BadRequest(e, "The owner stays an admin.")
		}
		u.Set("admin", *b.Admin)
	}
	if b.Password != nil {
		if u.GetBool("owner") && u.Id != e.Auth.Id {
			return apierr.BadRequest(e, "The owner's password is reset in Yard.")
		}
		if !accounts.ValidPassword(*b.Password) {
			return apierr.BadRequest(e, "The password must be 8 characters to 72 bytes.")
		}
		accounts.SetPassword(u, *b.Password)
	}
	if err := e.App.Save(u); err != nil {
		return apierr.Internal(e, err)
	}
	return e.JSON(http.StatusOK, personOf(u))
}

func (r *Routes) remove(e *core.RequestEvent) error {
	if r.Managed {
		return r.managedRefusal(e)
	}
	u, err := e.App.FindRecordById("users", e.Request.PathValue("id"))
	if err != nil {
		return apierr.NotFound(e, "Not found")
	}
	if u.GetBool("owner") {
		return apierr.BadRequest(e, "The owner's account cannot be removed.")
	}
	if u.Id == e.Auth.Id {
		return apierr.BadRequest(e, "You cannot remove your own account.")
	}
	if err := e.App.Delete(u); err != nil {
		return apierr.Internal(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}
