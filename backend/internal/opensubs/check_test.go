// @file check_test.go
// @description CheckKey: an accepted key, a refused one (ErrAuth), and the key sent only as the Api-Key header.
package opensubs

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/infos/formats" || r.URL.RawQuery != "" {
			t.Errorf("request: %s", r.URL)
		}
		if r.Header.Get("Api-Key") != "good" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Invalid API key"}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"output_formats":["srt"]}}`))
	}))
	defer srv.Close()
	if err := (&Client{APIKey: "good", BaseURL: srv.URL}).CheckKey(context.Background()); err != nil {
		t.Errorf("good key: %v", err)
	}
	if err := (&Client{APIKey: "bad", BaseURL: srv.URL}).CheckKey(context.Background()); !errors.Is(err, ErrAuth) {
		t.Errorf("bad key: %v", err)
	}
}
