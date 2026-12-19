// @file service.go
// @description The settings store from Frameer's Go kit (`settings`) bound to Reel: values live in the `settings` collection, one row per (scope, key) with a JSON value, behind an in-memory cache. Scope is "system" or "user:<userId>". Reel's secrets (API keys, the OpenSubtitles password, the paired TVs) are sealed at rest with config.Secrets and masked in every read the API returns; the defaults below are seeded once.
// Used by: internal/server (wiring, routes), internal/app (outside clients, library roots, schedules).
//
// A secret that fails to decrypt reads as empty and is logged, it is never returned as the value; keys and values are
// bounded. Lighthouse uses the same kit store.
package settings

import (
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	kitsettings "github.com/jessevl/frameer/go/settings"

	"reel/internal/config"
)

// Mask is what a secret reads as in the API when it is set.
const Mask = kitsettings.Mask

// SystemScope is the scope of server-wide settings; UserScope builds a user's.
const SystemScope = kitsettings.SystemScope

func UserScope(userID string) string { return kitsettings.UserScope(userID) }

// ErrInvalid marks a key or value the store refuses; the message is safe to show.
var ErrInvalid = kitsettings.ErrInvalid

// Service reads and writes settings. Create it with New and call Seed once at start.
type Service = kitsettings.Service

// Routes are the /v1/settings routes; writes of system keys need users.admin.
type Routes = kitsettings.Routes

// secretKeys are sealed at rest and masked in reads.
var secretKeys = []string{
	"tmdb.api_key", "sabnzbd.api_key", "opensubtitles.api_key", "opensubtitles.password",
	"trakt.client_id", "omdb.api_key",
	// The paired TVs with their pairing keys, as one JSON text (internal/tv).
	"tv.devices",
}

// IsSecret reports whether a key is sealed at rest and masked in reads.
func IsSecret(key string) bool { return slices.Contains(secretKeys, key) }

// New returns a Service and keeps its cache in step with changes made behind its back (the dashboard, other code).
func New(app core.App, secretKey string) *Service {
	return kitsettings.New(app, secretKey, kitsettings.Options{Box: config.Secrets, Secrets: secretKeys, Defaults: defaults})
}

// defaults are seeded once and never overwrite a stored choice.
var defaults = map[string]any{
	"tmdb.api_key":  "",
	"tmdb.language": "en-US",
	"tmdb.region":   "US",

	"sabnzbd.url":             "",
	"sabnzbd.api_key":         "",
	"sabnzbd.category_series": "reel-series",
	"sabnzbd.category_films":  "reel-films",
	// SABnzbd reports finished downloads by its own path; when it mounts the shared tree elsewhere, path_from is
	// replaced by path_to. Under Yard both mount it as /data, so both stay empty.
	"sabnzbd.path_from": "",
	"sabnzbd.path_to":   "",

	"library.series_root":        "/data/media/tv",
	"library.films_root":         "/data/media/movies",
	"library.write_nfo":          true,
	"library.keep_replaced_days": 7,
	// An import that would leave less than keep_free_gb free on the library's disk is refused (Needs you); under
	// warn_free_gb Health warns. Both in GB (2^30 bytes).
	"library.keep_free_gb": 20,
	"library.warn_free_gb": 100,

	"acquire.rss_minutes":     15,
	"acquire.max_tries":       3,
	"acquire.missing_per_day": 40,

	"discover.providers":         []any{},
	"discover.hide_on_providers": false,

	"subtitles.enabled":      true,
	"subtitles.languages":    []any{"en"},
	"opensubtitles.api_key":  "",
	"opensubtitles.username": "",
	"opensubtitles.password": "",
	// Subtitle sites Reel asks, and the scores it takes a subtitle at without a person (internal/subtitles).
	"subtitles.sites.opensubtitles": true,
	"subtitles.sites.podnapisi":     true,
	"subtitles.sites.gestdown":      true,
	"subtitles.pass_mark_film":      70,
	"subtitles.pass_mark_episode":   90,

	"trakt.client_id": "",

	// Optional: IMDb, Rotten Tomatoes and Metacritic scores beside TMDB's on title pages (internal/ratings).
	"omdb.api_key": "",
}
