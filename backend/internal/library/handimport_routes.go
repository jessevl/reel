// @file handimport_routes.go
// @description The admin routes of Import files: start a scan of a folder and follow it, adopt the files chosen and
// follow that, a small folder browser for "Choose folder…" (subfolders only, starting at the library roots' parent
// folders and the downloads folder), and the search behind "Which title is this?" (the library and TMDB, one kind).
// Used by: routes.go (Register).
package library

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/outside"
	"reel/internal/parse"
	"reel/internal/store"
	"reel/internal/tmdb"
)

func (s *Service) registerHandImport(g *router.RouterGroup[*core.RequestEvent]) {
	admin := func(h func(*core.RequestEvent) error) func(*core.RequestEvent) error {
		return func(e *core.RequestEvent) error {
			if !e.Auth.GetBool("admin") {
				return apierr.Forbidden(e, "Only an admin can import files.")
			}
			return h(e)
		}
	}
	g.POST("/import-files/scan", admin(s.handScanRoute))
	g.GET("/import-files/scan/{id}", admin(s.handJobRoute("scan")))
	g.POST("/import-files/adopt", admin(s.handAdoptRoute))
	g.GET("/import-files/adopt/{id}", admin(s.handJobRoute("adopt")))
	g.GET("/import-files/last", admin(s.handLastRoute))
	g.GET("/import-files/dirs", admin(s.handDirsRoute))
	g.GET("/import-files/search", admin(s.handSearchRoute))
}

func (s *Service) handScanRoute(e *core.RequestEvent) error {
	var body struct {
		Path string `json:"path"`
	}
	if err := readJSON(e, &body); err != nil {
		return err
	}
	j, err := s.StartHandScan(body.Path)
	if err != nil {
		return Fail(e, err)
	}
	return e.JSON(http.StatusAccepted, j)
}

func (s *Service) handJobRoute(kind string) func(*core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		j, ok := s.HandJob(e.Request.PathValue("id"))
		if !ok || j.Kind != kind {
			return apierr.NotFound(e, "That scan is gone. Look again.")
		}
		return e.JSON(http.StatusOK, j)
	}
}

// handLastRoute answers with the last scan and the last adoption after it (either may be null), from the database
// after a restart.
func (s *Service) handLastRoute(e *core.RequestEvent) error {
	scan, adopt := s.HandLast()
	return e.JSON(http.StatusOK, map[string]any{"scan": scan, "adopt": adopt})
}

func (s *Service) handAdoptRoute(e *core.RequestEvent) error {
	var body struct {
		Items []AdoptItem `json:"items"`
		Mode  string      `json:"mode"`
	}
	if err := readJSON(e, &body); err != nil {
		return err
	}
	if body.Mode == "" {
		body.Mode = "link"
	}
	j, err := s.StartAdopt(body.Items, body.Mode, e.Auth.Id)
	if err != nil {
		return Fail(e, err)
	}
	return e.JSON(http.StatusAccepted, j)
}

// HandDir is a folder in the folder browser.
type HandDir struct {
	Name string `json:"name"`
	Path string `json:"path"`
	// Library marks a library root or a folder inside one: it cannot be imported from.
	Library bool `json:"library"`
}

// HandPlace is a starting point of the folder browser.
type HandPlace struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

// handPlaces are where the folder browser starts: the folders the library roots sit in, and the downloads folder.
func (s *Service) handPlaces(ctx context.Context) []HandPlace {
	out := []HandPlace{}
	seen := map[string]bool{}
	add := func(label, p string) {
		p = filepath.Clean(p)
		if p == "" || seen[p] || !filepath.IsAbs(p) {
			return
		}
		if info, err := os.Stat(p); err != nil || !info.IsDir() {
			return
		}
		seen[p] = true
		out = append(out, HandPlace{Label: label, Path: p})
	}
	if sab, err := s.Clients.SAB(); err == nil {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		dir, err := sab.CompleteDir(ctx)
		cancel()
		if err == nil {
			from, to := s.Settings.String("sabnzbd.path_from"), s.Settings.String("sabnzbd.path_to")
			if from != "" && strings.HasPrefix(dir, from) {
				dir = to + strings.TrimPrefix(dir, from)
			}
			add("Downloads", dir)
		}
	}
	for _, kind := range []string{"series", "film"} {
		parent := filepath.Dir(s.Root(kind))
		add(filepath.Base(parent), parent)
	}
	return out
}

func (s *Service) handDirsRoute(e *core.RequestEvent) error {
	places := s.handPlaces(e.Request.Context())
	p := strings.TrimSpace(e.Request.URL.Query().Get("path"))
	if p == "" {
		if len(places) == 0 {
			p = "/"
		} else {
			p = places[0].Path
		}
	}
	if !filepath.IsAbs(p) {
		return apierr.BadRequest(e, "Give the folder's full path, starting with /.")
	}
	p = filepath.Clean(p)
	entries, err := os.ReadDir(p)
	if err != nil {
		return apierr.BadRequest(e, "Reel cannot read "+p+".")
	}
	dirs := []HandDir{}
	for _, d := range entries {
		name := d.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "@") {
			continue
		}
		full := filepath.Join(p, name)
		if !d.IsDir() {
			if d.Type()&os.ModeSymlink == 0 {
				continue
			}
			if info, err := os.Stat(full); err != nil || !info.IsDir() {
				continue
			}
		}
		dirs = append(dirs, HandDir{Name: name, Path: full, Library: s.inLibrary(full)})
		if len(dirs) == 1000 {
			break
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name) })
	parent := filepath.Dir(p)
	if parent == p {
		parent = ""
	}
	return e.JSON(http.StatusOK, map[string]any{"path": p, "parent": parent, "library": s.inLibrary(p), "dirs": dirs, "places": places})
}

// HandSearch finds titles of one kind for "Which title is this?": the library's first, then TMDB's.
func (s *Service) HandSearch(ctx context.Context, kind, q string) ([]HandCandidate, error) {
	out := []HandCandidate{}
	q = strings.TrimSpace(q)
	if q == "" || (kind != "series" && kind != "film") {
		return out, nil
	}
	pr := parse.Parse(q)
	title, year := pr.Title, pr.Year
	if title == "" {
		title = q
	}
	var lib []store.Title
	_ = s.App.DB().Select("*").From("titles").
		Where(dbx.HashExp{"kind": kind, "match": "matched"}).
		AndWhere(dbx.NewExp("(title LIKE {:q} OR original_title LIKE {:q})", dbx.Params{"q": "%" + strings.ReplaceAll(strings.ReplaceAll(title, "%", ""), "_", "") + "%"})).
		OrderBy("sort_title").Limit(6).All(&lib)
	seen := map[int]bool{}
	for _, t := range lib {
		out = append(out, candidateOf(t))
		seen[t.TMDBID] = true
	}
	c, err := s.Clients.TMDB()
	if err != nil {
		if len(out) > 0 {
			return out, nil
		}
		return out, err
	}
	var page tmdb.Page
	if kind == "film" {
		page, err = c.SearchMovie(ctx, title, year)
	} else {
		page, err = c.SearchTV(ctx, title, year)
	}
	if err != nil {
		return out, err
	}
	m := &handMatcher{s: s}
	for _, r := range page.Results {
		if seen[r.ID] {
			continue
		}
		out = append(out, m.fromResult(r, kind))
		if len(out) >= 12 {
			break
		}
	}
	return out, nil
}

func (s *Service) handSearchRoute(e *core.RequestEvent) error {
	q := e.Request.URL.Query()
	kind := q.Get("kind")
	if kind != "series" && kind != "film" {
		return apierr.BadRequest(e, "kind must be series or film")
	}
	list, err := s.HandSearch(e.Request.Context(), kind, q.Get("q"))
	if err != nil && len(list) == 0 {
		if outside.IsNotSetUp(err) {
			return Fail(e, err)
		}
		return apierr.Write(e, http.StatusBadGateway, "TMDB did not answer. Try again in a moment.")
	}
	return e.JSON(http.StatusOK, map[string]any{"candidates": list})
}
