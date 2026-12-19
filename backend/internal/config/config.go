// @file config.go
// @description Runtime configuration for Reel, read from environment variables. Load returns a value that callers pass down (no package singleton), so tests never share state.
// Used by: cmd/reel, internal/server, internal/accounts, internal/setup; Secrets by internal/settings and internal/acquire.
//
// The first account comes from Yard's setup claim or from REEL_ADMIN_EMAIL and REEL_ADMIN_PASSWORD (Yard's accounts
// contract). REEL_SABNZBD_URL and REEL_SABNZBD_API_KEY are how Yard links SABnzbd: they fill the SABnzbd settings
// once, while those are empty.
package config

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/jessevl/frameer/go/secretbox"
)

// Secrets seals and opens the secrets Reel keeps at rest (service passwords, indexer API keys) with SECRET_KEY.
// The label is fixed: the key is derived from it, so changing it would make every sealed value unreadable.
var Secrets = secretbox.New("lido settings secret v1")

// DevSecretKey is the SECRET_KEY used in development only; Load refuses to start without a real one otherwise.
const DevSecretKey = "dev-secret-do-not-use-in-production"

// Development account created on an empty database when neither the claim nor REEL_ADMIN_* applies.
const (
	DevAdminEmail    = "admin@reel.local"
	DevAdminPassword = "changeme"
)

var setupTokenPattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// Config holds every setting read from the environment.
type Config struct {
	// Dev (REEL_DEV=true or NODE_ENV=development) turns on automigrate, the admin UI, the development
	// SECRET_KEY and the development owner.
	Dev bool
	// SecretKey (SECRET_KEY) seals secrets at rest (the NRC password, later slices). Never logged.
	SecretKey string
	// DataDir (DATA_DIR) holds pb_data (PocketBase), the picture cache (images/) and stream sessions (stream/).
	DataDir string
	// Host and Port (HOST, PORT) map to PocketBase's serve address.
	Host string
	Port string
	// PublicURL (REEL_PUBLIC_URL, no trailing slash) is the address people use.
	PublicURL string
	// AllowAdminUI (REEL_ALLOW_ADMIN_UI) exposes PocketBase's dashboard (/_/) outside development.
	AllowAdminUI bool
	// SABnzbdURL and SABnzbdAPIKey (REEL_SABNZBD_URL, REEL_SABNZBD_API_KEY) are Yard's link to SABnzbd.
	SABnzbdURL    string
	SABnzbdAPIKey string
	// SetupToken (REEL_SETUP_TOKEN, 64 hex characters) is Yard's one-time token. Never logged. Empty: no claim.
	SetupToken string
	// TrustedProxyHeaders (REEL_TRUSTED_PROXY_HEADERS) lists the headers PocketBase reads the client address from.
	// TRUST_PROXY (true or a number of proxies) is the older switch and means X-Forwarded-For here.
	TrustedProxyHeaders string
	// AdminEmail and AdminPassword create the owner on an empty database when no setup token is set.
	AdminEmail    string
	AdminPassword string
	// ResetAdminPassword (not trimmed, 8 characters to 72 bytes) sets the password of ResetAdminEmail's account, or of
	// the owner, at start. Removed again by the person afterwards.
	ResetAdminPassword string
	ResetAdminEmail    string
	// SuiteApps (REEL_SUITE_APPS) is Yard's list of the installed suite apps: "Name=https://address" pairs separated by
	// commas, served at /api/suite/apps for the app switcher. Empty: no switcher.
	SuiteApps string
	// YardURL (REEL_YARD_URL, no trailing slash) and SuiteSecret (REEL_SUITE_SECRET, 64 hex) together make Reel
	// managed by Yard: people come from Yard and sign in with it. Either alone leaves Reel standalone.
	YardURL     string
	SuiteSecret string
	// FrontendDir (FRONTEND_DIR) is where the built app is served from (later slice).
	FrontendDir string
}

// Load reads the configuration through getenv (os.Getenv in production). It returns an error, never echoing a
// secret, for a configuration that must stop the start.
func Load(getenv func(string) string) (Config, error) {
	get := func(k string) string { return strings.TrimSpace(getenv(k)) }
	dev := envBool(get("REEL_DEV")) || get("NODE_ENV") == "development"
	cfg := Config{
		Dev:                 dev,
		SecretKey:           get("SECRET_KEY"),
		DataDir:             or(get("DATA_DIR"), "./data"),
		Host:                or(get("HOST"), "0.0.0.0"),
		Port:                or(get("PORT"), "3014"),
		PublicURL:           strings.TrimRight(get("REEL_PUBLIC_URL"), "/"),
		AllowAdminUI:        envBool(get("REEL_ALLOW_ADMIN_UI")),
		SABnzbdURL:          get("REEL_SABNZBD_URL"),
		SABnzbdAPIKey:       get("REEL_SABNZBD_API_KEY"),
		SetupToken:          get("REEL_SETUP_TOKEN"),
		TrustedProxyHeaders: get("REEL_TRUSTED_PROXY_HEADERS"),
		AdminEmail:          strings.ToLower(get("REEL_ADMIN_EMAIL")),
		AdminPassword:       getenv("REEL_ADMIN_PASSWORD"),
		ResetAdminPassword:  getenv("REEL_RESET_ADMIN_PASSWORD"),
		ResetAdminEmail:     strings.ToLower(get("REEL_RESET_ADMIN_EMAIL")),
		SuiteApps:           get("REEL_SUITE_APPS"),
		YardURL:             strings.TrimRight(get("REEL_YARD_URL"), "/"),
		SuiteSecret:         get("REEL_SUITE_SECRET"),
		FrontendDir:         or(get("FRONTEND_DIR"), "./public"),
	}
	if trust := get("TRUST_PROXY"); cfg.TrustedProxyHeaders == "" && trustProxyOn(trust) {
		cfg.TrustedProxyHeaders = "X-Forwarded-For"
	}

	if cfg.SecretKey == "" {
		if !dev {
			return cfg, errors.New("SECRET_KEY must be set. Generate one with: openssl rand -hex 32")
		}
		cfg.SecretKey = DevSecretKey
	}
	if cfg.SetupToken != "" && !setupTokenPattern.MatchString(cfg.SetupToken) {
		return cfg, errors.New("REEL_SETUP_TOKEN must be 64 hex characters (32 random bytes)")
	}
	if cfg.SuiteSecret != "" && !setupTokenPattern.MatchString(cfg.SuiteSecret) {
		return cfg, errors.New("REEL_SUITE_SECRET must be 64 hex characters (32 random bytes)")
	}
	if cfg.YardURL != "" && cfg.SuiteSecret == "" {
		return cfg, errors.New("REEL_YARD_URL is set but REEL_SUITE_SECRET is not: set both to be managed by Yard, or neither")
	}
	if _, err := strconv.Atoi(cfg.Port); err != nil {
		return cfg, fmt.Errorf("PORT %q is not a number", cfg.Port)
	}
	return cfg, nil
}

// Managed reports whether Yard manages this Reel: both REEL_YARD_URL and REEL_SUITE_SECRET are set.
func (c Config) Managed() bool { return c.YardURL != "" && c.SuiteSecret != "" }

// Addr is the address PocketBase serves on.
func (c Config) Addr() string { return net.JoinHostPort(c.Host, c.Port) }

// PocketBaseDir is PocketBase's data directory, inside DATA_DIR beside the picture cache.
func (c Config) PocketBaseDir() string { return filepath.Join(c.DataDir, "pb_data") }

// ProxyHeaders is TrustedProxyHeaders as a list, blanks dropped.
func (c Config) ProxyHeaders() []string {
	var out []string
	for _, p := range strings.Split(c.TrustedProxyHeaders, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// trustProxyOn reads TRUST_PROXY: true, yes or a positive number. PocketBase cannot count proxies, so
// any of them means "read X-Forwarded-For from the right".
func trustProxyOn(v string) bool {
	v = strings.ToLower(v)
	if v == "true" || v == "yes" {
		return true
	}
	n, err := strconv.Atoi(v)
	return err == nil && n > 0
}

func envBool(v string) bool {
	b, err := strconv.ParseBool(v)
	return err == nil && b
}

func or(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
