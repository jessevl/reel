// @file client.go
// @description OpenSubtitles.com REST v1 client: login (token kept 23 h), subtitle search and download. Rules: the API
// wants query parameters sorted, values lowercased and IMDb ids without "tt" or leading zeros, and answers anything else
// with a 301, so queries are built in that canonical form (redirects are still followed). Downloads need a login and
// count against a daily quota (406 → ErrQuota). The API key, password and token never appear in errors; bodies are
// capped at 5 MB; every request runs under a context (20 s when the caller gives no deadline).
// Used by: the subtitle fetcher (library imports and the player's "find subtitles").
package opensubs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultBaseURL is the public API root. After login the API may name a VIP host, which is used only with this default.
const DefaultBaseURL = "https://api.opensubtitles.com/api/v1"

const (
	defaultTimeout   = 20 * time.Second
	defaultUserAgent = "Reel v1.0"
	maxBody          = 5 << 20
	tokenLife        = 23 * time.Hour
)

var (
	// ErrAuth: bad API key or credentials, or a download attempted without credentials.
	ErrAuth = errors.New("opensubs: unauthorized")
	// ErrQuota: the account's daily download allowance is used up.
	ErrQuota = errors.New("opensubs: download quota reached")
)

// StatusError is any other non-2xx answer; Message is the API's own message, which never echoes secrets.
type StatusError struct {
	Status  int
	Op      string
	Message string
}

func (e *StatusError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("opensubs: %s: HTTP %d", e.Op, e.Status)
	}
	return fmt.Sprintf("opensubs: %s: HTTP %d: %s", e.Op, e.Status, e.Message)
}

// Client talks to OpenSubtitles. UserAgent must name the app ("Reel v1.0" by default); the API refuses empty ones.
type Client struct {
	APIKey, Username, Password, UserAgent string
	BaseURL                               string
	HTTP                                  *http.Client

	mu       sync.Mutex
	token    string
	tokenExp time.Time
	apiBase  string // VIP base from login, only when BaseURL is the default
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

func (c *Client) userAgent() string {
	if c.UserAgent == "" {
		return defaultUserAgent
	}
	return c.UserAgent
}

// session returns the base URL and token to use (token "" when not logged in).
func (c *Client) session() (base, token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	base = c.baseURL()
	if c.token != "" && time.Now().Before(c.tokenExp) {
		token = c.token
		if c.apiBase != "" {
			base = c.apiBase
		}
	}
	return base, token
}

func (c *Client) dropToken() {
	c.mu.Lock()
	c.token, c.apiBase = "", ""
	c.mu.Unlock()
}

func withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, defaultTimeout)
}

// call sends one API request and returns status and capped body. The URL is left out of transport errors.
func (c *Client) call(ctx context.Context, method, rawURL, token string, payload any, op string) (int, []byte, error) {
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, fmt.Errorf("opensubs: %s: %w", op, err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return 0, nil, fmt.Errorf("opensubs: %s: bad request", op)
	}
	req.Header.Set("Api-Key", c.APIKey)
	req.Header.Set("User-Agent", c.userAgent())
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("opensubs: %s: %w", op, stripURL(err))
	}
	defer resp.Body.Close()
	b, err := readCapped(resp.Body, op)
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, b, nil
}

func readCapped(r io.Reader, op string) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("opensubs: %s: read body: %w", op, stripURL(err))
	}
	if len(b) > maxBody {
		return nil, fmt.Errorf("opensubs: %s: body larger than %d bytes", op, maxBody)
	}
	return b, nil
}

func stripURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// apiMessage pulls "message" (or the first of "errors") out of an error body.
func apiMessage(b []byte) string {
	var m struct {
		Message string   `json:"message"`
		Errors  []string `json:"errors"`
	}
	_ = json.Unmarshal(b, &m)
	if m.Message == "" && len(m.Errors) > 0 {
		return m.Errors[0]
	}
	return m.Message
}

func statusErr(status int, body []byte, op string) error {
	msg := apiMessage(body)
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		if msg != "" {
			return fmt.Errorf("%w: %s: %s", ErrAuth, op, msg)
		}
		return fmt.Errorf("%w: %s", ErrAuth, op)
	case http.StatusNotAcceptable:
		return fmt.Errorf("%w: %s", ErrQuota, msg)
	}
	return &StatusError{Status: status, Op: op, Message: msg}
}

// Login exchanges username and password for a token, kept for 23 hours (the API issues 24).
func (c *Client) Login(ctx context.Context) error {
	if c.Username == "" || c.Password == "" {
		return fmt.Errorf("%w: username and password are not set", ErrAuth)
	}
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	status, b, err := c.call(ctx, http.MethodPost, c.baseURL()+"/login", "",
		map[string]string{"username": c.Username, "password": c.Password}, "login")
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return statusErr(status, b, "login")
	}
	var out struct {
		Token   string `json:"token"`
		BaseURL string `json:"base_url"`
	}
	if err := json.Unmarshal(b, &out); err != nil || out.Token == "" {
		return fmt.Errorf("opensubs: login: no token in answer")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token, c.tokenExp, c.apiBase = out.Token, time.Now().Add(tokenLife), ""
	// Follow the VIP host only from the real API and only to an opensubtitles.com host, so a custom BaseURL (tests,
	// a proxy) stays in charge and the token is never sent to a host the API did not own.
	host := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(out.BaseURL, "https://"), "http://"), "/")
	if c.baseURL() == DefaultBaseURL && host != "" && validHost(host) {
		c.apiBase = "https://" + host + "/api/v1"
	}
	return nil
}

func validHost(h string) bool {
	if h != "opensubtitles.com" && !strings.HasSuffix(h, ".opensubtitles.com") {
		return false
	}
	for _, r := range h {
		if !(r == '.' || r == '-' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func (c *Client) ensureLogin(ctx context.Context) error {
	if _, token := c.session(); token != "" {
		return nil
	}
	return c.Login(ctx)
}

// Query selects subtitles. For episodes give ParentTMDBID (the series) with Season and Episode, or IMDBID of the
// episode; MovieHash finds exact file matches.
type Query struct {
	MovieHash    string
	IMDBID       string
	TMDBID       int
	ParentTMDBID int
	Season       int
	Episode      int
	Languages    []string // "nl", "en", "pt-br"
	Type         string   // movie | episode
}

// Subtitle is one search hit (its first file; multi-CD subtitles are rare and not handled).
type Subtitle struct {
	ID                string    `json:"id"`
	FileID            int       `json:"file_id"`
	Language          string    `json:"language"`
	Release           string    `json:"release"`
	Format            string    `json:"format"`
	HearingImpaired   bool      `json:"hearing_impaired"`
	Foreign           bool      `json:"foreign_parts_only"`
	MachineTranslated bool      `json:"machine_translated"`
	AITranslated      bool      `json:"ai_translated"`
	Downloads         int       `json:"download_count"`
	HashMatch         bool      `json:"moviehash_match"`
	FileName          string    `json:"file_name"`
	Uploaded          time.Time `json:"upload_date"`
	FPS               float64   `json:"fps"` // the frame rate it was timed for; 0 when the uploader did not say
}

// searchQuery renders q in the API's canonical form: keys sorted (url.Values.Encode sorts), values lowercased, and
// commas in the language list left unescaped.
func searchQuery(q Query) string {
	v := url.Values{}
	if h := strings.ToLower(strings.TrimSpace(q.MovieHash)); h != "" {
		v.Set("moviehash", h)
	}
	if id := normalizeIMDB(q.IMDBID); id != "" {
		v.Set("imdb_id", id)
	}
	if q.TMDBID > 0 {
		v.Set("tmdb_id", strconv.Itoa(q.TMDBID))
	}
	if q.ParentTMDBID > 0 {
		v.Set("parent_tmdb_id", strconv.Itoa(q.ParentTMDBID))
	}
	if q.Season > 0 {
		v.Set("season_number", strconv.Itoa(q.Season))
	}
	if q.Episode > 0 {
		v.Set("episode_number", strconv.Itoa(q.Episode))
	}
	if t := strings.ToLower(strings.TrimSpace(q.Type)); t != "" {
		v.Set("type", t)
	}
	seen := map[string]bool{}
	var langs []string
	for _, l := range q.Languages {
		l = strings.ToLower(strings.TrimSpace(l))
		if l != "" && !seen[l] {
			seen[l] = true
			langs = append(langs, l)
		}
	}
	sort.Strings(langs)
	if len(langs) > 0 {
		v.Set("languages", strings.Join(langs, ","))
	}
	return strings.ReplaceAll(v.Encode(), "%2C", ",")
}

// normalizeIMDB turns "tt0012345" into "12345", as the API expects.
func normalizeIMDB(id string) string {
	id = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(id)), "tt")
	id = strings.TrimLeft(id, "0")
	if _, err := strconv.Atoi(id); err != nil {
		return ""
	}
	return id
}

type searchResponse struct {
	Data []struct {
		ID         string `json:"id"`
		Attributes struct {
			Language          string  `json:"language"`
			Release           string  `json:"release"`
			Format            string  `json:"format"`
			HearingImpaired   bool    `json:"hearing_impaired"`
			ForeignPartsOnly  bool    `json:"foreign_parts_only"`
			MachineTranslated bool    `json:"machine_translated"`
			AITranslated      bool    `json:"ai_translated"`
			DownloadCount     int     `json:"download_count"`
			MoviehashMatch    bool    `json:"moviehash_match"`
			UploadDate        string  `json:"upload_date"`
			FPS               float64 `json:"fps"`
			Files             []struct {
				FileID   int    `json:"file_id"`
				FileName string `json:"file_name"`
			} `json:"files"`
		} `json:"attributes"`
	} `json:"data"`
}

// Search lists matching subtitles (the API's first page, up to 60). It needs no login.
func (c *Client) Search(ctx context.Context, q Query) ([]Subtitle, error) {
	query := searchQuery(q)
	if query == "" {
		return nil, fmt.Errorf("opensubs: search needs at least one criterion")
	}
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	base, token := c.session()
	status, b, err := c.call(ctx, http.MethodGet, base+"/subtitles?"+query, token, nil, "search")
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, statusErr(status, b, "search")
	}
	var out searchResponse
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("opensubs: search: decode: %w", err)
	}
	subs := make([]Subtitle, 0, len(out.Data))
	for _, d := range out.Data {
		a := d.Attributes
		if len(a.Files) == 0 {
			continue
		}
		s := Subtitle{
			ID: d.ID, FileID: a.Files[0].FileID, FileName: a.Files[0].FileName,
			Language: strings.ToLower(a.Language), Release: a.Release, Format: strings.ToLower(a.Format),
			HearingImpaired: a.HearingImpaired, Foreign: a.ForeignPartsOnly,
			MachineTranslated: a.MachineTranslated, AITranslated: a.AITranslated,
			Downloads: a.DownloadCount, HashMatch: a.MoviehashMatch, FPS: a.FPS,
		}
		if s.Format == "" {
			s.Format = strings.TrimPrefix(strings.ToLower(path.Ext(s.FileName)), ".")
		}
		if s.Format == "" {
			s.Format = "srt"
		}
		if t, err := time.Parse(time.RFC3339, a.UploadDate); err == nil {
			s.Uploaded = t
		}
		subs = append(subs, s)
	}
	return subs, nil
}

// Download is the API's answer to a download request; Remaining is what is left of today's allowance.
type Download struct {
	Link      string `json:"link"`
	FileName  string `json:"file_name"`
	Remaining int    `json:"remaining"`
	ResetTime string `json:"reset_time"`
}

// Download asks for a temporary link to fileID and fetches the file (capped at 5 MB). It logs in when needed and
// once more if the token was refused.
func (c *Client) Download(ctx context.Context, fileID int) (Download, []byte, error) {
	if fileID <= 0 {
		return Download{}, nil, fmt.Errorf("opensubs: invalid file id %d", fileID)
	}
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	var d Download
	for attempt := 0; ; attempt++ {
		if err := c.ensureLogin(ctx); err != nil {
			return Download{}, nil, err
		}
		base, token := c.session()
		status, b, err := c.call(ctx, http.MethodPost, base+"/download", token, map[string]int{"file_id": fileID}, "download")
		if err != nil {
			return Download{}, nil, err
		}
		if status == http.StatusUnauthorized && attempt == 0 {
			c.dropToken()
			continue
		}
		if status == http.StatusNotAcceptable {
			var q Download
			_ = json.Unmarshal(b, &q)
			msg := apiMessage(b)
			if q.ResetTime != "" {
				msg += " (resets in " + q.ResetTime + ")"
			}
			return q, nil, fmt.Errorf("%w: %s", ErrQuota, strings.TrimSpace(msg))
		}
		if status != http.StatusOK {
			return Download{}, nil, statusErr(status, b, "download")
		}
		if err := json.Unmarshal(b, &d); err != nil || d.Link == "" {
			return Download{}, nil, fmt.Errorf("opensubs: download: no link in answer")
		}
		break
	}
	data, err := c.fetchFile(ctx, d.Link)
	if err != nil {
		return d, nil, err
	}
	return d, data, nil
}

// fetchFile GETs the signed link. It carries no API key or token: the link is its own authorization.
func (c *Client) fetchFile(ctx context.Context, link string) ([]byte, error) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("opensubs: download file: bad link")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, fmt.Errorf("opensubs: download file: bad link")
	}
	req.Header.Set("User-Agent", c.userAgent())
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("opensubs: download file from %s: %w", u.Host, stripURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{Status: resp.StatusCode, Op: "download file"}
	}
	if resp.ContentLength > maxBody {
		return nil, fmt.Errorf("opensubs: download file: body larger than %d bytes", maxBody)
	}
	return readCapped(resp.Body, "download file")
}
