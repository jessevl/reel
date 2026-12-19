// @file client.go
// @description The TMDB v3 HTTP client: authentication (v3 key or v4 read token), pacing, one retry on 429, a capped body
// read and a small TTL cache. Rules: the key never appears in an error, a log line or a cache key; every request runs
// under a context (20 s when the caller gives no deadline); bodies over 5 MB are refused.
// Used by: every method in this package (details.go, lists.go).
package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultBaseURL is TMDB's v3 API root.
const DefaultBaseURL = "https://api.themoviedb.org/3"

const (
	defaultTimeout = 20 * time.Second
	maxBody        = 5 << 20

	// Details change rarely within a day; lists move faster but are expensive to refetch page by page.
	ttlDetails = time.Hour
	ttlLists   = 6 * time.Hour
	cacheMax   = 2000

	// TMDB tolerates roughly 40-50 requests per second per IP; 30 leaves room for a second client on the same host.
	ratePerSecond = 30
	rateBurst     = 10
	maxRetryAfter = 5 * time.Second
)

var (
	// ErrNotFound matches (errors.Is) a 404 from TMDB: a removed or never-existing id.
	ErrNotFound = errors.New("tmdb: not found")
	// ErrAuth matches (errors.Is) a 401: the key or token is missing, wrong or revoked.
	ErrAuth = errors.New("tmdb: unauthorized, check the API key")
)

// StatusError is any non-2xx answer. Message is TMDB's status_message, which never echoes the key.
type StatusError struct {
	Status  int
	Path    string
	Message string
}

func (e *StatusError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("tmdb: GET %s: HTTP %d", e.Path, e.Status)
	}
	return fmt.Sprintf("tmdb: GET %s: HTTP %d: %s", e.Path, e.Status, e.Message)
}

// Is lets callers test errors.Is(err, ErrNotFound) / ErrAuth while still reading the status code.
func (e *StatusError) Is(target error) bool {
	return (target == ErrNotFound && e.Status == http.StatusNotFound) ||
		(target == ErrAuth && e.Status == http.StatusUnauthorized)
}

// Client talks to TMDB. Fields may be changed before first use; zero values fall back to the defaults New sets.
type Client struct {
	// APIKey is a v3 key (sent as the api_key query parameter) or a v4 read access token (a JWT, so it starts with
	// "eyJ"; sent as a Bearer header).
	APIKey string
	// Language is asked for first (default "en-US").
	Language string
	// FallbackLanguage fills blank overviews and names (default "en-US"). Set it equal to Language to turn it off.
	FallbackLanguage string
	// Region drives upcoming movies and the provider list (default "US").
	Region  string
	BaseURL string
	HTTP    *http.Client

	once    sync.Once
	limiter *bucket
	cache   *ttlCache
}

// New returns a client with the defaults: American English, the United States.
func New(apiKey string) *Client {
	return &Client{
		APIKey:           apiKey,
		Language:         "en-US",
		FallbackLanguage: "en-US",
		Region:           "US",
		BaseURL:          DefaultBaseURL,
		HTTP:             &http.Client{Timeout: defaultTimeout},
	}
}

var defaultHTTP = &http.Client{Timeout: defaultTimeout}

func (c *Client) init() {
	c.once.Do(func() {
		c.limiter = newBucket(ratePerSecond, rateBurst)
		c.cache = newCache(cacheMax)
	})
}

// ClearCache drops every cached answer, e.g. after the language or key changes in settings.
func (c *Client) ClearCache() {
	c.init()
	c.cache.clear()
}

func (c *Client) language() string {
	if c.Language == "" {
		return "en-US"
	}
	return c.Language
}

func (c *Client) fallbackLanguage() string {
	if c.FallbackLanguage == "" {
		return "en-US"
	}
	return c.FallbackLanguage
}

func (c *Client) region() string {
	if c.Region == "" {
		return "US"
	}
	return strings.ToUpper(c.Region)
}

// iso639 is the language part of Language ("en" of "en-US"), which TMDB uses for image and video filters.
func (c *Client) iso639() string {
	l, _, _ := strings.Cut(c.language(), "-")
	return strings.ToLower(l)
}

// Logo picks a title's logo: in the household's language, then in English, then without text, by votes.
func (c *Client) Logo(logos []Image) string {
	best, bestRank, bestVote := "", 3, -1.0
	for _, l := range logos {
		r := 3
		switch l.ISO6391 {
		case c.iso639():
			r = 0
		case "en":
			r = 1
		case "":
			r = 2
		}
		if r < bestRank || r == bestRank && r < 3 && l.VoteAverage > bestVote {
			best, bestRank, bestVote = l.FilePath, r, l.VoteAverage
		}
	}
	return best
}

func (c *Client) baseURL() string {
	if c.BaseURL == "" {
		return DefaultBaseURL
	}
	return strings.TrimRight(c.BaseURL, "/")
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP == nil {
		return defaultHTTP
	}
	return c.HTTP
}

func (c *Client) bearer() bool { return strings.HasPrefix(c.APIKey, "eyJ") }

// langParams starts a query with the client's language; most endpoints take it.
func (c *Client) langParams() url.Values {
	return url.Values{"language": {c.language()}}
}

// get fetches path+params (params never hold the key), serving and filling the cache when ttl > 0, and decodes into out.
func (c *Client) get(ctx context.Context, path string, params url.Values, ttl time.Duration, out any) error {
	c.init()
	if params == nil {
		params = url.Values{}
	}
	params.Del("api_key")
	key := path + "?" + params.Encode()
	if ttl > 0 {
		if body, ok := c.cache.get(key); ok {
			return decode(body, path, out)
		}
	}
	body, err := c.fetch(ctx, path, params)
	if err != nil {
		return err
	}
	// Decode before caching so a body that does not parse is never served again.
	if err := decode(body, path, out); err != nil {
		return err
	}
	if ttl > 0 {
		c.cache.put(key, body, ttl)
	}
	return nil
}

func decode(body []byte, path string, out any) error {
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("tmdb: decode %s: %w", path, err)
	}
	return nil
}

// fetch performs the GET with pacing and a single retry on 429.
func (c *Client) fetch(ctx context.Context, path string, params url.Values) ([]byte, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultTimeout)
		defer cancel()
	}
	for attempt := 0; ; attempt++ {
		if err := c.limiter.wait(ctx); err != nil {
			return nil, fmt.Errorf("tmdb: GET %s: %w", path, err)
		}
		status, header, body, err := c.do(ctx, path, params)
		if err != nil {
			return nil, err
		}
		if status == http.StatusTooManyRequests && attempt == 0 {
			if err := sleep(ctx, retryAfter(header)); err != nil {
				return nil, fmt.Errorf("tmdb: GET %s: %w", path, err)
			}
			continue
		}
		if status >= 200 && status < 300 {
			return body, nil
		}
		var msg struct {
			StatusMessage string `json:"status_message"`
		}
		_ = json.Unmarshal(body, &msg)
		return nil, &StatusError{Status: status, Path: path, Message: msg.StatusMessage}
	}
}

func (c *Client) do(ctx context.Context, path string, params url.Values) (int, http.Header, []byte, error) {
	q := url.Values{}
	for k, v := range params {
		q[k] = v
	}
	if c.APIKey != "" && !c.bearer() {
		q.Set("api_key", c.APIKey)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL()+path, nil)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("tmdb: GET %s: bad request", path)
	}
	req.URL.RawQuery = q.Encode()
	req.Header.Set("Accept", "application/json")
	if c.bearer() {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("tmdb: GET %s: %w", path, stripURL(err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return 0, nil, nil, fmt.Errorf("tmdb: GET %s: read body: %w", path, stripURL(err))
	}
	if len(body) > maxBody {
		return 0, nil, nil, fmt.Errorf("tmdb: GET %s: body larger than %d bytes", path, maxBody)
	}
	return resp.StatusCode, resp.Header, body, nil
}

// stripURL drops the request URL from transport errors: with a v3 key it carries api_key in the query.
func stripURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// retryAfter reads seconds or an HTTP date, defaulting to one second and capped so a request never stalls long.
func retryAfter(h http.Header) time.Duration {
	d := time.Second
	if v := strings.TrimSpace(h.Get("Retry-After")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			d = time.Duration(n) * time.Second
		} else if t, err := http.ParseTime(v); err == nil {
			d = time.Until(t)
		}
	}
	return min(max(d, 0), maxRetryAfter)
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// bucket is a token bucket: rate tokens per second, holding at most burst.
type bucket struct {
	mu     sync.Mutex
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
}

func newBucket(rate, burst float64) *bucket {
	return &bucket{rate: rate, burst: burst, tokens: burst}
}

// wait takes a token, sleeping until it is due. A token reserved by a cancelled wait is handed back.
func (b *bucket) wait(ctx context.Context) error {
	b.mu.Lock()
	now := time.Now()
	if !b.last.IsZero() {
		b.tokens = min(b.burst, b.tokens+now.Sub(b.last).Seconds()*b.rate)
	}
	b.last = now
	b.tokens--
	var delay time.Duration
	if b.tokens < 0 {
		delay = time.Duration(-b.tokens / b.rate * float64(time.Second))
	}
	b.mu.Unlock()
	if delay == 0 {
		return nil
	}
	if err := sleep(ctx, delay); err != nil {
		b.mu.Lock()
		b.tokens++
		b.mu.Unlock()
		return err
	}
	return nil
}

type cacheEntry struct {
	body    []byte
	expires time.Time
}

// ttlCache holds raw bodies so each caller decodes its own copy and no cached struct is shared or mutated.
type ttlCache struct {
	mu  sync.Mutex
	max int
	m   map[string]cacheEntry
}

func newCache(max int) *ttlCache { return &ttlCache{max: max, m: map[string]cacheEntry{}} }

func (c *ttlCache) get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	if !ok {
		return nil, false
	}
	if time.Now().After(e.expires) {
		delete(c.m, key)
		return nil, false
	}
	return e.body, true
}

func (c *ttlCache) put(key string, body []byte, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.m[key]; !exists && len(c.m) >= c.max {
		c.evict()
	}
	c.m[key] = cacheEntry{body: body, expires: time.Now().Add(ttl)}
}

// evict drops expired entries, then (if still full) the one closest to expiry. A linear scan over 2000 entries only
// runs when the cache is full, which is cheap next to a network request.
func (c *ttlCache) evict() {
	now := time.Now()
	for k, e := range c.m {
		if now.After(e.expires) {
			delete(c.m, k)
		}
	}
	for len(c.m) >= c.max {
		var oldest string
		var at time.Time
		for k, e := range c.m {
			if oldest == "" || e.expires.Before(at) {
				oldest, at = k, e.expires
			}
		}
		delete(c.m, oldest)
	}
}

func (c *ttlCache) clear() {
	c.mu.Lock()
	c.m = map[string]cacheEntry{}
	c.mu.Unlock()
}
