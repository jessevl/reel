// @file server.go
// @description Setup wires Reel onto a PocketBase app: the services (library, acquire, play, discover, people, problems), their hooks on each other, middleware and routes. cmd/reel calls it once and starts the returned scheduler.
// Used by: cmd/reel, tests (through testutil.NewServer).
//
// OnServe order: the owner from the environment, the password reset, the owner's superuser, PocketBase's settings
// (public URL, trusted proxy headers), seeded settings and profiles, then middleware and routes. Routes: /health,
// the claim, /v1 (signed in), /images and /stream (public; stream URLs carry a signed token), the app.
package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/jessevl/frameer/go/ratelimit"
	kitstatic "github.com/jessevl/frameer/go/static"

	"reel/internal/accounts"
	"reel/internal/acquire"
	"reel/internal/config"
	"reel/internal/discover"
	"reel/internal/health"
	"reel/internal/images"
	"reel/internal/jobs"
	"reel/internal/library"
	"reel/internal/logbook"
	"reel/internal/outside"
	"reel/internal/people"
	"reel/internal/play"
	"reel/internal/probe"
	"reel/internal/problems"
	"reel/internal/ratings"
	"reel/internal/settings"
	"reel/internal/setup"
	"reel/internal/subtitles"
	"reel/internal/suite"
	"reel/internal/tv"
)

// Option adjusts what Setup wires; tests use them.
type Option func(*Services)

// WithClients lets a test adjust the outside clients (stub servers) before routes are registered.
func WithClients(fn func(*outside.Clients)) Option {
	return func(s *Services) { fn(s.Clients) }
}

// Services are Reel's parts, for cmd/reel and tests.
type Services struct {
	Settings *settings.Service
	Clients  *outside.Clients
	Images   *images.Cache
	Library  *library.Service
	Acquire  *acquire.Service
	Play     *play.Service
	// TV plays on paired Apple TVs, commanded from the server (internal/tv).
	TV        *tv.Service
	Discover  *discover.Service
	Problems  *problems.Service
	Subtitles *subtitles.Service
	Scheduler *jobs.Scheduler
	// Ratings are OMDb's scores beside TMDB's; Ratings.Health is the Health page's OMDb check.
	Ratings *ratings.Service
}

// streamKey derives the key that signs stream URLs from SECRET_KEY, so it survives restarts and never equals it.
func streamKey(secret string) []byte {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte("lido stream urls v1")) // This label derives the signing key: changing it would invalidate every signed URL.
	return m.Sum(nil)
}

// Setup registers Reel's hooks and, on serve, its start-up work, middleware and routes.
func Setup(app core.App, cfg config.Config, version string, opts ...Option) *Services {
	svc := settings.New(app, cfg.SecretKey)
	clients := outside.New(svc)
	img := images.New(filepath.Join(cfg.DataDir, "images"))
	prober := &probe.Prober{Timeout: 60 * time.Second}
	lib := library.New(app, svc, clients, img, prober)
	acq := acquire.New(app, svc, clients, lib, cfg.SecretKey)
	pl := play.New(app, svc, clients, lib, prober, cfg.DataDir, streamKey(cfg.SecretKey))
	disc := discover.New(app, svc, clients, lib)
	probs := problems.New(app, acq)
	rat := ratings.New(app, svc, clients)
	subs := subtitles.New(app, svc, clients, lib)
	pl.Subs = subs
	tvs := tv.New(svc, pl)
	s := &Services{
		Settings: svc, Clients: clients, Images: img, Library: lib, Acquire: acq, Play: pl, TV: tvs, Discover: disc, Problems: probs, Ratings: rat, Subtitles: subs,
		Scheduler: &jobs.Scheduler{Acquire: acq, Library: lib, Play: pl, Discover: disc, Settings: svc, Log: app.Logger(), App: app},
	}
	for _, opt := range opts {
		opt(s)
	}
	// A title followed (added, or followed again) is searched for at once; an imported file gets its subtitles.
	lib.OnAdded = func(titleID string) {
		if _, err := clients.SAB(); err != nil {
			return
		}
		acq.SearchInBackground(titleID, nil, "added")
	}
	lib.OnImported = subs.OnArrived
	// A person fixing a file's subtitles closes its subtitle problems; Activity › Subtitles lists the open ones.
	subs.OnFixed = func(fileID string) { probs.SubtitlesFixed(fileID, "", "") }
	subs.OpenProblems = probs.OpenSubtitleProblems

	// A file replaced by an import closes the problems reported on it.
	lib.OnReplaced = probs.FileReplaced

	logMask.Register(app)
	// The log masks the secrets Reel holds wherever they appear.
	maskSecretsInLog(svc, acq.IndexerKeys)
	registerHealthChecks(app, s)
	managed := suite.New(cfg, slog.Default())
	accounts.RegisterHooks(app, managed.On())
	managed.RegisterHooks(app)
	// A person whose access ends (disabled or removed) loses their signed stream links and TV playback at once.
	if managed.On() {
		managed.OnAccess = func(userID string, enabled bool) {
			if enabled {
				pl.Restore(userID)
				return
			}
			pl.Revoke(userID)
			tvs.StopFor(userID)
		}
	}
	failures := ratelimit.NewAuthFailures()
	claim := setup.New(cfg, failures)

	bindSuperuserHomeOnly(app, managed)

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		log := app.Logger()
		if err := accounts.CreateOwnerFromEnv(app, cfg, log); err != nil {
			return fmt.Errorf("initial owner: %w", err)
		}
		if err := accounts.ResetPassword(app, cfg, log, managed.On()); err != nil {
			return fmt.Errorf("reset admin password: %w", err)
		}
		if managed.On() {
			// Under Yard the database admin is its own account, off until Yard switches it on: no other superuser stays.
			if err := accounts.ManagedStart(app, log); err != nil {
				return fmt.Errorf("managed accounts: %w", err)
			}
			// PocketBase would make a temporary installer superuser and print a /_/ link when none exists: never under Yard.
			se.InstallerFunc = nil
		} else if err := accounts.EnsureOwnerSuperuser(app, log); err != nil {
			return fmt.Errorf("owner superuser: %w", err)
		}
		if err := applySettings(app, cfg); err != nil {
			return fmt.Errorf("settings: %w", err)
		}
		if err := svc.Seed(); err != nil {
			return fmt.Errorf("seed settings: %w", err)
		}
		if cfg.SABnzbdURL != "" && cfg.SABnzbdAPIKey != "" && svc.String("sabnzbd.url") == "" {
			if err := svc.Update(map[string]any{"sabnzbd.url": cfg.SABnzbdURL, "sabnzbd.api_key": cfg.SABnzbdAPIKey}, settings.SystemScope); err != nil {
				return fmt.Errorf("SABnzbd from the environment: %w", err)
			}
		}
		if err := acq.Start(); err != nil {
			return fmt.Errorf("seed profiles: %w", err)
		}
		if err := ensureOwnerAdmin(app); err != nil {
			return fmt.Errorf("owner admin: %w", err)
		}
		if err := logbook.Default().Open(filepath.Join(cfg.DataDir, "logs")); err != nil {
			log.Warn("the log folder cannot be used; lines are kept in memory only", "error", err)
		}
		logbook.Info(logbook.Reel, "Reel "+version+" started.")

		// Security first, so even the health response carries the headers.
		se.Router.Bind(forgetDeadTokenMiddleware())
		se.Router.BindFunc(securityMiddleware(app, cfg, failures, managed))
		se.Router.GET("/health", publicHealth(app, version, svc, s.Scheduler.Running))
		claim.RegisterRoutes(se.Router)
		img.Register(se.Router)
		pl.RegisterStreams(se.Router)
		registerSuiteApps(se.Router, cfg.SuiteApps)
		suite.RegisterRoutes(se.Router, managed)
		if managed.On() {
			if err := pl.LoadRevoked(); err != nil {
				return fmt.Errorf("revoked stream people: %w", err)
			}
		}
		g := registerV1(se.Router)
		(&people.Routes{Settings: svc, Managed: managed.On(), YardURL: managed.YardURL()}).Register(g)
		(&settingsRoutes{Settings: svc, Clients: clients, Images: img, Ratings: rat}).Register(g)
		lib.Register(g)
		acq.Register(g)
		pl.Register(g)
		tvs.Register(g)
		subs.Register(g)
		disc.Register(g)
		probs.Register(g)
		s.Scheduler.Register(g)
		(&logbook.Routes{Book: logbook.Default()}).Register(g)
		(&health.Routes{Engine: health.Default()}).Register(g)
		rat.Register(g)
		// Last, so every route above wins; the app answers what is left.
		se.Router.Any("/{path...}", kitstatic.Fallback(kitstatic.BuildFS(cfg.FrontendDir), apiPrefixes))
		return se.Next()
	})
	return s
}

// ensureOwnerAdmin makes the owner an admin (Yard's claim and the environment create the owner without the flag).
func ensureOwnerAdmin(app core.App) error {
	owner, err := accounts.FindOwner(app)
	if err != nil || owner == nil || owner.GetBool("admin") {
		return nil
	}
	owner.Set("admin", true)
	return app.Save(owner)
}
