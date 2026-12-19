// @file store.go
// @description Rows of the library as Go values and the queries every area shares: titles, seasons, episodes, files, history. Writes go through plain SQL with bound parameters; ids come from NewID, the same alphabet and length PocketBase uses.
// Used by: internal/library, internal/acquire, internal/play, internal/discover.
//
// Times are UTC text ("2006-01-02 15:04:05") and air dates "2006-01-02", so they compare as strings in SQL.
// JSON columns are read as types.JSONRaw and decoded where they are used.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// TimeLayout is how every timestamp column is written.
const TimeLayout = "2006-01-02 15:04:05"

// DateLayout is how air and release dates are written.
const DateLayout = "2006-01-02"

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// NewID makes a record id as PocketBase does (15 characters, lowercase letters and digits).
func NewID() string { return security.RandomStringWithAlphabet(15, core.DefaultIdAlphabet) }

// Now is the current time as a timestamp column value.
func Now() string { return time.Now().UTC().Format(TimeLayout) }

// Stamp formats a time as a timestamp column value ("" for the zero time).
func Stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(TimeLayout)
}

// ParseStamp reads a timestamp column; the zero time when empty or malformed.
func ParseStamp(s string) time.Time {
	t, err := time.Parse(TimeLayout, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Today is the current UTC date as an air date.
func Today() string { return time.Now().UTC().Format(DateLayout) }

// JSON encodes v for a JSON column; nil becomes "null".
func JSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}

// Decode decodes a JSON column into v, leaving v as it was when the column is empty or null.
func Decode(raw types.JSONRaw, v any) {
	if len(raw) == 0 || string(raw) == "null" {
		return
	}
	_ = json.Unmarshal(raw, v)
}

// Title is a series or a film in the library.
type Title struct {
	ID               string        `db:"id" json:"id"`
	Kind             string        `db:"kind" json:"kind"`
	TMDBID           int           `db:"tmdb_id" json:"tmdb_id"`
	IMDBID           string        `db:"imdb_id" json:"imdb_id"`
	TVDBID           int           `db:"tvdb_id" json:"tvdb_id"`
	Title            string        `db:"title" json:"title"`
	OriginalTitle    string        `db:"original_title" json:"original_title"`
	OriginalLanguage string        `db:"original_language" json:"original_language"`
	SortTitle        string        `db:"sort_title" json:"sort_title"`
	Year             int           `db:"year" json:"year"`
	Overview         string        `db:"overview" json:"overview"`
	Tagline          string        `db:"tagline" json:"tagline"`
	Status           string        `db:"status" json:"status"`
	Genres           types.JSONRaw `db:"genres" json:"genres"`
	Runtime          int           `db:"runtime" json:"runtime"`
	Certification    string        `db:"certification" json:"certification"`
	Networks         types.JSONRaw `db:"networks" json:"networks"`
	Rating           float64       `db:"rating" json:"rating"`
	Votes            int           `db:"votes" json:"votes"`
	Poster           string        `db:"poster" json:"poster"`
	Backdrop         string        `db:"backdrop" json:"backdrop"`
	Logo             string        `db:"logo" json:"logo"`
	FirstAir         string        `db:"first_air" json:"first_air"`
	LastAir          string        `db:"last_air" json:"last_air"`
	NextAir          string        `db:"next_air" json:"next_air"`
	ReleaseDate      string        `db:"release_date" json:"release_date"`
	DigitalRelease   string        `db:"digital_release" json:"digital_release"`
	Aliases          types.JSONRaw `db:"aliases" json:"aliases"`
	Extra            types.JSONRaw `db:"extra" json:"extra"`
	Following        bool          `db:"following" json:"following"`
	ProfileID        string        `db:"profile_id" json:"profile_id"`
	Folder           string        `db:"folder" json:"folder"`
	Match            string        `db:"match" json:"match"`
	MatchGuesses     types.JSONRaw `db:"match_guesses" json:"match_guesses"`
	AddedBy          string        `db:"added_by" json:"added_by"`
	AddedAt          string        `db:"added_at" json:"added_at"`
	RefreshedAt      string        `db:"refreshed_at" json:"refreshed_at"`
	SearchedAt       string        `db:"searched_at" json:"searched_at"`
}

// GenreNames decodes the genres column.
func (t Title) GenreNames() []string {
	var g []string
	Decode(t.Genres, &g)
	return g
}

// AliasList decodes the aliases column (alternative titles used to match releases).
func (t Title) AliasList() []string {
	var a []string
	Decode(t.Aliases, &a)
	return a
}

// Season is one season of a series.
type Season struct {
	ID           string `db:"id" json:"id"`
	TitleID      string `db:"title_id" json:"title_id"`
	Number       int    `db:"number" json:"number"`
	Name         string `db:"name" json:"name"`
	Overview     string `db:"overview" json:"overview"`
	Poster       string `db:"poster" json:"poster"`
	AirDate      string `db:"air_date" json:"air_date"`
	EpisodeCount int    `db:"episode_count" json:"episode_count"`
	Following    bool   `db:"following" json:"following"`
}

// Episode is one episode of a series.
type Episode struct {
	ID         string `db:"id" json:"id"`
	TitleID    string `db:"title_id" json:"title_id"`
	Season     int    `db:"season" json:"season"`
	Number     int    `db:"number" json:"number"`
	Absolute   int    `db:"absolute" json:"absolute"`
	Name       string `db:"name" json:"name"`
	Overview   string `db:"overview" json:"overview"`
	AirDate    string `db:"air_date" json:"air_date"`
	AirAt      string `db:"air_at" json:"air_at"`
	Runtime    int    `db:"runtime" json:"runtime"`
	Still      string `db:"still" json:"still"`
	Following  bool   `db:"following" json:"following"`
	FileID     string `db:"file_id" json:"file_id"`
	SearchedAt string `db:"searched_at" json:"searched_at"`
}

// Aired reports whether the episode has aired by today (an episode without a date has not).
func (e Episode) Aired(today string) bool { return e.AirDate != "" && e.AirDate <= today }

// Code is "S04E03".
func (e Episode) Code() string { return fmt.Sprintf("S%02dE%02d", e.Season, e.Number) }

// File is a video file in the library.
type File struct {
	ID             string        `db:"id" json:"id"`
	TitleID        string        `db:"title_id" json:"title_id"`
	Path           string        `db:"path" json:"path"`
	Size           int64         `db:"size" json:"size"`
	Quality        string        `db:"quality" json:"quality"`
	Revision       int           `db:"revision" json:"revision"`
	ReleaseGroup   string        `db:"release_group" json:"release_group"`
	ReleaseName    string        `db:"release_name" json:"release_name"`
	Edition        string        `db:"edition" json:"edition"`
	MediaInfo      types.JSONRaw `db:"media_info" json:"media_info"`
	Subtitles      types.JSONRaw `db:"subtitles" json:"subtitles"`
	AddedAt        string        `db:"added_at" json:"added_at"`
	ProbedAt       string        `db:"probed_at" json:"probed_at"`
	SubsSearchedAt string        `db:"subs_searched_at" json:"subs_searched_at"`
}

// Sidecar is a subtitle file next to a video.
type Sidecar struct {
	Path     string `json:"path"`
	Language string `json:"language"`
	Forced   bool   `json:"forced"`
	HI       bool   `json:"hi"`
	Source   string `json:"source"` // "disk", "opensubtitles"
}

// SidecarList decodes the subtitles column.
func (f File) SidecarList() []Sidecar {
	var s []Sidecar
	Decode(f.Subtitles, &s)
	return s
}

// Q is a short alias for bound parameters.
type Q = dbx.Params

func one[T any](db dbx.Builder, table, where string, params dbx.Params) (T, error) {
	var out T
	err := db.Select("*").From(table).Where(dbx.NewExp(where, params)).Limit(1).One(&out)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrNotFound
	}
	if err != nil {
		return out, fmt.Errorf("read %s: %w", table, err)
	}
	return out, nil
}

// GetTitle reads a title by id.
func GetTitle(db dbx.Builder, id string) (Title, error) {
	return one[Title](db, "titles", "id = {:id}", Q{"id": id})
}

// TitleByTMDB reads a title by kind and TMDB number.
func TitleByTMDB(db dbx.Builder, kind string, tmdbID int) (Title, error) {
	return one[Title](db, "titles", "kind = {:k} AND tmdb_id = {:t}", Q{"k": kind, "t": tmdbID})
}

// GetEpisode reads an episode by id.
func GetEpisode(db dbx.Builder, id string) (Episode, error) {
	return one[Episode](db, "episodes", "id = {:id}", Q{"id": id})
}

// GetFile reads a file by id.
func GetFile(db dbx.Builder, id string) (File, error) {
	return one[File](db, "files", "id = {:id}", Q{"id": id})
}

// Episodes lists a series' episodes in order.
func Episodes(db dbx.Builder, titleID string) ([]Episode, error) {
	var out []Episode
	err := db.Select("*").From("episodes").Where(dbx.HashExp{"title_id": titleID}).OrderBy("season", "number").All(&out)
	if err != nil {
		return nil, fmt.Errorf("list episodes: %w", err)
	}
	return out, nil
}

// Seasons lists a series' seasons in order.
func Seasons(db dbx.Builder, titleID string) ([]Season, error) {
	var out []Season
	err := db.Select("*").From("seasons").Where(dbx.HashExp{"title_id": titleID}).OrderBy("number").All(&out)
	if err != nil {
		return nil, fmt.Errorf("list seasons: %w", err)
	}
	return out, nil
}

// Files lists a title's files.
func Files(db dbx.Builder, titleID string) ([]File, error) {
	var out []File
	err := db.Select("*").From("files").Where(dbx.HashExp{"title_id": titleID}).OrderBy("path").All(&out)
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}
	return out, nil
}

// FilmFile returns a film's file (the newest when there are several), or ErrNotFound.
func FilmFile(db dbx.Builder, titleID string) (File, error) {
	var out File
	err := db.Select("*").From("files").Where(dbx.HashExp{"title_id": titleID}).OrderBy("added_at DESC").Limit(1).One(&out)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrNotFound
	}
	return out, err
}

// Exec runs a statement with bound parameters.
func Exec(db dbx.Builder, q string, p dbx.Params) error {
	if _, err := db.NewQuery(q).Bind(p).Execute(); err != nil {
		return fmt.Errorf("%s: %w", firstWords(q), err)
	}
	return nil
}

// Insert adds a row with a new id and returns the id. Columns not given keep their defaults.
func Insert(db dbx.Builder, table string, cols dbx.Params) (string, error) {
	id, _ := cols["id"].(string)
	if id == "" {
		id = NewID()
		cols["id"] = id
	}
	if _, err := db.Insert(table, cols).Execute(); err != nil {
		return "", fmt.Errorf("insert into %s: %w", table, err)
	}
	return id, nil
}

// Update sets columns of one row.
func Update(db dbx.Builder, table, id string, cols dbx.Params) error {
	if _, err := db.Update(table, cols, dbx.HashExp{"id": id}).Execute(); err != nil {
		return fmt.Errorf("update %s: %w", table, err)
	}
	return nil
}

// Event is a row of the history shown in Activity.
type Event struct {
	ID         string        `db:"id" json:"id"`
	TitleID    string        `db:"title_id" json:"title_id"`
	EpisodeIDs types.JSONRaw `db:"episode_ids" json:"episode_ids"`
	Event      string        `db:"event" json:"event"`
	Message    string        `db:"message" json:"message"`
	Data       types.JSONRaw `db:"data" json:"data"`
	At         string        `db:"at" json:"at"`
}

// Record adds a history row. Failing to record is logged by the caller, never fatal.
func Record(db dbx.Builder, titleID string, episodeIDs []string, event, message string, data any) error {
	if episodeIDs == nil {
		episodeIDs = []string{}
	}
	_, err := Insert(db, "history", dbx.Params{
		"title_id": titleID, "episode_ids": JSON(episodeIDs), "event": event, "message": message,
		"data": JSON(data), "at": Now(),
	})
	return err
}

func firstWords(q string) string {
	f := strings.Fields(q)
	if len(f) > 3 {
		f = f[:3]
	}
	return strings.Join(f, " ")
}
