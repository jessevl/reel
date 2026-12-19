// @file opensubs_test.go
// @description Tests for the OpenSubtitles client against an httptest server with fixtures shaped like the real API:
// canonical query form, redirects, login and token reuse, download with quota errors and size cap, Best's ordering and
// the file hash against constructed vectors. No network.
package opensubs

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	testKey  = "os-api-key-secret"
	testPass = "hunter2-secret"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newClient(url string) *Client {
	return &Client{APIKey: testKey, Username: "reel", Password: testPass, BaseURL: url}
}

func TestSearchCanonicalQuery(t *testing.T) {
	var gotQuery, gotKey, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery, gotKey, gotUA = r.URL.RawQuery, r.Header.Get("Api-Key"), r.Header.Get("User-Agent")
		if r.URL.Path != "/subtitles" {
			t.Errorf("path %q", r.URL.Path)
		}
		_, _ = w.Write(fixture(t, "search_episode.json"))
	}))
	defer srv.Close()
	subs, err := newClient(srv.URL).Search(context.Background(), Query{
		IMDBID: "tt0005875444", ParentTMDBID: 95480, Season: 1, Episode: 2,
		Languages: []string{"NL", "en", "nl"}, Type: "Episode", MovieHash: "8E245D9679D31E12",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "episode_number=2&imdb_id=5875444&languages=en,nl&moviehash=8e245d9679d31e12&parent_tmdb_id=95480&season_number=1&type=episode"
	if gotQuery != want {
		t.Fatalf("query\n got %s\nwant %s", gotQuery, want)
	}
	if gotKey != testKey || gotUA != "Reel v1.0" {
		t.Fatalf("headers key=%q ua=%q", gotKey, gotUA)
	}
	// The third hit has no files and is skipped.
	if len(subs) != 2 {
		t.Fatalf("subs = %d", len(subs))
	}
	s := subs[0]
	if s.ID != "7120345" || s.FileID != 8100001 || s.Language != "nl" || s.Downloads != 1532 || s.Format != "srt" ||
		s.Uploaded.Year() != 2022 || !strings.HasSuffix(s.FileName, ".nl.srt") {
		t.Fatalf("sub[0] = %+v", s)
	}
	if !subs[1].HearingImpaired || !subs[1].MachineTranslated || subs[1].Format != "ass" || subs[1].Uploaded.IsZero() {
		t.Fatalf("sub[1] = %+v", subs[1])
	}
}

func TestSearchFollowsRedirect(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/subtitles" {
			http.Redirect(w, r, "/subtitles/canonical?"+r.URL.RawQuery, http.StatusMovedPermanently)
			return
		}
		if r.Header.Get("Api-Key") != testKey {
			t.Errorf("Api-Key lost on redirect")
		}
		_, _ = w.Write(fixture(t, "search_episode.json"))
	}))
	defer srv.Close()
	subs, err := newClient(srv.URL).Search(context.Background(), Query{TMDBID: 693134, Languages: []string{"nl"}})
	if err != nil || len(subs) != 2 || hits.Load() != 2 {
		t.Fatalf("subs=%d err=%v hits=%d", len(subs), err, hits.Load())
	}
}

func TestSearchNeedsCriteria(t *testing.T) {
	if _, err := (&Client{}).Search(context.Background(), Query{IMDBID: "ttabc"}); err == nil {
		t.Fatal("empty query accepted")
	}
}

// downloadServer serves login, download and the file. quota makes /download answer 406.
func downloadServer(t *testing.T, quota bool, file []byte) (*httptest.Server, *atomic.Int32) {
	logins := &atomic.Int32{}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			logins.Add(1)
			if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("login %s %q", r.Method, r.Header.Get("Content-Type"))
			}
			_, _ = w.Write(fixture(t, "login.json"))
		case "/download":
			if r.Header.Get("Authorization") != "Bearer eyJ0eXAiOiJKV1QiLCJhbGciOiJIUzI1NiJ9.session.token" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"message":"You must be logged in"}`))
				return
			}
			if quota {
				w.WriteHeader(http.StatusNotAcceptable)
				_, _ = w.Write(fixture(t, "download_quota.json"))
				return
			}
			body := strings.Replace(string(fixture(t, "download.json")), "LINK_PLACEHOLDER", srv.URL+"/files/abc/sub.srt", 1)
			_, _ = w.Write([]byte(body))
		case "/files/abc/sub.srt":
			if r.Header.Get("Api-Key") != "" || r.Header.Get("Authorization") != "" {
				t.Errorf("secrets sent to the file link")
			}
			_, _ = w.Write(file)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, logins
}

func TestLoginAndDownload(t *testing.T) {
	srt := fixture(t, "episode.nl.srt")
	srv, logins := downloadServer(t, false, srt)
	c := newClient(srv.URL)
	for range 2 {
		d, data, err := c.Download(context.Background(), 8100001)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, srt) || d.Remaining != 17 || d.ResetTime != "13 hours and 21 minutes" || !strings.HasSuffix(d.FileName, ".srt") {
			t.Fatalf("download %+v %q", d, data)
		}
	}
	if logins.Load() != 1 {
		t.Fatalf("logins = %d, want 1 (token reused)", logins.Load())
	}
	// The VIP base_url from login is ignored for a custom BaseURL.
	if base, _ := c.session(); base != srv.URL {
		t.Fatalf("base = %q", base)
	}
}

func TestLoginVIPBaseOnlyForRealAPI(t *testing.T) {
	c := &Client{}
	c.token, c.tokenExp = "t", c.tokenExp.AddDate(3000, 0, 0)
	c.apiBase = "https://vip-api.opensubtitles.com/api/v1"
	if base, tok := c.session(); base != c.apiBase || tok != "t" {
		t.Fatalf("session %q %q", base, tok)
	}
	for h, ok := range map[string]bool{"vip-api.opensubtitles.com": true, "evil.com": false, "opensubtitles.com.evil.com": false, "x.opensubtitles.com/": false} {
		if validHost(h) != ok {
			t.Fatalf("validHost(%q) = %v", h, !ok)
		}
	}
}

func TestDownloadReloginOnStaleToken(t *testing.T) {
	srv, logins := downloadServer(t, false, []byte("1\n"))
	c := newClient(srv.URL)
	c.token, c.tokenExp = "stale", c.tokenExp.AddDate(3000, 0, 0)
	if _, _, err := c.Download(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if logins.Load() != 1 {
		t.Fatalf("logins = %d", logins.Load())
	}
}

func TestDownloadQuota(t *testing.T) {
	srv, _ := downloadServer(t, true, nil)
	d, _, err := newClient(srv.URL).Download(context.Background(), 8100001)
	if !errors.Is(err, ErrQuota) || !strings.Contains(err.Error(), "03 hours") || d.Remaining != -1 {
		t.Fatalf("err = %v, d = %+v", err, d)
	}
}

func TestDownloadSizeCap(t *testing.T) {
	srv, _ := downloadServer(t, false, bytes.Repeat([]byte("a"), maxBody+10))
	_, _, err := newClient(srv.URL).Download(context.Background(), 8100001)
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("err = %v", err)
	}
}

func TestDownloadNeedsCredentials(t *testing.T) {
	_, _, err := (&Client{APIKey: testKey, BaseURL: "http://127.0.0.1:1"}).Download(context.Background(), 1)
	if !errors.Is(err, ErrAuth) {
		t.Fatalf("err = %v", err)
	}
}

func TestLoginBadCredentialsNoLeak(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"Error, invalid username/password","status":401}`))
	}))
	defer srv.Close()
	err := newClient(srv.URL).Login(context.Background())
	if !errors.Is(err, ErrAuth) || strings.Contains(err.Error(), testPass) || strings.Contains(err.Error(), testKey) {
		t.Fatalf("err = %v", err)
	}
	srv.Close()
	err = newClient(srv.URL).Login(context.Background())
	if err == nil || strings.Contains(err.Error(), testPass) || strings.Contains(err.Error(), testKey) {
		t.Fatalf("transport err = %v", err)
	}
}

func TestHashConstructedVector(t *testing.T) {
	// 128 KiB of zeros except the first word (1) and the last word (2): hash = size + 1 + 2 = 0x20003.
	buf := make([]byte, 2*hashChunk)
	binary.LittleEndian.PutUint64(buf, 1)
	binary.LittleEndian.PutUint64(buf[len(buf)-8:], 2)
	h, err := Hash(bytes.NewReader(buf), int64(len(buf)))
	if err != nil || h != "0000000000020003" {
		t.Fatalf("hash = %s, %v", h, err)
	}
	// Overflow wraps: the last word 0xFFFF...FF adds -1.
	binary.LittleEndian.PutUint64(buf[len(buf)-8:], ^uint64(0))
	if h, _ := Hash(bytes.NewReader(buf), int64(len(buf))); h != "0000000000020000" {
		t.Fatalf("wrapped hash = %s", h)
	}
}

func TestHashMatchesReference(t *testing.T) {
	// 300 000 bytes of a pattern; the reference sums byte by byte (b << 8*(i%8)) to stay independent of Hash.
	size := 300000
	buf := make([]byte, size)
	for i := range buf {
		buf[i] = byte(i*31 + i/7)
	}
	ref := uint64(size)
	for _, start := range []int{0, size - hashChunk} {
		for i := range hashChunk {
			ref += uint64(buf[start+i]) << (8 * (i % 8))
		}
	}
	h, err := Hash(bytes.NewReader(buf), int64(size))
	if err != nil || h != fmt.Sprintf("%016x", ref) {
		t.Fatalf("hash = %s, want %016x (%v)", h, ref, err)
	}
	if _, err := Hash(bytes.NewReader(buf[:1000]), 1000); err == nil {
		t.Fatal("small file hashed")
	}
}
