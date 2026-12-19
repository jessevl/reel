// @file routes.go
// @description The /v1/tv routes: the paired TVs and what they play (everyone signed in), the remote control (play, pause, resume, seek, stop, subtitle, audio), and pairing (admins: find TVs on the network, start a pairing so the TV shows its code, finish it with the code, forget a TV). Rules: a TV's pairing keys are never in an answer; failures carry the sentence the service wrote (tv.Problem) with its status.
// Used by: the server (Register), the app's player ("Play on TV") and Settings › TVs.
package tv

import (
	"encoding/json"
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/airplay"
)

// Register adds the routes to the signed-in /v1 group.
func (s *Service) Register(g *router.RouterGroup[*core.RequestEvent]) {
	g.GET("/tv/devices", s.list)
	g.DELETE("/tv/devices/{id}", s.forget)
	g.POST("/tv/devices/{id}/play", s.playRoute)
	g.GET("/tv/devices/{id}/now", s.nowRoute)
	g.POST("/tv/devices/{id}/control", s.control)
	g.GET("/tv/find", s.findRoute)
	g.POST("/tv/pair", s.pairStart)
	g.POST("/tv/pair/{id}", s.pairFinish)
}

// deviceView is a paired TV as the app sees it.
type deviceView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Model   string `json:"model"`
	Address string `json:"address"`
	Now     *Now   `json:"now"` // what Reel plays on it, when it does
}

func fail(e *core.RequestEvent, err error) error {
	var p *Problem
	if errors.As(err, &p) {
		return apierr.Write(e, p.Status, p.Message)
	}
	return apierr.Internal(e, err)
}

func admin(e *core.RequestEvent) bool { return e.Auth.GetBool("admin") }

func decode(e *core.RequestEvent, v any) bool {
	return json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 16<<10)).Decode(v) == nil
}

func (s *Service) list(e *core.RequestEvent) error {
	out := []deviceView{}
	for _, d := range s.Devices() {
		v := deviceView{ID: d.ID, Name: d.Name, Model: d.Model, Address: d.Address}
		if now, ok := s.Now(d.ID); ok && (now.State == airplay.StateLoading || now.State == airplay.StatePlaying || now.State == airplay.StatePaused) {
			v.Now = &now
		}
		out = append(out, v)
	}
	return e.JSON(http.StatusOK, map[string]any{"devices": out})
}

func (s *Service) findRoute(e *core.RequestEvent) error {
	if !admin(e) {
		return apierr.Forbidden(e, "Only an admin can pair a TV.")
	}
	return e.JSON(http.StatusOK, map[string]any{"found": s.Discover(e.Request.Context(), Sweep(e.RealIP()))})
}

func (s *Service) pairStart(e *core.RequestEvent) error {
	if !admin(e) {
		return apierr.Forbidden(e, "Only an admin can pair a TV.")
	}
	var found airplay.Found
	if !decode(e, &found) {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	id, err := s.StartPairing(e.Request.Context(), found)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]string{"pairing_id": id})
}

func (s *Service) pairFinish(e *core.RequestEvent) error {
	if !admin(e) {
		return apierr.Forbidden(e, "Only an admin can pair a TV.")
	}
	var b struct {
		Code string `json:"code"`
	}
	if !decode(e, &b) || b.Code == "" {
		return apierr.BadRequest(e, "Give the code the TV shows.")
	}
	dev, err := s.FinishPairing(e.Request.PathValue("id"), b.Code)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, deviceView{ID: dev.ID, Name: dev.Name, Model: dev.Model, Address: dev.Address})
}

func (s *Service) forget(e *core.RequestEvent) error {
	if !admin(e) {
		return apierr.Forbidden(e, "Only an admin can remove a TV.")
	}
	if err := s.Forget(e.Request.PathValue("id")); err != nil {
		return fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}

func (s *Service) playRoute(e *core.RequestEvent) error {
	var req Request
	if !decode(e, &req) || req.FileID == "" {
		return apierr.BadRequest(e, "Say which file to play.")
	}
	scheme := e.Request.Header.Get("X-Forwarded-Proto")
	if scheme == "" {
		scheme = "http"
		if e.Request.TLS != nil {
			scheme = "https"
		}
	}
	base := Address(s.Settings.String("tv.reel_address"), scheme, e.Request.Host)
	now, err := s.Start(e.Request.Context(), e.Request.PathValue("id"), e.Auth.Id, e.Auth.GetString("name"), base, req)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, now)
}

func (s *Service) nowRoute(e *core.RequestEvent) error {
	now, ok := s.Now(e.Request.PathValue("id"))
	if !ok {
		return apierr.NotFound(e, "Nothing from Reel is playing on that TV.")
	}
	return e.JSON(http.StatusOK, now)
}

func (s *Service) control(e *core.RequestEvent) error {
	var c Control
	if !decode(e, &c) {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	now, err := s.Do(e.Request.Context(), e.Request.PathValue("id"), c)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, now)
}
