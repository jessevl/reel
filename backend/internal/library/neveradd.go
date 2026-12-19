// @file neveradd.go
// @description The never-add list: titles a list's sync must not add to the library again. Every title removed from
// the library goes on it (whether a list added it or a person did: Reel does not record where a title came from, and
// a list may pick up a removed title later). A person adding the title again takes it off; so does Remove in
// Settings › Discover. Only list syncs read it.
// Used by: service.go (Remove, Add), internal/discover (SyncList), routes.go (GET and DELETE /v1/never-add).
package library

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/store"
)

// NeverAddRow is a never_add row.
type NeverAddRow struct {
	ID      string `db:"id" json:"id"`
	Kind    string `db:"kind" json:"kind"`
	TMDBID  int    `db:"tmdb_id" json:"tmdb_id"`
	Title   string `db:"title" json:"title"`
	Year    int    `db:"year" json:"year"`
	Reason  string `db:"reason" json:"reason"`
	AddedAt string `db:"added_at" json:"added_at"`
}

// neverAddRemoved is the reason a removed title gets.
const neverAddRemoved = "Removed from the library."

// NeverAdd puts a title on the never-add list; a title already there keeps its first entry.
func (s *Service) NeverAdd(t store.Title, reason string) {
	if t.TMDBID <= 0 || s.NeverAdded(t.Kind, t.TMDBID) {
		return
	}
	if _, err := store.Insert(s.App.DB(), "never_add", dbx.Params{
		"kind": t.Kind, "tmdb_id": t.TMDBID, "title": t.Title, "year": t.Year, "reason": reason, "added_at": store.Now(),
	}); err != nil {
		s.Log.Warn("could not put a title on the never-add list", "title", t.Title, "error", err)
	}
}

// NeverAdded reports whether a title is on the never-add list.
func (s *Service) NeverAdded(kind string, tmdbID int) bool {
	var n int
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM never_add WHERE kind = {:k} AND tmdb_id = {:t}`).
		Bind(dbx.Params{"k": kind, "t": tmdbID}).Row(&n)
	return n > 0
}

// allowAdd takes a title off the never-add list (a person added it again).
func (s *Service) allowAdd(kind string, tmdbID int) {
	_ = store.Exec(s.App.DB(), `DELETE FROM never_add WHERE kind = {:k} AND tmdb_id = {:t}`, dbx.Params{"k": kind, "t": tmdbID})
}

// NeverAddList is the never-add list, newest first.
func (s *Service) NeverAddList() ([]NeverAddRow, error) {
	rows := []NeverAddRow{}
	err := s.App.DB().NewQuery(`SELECT id, kind, tmdb_id, title, year, reason, added_at FROM never_add ORDER BY added_at DESC, title LIMIT 1000`).All(&rows)
	return rows, err
}

func (s *Service) listNeverAdd(e *core.RequestEvent) error {
	rows, err := s.NeverAddList()
	if err != nil {
		return Fail(e, err)
	}
	return e.JSON(http.StatusOK, map[string]any{"never_add": rows})
}

func (s *Service) deleteNeverAdd(e *core.RequestEvent) error {
	var n int
	id := e.Request.PathValue("id")
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM never_add WHERE id = {:id}`).Bind(dbx.Params{"id": id}).Row(&n)
	if n == 0 {
		return apierr.NotFound(e, "Not found")
	}
	if err := store.Exec(s.App.DB(), `DELETE FROM never_add WHERE id = {:id}`, dbx.Params{"id": id}); err != nil {
		return Fail(e, err)
	}
	return e.NoContent(http.StatusNoContent)
}
