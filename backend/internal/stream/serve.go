// @file serve.go
// @description Direct play: serves a media file with byte ranges, the right Content-Type and CORS. Chromecast receivers load media from their own origin (gstatic.com) and AirPlay targets fetch it themselves, so every media response allows any origin and exposes the range headers; access control comes from the signed URL, not from cookies or origin checks.
// Used by: the direct-play and subtitle routes; Manager.ServeHLS shares CORS.
package stream

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// contentTypes covers what Reel serves. Cast receivers pick their demuxer from the
// Content-Type, so .m4v goes out as video/mp4 rather than video/x-m4v.
var contentTypes = map[string]string{
	".mp4":  "video/mp4",
	".m4v":  "video/mp4",
	".mov":  "video/quicktime",
	".webm": "video/webm",
	".mkv":  "video/x-matroska",
	".avi":  "video/x-msvideo",
	".ts":   "video/mp2t",
	".m3u8": "application/vnd.apple.mpegurl",
	".m4s":  "video/iso.segment",
	".vtt":  "text/vtt; charset=utf-8",
	".srt":  "application/x-subrip",
}

// ContentType returns the Content-Type Reel sends for a file name.
func ContentType(name string) string {
	if ct, ok := contentTypes[strings.ToLower(filepath.Ext(name))]; ok {
		return ct
	}
	return "application/octet-stream"
}

// CORS sets the headers cross-origin players (Chromecast, hls.js on another origin) need.
func CORS(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
	h.Set("Access-Control-Allow-Headers", "Range, Content-Type")
	h.Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges")
	h.Set("Access-Control-Max-Age", "86400")
}

// ServeFile serves path for direct play, answering preflights and Range requests.
// The caller has already verified the signed token and that path is inside the library.
func ServeFile(w http.ResponseWriter, r *http.Request, path string) {
	CORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		http.Error(w, "can't open file", http.StatusInternalServerError)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", ContentType(path))
	w.Header().Set("Accept-Ranges", "bytes")
	// ServeContent handles Range, If-Range and HEAD; the name is only used for type sniffing, which we skip.
	http.ServeContent(w, r, "", st.ModTime(), f)
}
