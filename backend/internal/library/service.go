// @file service.go
// @description The library: titles, seasons, episodes and files, kept in step with TMDB and with the folders on disk. Adding a title, following and unfollowing, refreshing metadata, removing; the scan, the import of finished downloads and the file work live beside it.
// Used by: internal/server (wiring and routes), internal/acquire (what is wanted, importing grabs), internal/play, internal/discover.
//
// Rules it holds:
//   - A title's identity is (kind, tmdb_id). A folder on disk that matches nothing is a title with match
//     "needs_match" and tmdb_id 0 until a person picks the right one; nothing on disk is renamed before that.
//   - Folders are relative to the library root of their kind (library.series_root, library.films_root), so a root
//     can move without rewriting rows. File paths are absolute.
//   - Following is per title, season and episode. Adding with "future" follows only what has not aired yet.
package library

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"reel/internal/images"
	"reel/internal/outside"
	"reel/internal/probe"
	"reel/internal/settings"
	"reel/internal/store"
)

// Service is the library.
type Service struct {
	App      core.App
	Settings *settings.Service
	Clients  *outside.Clients
	Images   *images.Cache
	Prober   *probe.Prober
	Log      *slog.Logger

	// OnAdded runs after a title was added and followed, so acquire can search for it. May be nil.
	OnAdded func(titleID string)
	// OnImported runs after a file was imported, so subtitles can be fetched. May be nil.
	OnImported func(fileID string)
	// OnReplaced runs after an imported file took the place of others (their rows are gone, the files moved aside),
	// so problems reported on the old files can close. May be nil.
	OnReplaced func(oldFileIDs []string, file store.File)

	scanMu sync.Mutex
	scan   ScanStatus

	hand handJobs // Import files by hand: its scans and adoptions
}

// New returns the library service.
func New(app core.App, svc *settings.Service, clients *outside.Clients, img *images.Cache, prober *probe.Prober) *Service {
	return &Service{App: app, Settings: svc, Clients: clients, Images: img, Prober: prober, Log: app.Logger()}
}

// ErrInvalid marks a request the library refuses; its message is safe to show.
var ErrInvalid = errors.New("invalid")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Root is the library root for a kind.
func (s *Service) Root(kind string) string {
	if kind == "film" {
		return filepath.Clean(s.Settings.String("library.films_root"))
	}
	return filepath.Clean(s.Settings.String("library.series_root"))
}

// TitleDir is a title's folder on disk.
func (s *Service) TitleDir(t store.Title) string { return filepath.Join(s.Root(t.Kind), t.Folder) }

// AddOptions say how a new title is followed.
type AddOptions struct {
	Following bool
	ProfileID string
	// Seasons is "all" (every episode), "future" (episodes not aired yet), "latest" (the last season and later) or
	// "none". Films ignore it.
	Seasons string
	By      string
	// NoSearch skips the search that following a title starts (bulk imports search through the daily job).
	NoSearch bool
}

// Add adds a title from TMDB, or returns the one that is already there (following it when asked).
func (s *Service) Add(ctx context.Context, kind string, tmdbID int, opt AddOptions) (store.Title, error) {
	if kind != "series" && kind != "film" {
		return store.Title{}, invalid("kind must be series or film")
	}
	if tmdbID <= 0 {
		return store.Title{}, invalid("a TMDB number is required")
	}
	if opt.By != "" {
		// A person adds it again: it comes off the never-add list.
		s.allowAdd(kind, tmdbID)
	}
	if existing, err := store.TitleByTMDB(s.App.DB(), kind, tmdbID); err == nil {
		if opt.Following && !existing.Following {
			if err := s.SetFollowing(existing.ID, true, opt.Seasons); err != nil {
				return existing, err
			}
			if !opt.NoSearch && s.OnAdded != nil {
				s.OnAdded(existing.ID)
			}
		}
		return store.GetTitle(s.App.DB(), existing.ID)
	}
	t, err := s.create(ctx, kind, tmdbID, "", opt)
	if err != nil {
		return t, err
	}
	id := t.ID
	_ = store.Record(s.App.DB(), id, nil, "added", fmt.Sprintf("%s added to the library", displayName(t)), map[string]any{"by": opt.By})
	if opt.Following && !opt.NoSearch && s.OnAdded != nil {
		s.OnAdded(id)
	}
	return t, nil
}

// uniqueFolder returns name, or name with " (2)" and so on when another title of the kind has it.
func (s *Service) uniqueFolder(tx core.App, kind, name, selfID string) string {
	candidate := name
	for i := 2; i < 50; i++ {
		var n int
		_ = tx.DB().NewQuery(`SELECT COUNT(*) FROM titles WHERE kind = {:k} AND folder = {:f} AND id != {:id}`).
			Bind(dbx.Params{"k": kind, "f": candidate, "id": selfID}).Row(&n)
		if n == 0 {
			return candidate
		}
		candidate = fmt.Sprintf("%s (%d)", name, i)
	}
	return candidate
}

// followFrom turns an AddOptions.Seasons choice into a rule for each episode.
func followFrom(choice string, meta metadata) func(season int, airDate string) bool {
	today := store.Today()
	switch choice {
	case "none":
		return func(int, string) bool { return false }
	case "future":
		return func(_ int, air string) bool { return air == "" || air > today }
	case "latest":
		latest := 0
		for _, se := range meta.seasons {
			if se.Number > latest {
				latest = se.Number
			}
		}
		return func(season int, air string) bool { return season >= latest || air == "" || air > today }
	default:
		return func(season int, _ string) bool { return season > 0 }
	}
}

// SetFollowing follows or unfollows a title; following a series applies the seasons choice to its episodes.
func (s *Service) SetFollowing(titleID string, following bool, seasons string) error {
	t, err := store.GetTitle(s.App.DB(), titleID)
	if err != nil {
		return err
	}
	return s.App.RunInTransaction(func(tx core.App) error {
		if err := store.Update(tx.DB(), "titles", titleID, dbx.Params{"following": following}); err != nil {
			return err
		}
		if t.Kind != "series" {
			return nil
		}
		if !following {
			return nil // episodes keep their marks; an unfollowed title wants nothing
		}
		eps, err := store.Episodes(tx.DB(), titleID)
		if err != nil {
			return err
		}
		meta := metadata{}
		for _, e := range eps {
			meta.seasons = append(meta.seasons, seasonMeta{Number: e.Season})
		}
		rule := followFrom(seasons, meta)
		for _, e := range eps {
			want := rule(e.Season, e.AirDate)
			if seasons == "" {
				want = e.Following || e.Season > 0
			}
			if want != e.Following {
				if err := store.Update(tx.DB(), "episodes", e.ID, dbx.Params{"following": want}); err != nil {
					return err
				}
			}
		}
		return store.Exec(tx.DB(), `UPDATE seasons SET following = EXISTS (SELECT 1 FROM episodes e WHERE e.title_id = seasons.title_id AND e.season = seasons.number AND e.following = 1) WHERE title_id = {:t}`, dbx.Params{"t": titleID})
	})
}

// SetEpisodesFollowing marks single episodes, or whole seasons, as followed or not.
func (s *Service) SetEpisodesFollowing(titleID string, seasons map[int]bool, episodes map[string]bool) error {
	return s.App.RunInTransaction(func(tx core.App) error {
		for n, f := range seasons {
			if err := store.Exec(tx.DB(), `UPDATE episodes SET following = {:f} WHERE title_id = {:t} AND season = {:n}`, dbx.Params{"f": f, "t": titleID, "n": n}); err != nil {
				return err
			}
			if err := store.Exec(tx.DB(), `UPDATE seasons SET following = {:f} WHERE title_id = {:t} AND number = {:n}`, dbx.Params{"f": f, "t": titleID, "n": n}); err != nil {
				return err
			}
		}
		for id, f := range episodes {
			if err := store.Exec(tx.DB(), `UPDATE episodes SET following = {:f} WHERE id = {:id} AND title_id = {:t}`, dbx.Params{"f": f, "id": id, "t": titleID}); err != nil {
				return err
			}
		}
		if len(episodes) > 0 {
			return store.Exec(tx.DB(), `UPDATE seasons SET following = EXISTS (SELECT 1 FROM episodes e WHERE e.title_id = seasons.title_id AND e.season = seasons.number AND e.following = 1) WHERE title_id = {:t}`, dbx.Params{"t": titleID})
		}
		return nil
	})
}

// SetProfile changes a title's quality profile.
func (s *Service) SetProfile(titleID, profileID string) error {
	var n int
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM profiles WHERE id = {:id}`).Bind(dbx.Params{"id": profileID}).Row(&n)
	if n == 0 {
		return invalid("that quality profile does not exist")
	}
	return store.Update(s.App.DB(), "titles", titleID, dbx.Params{"profile_id": profileID})
}

// DefaultProfileID is the profile new titles get.
func (s *Service) DefaultProfileID() string {
	var id string
	_ = s.App.DB().NewQuery(`SELECT id FROM profiles ORDER BY is_default DESC, name LIMIT 1`).Row(&id)
	return id
}

// Remove deletes a title. With deleteFiles its files go to the replaced-files folder (kept for
// library.keep_replaced_days) and its folder is removed when empty; without, the files stay on disk untouched.
func (s *Service) Remove(titleID string, deleteFiles bool) error {
	t, err := store.GetTitle(s.App.DB(), titleID)
	if err != nil {
		return err
	}
	if deleteFiles {
		files, err := store.Files(s.App.DB(), titleID)
		if err != nil {
			return err
		}
		for _, f := range files {
			if err := s.recycle(t.Kind, f.Path); err != nil {
				s.Log.Warn("remove title: could not move a file aside", "path", f.Path, "error", err)
			}
		}
		if t.Folder != "" {
			removeEmptyDirs(s.TitleDir(t), s.Root(t.Kind))
		}
	}
	rec, err := s.App.FindRecordById("titles", titleID)
	if err != nil {
		return err
	}
	if err := s.App.Delete(rec); err != nil {
		return fmt.Errorf("delete title: %w", err)
	}
	_ = store.Record(s.App.DB(), "", nil, "removed", fmt.Sprintf("%s removed from the library", displayName(t)), map[string]any{"files_deleted": deleteFiles})
	// A list's nightly sync must not bring it back (neveradd.go).
	s.NeverAdd(t, neverAddRemoved)
	return nil
}

func displayName(t store.Title) string {
	if t.Year > 0 {
		return fmt.Sprintf("%s (%d)", t.Title, t.Year)
	}
	return t.Title
}

// prefetch fetches the pictures a title page shows first.
func (s *Service) prefetch(m metadata) {
	if s.Images == nil {
		return
	}
	s.Images.Prefetch([2]string{"w342", m.poster}, [2]string{"w1280", m.backdrop}, [2]string{"w500", m.logo})
}

// ProfileIDBySlug finds a profile by its slug ("hd-1080p").
func (s *Service) ProfileIDBySlug(slug string) string {
	var id string
	_ = s.App.DB().NewQuery(`SELECT id FROM profiles WHERE slug = {:s}`).Bind(dbx.Params{"s": slug}).Row(&id)
	return id
}

func sortTitle(title string) string {
	l := strings.ToLower(strings.TrimSpace(title))
	for _, p := range []string{"the ", "a ", "an ", "de ", "het ", "een "} {
		if strings.HasPrefix(l, p) {
			return strings.TrimPrefix(l, p)
		}
	}
	return l
}
