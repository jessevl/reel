// @file subsites.go
// @description Clients for the subtitle sites that need no key: Podnapisi (films and series) and Gestdown (series;
// Addic7ed's subtitles as JSON). What they share: the query and candidate shapes, a gentle HTTP client (one call a
// second per site, answers capped, links that leave the site's host refused, errors without URLs), and the error
// kinds the subtitle service turns into a site's state.
// Used by: internal/outside (builds them), internal/subtitles (searches and downloads).
//
// Adapted from HolyArrs (AGPL-3.0), app/backend/internal/subtitles/sites/sites.go and adapters.go. The answer shapes
// follow each site's public API and are checked against recorded replies (testdata), never against the live sites.
package subsites

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Query is what a search asks a site for.
type Query struct {
	Kind      string // "film" or "episode"
	Title     string // the film's or the series' name
	Year      int
	Season    int
	Episode   int
	IMDBID    string // "tt0101"
	TMDBID    int
	TVDBID    int
	Languages []string // two-letter codes
}

// Candidate is one subtitle a site offers.
type Candidate struct {
	Site            string   // "podnapisi", "gestdown"
	ID              string   // the site's own id
	Language        string   // two-letter code
	Releases        []string // the release names the subtitle was made for
	Title           string
	Year            int
	Season          int
	Episode         int
	MatchedByID     bool // the site found it by the title's own id
	HearingImpaired bool
	Forced          bool // foreign parts only
	FPS             float64
	Corrected       bool
	Trusted         bool
	Downloads       int
	Link            string // where Download fetches it; never shown
}

// Error kinds.
const (
	KindDown       = "down"       // no answer, a timeout, a 5xx
	KindRefused    = "refused"    // 401, 403, 429
	KindUnreadable = "unreadable" // an answer Reel cannot read
)

// Error is a failed call to a site. It never holds a URL, so it is safe to log and show.
type Error struct {
	Kind string
	Msg  string
}

func (e *Error) Error() string { return "subtitle site " + e.Kind + ": " + e.Msg }

// KindOf returns the kind of a site error ("" for none, KindDown for anything that is not an *Error).
func KindOf(err error) string {
	if err == nil {
		return ""
	}
	var se *Error
	if errors.As(err, &se) {
		return se.Kind
	}
	return KindDown
}

// Caps on the size of an answer.
const (
	maxSearchBody   = 4 << 20
	maxDownloadBody = 8 << 20
	defaultGap      = time.Second
	defaultTimeout  = 20 * time.Second
)

// client is the HTTP part each site shares.
type client struct {
	base      *url.URL
	http      *http.Client
	userAgent string
	gap       time.Duration

	mu   sync.Mutex
	last time.Time
}

func newClient(base, userAgent string, h *http.Client) (*client, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return nil, errors.New("a subtitle site needs an http or https address without a user name")
	}
	if h == nil {
		h = &http.Client{Timeout: defaultTimeout}
	}
	cp := *h
	cp.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
			return errors.New("the site redirected to another host; refused")
		}
		return nil
	}
	if userAgent == "" {
		userAgent = "Reel/1.0"
	}
	return &client{base: u, http: &cp, userAgent: userAgent, gap: defaultGap}, nil
}

// wait spaces calls to one site by the gap.
func (c *client) wait(ctx context.Context) error {
	c.mu.Lock()
	at := time.Now()
	if next := c.last.Add(c.gap); next.After(at) {
		at = next
	}
	c.last = at
	c.mu.Unlock()
	if d := time.Until(at); d > 0 {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// ref resolves a path (with its query) against the site's address; the result must stay on the site's host.
func (c *client) ref(p string) (string, error) {
	if !strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "http") {
		return "", &Error{Kind: KindUnreadable, Msg: "the site sent a link Reel cannot follow"}
	}
	u, err := c.base.Parse(p)
	if err != nil || u.Host != c.base.Host || u.Scheme != c.base.Scheme {
		return "", &Error{Kind: KindUnreadable, Msg: "the site pointed at another address"}
	}
	if strings.HasPrefix(p, "/") && c.base.Path != "" {
		u.Path = c.base.Path + u.Path
	}
	return u.String(), nil
}

// get fetches a path on the site. With missingOK, a 404 answers nil and no error.
func (c *client) get(ctx context.Context, p, accept string, limit int64, missingOK bool) ([]byte, error) {
	raw, err := c.ref(p)
	if err != nil {
		return nil, err
	}
	if err := c.wait(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, &Error{Kind: KindUnreadable, Msg: "bad site address"}
	}
	req.Header.Set("User-Agent", c.userAgent)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // drop the URL
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return nil, &Error{Kind: KindDown, Msg: "the site did not answer in time"}
		}
		return nil, &Error{Kind: KindDown, Msg: "the site could not be reached"}
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, &Error{Kind: KindDown, Msg: "reading the answer failed"}
	}
	switch {
	case resp.StatusCode == http.StatusNotFound && missingOK:
		return nil, nil
	case resp.StatusCode == http.StatusTooManyRequests, resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		return nil, &Error{Kind: KindRefused, Msg: resp.Status}
	case resp.StatusCode >= 500:
		return nil, &Error{Kind: KindDown, Msg: resp.Status}
	case resp.StatusCode != http.StatusOK:
		return nil, &Error{Kind: KindUnreadable, Msg: resp.Status}
	}
	if int64(len(out)) > limit {
		return nil, &Error{Kind: KindUnreadable, Msg: fmt.Sprintf("the answer is over %d bytes", limit)}
	}
	return out, nil
}

// SetGap changes the shortest time between two calls to the site (tests use 0).
func (p *Podnapisi) SetGap(d time.Duration) { p.c.mu.Lock(); p.c.gap = d; p.c.mu.Unlock() }

// SetGap changes the shortest time between two calls to the site (tests use 0).
func (g *Gestdown) SetGap(d time.Duration) { g.c.mu.Lock(); g.c.gap = d; g.c.mu.Unlock() }

func unreadable(what string, err error) error {
	return &Error{Kind: KindUnreadable, Msg: what + ": " + err.Error()}
}

func two(n int) string { return fmt.Sprintf("%02d", n) }

// SameName compares names ignoring case and every character but letters and digits.
func SameName(a, b string) bool { return Fold(a) == Fold(b) && Fold(a) != "" }

// Fold keeps the letters and digits of s in lower case.
func Fold(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}
