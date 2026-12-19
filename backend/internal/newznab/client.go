// @file client.go
// @description The newznab HTTP client: builds API URLs from an indexer's settings, fetches with a deadline and a size cap,
// and sorts each answer into "newznab XML to decode", a newznab `<error>`, an HTTP failure, or "not the API at all".
// Rules: the API key is only ever in the request URL, never in an error (every message goes through scrub); every request
// has a deadline (30 s, 60 s for NZBs) even when the caller's context has none; bodies are capped before decoding.
// Used by: caps.go, search.go, nzb.go; the indexer and grab services.
//
// Indexer URLs are set by the admin (and are often on the LAN, such as NZBHydra), so they are fetched directly rather than
// through netguard's SafeFetch, which exists for URLs that end users type.
package newznab

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// DefaultTimeout bounds an API call (caps, search, RSS).
	DefaultTimeout = 30 * time.Second
	// NZBTimeout bounds an NZB download, which can be tens of megabytes from a slow indexer.
	NZBTimeout = 60 * time.Second

	maxAPIBody = 10 << 20
	maxNZBBody = 30 << 20

	defaultUserAgent = "Reel/1.0"
	defaultAPIPath   = "/api"
)

// Default categories (newznab standard): 5000 TV, 2000 Movies.
var (
	DefaultSeriesCats = []int{5000}
	DefaultFilmCats   = []int{2000}
)

// Indexer is one configured newznab indexer.
type Indexer struct {
	ID, Name string
	// URL is the base address, e.g. https://api.indexer-a.example; it may already end in the API path.
	URL string
	// APIPath defaults to "/api".
	APIPath string
	APIKey  string
	// SeriesCats defaults to 5000 (TV); FilmCats to 2000 (Movies).
	SeriesCats []int
	FilmCats   []int
}

func (ix Indexer) seriesCats() []int {
	if len(ix.SeriesCats) > 0 {
		return ix.SeriesCats
	}
	return DefaultSeriesCats
}

func (ix Indexer) filmCats() []int {
	if len(ix.FilmCats) > 0 {
		return ix.FilmCats
	}
	return DefaultFilmCats
}

// label names the indexer in errors.
func (ix Indexer) label() string {
	if ix.Name != "" {
		return ix.Name
	}
	if ix.ID != "" {
		return ix.ID
	}
	return "indexer"
}

// endpoint returns the API URL for ix. A base that already ends in the API path is used as is, so both
// "https://api.indexer-a.example" and "https://api.indexer-a.example/api" work.
func (ix Indexer) endpoint() (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(ix.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		// The parse error repeats the URL, which may hold a pasted key, so it is not wrapped.
		return nil, fmt.Errorf("%s: the URL must be an http(s) address, got %q", ix.label(), scrub(ix.URL, ix.APIKey))
	}
	apiPath := "/" + strings.Trim(strings.TrimSpace(ix.APIPath), "/")
	if apiPath == "/" {
		apiPath = defaultAPIPath
	}
	p := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(p, apiPath) {
		p += apiPath
	}
	u.Path, u.RawPath, u.Fragment = p, "", ""
	return u, nil
}

// Client talks to newznab indexers. The zero value is usable.
type Client struct {
	HTTP      *http.Client
	UserAgent string
}

// New returns a Client with its own HTTP client and the default User-Agent.
func New() *Client {
	return &Client{HTTP: &http.Client{}, UserAgent: defaultUserAgent}
}

// defaultHTTP serves zero-value Clients. Deadlines come from contexts, so it needs no Timeout of its own.
var defaultHTTP = &http.Client{}

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTP != nil {
		return c.HTTP
	}
	return defaultHTTP
}

func (c *Client) userAgent() string {
	if c != nil && c.UserAgent != "" {
		return c.UserAgent
	}
	return defaultUserAgent
}

// apiGet calls the indexer's API with params and returns the body once it is known to be a newznab document that is
// not an `<error>`.
func (c *Client) apiGet(ctx context.Context, ix Indexer, params url.Values, wantRoot string) ([]byte, error) {
	u, err := ix.endpoint()
	if err != nil {
		return nil, err
	}
	q := u.Query()
	for k, v := range params {
		q[k] = v
	}
	if ix.APIKey != "" {
		q.Set("apikey", ix.APIKey)
	}
	u.RawQuery = q.Encode()

	resp, body, err := c.fetch(ctx, u.String(), DefaultTimeout, maxAPIBody, "application/rss+xml, application/xml;q=0.9, text/xml;q=0.9, */*;q=0.1", ix.APIKey)
	if err != nil {
		return nil, prefix(ix, err)
	}
	if err := classify(resp, body, ix.APIKey, wantRoot); err != nil {
		return nil, prefix(ix, err)
	}
	return body, nil
}

// prefix names the indexer in front of err without hiding its type.
func prefix(ix Indexer, err error) error {
	return &wrapped{msg: ix.label() + ": " + err.Error(), err: err}
}

// fetch GETs rawURL under a deadline and reads at most limit bytes. Any error it returns is already redacted.
func (c *Client) fetch(ctx context.Context, rawURL string, timeout time.Duration, limit int64, accept, key string) (*http.Response, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid request URL %q", scrub(rawURL, key))
	}
	req.Header.Set("User-Agent", c.userAgent())
	req.Header.Set("Accept", accept)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, nil, safeError(err, key)
	}
	defer resp.Body.Close()
	body, err := readCapped(resp.Body, limit)
	if err != nil {
		return nil, nil, safeError(err, key)
	}
	return resp, body, nil
}

// safeError hides the key in err's text (a *url.Error prints the full request URL) while keeping it unwrappable.
func safeError(err error, key string) error {
	if ue, ok := errors.AsType[*url.Error](err); ok {
		ue.URL = scrub(ue.URL, key)
	}
	return &wrapped{msg: scrub(err.Error(), key), err: err}
}

func readCapped(r io.Reader, limit int64) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("reading the response: %w", err)
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("%w (over %d MB)", ErrTooLarge, limit>>20)
	}
	return body, nil
}

// classify returns nil when body is a newznab document with the wanted root element ("rss", "caps"), or else the error
// the response stands for.
func classify(resp *http.Response, body []byte, key, wantRoot string) error {
	root, _ := rootElement(body)
	if root == "error" {
		if e := parseError(body, key); e != nil {
			return e
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return statusError(resp, body, key)
	}
	if root == wantRoot {
		return nil
	}
	if root == "html" || looksHTML(body) {
		return ErrNotAPI
	}
	return &wrapped{msg: fmt.Sprintf("the indexer did not answer with newznab XML (it starts with %q); check the URL", snippet(body, key)), err: ErrNotAPI}
}

func statusError(resp *http.Response, body []byte, key string) *StatusError {
	e := &StatusError{StatusCode: resp.StatusCode}
	if s, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && s > 0 {
		e.RetryAfter = time.Duration(s) * time.Second
	}
	if !looksHTML(body) && utf8.Valid(body) {
		e.Body = snippet(body, key)
	}
	return e
}

// snippet is the start of body as one short, redacted line, for error messages.
func snippet(body []byte, key string) string {
	s := strings.Join(strings.Fields(string(bytes.ToValidUTF8(body[:min(len(body), 200)], nil))), " ")
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80]) + "…"
	}
	return scrub(s, key)
}

func looksHTML(body []byte) bool {
	head := bytes.ToLower(bytes.TrimSpace(bytes.TrimPrefix(body[:min(len(body), 1024)], utf8BOM)))
	return bytes.HasPrefix(head, []byte("<!doctype html")) || bytes.HasPrefix(head, []byte("<html")) ||
		bytes.Contains(head, []byte("<html")) || bytes.Contains(head, []byte("<head>")) || bytes.Contains(head, []byte("<body"))
}

var utf8BOM = []byte("\xef\xbb\xbf")

// newDecoder is lenient on purpose: indexers put HTML entities (&nbsp;) in titles and descriptions, and a few still
// declare ISO-8859-1. It must not use xml.HTMLAutoClose: that list holds "link", which would empty every RSS <link>.
func newDecoder(body []byte) *xml.Decoder {
	d := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(body, utf8BOM)))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = charsetReader
	return d
}

// rootElement returns the lower-cased local name of the first element, or "" when there is none.
func rootElement(body []byte) (string, error) {
	d := newDecoder(body)
	for range 64 {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		if se, ok := tok.(xml.StartElement); ok {
			return strings.ToLower(se.Name.Local), nil
		}
	}
	return "", errors.New("no root element")
}

// parseError decodes a newznab `<error code description/>` document, or returns nil if it is not one.
func parseError(body []byte, key string) *Error {
	var doc struct {
		Code        string `xml:"code,attr"`
		Description string `xml:"description,attr"`
		Text        string `xml:",chardata"`
	}
	if err := newDecoder(body).Decode(&doc); err != nil {
		return nil
	}
	code, err := strconv.Atoi(strings.TrimSpace(doc.Code))
	if err != nil {
		code = 900 // newznab's "unknown error"
	}
	desc := strings.TrimSpace(doc.Description)
	if desc == "" {
		desc = strings.TrimSpace(doc.Text)
	}
	return &Error{Code: code, Description: scrub(desc, key)}
}

// charsetReader accepts UTF-8 and the Latin-1 family (Windows-1252 read as Latin-1, close enough for release titles).
func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "", "utf-8", "utf8", "us-ascii", "ascii":
		return input, nil
	case "iso-8859-1", "iso8859-1", "latin1", "latin-1", "windows-1252", "cp1252":
		raw, err := io.ReadAll(input)
		if err != nil {
			return nil, err
		}
		out := make([]rune, len(raw))
		for i, b := range raw {
			out[i] = rune(b)
		}
		return strings.NewReader(string(out)), nil
	}
	return nil, fmt.Errorf("unsupported charset %q", charset)
}

func joinInts(v []int) string {
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ",")
}
