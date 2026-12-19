// @file routes.go
// @description The /v1 subtitle routes: the missing list for Activity, the sites and their state, searching (all,
// or one file), a file's candidates for a language, using one, and saving a timing fix for everyone. Anyone in the
// household may use them (fixing a subtitle is not a setting).
// Used by: internal/server (Register on the /v1 group).
package subtitles

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/opensubs"
	"reel/internal/outside"
	"reel/internal/store"
	"reel/internal/subsites"
	"reel/internal/subtext"
)

// Register adds the routes.
func (s *Service) Register(g *router.RouterGroup[*core.RequestEvent]) {
	g.GET("/subtitles/missing", s.getMissing)
	g.GET("/subtitles/sites", s.getSites)
	g.POST("/subtitles/search", s.postSearch)
	g.GET("/files/{id}/subtitles/candidates", s.getCandidates)
	g.POST("/files/{id}/subtitles/use", s.postUse)
	g.POST("/files/{id}/subtitles/search", s.postFileSearch)
	g.POST("/files/{id}/subtitles/{sub}/timing", s.postTiming)
}

func readJSON(e *core.RequestEvent, v any) error {
	if e.Request.ContentLength == 0 {
		return nil
	}
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 1<<20)).Decode(v); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	return nil
}

// fail turns an error into the sentence a person sees.
func fail(e *core.RequestEvent, err error) error {
	var se *subsites.Error
	switch {
	case errors.Is(err, store.ErrNotFound):
		return apierr.NotFound(e, "That file is not in the library anymore.")
	case errors.Is(err, ErrNoSite):
		return apierr.Write(e, http.StatusConflict, ErrNoSite.Error())
	case outside.IsNotSetUp(err):
		return apierr.Write(e, http.StatusConflict, err.Error())
	case errors.Is(err, opensubs.ErrQuota):
		return apierr.Write(e, http.StatusTooManyRequests, "OpenSubtitles' daily download limit is reached. Try again tomorrow, or choose a subtitle from another site.")
	case errors.Is(err, opensubs.ErrAuth):
		return apierr.BadRequest(e, "OpenSubtitles refused the key or account. Check them in Settings › Subtitles.")
	case errors.Is(err, ErrInsideFile), errors.Is(err, ErrNoTrack):
		return apierr.BadRequest(e, err.Error())
	case errors.Is(err, subtext.ErrBadFix):
		return apierr.BadRequest(e, "That timing change is out of range: at most 10 minutes either way, frame rates from 1 to 120.")
	case errors.Is(err, subtext.ErrArchive), errors.Is(err, subtext.ErrNotSubtitle), errors.Is(err, subtext.ErrTooBig):
		return apierr.Write(e, http.StatusBadGateway, "The site sent something that is not a subtitle Reel can use. Choose another one.")
	case errors.As(err, &se):
		return apierr.Write(e, http.StatusBadGateway, "The subtitle site did not answer. Try again later, or choose one from another site.")
	}
	return apierr.Internal(e, err)
}

func (s *Service) getMissing(e *core.RequestEvent) error {
	filter := e.Request.URL.Query().Get("filter")
	switch filter {
	case "", "missing", "below", "problems":
	default:
		return apierr.BadRequest(e, "filter is missing, below or problems")
	}
	m, err := s.MissingList(filter)
	if err != nil {
		return apierr.Internal(e, err)
	}
	return e.JSON(http.StatusOK, m)
}

func (s *Service) getSites(e *core.RequestEvent) error {
	return e.JSON(http.StatusOK, map[string]any{"sites": s.Sites()})
}

func (s *Service) postSearch(e *core.RequestEvent) error {
	var body struct {
		FileID string `json:"file_id"`
	}
	if err := readJSON(e, &body); err != nil {
		return err
	}
	if body.FileID != "" {
		res, err := s.SearchFile(e.Request.Context(), body.FileID, false)
		if err != nil {
			return fail(e, err)
		}
		return e.JSON(http.StatusOK, res)
	}
	n, started := s.SearchAll()
	return e.JSON(http.StatusOK, map[string]any{"started": started, "files": n, "searching": s.Searching()})
}

// postFileSearch is the older "Look for subtitles" on a file: it answers the languages it added.
func (s *Service) postFileSearch(e *core.RequestEvent) error {
	res, err := s.SearchFile(e.Request.Context(), e.Request.PathValue("id"), false)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"added": append(res.Added, res.Replaced...)})
}

// Choice is a candidate as the chooser shows it.
type Choice struct {
	Scored
	SiteName string `json:"site_name"`
}

func (s *Service) getCandidates(e *core.RequestEvent) error {
	lang := strings.ToLower(strings.TrimSpace(e.Request.URL.Query().Get("lang")))
	if lang == "" {
		if l := s.Settings.Strings("subtitles.languages", []string{"en"}); len(l) > 0 {
			lang = l[0]
		}
	}
	fc, list, answered, problems, err := s.Candidates(e.Request.Context(), e.Request.PathValue("id"), lang)
	if err != nil {
		return fail(e, err)
	}
	out := make([]Choice, 0, len(list))
	for _, c := range list {
		out = append(out, Choice{Scored: c, SiteName: siteName(c.Site)})
	}
	if problems == nil {
		problems = []SiteProblem{}
	}
	var current *Row
	if rows, err := s.rows(fc.file.ID); err == nil {
		for i := range rows {
			if rows[i].Lang == lang {
				current = &rows[i]
			}
		}
	}
	return e.JSON(http.StatusOK, map[string]any{
		"file_id": fc.file.ID, "lang": lang, "label": fc.label(), "kind": fc.kind(), "title_id": fc.title.ID,
		"pass_mark": s.passMark(fc.kind()), "sites": answered, "problems": problems, "candidates": out, "current": current,
	})
}

func (s *Service) postUse(e *core.RequestEvent) error {
	var body struct {
		Site string `json:"site"`
		ID   string `json:"id"`
		Lang string `json:"lang"`
	}
	if err := readJSON(e, &body); err != nil {
		return err
	}
	if body.Site == "" || body.ID == "" || body.Lang == "" {
		return apierr.BadRequest(e, "site, id and lang are needed")
	}
	row, err := s.Use(e.Request.Context(), e.Request.PathValue("id"), body.Site, body.ID, strings.ToLower(body.Lang))
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, row)
}

func (s *Service) postTiming(e *core.RequestEvent) error {
	var body Timing
	if err := readJSON(e, &body); err != nil {
		return err
	}
	if body.Scope != "" && body.Scope != "everyone" {
		return apierr.BadRequest(e, "Only a fix for everyone is saved; a fix only while you watch stays in the player.")
	}
	path, err := s.FixTiming(e.Request.PathValue("id"), e.Request.PathValue("sub"), body)
	if err != nil {
		return fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"ok": true, "track": e.Request.PathValue("sub"), "name": baseName(path)})
}
