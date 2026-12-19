// @file trakt.go
// @description Reads public Trakt lists and watchlists with only a client id (no OAuth), so a household member can
// paste a list link and Reel imports its films and series by TMDB id. Seasons and episodes on a list count as their
// show; people are skipped. Rules: the client id goes only in the trakt-api-key header and never into an error; pages
// are followed up to a fixed cap; bodies are capped at 5 MB; every request runs under a context (20 s default).
// Used by: list imports (watchlist sync).
package trakt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is Trakt's API root.
const DefaultBaseURL = "https://api.trakt.tv"

const (
	defaultTimeout = 20 * time.Second
	maxBody        = 5 << 20
	pageLimit      = 100
	maxPages       = 50 // 5000 items: far beyond any household list, small enough to bound a runaway loop
)

var (
	// ErrNotFound: no such user or list, or a private list (Trakt hides those behind 404 without OAuth).
	ErrNotFound = errors.New("trakt: list not found or private")
	// ErrAuth: the client id was refused, or the list is private.
	ErrAuth = errors.New("trakt: unauthorized, check the client id or the list's privacy")
)

// StatusError is any other non-2xx answer.
type StatusError struct {
	Status int
	Path   string
}

func (e *StatusError) Error() string { return fmt.Sprintf("trakt: GET %s: HTTP %d", e.Path, e.Status) }

type Client struct {
	ClientID string
	BaseURL  string
	HTTP     *http.Client
}

// ListItem is one film or show; ids are 0/"" when Trakt does not know them.
type ListItem struct {
	Type   string `json:"type"` // movie | show
	Title  string `json:"title"`
	Year   int    `json:"year"`
	TMDBID int    `json:"tmdb_id"`
	IMDBID string `json:"imdb_id"`
	TVDBID int    `json:"tvdb_id"`
}

var defaultHTTP = &http.Client{Timeout: defaultTimeout}

func (c *Client) httpClient() *http.Client {
	if c.HTTP == nil {
		return defaultHTTP
	}
	return c.HTTP
}

func (c *Client) baseURL() string {
	if c.BaseURL == "" {
		return DefaultBaseURL
	}
	return strings.TrimRight(c.BaseURL, "/")
}

// ListItems reads a user's public list. Slug "watchlist" reads the watchlist instead.
func (c *Client) ListItems(ctx context.Context, user, slug string) ([]ListItem, error) {
	if !validName(user) || !validName(slug) {
		return nil, fmt.Errorf("trakt: invalid user or list name")
	}
	if slug == "watchlist" {
		return c.Watchlist(ctx, user)
	}
	return c.items(ctx, "/users/"+url.PathEscape(user)+"/lists/"+url.PathEscape(slug)+"/items")
}

// Watchlist reads a user's watchlist; it must be public on Trakt.
func (c *Client) Watchlist(ctx context.Context, user string) ([]ListItem, error) {
	if !validName(user) {
		return nil, fmt.Errorf("trakt: invalid user name")
	}
	return c.items(ctx, "/users/"+url.PathEscape(user)+"/watchlist")
}

type ids struct {
	Trakt int    `json:"trakt"`
	TMDB  int    `json:"tmdb"`
	IMDB  string `json:"imdb"`
	TVDB  int    `json:"tvdb"`
}

type media struct {
	Title string `json:"title"`
	Year  int    `json:"year"`
	IDs   ids    `json:"ids"`
}

type rawItem struct {
	Type  string `json:"type"`
	Movie *media `json:"movie"`
	Show  *media `json:"show"`
}

func (c *Client) items(ctx context.Context, path string) ([]ListItem, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultTimeout)
		defer cancel()
	}
	var out []ListItem
	seen := map[string]bool{}
	for page := 1; page <= maxPages; page++ {
		raw, pageCount, err := c.page(ctx, path, page)
		if err != nil {
			return nil, err
		}
		for _, r := range raw {
			var it ListItem
			switch {
			case r.Type == "movie" && r.Movie != nil:
				it = toItem("movie", r.Movie)
			case (r.Type == "show" || r.Type == "season" || r.Type == "episode") && r.Show != nil:
				it = toItem("show", r.Show)
			default:
				continue
			}
			key := it.Type + ":" + strconv.Itoa(r.idOf()) + ":" + it.Title
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, it)
		}
		if pageCount <= page {
			break
		}
	}
	return out, nil
}

func (r rawItem) idOf() int {
	if r.Type == "movie" {
		return r.Movie.IDs.Trakt
	}
	return r.Show.IDs.Trakt
}

func toItem(typ string, m *media) ListItem {
	return ListItem{Type: typ, Title: m.Title, Year: m.Year, TMDBID: m.IDs.TMDB, IMDBID: m.IDs.IMDB, TVDBID: m.IDs.TVDB}
}

// page fetches one page; pageCount comes from X-Pagination-Page-Count (1 when absent: an unpaginated answer).
func (c *Client) page(ctx context.Context, path string, page int) ([]rawItem, int, error) {
	q := url.Values{"page": {strconv.Itoa(page)}, "limit": {strconv.Itoa(pageLimit)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL()+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, 0, fmt.Errorf("trakt: GET %s: bad request", path)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("trakt-api-version", "2")
	req.Header.Set("trakt-api-key", c.ClientID)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, 0, fmt.Errorf("trakt: GET %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, 0, fmt.Errorf("trakt: GET %s: read body: %w", path, err)
	}
	if len(body) > maxBody {
		return nil, 0, fmt.Errorf("trakt: GET %s: body larger than %d bytes", path, maxBody)
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, 0, fmt.Errorf("%w: %s", ErrNotFound, path)
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, 0, fmt.Errorf("%w: %s", ErrAuth, path)
	case resp.StatusCode != http.StatusOK:
		return nil, 0, &StatusError{Status: resp.StatusCode, Path: path}
	}
	var raw []rawItem
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, 0, fmt.Errorf("trakt: GET %s: decode: %w", path, err)
	}
	pageCount := 1
	if n, err := strconv.Atoi(resp.Header.Get("X-Pagination-Page-Count")); err == nil {
		pageCount = n
	}
	return raw, pageCount, nil
}

// nameRe is Trakt's user/slug alphabet (slugs are lowercase-dashed; usernames may carry dots, underscores, capitals).
var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

func validName(s string) bool { return nameRe.MatchString(s) }

// ParseListURL reads "https://trakt.tv/users/x/lists/y[?...]", ".../users/x/watchlist" (slug "watchlist"), or the
// short forms "x/y" and "x/watchlist".
func ParseListURL(u string) (user, slug string, ok bool) {
	u = strings.TrimSpace(u)
	var parts []string
	if strings.Contains(u, "://") || strings.HasPrefix(u, "trakt.tv/") || strings.HasPrefix(u, "app.trakt.tv/") || strings.HasPrefix(u, "www.trakt.tv/") {
		if !strings.Contains(u, "://") {
			u = "https://" + u
		}
		p, err := url.Parse(u)
		if err != nil || (p.Scheme != "https" && p.Scheme != "http") {
			return "", "", false
		}
		h := strings.ToLower(p.Hostname())
		if h != "trakt.tv" && !strings.HasSuffix(h, ".trakt.tv") {
			return "", "", false
		}
		parts = strings.Split(strings.Trim(p.Path, "/"), "/")
		switch {
		case len(parts) == 4 && parts[0] == "users" && parts[2] == "lists":
			user, slug = parts[1], parts[3]
		case len(parts) == 3 && parts[0] == "users" && parts[2] == "watchlist":
			user, slug = parts[1], "watchlist"
		default:
			return "", "", false
		}
	} else {
		if i := strings.IndexAny(u, "?#"); i >= 0 {
			u = u[:i]
		}
		parts = strings.Split(strings.Trim(u, "/"), "/")
		if len(parts) != 2 {
			return "", "", false
		}
		user, slug = parts[0], parts[1]
	}
	if !validName(user) || !validName(slug) {
		return "", "", false
	}
	return user, slug, true
}
