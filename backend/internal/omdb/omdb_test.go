// @file omdb_test.go
// @description Tests for the OMDb client against an httptest server: scores read from both shapes OMDb answers with,
// "N/A" as unknown, the refused key and the daily limit as errors of their own, and the key kept out of errors.
package omdb

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const key = "secret-omdb-key"

func stub(t *testing.T, status int, body string) (*Client, *http.Request) {
	t.Helper()
	var last http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		last = *r
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	c := New(key)
	c.BaseURL = srv.URL + "/"
	return c, &last
}

func TestGetReadsTheScores(t *testing.T) {
	c, last := stub(t, 200, `{"Title":"Severance","imdbRating":"8.7","imdbVotes":"312,345","Metascore":"N/A",
		"Ratings":[{"Source":"Internet Movie Database","Value":"8.7/10"},{"Source":"Rotten Tomatoes","Value":"96%"},{"Source":"Metacritic","Value":"80/100"}],
		"Response":"True"}`)
	r, err := c.Get(context.Background(), "tt11280740")
	if err != nil {
		t.Fatal(err)
	}
	if r.IMDbRating != 8.7 || r.IMDbVotes != 312345 || r.RottenTomatoes != 96 || r.Metacritic != 80 {
		t.Fatalf("ratings = %+v", r)
	}
	if q := last.URL.Query(); q.Get("i") != "tt11280740" || q.Get("apikey") != key {
		t.Fatalf("query = %v", q)
	}
}

func TestGetUnknownScoresAreZero(t *testing.T) {
	c, _ := stub(t, 200, `{"imdbRating":"N/A","imdbVotes":"N/A","Metascore":"N/A","Ratings":[],"Response":"True"}`)
	r, err := c.Get(context.Background(), "tt0000001")
	if err != nil || r != (Ratings{}) {
		t.Fatalf("ratings = %+v, %v", r, err)
	}
}

func TestGetErrors(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   error
	}{
		{401, `{"Response":"False","Error":"Invalid API key!"}`, ErrAuth},
		{401, `{"Response":"False","Error":"Request limit reached!"}`, ErrLimit},
		{200, `{"Response":"False","Error":"Incorrect IMDb ID."}`, ErrNotFound},
		{200, `{"Response":"False","Error":"Error getting data."}`, nil},
		{500, `oops`, nil},
	}
	for _, tc := range cases {
		c, _ := stub(t, tc.status, tc.body)
		_, err := c.Get(context.Background(), "tt0903747")
		if err == nil {
			t.Fatalf("%s: no error", tc.body)
		}
		if tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.body, err, tc.want)
		}
		if strings.Contains(err.Error(), key) {
			t.Errorf("the key leaked into %q", err)
		}
	}
}

func TestGetRefusesWhatIsNotAnIMDbID(t *testing.T) {
	c, _ := stub(t, 200, `{}`)
	for _, id := range []string{"", "nm0779084", "tt", "tt12a", "../tt1234567"} {
		if _, err := c.Get(context.Background(), id); err == nil {
			t.Errorf("%q was asked for", id)
		}
	}
}

func TestTransportErrorsHideTheKey(t *testing.T) {
	c := New(key)
	c.BaseURL = "http://127.0.0.1:1/"
	_, err := c.Get(context.Background(), "tt0903747")
	if err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("err = %v", err)
	}
}
