// @file omdb.go
// @description The OMDb client: one title's ratings by IMDb id (IMDb's rating and votes, Rotten Tomatoes' critics
// score, Metacritic). OMDb's free key allows 1,000 calls a day. Rules: the key never appears in an error or a log line;
// a refused key and the daily limit are errors of their own (ErrAuth, ErrLimit) so callers can stop asking; "N/A" and
// missing scores read as zero (unknown). OMDb has no Rotten Tomatoes audience score, so there is none here.
// Used by: internal/outside (builds it from settings), internal/ratings (the cache in front of it).
package omdb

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

// DefaultBaseURL is OMDb's API root.
const DefaultBaseURL = "https://www.omdbapi.com/"

// DailyLimit is the free key's allowance of calls a day.
const DailyLimit = 1000

var (
	// ErrAuth means OMDb refused the key (a wrong or deactivated key).
	ErrAuth = errors.New("omdb: the key was refused")
	// ErrLimit means the key used up its calls for the day.
	ErrLimit = errors.New("omdb: the daily limit is reached")
	// ErrNotFound means OMDb does not know the IMDb id.
	ErrNotFound = errors.New("omdb: not found")
)

// Ratings are one title's scores. Zero means unknown.
type Ratings struct {
	IMDbRating float64 `json:"imdb_rating"`
	IMDbVotes  int     `json:"imdb_votes"`
	// RottenTomatoes is the critics' Tomatometer in percent.
	RottenTomatoes int `json:"rotten_tomatoes"`
	// Metacritic is the Metascore out of 100.
	Metacritic int `json:"metacritic"`
}

// Client asks OMDb.
type Client struct {
	APIKey  string
	BaseURL string
	HTTP    *http.Client
}

// New returns a client for the key.
func New(key string) *Client {
	return &Client{APIKey: key, BaseURL: DefaultBaseURL, HTTP: &http.Client{Timeout: 10 * time.Second}}
}

var imdbID = regexp.MustCompile(`^tt\d{5,10}$`)

// ValidID reports whether s looks like an IMDb title id ("tt0903747").
func ValidID(s string) bool { return imdbID.MatchString(s) }

type answer struct {
	Response   string `json:"Response"`
	Error      string `json:"Error"`
	IMDbRating string `json:"imdbRating"`
	IMDbVotes  string `json:"imdbVotes"`
	Metascore  string `json:"Metascore"`
	Ratings    []struct {
		Source string `json:"Source"`
		Value  string `json:"Value"`
	} `json:"Ratings"`
}

// Get asks OMDb for one title's ratings.
func (c *Client) Get(ctx context.Context, id string) (Ratings, error) {
	if !ValidID(id) {
		return Ratings{}, fmt.Errorf("omdb: %q is not an IMDb id", id)
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
	}
	base := c.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	q := url.Values{"i": {id}, "apikey": {c.APIKey}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"?"+q.Encode(), nil)
	if err != nil {
		return Ratings{}, errors.New("omdb: bad request")
	}
	req.Header.Set("Accept", "application/json")
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		// The URL carries the key: report the cause only.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return Ratings{}, fmt.Errorf("omdb: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Ratings{}, fmt.Errorf("omdb: read: %w", err)
	}
	var a answer
	jsonErr := json.Unmarshal(body, &a)
	msg := strings.ToLower(a.Error)
	switch {
	case strings.Contains(msg, "limit"):
		return Ratings{}, ErrLimit
	case resp.StatusCode == http.StatusUnauthorized || strings.Contains(msg, "api key"):
		return Ratings{}, ErrAuth
	case resp.StatusCode != http.StatusOK:
		return Ratings{}, fmt.Errorf("omdb: HTTP %d", resp.StatusCode)
	case jsonErr != nil:
		return Ratings{}, fmt.Errorf("omdb: the answer is not JSON")
	case a.Response != "True":
		if strings.Contains(msg, "not found") || strings.Contains(msg, "incorrect imdb id") {
			return Ratings{}, ErrNotFound
		}
		return Ratings{}, fmt.Errorf("omdb: %s", a.Error)
	}
	r := Ratings{IMDbRating: number(a.IMDbRating), IMDbVotes: int(number(strings.ReplaceAll(a.IMDbVotes, ",", ""))), Metacritic: int(number(a.Metascore))}
	for _, x := range a.Ratings {
		switch x.Source {
		case "Rotten Tomatoes":
			r.RottenTomatoes = int(number(strings.TrimSuffix(x.Value, "%")))
		case "Metacritic":
			if r.Metacritic == 0 {
				v, _, _ := strings.Cut(x.Value, "/")
				r.Metacritic = int(number(v))
			}
		case "Internet Movie Database":
			if r.IMDbRating == 0 {
				v, _, _ := strings.Cut(x.Value, "/")
				r.IMDbRating = number(v)
			}
		}
	}
	return r, nil
}

// number reads "8.7", "312345" or "N/A" (zero).
func number(s string) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || f < 0 {
		return 0
	}
	return f
}
