// @file subtitles_test.go
// @description The subtitle routes through the real router, against a stub Podnapisi (no network): the sites and
// their states, the missing list, a file's candidates, a preview played as a signed track, Use, and a timing fix
// for everyone.
package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/outside"
	"reel/internal/server"
	"reel/internal/store"
	"reel/internal/subsites"
)

const podnapisiAnswer = `{"data":[{"id":"pX","language":"nl","flags":[],"releases":["Quiet.Film.2011.1080p.WEB.x264-OTHER"],"download":"/subtitles/pX/download",
"movie":{"title":"Quiet Film","year":2011,"providers":[]},"stats":{"downloads":3},"author":{"trusted":false}}]}`

func TestSubtitleRoutes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/subtitles/search/advanced":
			_, _ = w.Write([]byte(podnapisiAnswer))
		case r.URL.Path == "/subtitles/pX/download":
			_, _ = w.Write([]byte("1\n00:00:01,000 --> 00:00:02,000\nStil.\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	a := newActors(t, server.WithClients(func(c *outside.Clients) {
		p, _ := subsites.NewPodnapisi(srv.URL, "", srv.Client())
		p.SetGap(0)
		c.SetPodnapisi(p)
	}))
	lib := t.TempDir()
	set := `{"library.films_root":"` + filepath.Join(lib, "movies") + `","library.series_root":"` + filepath.Join(lib, "tv") + `","subtitles.languages":["nl"]}`
	if rec := a.do("PUT", "/v1/settings", a.admin, set); rec.Code != 200 {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body)
	}
	dir := filepath.Join(lib, "movies", "Quiet Film (2011)")
	_ = os.MkdirAll(dir, 0o755)
	video := filepath.Join(dir, "Quiet Film (2011).mkv")
	_ = os.WriteFile(video, []byte("x"), 0o644)
	db := a.s.App.DB()
	titleID, _ := store.Insert(db, "titles", dbx.Params{"kind": "film", "tmdb_id": 7, "title": "Quiet Film", "original_language": "en", "year": 2011, "folder": "Quiet Film (2011)"})
	fileID, err := store.Insert(db, "files", dbx.Params{"title_id": titleID, "path": video, "release_name": "Quiet.Film.2011.1080p.BluRay.x264-GRP",
		"subtitles": "[]", "media_info": "null", "added_at": store.Now(), "probed_at": store.Now()})
	if err != nil {
		t.Fatal(err)
	}

	// Sites: OpenSubtitles has no key, the others need none.
	rec := a.do("GET", "/v1/subtitles/sites", a.user, "")
	if rec.Code != 200 || !contains(rec.Body.String(), `"state":"no_key"`) || !contains(rec.Body.String(), `"state":"no_key_needed"`) {
		t.Fatalf("sites: %d %s", rec.Code, rec.Body)
	}

	// The missing list makes rows for the file and lists it as missing.
	rec = a.do("GET", "/v1/subtitles/missing?filter=missing", a.user, "")
	var m struct {
		Total  int `json:"total"`
		Groups []struct {
			FileID string `json:"file_id"`
			Lang   string `json:"lang"`
		} `json:"groups"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &m) != nil || m.Total != 1 || len(m.Groups) != 1 || m.Groups[0].FileID != fileID || m.Groups[0].Lang != "nl" {
		t.Fatalf("missing: %d %s", rec.Code, rec.Body)
	}
	if rec := a.do("GET", "/v1/subtitles/missing?filter=nope", a.user, ""); rec.Code != 400 {
		t.Errorf("bad filter: %d", rec.Code)
	}

	// Candidates: one, below the pass mark, with its reason.
	rec = a.do("GET", "/v1/files/"+fileID+"/subtitles/candidates?lang=nl", a.user, "")
	if rec.Code != 200 || !contains(rec.Body.String(), `"site_name":"Podnapisi"`) || !contains(rec.Body.String(), "Below the pass mark") || !contains(rec.Body.String(), `"pass_mark":70`) {
		t.Fatalf("candidates: %d %s", rec.Code, rec.Body)
	}

	// Preview: a signed track that serves the subtitle as WebVTT.
	rec = a.do("GET", "/v1/files/"+fileID+"/subtitles/preview?site=podnapisi&id=pX&lang=nl", a.user, "")
	var track struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &track) != nil || !strings.HasPrefix(track.ID, "p") {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	rec = a.do("GET", track.URL, "", "")
	if rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), "WEBVTT") || !contains(rec.Body.String(), "Stil.") {
		t.Fatalf("preview track: %d %s", rec.Code, rec.Body)
	}

	// Use it: saved beside the video; the list empties.
	rec = a.do("POST", "/v1/files/"+fileID+"/subtitles/use", a.user, `{"site":"podnapisi","id":"pX","lang":"nl"}`)
	if rec.Code != 200 || !contains(rec.Body.String(), `"have":"chosen"`) {
		t.Fatalf("use: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "Quiet Film (2011).nl.srt")); err != nil {
		t.Fatal(err)
	}
	rec = a.do("GET", "/v1/subtitles/missing", a.user, "")
	if !contains(rec.Body.String(), `"total":0`) {
		t.Errorf("after use: %s", rec.Body)
	}

	// Timing for everyone on the sidecar; a fix "only while I watch" is not the server's.
	rec = a.do("POST", "/v1/files/"+fileID+"/subtitles/s0/timing", a.user, `{"offset_ms":-500,"scope":"everyone"}`)
	if rec.Code != 200 {
		t.Fatalf("timing: %d %s", rec.Code, rec.Body)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "Quiet Film (2011).nl.srt"))
	if !contains(string(got), "00:00:00,500 --> 00:00:01,500") {
		t.Errorf("timing not applied:\n%s", got)
	}
	if rec := a.do("POST", "/v1/files/"+fileID+"/subtitles/s0/timing", a.user, `{"offset_ms":100,"scope":"me"}`); rec.Code != 400 {
		t.Errorf("scope me: %d", rec.Code)
	}
	if rec := a.do("POST", "/v1/files/"+fileID+"/subtitles/s0/timing", a.user, `{"offset_ms":0}`); rec.Code != 400 {
		t.Errorf("nothing to change: %d", rec.Code)
	}
}
