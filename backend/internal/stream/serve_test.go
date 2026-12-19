// @file serve_test.go
// @description Signed tokens, direct play (ranges, types, CORS for cast receivers) and preflights.
package stream

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSigner(t *testing.T) {
	s := Signer{Key: []byte("0123456789abcdef0123456789abcdef")}
	now := time.Unix(1_800_000_000, 0)
	tok := s.Sign("file:abc", 12*time.Hour, now)
	if len(tok) != 38 || strings.ContainsAny(tok, "+/=") {
		t.Errorf("token %q is not compact base64url", tok)
	}
	if err := s.Verify(tok, "file:abc", now.Add(11*time.Hour)); err != nil {
		t.Errorf("valid token: %v", err)
	}
	if err := s.Verify(tok, "file:abd", now); !errors.Is(err, ErrTokenInvalid) {
		t.Errorf("other subject: %v", err)
	}
	if err := s.Verify(tok, "file:abc", now.Add(12*time.Hour)); !errors.Is(err, ErrTokenExpired) {
		t.Errorf("expired: %v", err)
	}
	if err := (Signer{Key: []byte("other key")}).Verify(tok, "file:abc", now); !errors.Is(err, ErrTokenInvalid) {
		t.Errorf("other key: %v", err)
	}
	if err := (Signer{}).Verify((Signer{}).Sign("file:abc", time.Hour, now), "file:abc", now); !errors.Is(err, ErrTokenInvalid) {
		t.Errorf("empty key must never verify: %v", err)
	}
	// Tampering with the expiry breaks the MAC.
	raw := []byte(tok)
	raw[3] ^= 1
	if err := s.Verify(string(raw), "file:abc", now); !errors.Is(err, ErrTokenInvalid) {
		t.Errorf("tampered: %v", err)
	}
	for _, bad := range []string{"", "!!!", tok[:20], tok + "AA"} {
		if err := s.Verify(bad, "file:abc", now); !errors.Is(err, ErrTokenInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestServeFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "film.mkv")
	if err := os.WriteFile(path, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/x", nil)
	r.Header.Set("Range", "bytes=2-5")
	w := httptest.NewRecorder()
	ServeFile(w, r, path)
	res := w.Result()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusPartialContent || string(body) != "2345" {
		t.Errorf("range: %d %q", res.StatusCode, body)
	}
	h := res.Header
	if h.Get("Content-Type") != "video/x-matroska" || h.Get("Accept-Ranges") != "bytes" || h.Get("Content-Range") != "bytes 2-5/10" {
		t.Errorf("headers = %v", h)
	}
	if h.Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(h.Get("Access-Control-Expose-Headers"), "Content-Range") || !strings.Contains(h.Get("Access-Control-Allow-Headers"), "Range") {
		t.Errorf("cors = %v", h)
	}

	w = httptest.NewRecorder()
	ServeFile(w, httptest.NewRequest("OPTIONS", "/x", nil), path)
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("preflight = %d", w.Code)
	}
	w = httptest.NewRecorder()
	ServeFile(w, httptest.NewRequest("GET", "/x", nil), filepath.Join(dir, "missing.mp4"))
	if w.Code != http.StatusNotFound {
		t.Errorf("missing = %d", w.Code)
	}
	w = httptest.NewRecorder()
	ServeFile(w, httptest.NewRequest("GET", "/x", nil), dir)
	if w.Code != http.StatusNotFound {
		t.Errorf("directory = %d", w.Code)
	}
}

func TestContentType(t *testing.T) {
	cases := map[string]string{
		"a.mp4": "video/mp4", "a.M4V": "video/mp4", "a.webm": "video/webm", "a.mkv": "video/x-matroska",
		"index.m3u8": "application/vnd.apple.mpegurl", "seg.m4s": "video/iso.segment", "x.bin": "application/octet-stream",
	}
	for name, want := range cases {
		if got := ContentType(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}
