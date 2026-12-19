// @file outside.go
// @description The outside clients Reel uses (TMDB, SABnzbd, Newznab, OpenSubtitles, Podnapisi, Gestdown, Trakt, OMDb), built from the settings and rebuilt when a key or address changes. A service that is not set up answers ErrNotSetUp with a sentence that says where to set it up.
// Used by: internal/library, internal/acquire, internal/discover, internal/play, internal/server.
//
// The clients are built lazily and cached; settings.OnUpdate drops the cache of the clients whose keys changed, so a
// new API key takes effect on the next call without a restart. Tests replace clients with Set*.
package outside

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"reel/internal/newznab"
	"reel/internal/omdb"
	"reel/internal/opensubs"
	"reel/internal/sabnzbd"
	"reel/internal/settings"
	"reel/internal/subsites"
	"reel/internal/tmdb"
	"reel/internal/trakt"
)

// UserAgent is sent to every outside service that asks for one.
const UserAgent = "Reel/1.0 (+https://github.com/jessevl/reel)"

// ErrNotSetUp means a service has no key or address yet. Its message is safe to show.
type ErrNotSetUp struct{ Service, Where string }

func (e ErrNotSetUp) Error() string {
	return e.Service + " is not set up yet. Add it in Settings › " + e.Where + "."
}

// IsNotSetUp reports whether err is an ErrNotSetUp.
func IsNotSetUp(err error) bool {
	var e ErrNotSetUp
	return errors.As(err, &e)
}

// Clients hands out the outside clients.
type Clients struct {
	settings *settings.Service
	http     *http.Client

	mu      sync.Mutex
	tmdb    *tmdb.Client
	sab     *sabnzbd.Client
	opensub *opensubs.Client
	trakt   *trakt.Client
	nzb     *newznab.Client
	omdb    *omdb.Client
	podnap  *subsites.Podnapisi
	gestd   *subsites.Gestdown
	fixed   map[string]bool // clients set by tests, never rebuilt
}

// New returns the registry and subscribes it to settings changes.
func New(svc *settings.Service) *Clients {
	c := &Clients{settings: svc, http: &http.Client{Timeout: 60 * time.Second}, fixed: map[string]bool{}}
	nzb := newznab.New()
	nzb.UserAgent = UserAgent
	c.nzb = nzb
	if svc != nil {
		svc.OnUpdate(func(scope string, keys []string) {
			if scope != settings.SystemScope {
				return
			}
			c.mu.Lock()
			defer c.mu.Unlock()
			for _, k := range keys {
				switch {
				case strings.HasPrefix(k, "tmdb.") && !c.fixed["tmdb"]:
					c.tmdb = nil
				case strings.HasPrefix(k, "sabnzbd.") && !c.fixed["sab"]:
					c.sab = nil
				case strings.HasPrefix(k, "opensubtitles.") && !c.fixed["opensub"]:
					c.opensub = nil
				case strings.HasPrefix(k, "trakt.") && !c.fixed["trakt"]:
					c.trakt = nil
				case strings.HasPrefix(k, "omdb.") && !c.fixed["omdb"]:
					c.omdb = nil
				}
			}
		})
	}
	return c
}

// TMDB returns the TMDB client, or ErrNotSetUp without a key.
func (c *Clients) TMDB() (*tmdb.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tmdb != nil {
		return c.tmdb, nil
	}
	key := c.settings.String("tmdb.api_key")
	if key == "" {
		return nil, ErrNotSetUp{"TMDB", "Services"}
	}
	t := tmdb.New(key)
	if lang := c.settings.String("tmdb.language"); lang != "" {
		t.Language = lang
	}
	if region := c.settings.String("tmdb.region"); region != "" {
		t.Region = region
	}
	c.tmdb = t
	return t, nil
}

// Region is the country used for where-to-watch and release dates.
func (c *Clients) Region() string {
	if r := c.settings.String("tmdb.region"); r != "" {
		return r
	}
	return "US"
}

// SAB returns the SABnzbd client, or ErrNotSetUp without an address and key.
func (c *Clients) SAB() (*sabnzbd.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sab != nil {
		return c.sab, nil
	}
	url, key := c.settings.String("sabnzbd.url"), c.settings.String("sabnzbd.api_key")
	if url == "" || key == "" {
		return nil, ErrNotSetUp{"SABnzbd", "Downloads"}
	}
	c.sab = sabnzbd.New(url, key)
	return c.sab, nil
}

// Newznab returns the shared indexer client (indexers carry their own keys).
func (c *Clients) Newznab() *newznab.Client { return c.nzb }

// OpenSubtitles returns the OpenSubtitles client, or ErrNotSetUp without a key and account.
func (c *Clients) OpenSubtitles() (*opensubs.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.opensub != nil {
		return c.opensub, nil
	}
	key := c.settings.String("opensubtitles.api_key")
	user, pass := c.settings.String("opensubtitles.username"), c.settings.String("opensubtitles.password")
	if key == "" || user == "" || pass == "" {
		return nil, ErrNotSetUp{"OpenSubtitles", "Subtitles"}
	}
	c.opensub = &opensubs.Client{APIKey: key, Username: user, Password: pass, UserAgent: "Reel v1.0"}
	return c.opensub, nil
}

// Trakt returns the Trakt client, or ErrNotSetUp without a client id.
func (c *Clients) Trakt() (*trakt.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.trakt != nil {
		return c.trakt, nil
	}
	id := c.settings.String("trakt.client_id")
	if id == "" {
		return nil, ErrNotSetUp{"Trakt", "Services"}
	}
	c.trakt = &trakt.Client{ClientID: id}
	return c.trakt, nil
}

// OMDb returns the OMDb client (ratings beside TMDB's), or ErrNotSetUp without a key. It is optional: without it
// title pages show TMDB's rating only.
func (c *Clients) OMDb() (*omdb.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.omdb != nil {
		return c.omdb, nil
	}
	key := c.settings.String("omdb.api_key")
	if key == "" {
		return nil, ErrNotSetUp{"OMDb", "Services"}
	}
	c.omdb = omdb.New(key)
	return c.omdb, nil
}

// SetOMDb replaces the OMDb client (tests).
func (c *Clients) SetOMDb(o *omdb.Client) {
	c.mu.Lock()
	c.omdb = o
	c.fixed["omdb"] = true
	c.mu.Unlock()
}

// Podnapisi returns the Podnapisi client. The site needs no key; whether Reel uses it is a setting
// (subtitles.sites.podnapisi) the subtitle service reads.
func (c *Clients) Podnapisi() *subsites.Podnapisi {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.podnap == nil {
		c.podnap, _ = subsites.NewPodnapisi("", UserAgent, c.http)
	}
	return c.podnap
}

// Gestdown returns the Gestdown client (series subtitles from Addic7ed; no key).
func (c *Clients) Gestdown() *subsites.Gestdown {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gestd == nil {
		c.gestd, _ = subsites.NewGestdown("", UserAgent, c.http)
	}
	return c.gestd
}

// SetPodnapisi replaces the Podnapisi client (tests).
func (c *Clients) SetPodnapisi(p *subsites.Podnapisi) { c.mu.Lock(); c.podnap = p; c.mu.Unlock() }

// SetGestdown replaces the Gestdown client (tests).
func (c *Clients) SetGestdown(g *subsites.Gestdown) { c.mu.Lock(); c.gestd = g; c.mu.Unlock() }

// HTTP is a plain client for fetching images from TMDB's image host.
func (c *Clients) HTTP() *http.Client { return c.http }

// SetTMDB replaces the TMDB client (tests).
func (c *Clients) SetTMDB(t *tmdb.Client) {
	c.mu.Lock()
	c.tmdb = t
	c.fixed["tmdb"] = true
	c.mu.Unlock()
}

// SetSAB replaces the SABnzbd client (tests).
func (c *Clients) SetSAB(s *sabnzbd.Client) {
	c.mu.Lock()
	c.sab = s
	c.fixed["sab"] = true
	c.mu.Unlock()
}

// SetNewznab replaces the indexer client (tests).
func (c *Clients) SetNewznab(n *newznab.Client) { c.mu.Lock(); c.nzb = n; c.mu.Unlock() }

// SetOpenSubtitles replaces the OpenSubtitles client (tests).
func (c *Clients) SetOpenSubtitles(o *opensubs.Client) {
	c.mu.Lock()
	c.opensub = o
	c.fixed["opensub"] = true
	c.mu.Unlock()
}

// SetTrakt replaces the Trakt client (tests).
func (c *Clients) SetTrakt(t *trakt.Client) {
	c.mu.Lock()
	c.trakt = t
	c.fixed["trakt"] = true
	c.mu.Unlock()
}
