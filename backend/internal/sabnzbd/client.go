// @file client.go
// @description The SABnzbd 4.x API client's plumbing: URL building (BaseURL may carry a url_base such as /sabnzbd), a
// deadline and a 10 MB cap on every answer, and error mapping. SABnzbd reports failures with HTTP 200, either as JSON
// `{"status": false, "error": "..."}` or as plain text "error: ...", so every answer is checked for both before it is
// decoded; a refused key becomes ErrAuth.
// Rules: the API key travels only in the request; error strings are scrubbed of it and of any indexer key carried by
// an addurl link (newznab.Redact).
// Used by: api.go; the download and import services.
package sabnzbd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"reel/internal/newznab"
)

const (
	// DefaultTimeout bounds every call.
	DefaultTimeout = 30 * time.Second
	// uploadTimeout bounds addfile, which sends an NZB of up to 30 MB.
	uploadTimeout = 60 * time.Second
	maxBody       = 10 << 20
)

var (
	// ErrAuth means SABnzbd refused the API key (wrong, missing, or an NZB-only key used for a full-access call).
	ErrAuth = errors.New("SABnzbd refused the API key")
	// ErrUnsupported means SABnzbd would not do what was asked (for example, creating a category through the API).
	ErrUnsupported = errors.New("SABnzbd did not accept the request")
	// ErrNotAPI means the address answered with something other than the SABnzbd API, such as a login page.
	ErrNotAPI = errors.New("SABnzbd answered with a web page, not the API; check the URL and url_base")
)

// Client talks to one SABnzbd. HTTP may be nil.
type Client struct {
	BaseURL, APIKey string
	HTTP            *http.Client
}

// New returns a Client for baseURL (such as http://sabnzbd:8080 or http://host/sabnzbd).
func New(baseURL, apiKey string) *Client {
	return &Client{BaseURL: baseURL, APIKey: apiKey, HTTP: &http.Client{}}
}

var defaultHTTP = &http.Client{}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return defaultHTTP
}

// endpoint is BaseURL + "/api", unless BaseURL already ends in /api.
func (c *Client) endpoint() (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(c.BaseURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("SABnzbd: the URL must be an http(s) address, got %q", c.scrub(c.BaseURL))
	}
	p := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(p, "/api") {
		p += "/api"
	}
	u.Path, u.RawPath, u.RawQuery, u.Fragment = p, "", "", ""
	return u, nil
}

// apiURL builds the request URL. output=json and the key go on every call, even mode=version, which some setups
// answer without a key: sending it costs nothing and keeps behind-a-proxy setups that demand it working.
func (c *Client) apiURL(params url.Values) (string, error) {
	u, err := c.endpoint()
	if err != nil {
		return "", err
	}
	q := url.Values{}
	for k, v := range params {
		q[k] = v
	}
	q.Set("output", "json")
	if c.APIKey != "" {
		q.Set("apikey", c.APIKey)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// get calls the API with params and decodes the answer into out (which may be nil).
func (c *Client) get(ctx context.Context, params url.Values, out any) error {
	rawURL, err := c.apiURL(params)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, DefaultTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("SABnzbd: invalid request URL %q", c.scrub(rawURL))
	}
	return c.do(req, params.Get("mode"), out)
}

func (c *Client) do(req *http.Request, mode string, out any) error {
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return c.wrap(mode, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return c.wrap(mode, err)
	}
	if len(body) > maxBody {
		return fmt.Errorf("SABnzbd %s: the answer is over %d MB", mode, maxBody>>20)
	}
	return c.decode(resp.StatusCode, mode, body, out)
}

// envelope is the part every SABnzbd JSON answer may carry when something went wrong.
type envelope struct {
	Status json.RawMessage `json:"status"`
	Error  *string         `json:"error"`
}

// failed reports an explicit status false. Only that counts: a missing or odd status is not a failure.
func (e envelope) failed() bool {
	switch strings.ToLower(strings.Trim(string(e.Status), `" `)) {
	case "false", "0":
		return true
	}
	return false
}

func (c *Client) decode(status int, mode string, body []byte, out any) error {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")))
	switch {
	case bytes.HasPrefix(trimmed, []byte("{")):
		var env envelope
		if err := json.Unmarshal(trimmed, &env); err != nil {
			return fmt.Errorf("SABnzbd %s: unreadable JSON: %w", mode, err)
		}
		if env.Error != nil && strings.TrimSpace(*env.Error) != "" {
			return c.apiError(mode, *env.Error)
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return fmt.Errorf("SABnzbd %s: HTTP %d: %w", mode, status, ErrAuth)
		}
		if status < 200 || status > 299 {
			return fmt.Errorf("SABnzbd %s: HTTP %d", mode, status)
		}
		if env.failed() {
			return fmt.Errorf("SABnzbd %s: %w", mode, ErrUnsupported)
		}
		if out == nil {
			return nil
		}
		if err := json.Unmarshal(trimmed, out); err != nil {
			return fmt.Errorf("SABnzbd %s: unexpected JSON: %w", mode, err)
		}
		return nil
	case len(trimmed) >= 6 && strings.EqualFold(string(trimmed[:6]), "error:"):
		return c.apiError(mode, string(trimmed[6:]))
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		if isAuthMessage(string(trimmed)) || len(trimmed) == 0 || bytes.HasPrefix(trimmed, []byte("<")) {
			return fmt.Errorf("SABnzbd %s: HTTP %d: %w", mode, status, ErrAuth)
		}
		return fmt.Errorf("SABnzbd %s: HTTP %d: %s", mode, status, c.snippet(trimmed))
	case bytes.HasPrefix(trimmed, []byte("<")):
		return fmt.Errorf("SABnzbd %s: %w", mode, ErrNotAPI)
	case isAuthMessage(string(trimmed)):
		return c.apiError(mode, string(trimmed))
	case status < 200 || status > 299:
		return fmt.Errorf("SABnzbd %s: HTTP %d: %s", mode, status, c.snippet(trimmed))
	default:
		return fmt.Errorf("SABnzbd %s: unexpected answer %q", mode, c.snippet(trimmed))
	}
}

// apiError turns SABnzbd's error text into an error, mapping refused keys to ErrAuth.
func (c *Client) apiError(mode, msg string) error {
	msg = c.scrub(strings.TrimSpace(msg))
	if isAuthMessage(msg) {
		return fmt.Errorf("SABnzbd %s: %s: %w", mode, msg, ErrAuth)
	}
	return &Error{Mode: mode, Message: msg}
}

// Error is a failure SABnzbd reported in words ("error: ..." or {"error": "..."}).
type Error struct {
	Mode, Message string
}

func (e *Error) Error() string { return fmt.Sprintf("SABnzbd %s: %s", e.Mode, e.Message) }

// isAuthMessage matches SABnzbd's key messages: "API Key Incorrect", "API Key Required", "Authentication Required".
func isAuthMessage(s string) bool {
	s = strings.ToLower(s)
	return strings.Contains(s, "api key") || strings.Contains(s, "apikey") || strings.Contains(s, "authentication")
}

// wrap names the mode and hides keys in a transport error (a *url.Error prints the whole request URL).
func (c *Client) wrap(mode string, err error) error {
	if ue, ok := errors.AsType[*url.Error](err); ok {
		ue.URL = c.scrub(ue.URL)
	}
	return &safeError{msg: fmt.Sprintf("SABnzbd %s: %s", mode, c.scrub(err.Error())), err: err}
}

type safeError struct {
	msg string
	err error
}

func (e *safeError) Error() string { return e.msg }
func (e *safeError) Unwrap() error { return e.err }

func (c *Client) scrub(s string) string {
	s = newznab.Redact(s)
	if len(c.APIKey) >= 4 {
		s = strings.ReplaceAll(s, c.APIKey, "REDACTED")
	}
	return s
}

func (c *Client) snippet(b []byte) string {
	b = b[:min(len(b), 200)]
	if !utf8.Valid(b) {
		b = bytes.ToValidUTF8(b, nil)
	}
	s := strings.Join(strings.Fields(string(b)), " ")
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80]) + "…"
	}
	return c.scrub(s)
}
