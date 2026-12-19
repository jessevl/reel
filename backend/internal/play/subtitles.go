// @file subtitles.go
// @description Playback's side of subtitles: the job's pass and a file's search hand over to internal/subtitles
// (which asks the sites, scores and saves), and a preview: a candidate from the chooser, downloaded and served as a
// WebVTT track so the file can play with it before anyone chooses it.
// Used by: internal/jobs (SubtitlePass), play.go (the preview route, the "p" tracks), internal/server (wiring Subs).
//
// A preview is cached in DATA_DIR/stream/subs/preview/<file>-<key>.vtt and served like any track, at
// /stream/sub/<token>/<file>/p<key>.vtt; key is a hash of the site, id and language, so the path holds nothing a
// person typed.
package play

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/jessevl/frameer/go/apierr"

	"reel/internal/opensubs"
	"reel/internal/outside"
	"reel/internal/store"
	"reel/internal/stream"
)

// SubtitlePass runs the subtitle job (files never searched, then those due for another look), at most limit files.
func (s *Service) SubtitlePass(ctx context.Context, limit int) int {
	if s.Subs == nil {
		return 0
	}
	return s.Subs.Pass(ctx, limit)
}

func previewKey(site, id, lang string) string {
	h := sha256.Sum256([]byte(site + "\x00" + id + "\x00" + lang))
	return hex.EncodeToString(h[:8])
}

func (s *Service) previewPath(fileID, key string) string {
	return filepath.Join(s.DataDir, "stream", "subs", "preview", fileID+"-"+key+".vtt")
}

// previewSubtitle answers a track for a candidate: GET /v1/files/{id}/subtitles/preview?site&id&lang.
func (s *Service) previewSubtitle(e *core.RequestEvent) error {
	if s.Subs == nil {
		return apierr.NotFound(e, "Not found")
	}
	fileID := e.Request.PathValue("id")
	q := e.Request.URL.Query()
	site, id, lang := q.Get("site"), q.Get("id"), strings.ToLower(q.Get("lang"))
	if site == "" || id == "" || lang == "" {
		return apierr.BadRequest(e, "site, id and lang are needed")
	}
	if _, err := store.GetFile(s.App.DB(), fileID); err != nil {
		return apierr.NotFound(e, "That file is not in the library anymore.")
	}
	key := previewKey(site, id, lang)
	path := s.previewPath(fileID, key)
	suffix := "(preview)"
	if _, err := os.Stat(path); err != nil {
		vtt, l, err := s.Subs.Preview(e.Request.Context(), fileID, site, id, lang)
		switch {
		case outside.IsNotSetUp(err):
			return apierr.Write(e, http.StatusConflict, err.Error())
		case errors.Is(err, opensubs.ErrQuota):
			return apierr.Write(e, http.StatusTooManyRequests, "OpenSubtitles' daily download limit is reached. Try again tomorrow.")
		case err != nil:
			return apierr.Write(e, http.StatusBadGateway, "This subtitle could not be fetched for a preview. Try another one.")
		}
		suffix = l
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, vtt, 0o644); err != nil {
			return apierr.Internal(e, err)
		}
	}
	track := "p" + key
	tok := s.Signer.SignFor("sub:"+fileID+":"+track, stream.TagFor(e.Auth.Id), TokenTTL, s.now())
	return e.JSON(http.StatusOK, Track{ID: track, Label: langName(lang) + " " + suffix, Language: lang, URL: "/stream/sub/" + tok + "/" + fileID + "/" + track + ".vtt", Default: true})
}
