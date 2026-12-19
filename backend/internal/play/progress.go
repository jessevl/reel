// @file progress.go
// @description Per-person progress (where they are in a film or episode, on which device), marking things watched, and Tonight: Continue watching, Next up, what is arriving and what is new in the library.
// Used by: play.go (routes).
//
// An item counts as watched when less than 5 % (and at most 10 minutes) is left, or the credits chapter started;
// a position under 30 seconds is not saved, so opening something by mistake does not put it in Continue watching.
package play

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/library"
	"reel/internal/store"
)

// Finished decides whether a position means the item was watched.
func Finished(position, duration float64) bool {
	if duration <= 0 {
		return false
	}
	left := duration - position
	return left <= duration*0.05 && left <= 600 || left <= 30
}

func (s *Service) putProgress(e *core.RequestEvent) error {
	var b struct {
		TitleID   string  `json:"title_id"`
		EpisodeID string  `json:"episode_id"`
		Position  float64 `json:"position"`
		Duration  float64 `json:"duration"`
		Device    string  `json:"device"`
		SessionID string  `json:"session_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 16<<10)).Decode(&b); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	if _, err := store.GetTitle(s.App.DB(), b.TitleID); err != nil {
		return apierr.NotFound(e, "Not found")
	}
	if b.SessionID != "" {
		s.touch(b.SessionID)
	}
	if b.Position < 30 && !Finished(b.Position, b.Duration) {
		return e.NoContent(http.StatusNoContent)
	}
	finished := Finished(b.Position, b.Duration)
	if err := s.save(e.Auth.Id, b.TitleID, b.EpisodeID, b.Position, b.Duration, finished, b.Device); err != nil {
		return apierr.Internal(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"finished": finished})
}

func (s *Service) save(userID, titleID, episodeID string, position, duration float64, finished bool, device string) error {
	db := s.App.DB()
	now := store.Now()
	var id string
	var wasFinished bool
	_ = db.NewQuery(`SELECT id, finished FROM progress WHERE user_id = {:u} AND title_id = {:t} AND episode_id = {:e}`).
		Bind(dbx.Params{"u": userID, "t": titleID, "e": episodeID}).Row(&id, &wasFinished)
	cols := dbx.Params{"position": position, "duration": duration, "finished": finished, "device": device, "updated_at": now}
	if finished {
		cols["position"] = 0
		if !wasFinished {
			cols["finished_at"] = now
		}
	}
	if id == "" {
		cols["user_id"], cols["title_id"], cols["episode_id"] = userID, titleID, episodeID
		if finished {
			cols["plays"] = 1
		}
		_, err := store.Insert(db, "progress", cols)
		return err
	}
	if finished && !wasFinished {
		if err := store.Exec(db, `UPDATE progress SET plays = plays + 1 WHERE id = {:id}`, dbx.Params{"id": id}); err != nil {
			return err
		}
	}
	return store.Update(db, "progress", id, cols)
}

func (s *Service) markWatched(e *core.RequestEvent) error {
	var b struct {
		TitleID    string   `json:"title_id"`
		EpisodeIDs []string `json:"episode_ids"`
		Season     *int     `json:"season"`
		Watched    bool     `json:"watched"`
		UpTo       string   `json:"up_to"` // an episode id: everything before it, and it, as watched
	}
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, 64<<10)).Decode(&b); err != nil {
		return apierr.BadRequest(e, "Request body must be JSON")
	}
	t, err := store.GetTitle(s.App.DB(), b.TitleID)
	if err != nil {
		return apierr.NotFound(e, "Not found")
	}
	ids := b.EpisodeIDs
	if t.Kind == "series" && (b.Season != nil || b.UpTo != "" || len(ids) == 0) {
		eps, _ := store.Episodes(s.App.DB(), t.ID)
		var limit *store.Episode
		if b.UpTo != "" {
			if ep, err := store.GetEpisode(s.App.DB(), b.UpTo); err == nil {
				limit = &ep
			}
		}
		ids = nil
		for _, ep := range eps {
			switch {
			case b.Season != nil && ep.Season == *b.Season,
				limit != nil && ep.Season > 0 && (ep.Season < limit.Season || ep.Season == limit.Season && ep.Number <= limit.Number),
				b.Season == nil && limit == nil && len(b.EpisodeIDs) == 0 && ep.Season > 0 && ep.Aired(store.Today()):
				ids = append(ids, ep.ID)
			}
		}
	}
	if t.Kind == "film" {
		ids = []string{""}
	}
	for _, id := range ids {
		if b.Watched {
			if err := s.save(e.Auth.Id, t.ID, id, 0, 0, true, "marked"); err != nil {
				return apierr.Internal(e, err)
			}
		} else if err := store.Exec(s.App.DB(), `DELETE FROM progress WHERE user_id = {:u} AND title_id = {:t} AND episode_id = {:e}`,
			dbx.Params{"u": e.Auth.Id, "t": t.ID, "e": id}); err != nil {
			return apierr.Internal(e, err)
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"changed": len(ids)})
}

// Shelf item on Tonight.
type Shelf struct {
	TitleID   string  `json:"title_id"`
	EpisodeID string  `json:"episode_id"`
	FileID    string  `json:"file_id"`
	Kind      string  `json:"kind"`
	TMDBID    int     `json:"tmdb_id"` // the title's, for its address
	Title     string  `json:"title"`
	Subtitle  string  `json:"subtitle"`
	Poster    string  `json:"poster"`
	Backdrop  string  `json:"backdrop"`
	Still     string  `json:"still"`
	Position  float64 `json:"position"`
	Duration  float64 `json:"duration"`
	Reason    string  `json:"reason"` // "31 min left", "New", "Next"
	UpdatedAt string  `json:"updated_at"`
}

type progRow struct {
	TitleID   string  `db:"title_id"`
	EpisodeID string  `db:"episode_id"`
	Position  float64 `db:"position"`
	Duration  float64 `db:"duration"`
	Finished  bool    `db:"finished"`
	UpdatedAt string  `db:"updated_at"`
}

func (s *Service) tonight(e *core.RequestEvent) error {
	db := s.App.DB()
	user := e.Auth.Id
	since := store.Stamp(s.now().AddDate(0, 0, -90))
	var rows []progRow
	_ = db.NewQuery(`SELECT title_id, episode_id, position, duration, finished, updated_at FROM progress
		WHERE user_id = {:u} AND updated_at >= {:since} ORDER BY updated_at DESC LIMIT 200`).
		Bind(dbx.Params{"u": user, "since": since}).All(&rows)
	cont := []Shelf{}
	next := []Shelf{}
	seenTitle := map[string]bool{}
	for _, r := range rows {
		if seenTitle[r.TitleID] {
			continue
		}
		t, err := store.GetTitle(db, r.TitleID)
		if err != nil {
			continue
		}
		if !r.Finished && r.Position > 0 {
			sh, ok := s.shelf(t, r.EpisodeID)
			if !ok {
				continue
			}
			seenTitle[r.TitleID] = true
			sh.Position, sh.Duration, sh.UpdatedAt = r.Position, r.Duration, r.UpdatedAt
			sh.Reason = left(r.Duration - r.Position)
			cont = append(cont, sh)
			continue
		}
		if r.Finished && t.Kind == "series" && r.EpisodeID != "" {
			seenTitle[r.TitleID] = true
			if sh, ok := s.nextUp(t, r.EpisodeID, user); ok {
				sh.UpdatedAt = r.UpdatedAt
				next = append(next, sh)
			}
		}
		if len(cont) >= 12 && len(next) >= 12 {
			break
		}
	}
	// What is on its way and what was just added, shared by the household.
	cards, _, _ := s.Library.Cards(library.ListOptions{Filter: "active", Sort: "next", Limit: 20})
	newFiles := []Shelf{}
	var recent []struct {
		TitleID string `db:"title_id"`
		FileID  string `db:"id"`
		AddedAt string `db:"added_at"`
	}
	_ = db.NewQuery(`SELECT title_id, id, added_at FROM files WHERE added_at >= {:since} ORDER BY added_at DESC LIMIT 60`).
		Bind(dbx.Params{"since": store.Stamp(s.now().AddDate(0, 0, -14))}).All(&recent)
	seen := map[string]bool{}
	for _, r := range recent {
		if seen[r.TitleID] {
			continue
		}
		seen[r.TitleID] = true
		t, err := store.GetTitle(db, r.TitleID)
		if err != nil {
			continue
		}
		sh := Shelf{TitleID: t.ID, FileID: r.FileID, Kind: t.Kind, TMDBID: t.TMDBID, Title: t.Title, Poster: t.Poster, Backdrop: t.Backdrop, UpdatedAt: r.AddedAt}
		if t.Kind == "series" {
			var ep store.Episode
			if err := db.Select("*").From("episodes").Where(dbx.HashExp{"file_id": r.FileID}).Limit(1).One(&ep); err == nil {
				sh.EpisodeID, sh.Subtitle, sh.Still = ep.ID, episodeLabel(ep), ep.Still
				sh.Reason = "New episode"
			}
		} else {
			sh.Reason = "Film"
			if t.Year > 0 {
				sh.Subtitle = fmt.Sprint(t.Year)
			}
		}
		newFiles = append(newFiles, sh)
		if len(newFiles) == 18 {
			break
		}
	}
	upcoming, _ := s.Library.Calendar(store.Today(), s.now().AddDate(0, 0, 7).Format(store.DateLayout), false)
	if len(upcoming) > 12 {
		upcoming = upcoming[:12]
	}
	return e.JSON(http.StatusOK, map[string]any{
		"continue": cont, "next_up": next, "arriving": cards, "new": newFiles, "upcoming": upcoming,
	})
}

// shelf describes a title's item (an episode, or the film) when it has a file.
func (s *Service) shelf(t store.Title, episodeID string) (Shelf, bool) {
	sh := Shelf{TitleID: t.ID, Kind: t.Kind, TMDBID: t.TMDBID, Title: t.Title, Poster: t.Poster, Backdrop: t.Backdrop}
	if t.Kind == "film" {
		f, err := store.FilmFile(s.App.DB(), t.ID)
		if err != nil {
			return sh, false
		}
		sh.FileID = f.ID
		if t.Year > 0 {
			sh.Subtitle = fmt.Sprint(t.Year)
		}
		return sh, true
	}
	ep, err := store.GetEpisode(s.App.DB(), episodeID)
	if err != nil || ep.FileID == "" {
		return sh, false
	}
	sh.EpisodeID, sh.FileID, sh.Subtitle, sh.Still = ep.ID, ep.FileID, episodeLabel(ep), ep.Still
	return sh, true
}

// nextUp finds the episode after one the person finished, when it is on disk and not watched.
func (s *Service) nextUp(t store.Title, episodeID, userID string) (Shelf, bool) {
	db := s.App.DB()
	cur, err := store.GetEpisode(db, episodeID)
	if err != nil {
		return Shelf{}, false
	}
	var ep store.Episode
	err = db.NewQuery(`SELECT * FROM episodes e WHERE e.title_id = {:t} AND e.season > 0 AND
		(e.season > {:s} OR (e.season = {:s} AND e.number > {:n})) ORDER BY e.season, e.number LIMIT 1`).
		Bind(dbx.Params{"t": t.ID, "s": cur.Season, "n": cur.Number}).One(&ep)
	if err != nil || ep.FileID == "" {
		return Shelf{}, false
	}
	var done bool
	_ = db.NewQuery(`SELECT finished FROM progress WHERE user_id = {:u} AND title_id = {:t} AND episode_id = {:e}`).
		Bind(dbx.Params{"u": userID, "t": t.ID, "e": ep.ID}).Row(&done)
	if done {
		return Shelf{}, false
	}
	sh, ok := s.shelf(t, ep.ID)
	if ok {
		sh.Reason = "Next"
		var f store.File
		if f, err = store.GetFile(db, ep.FileID); err == nil && store.ParseStamp(f.AddedAt).After(s.now().AddDate(0, 0, -7)) {
			sh.Reason = "New"
		}
	}
	return sh, ok
}

func left(seconds float64) string {
	d := time.Duration(seconds) * time.Second
	if d >= time.Hour {
		return fmt.Sprintf("%d h %d min left", int(d.Hours()), int(d.Minutes())%60)
	}
	m := int(d.Minutes())
	if m < 1 {
		m = 1
	}
	return fmt.Sprintf("%d min left", m)
}

// SaveProgress stores where a person is in a title, as a player's own progress report would: under 30 seconds
// nothing is kept, and a position close to the end marks it watched. device is shown with Continue watching.
// For players Reel drives itself (a TV over AirPlay), which have no page to report for them.
func (s *Service) SaveProgress(userID, titleID, episodeID string, position, duration float64, device string) error {
	finished := Finished(position, duration)
	if position < 30 && !finished {
		return nil
	}
	return s.save(userID, titleID, episodeID, position, duration, finished, device)
}

// Touch keeps a remux session alive while a player Reel drives is paused and asks for nothing.
func (s *Service) Touch(sessionID string) {
	if sessionID != "" {
		s.touch(sessionID)
	}
}
