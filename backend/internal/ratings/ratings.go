// @file ratings.go
// @description Ratings beside TMDB's: IMDb (with votes), Rotten Tomatoes critics and Metacritic from OMDb, for title
// pages and hover cards. OMDb is optional (Settings › Services); without a key the answer says so and the page shows
// TMDB only. Every answer (also "OMDb does not know this id") is kept a week in the `ratings` collection, so the free
// key's 1,000 calls a day go a long way; a hover card asks for kept scores only and never spends a call.
// Used by: internal/server (routes; the OMDb test in Settings), the Health page's checks (Health).
//
// Calls are counted per UTC day: at start from the scores fetched today, then every call this process makes. When
// OMDb refuses the key or the day's calls are used up, Reel stops asking until the key changes or the day turns.
package ratings

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/omdb"
	"reel/internal/outside"
	"reel/internal/settings"
	"reel/internal/store"
)

// keep is how long scores are kept before OMDb is asked again.
const keep = 7 * 24 * time.Hour

// Service serves and keeps ratings.
type Service struct {
	App     core.App
	Clients *outside.Clients

	mu        sync.Mutex
	day       string // UTC day the counters belong to
	calls     int    // calls made today (-1 until read from the database)
	refused   bool   // OMDb refused the key; cleared when the key changes
	limited   bool   // the day's calls are used up; cleared when the day turns
	lastError string
	lastAt    time.Time
}

// New returns the service and forgets a refused key when the key changes.
func New(app core.App, svc *settings.Service, clients *outside.Clients) *Service {
	s := &Service{App: app, Clients: clients, calls: -1}
	if svc != nil {
		svc.OnUpdate(func(scope string, keys []string) {
			for _, k := range keys {
				if k == "omdb.api_key" {
					s.mu.Lock()
					s.refused, s.limited, s.lastError = false, false, ""
					s.mu.Unlock()
				}
			}
		})
	}
	return s
}

// Scores is the answer for one title. SetUp is false without an OMDb key; Found is false when there are no scores.
type Scores struct {
	SetUp bool `json:"set_up"`
	Found bool `json:"found"`
	omdb.Ratings
	// Error is a sentence when OMDb could not be asked (the key was refused, the day's calls are used up).
	Error string `json:"error,omitempty"`
}

type row struct {
	IMDbRating     float64 `db:"imdb_rating"`
	IMDbVotes      int     `db:"imdb_votes"`
	RottenTomatoes int     `db:"rotten_tomatoes"`
	Metacritic     int     `db:"metacritic"`
	Found          bool    `db:"found"`
	FetchedAt      string  `db:"fetched_at"`
}

// Register adds GET /v1/ratings/{imdbId}[?cached=1].
func (s *Service) Register(g *router.RouterGroup[*core.RequestEvent]) {
	g.GET("/ratings/{imdbId}", s.route)
}

func (s *Service) route(e *core.RequestEvent) error {
	id := e.Request.PathValue("imdbId")
	if !omdb.ValidID(id) {
		return apierr.NotFound(e, "Not an IMDb id")
	}
	sc := s.get(e.Request.Context(), id, e.Request.URL.Query().Get("cached") == "1")
	return e.JSON(http.StatusOK, sc)
}

func (s *Service) get(ctx context.Context, imdbID string, cachedOnly bool) Scores {
	c, err := s.Clients.OMDb()
	if err != nil {
		return Scores{}
	}
	out := Scores{SetUp: true}
	var r row
	kept := s.App.DB().NewQuery(`SELECT imdb_rating, imdb_votes, rotten_tomatoes, metacritic, found, fetched_at FROM ratings WHERE imdb_id = {:id}`).
		Bind(dbx.Params{"id": imdbID}).One(&r) == nil
	fresh := false
	if kept {
		out.Found = r.Found
		out.Ratings = omdb.Ratings{IMDbRating: r.IMDbRating, IMDbVotes: r.IMDbVotes, RottenTomatoes: r.RottenTomatoes, Metacritic: r.Metacritic}
		if at := store.ParseStamp(r.FetchedAt); !at.IsZero() && time.Since(at) < keep {
			fresh = true
		}
	}
	if fresh || cachedOnly {
		return out
	}
	if msg := s.blocked(); msg != "" {
		out.Error = msg
		return out
	}
	s.count()
	got, err := c.Get(ctx, imdbID)
	switch {
	case err == nil:
		out.Found, out.Ratings = true, got
	case errors.Is(err, omdb.ErrNotFound):
		out.Found, out.Ratings = false, omdb.Ratings{}
	default:
		out.Error = s.failed(err)
		return out
	}
	s.keep(imdbID, out)
	return out
}

func (s *Service) keep(imdbID string, sc Scores) {
	_ = store.Exec(s.App.DB(), `INSERT INTO ratings (id, imdb_id, imdb_rating, imdb_votes, rotten_tomatoes, metacritic, found, fetched_at)
		VALUES ({:rid}, {:id}, {:r}, {:v}, {:rt}, {:mc}, {:f}, {:at})
		ON CONFLICT (imdb_id) DO UPDATE SET imdb_rating = excluded.imdb_rating, imdb_votes = excluded.imdb_votes,
		rotten_tomatoes = excluded.rotten_tomatoes, metacritic = excluded.metacritic, found = excluded.found, fetched_at = excluded.fetched_at`,
		dbx.Params{"rid": store.NewID(), "id": imdbID, "r": sc.IMDbRating, "v": sc.IMDbVotes, "rt": sc.RottenTomatoes, "mc": sc.Metacritic, "f": sc.Found, "at": store.Now()})
}

// roll starts a new day's counters; it must run under mu.
func (s *Service) roll() {
	today := store.Today()
	if s.day == today && s.calls >= 0 {
		return
	}
	if s.day != today {
		s.limited = false
	}
	s.day = today
	var n int
	_ = s.App.DB().NewQuery(`SELECT COUNT(*) FROM ratings WHERE fetched_at >= {:d}`).Bind(dbx.Params{"d": today}).Row(&n)
	s.calls = n
}

func (s *Service) count() {
	s.mu.Lock()
	s.roll()
	s.calls++
	s.mu.Unlock()
}

// blocked is the sentence why OMDb is not asked now, or "".
func (s *Service) blocked() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roll()
	switch {
	case s.refused:
		return refusedSentence
	case s.limited || s.calls >= omdb.DailyLimit:
		return limitSentence
	}
	return ""
}

const (
	refusedSentence = "OMDb refused the key. Check it in Settings › Services."
	limitSentence   = "OMDb's 1,000 calls for today are used up. Ratings come back tomorrow."
)

func (s *Service) failed(err error) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	msg := "OMDb did not answer. Ratings show again later."
	switch {
	case errors.Is(err, omdb.ErrAuth):
		s.refused, msg = true, refusedSentence
	case errors.Is(err, omdb.ErrLimit):
		s.limited, msg = true, limitSentence
	}
	s.lastError, s.lastAt = msg, time.Now()
	return msg
}

// Test asks OMDb once with the saved key (Settings › Services › Test). It counts as a call.
func (s *Service) Test(ctx context.Context) error {
	c, err := s.Clients.OMDb()
	if err != nil {
		return err
	}
	s.count()
	if _, err := c.Get(ctx, "tt0903747"); err != nil && !errors.Is(err, omdb.ErrNotFound) {
		s.failed(err)
		return err
	}
	s.mu.Lock()
	s.refused, s.lastError = false, ""
	s.mu.Unlock()
	return nil
}

// Health is how OMDb stands, for the Health page: whether a key is set, the calls today out of the daily limit, and
// whether the key was refused or the limit reached. LastError is the last failure's sentence ("" when none).
type Health struct {
	SetUp        bool      `json:"set_up"`
	CallsToday   int       `json:"calls_today"`
	DailyLimit   int       `json:"daily_limit"`
	KeyRefused   bool      `json:"key_refused"`
	LimitReached bool      `json:"limit_reached"`
	LastError    string    `json:"last_error,omitempty"`
	LastErrorAt  time.Time `json:"last_error_at,omitempty"`
}

// Health answers OMDb's state without calling it. State is "off" (no key: optional, nothing to fix), "ok", "warn"
// (most of today's calls used, or the limit reached) or "bad" (the key was refused); Line is the sentence to show.
func (s *Service) Health() (h Health, state, line string) {
	_, err := s.Clients.OMDb()
	s.mu.Lock()
	s.roll()
	h = Health{SetUp: err == nil, CallsToday: s.calls, DailyLimit: omdb.DailyLimit, KeyRefused: s.refused,
		LimitReached: s.limited || s.calls >= omdb.DailyLimit, LastError: s.lastError, LastErrorAt: s.lastAt}
	s.mu.Unlock()
	switch {
	case !h.SetUp:
		return h, "off", "Not set up. Title pages show TMDB's rating only."
	case h.KeyRefused:
		return h, "bad", refusedSentence
	case h.LimitReached:
		return h, "warn", limitSentence
	case h.CallsToday >= omdb.DailyLimit*9/10:
		return h, "warn", formatCalls(h.CallsToday) + ". Close to the daily limit."
	}
	return h, "ok", formatCalls(h.CallsToday)
}

func formatCalls(n int) string {
	return itoaThousands(n) + " of 1,000 calls today"
}

func itoaThousands(n int) string {
	digits := strconv.Itoa(n)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String()
}
