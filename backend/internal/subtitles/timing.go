// @file timing.go
// @description Save for everyone: a timing fix (an offset, and a frame-rate change) written to a subtitle beside the
// video. The fixed copy takes the subtitle's own name, so every player and every person gets it; the original moves
// to the library's replaced folder. Works on SRT and WebVTT (and ASS/SSA); a subtitle inside the file cannot be
// changed. "Only while I watch now" never reaches the server: the player shifts the cues itself.
// Used by: routes.go (POST /v1/files/{id}/subtitles/{sub}/timing).
package subtitles

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"

	"reel/internal/naming"
	"reel/internal/store"
	"reel/internal/subtext"
)

// Errors a timing fix answers with a sentence a person can read.
var (
	ErrInsideFile = errors.New("This subtitle is inside the video file, so it cannot be changed. Choose a subtitle beside the file, or fix it only while you watch.")
	ErrNoTrack    = errors.New("That subtitle is not beside this file anymore. Reload the player and try again.")
)

// Timing is a fix as the player sends it.
type Timing struct {
	OffsetMS int64   `json:"offset_ms"`
	FPSFrom  float64 `json:"fps_from"`
	FPSTo    float64 `json:"fps_to"`
	Scope    string  `json:"scope"` // "everyone"
}

// FixTiming writes the fix to the sidecar the player calls track ("s<n>": the n-th subtitle beside the file).
// It answers the sidecar's path.
func (s *Service) FixTiming(fileID, track string, t Timing) (string, error) {
	fix := subtext.Fix{OffsetMS: t.OffsetMS, FromFPS: t.FPSFrom, ToFPS: t.FPSTo}
	if err := fix.Check(); err != nil {
		return "", err
	}
	if strings.HasPrefix(track, "e") {
		return "", ErrInsideFile
	}
	n, err := strconv.Atoi(strings.TrimPrefix(track, "s"))
	if err != nil || !strings.HasPrefix(track, "s") {
		return "", ErrNoTrack
	}
	fc, err := s.load(fileID)
	if err != nil {
		return "", err
	}
	list := fc.file.SidecarList()
	if n < 0 || n >= len(list) || !s.inLibrary(list[n].Path) {
		return "", ErrNoTrack
	}
	sc := list[n]
	format := subtext.FormatOf(sc.Path)
	if format == "" {
		return "", fmt.Errorf("timing fixes work on SRT, WebVTT, ASS and SSA subtitles, not %s", filepath.Ext(sc.Path))
	}
	st, err := os.Lstat(sc.Path)
	if err != nil || !st.Mode().IsRegular() {
		return "", ErrNoTrack
	}
	if st.Size() > subtext.MaxText {
		return "", subtext.ErrTooBig
	}
	b, err := os.ReadFile(sc.Path)
	if err != nil {
		return "", err
	}
	text, err := subtext.Clean(b, format)
	if err != nil {
		return "", err
	}
	out, err := subtext.Retime(text, format, fix)
	if err != nil {
		return "", err
	}
	if _, err := s.Library.MoveAside(kindOf(fc.title.Kind), sc.Path); err != nil {
		return "", fmt.Errorf("move the original aside: %w", err)
	}
	if err := naming.WriteFileAtomic(sc.Path, []byte(out), 0o664); err != nil {
		return "", err
	}
	if sc.Language != "" {
		_ = store.Exec(s.App.DB(), `UPDATE subtitle_wants SET reason = {:r} WHERE file_id = {:f} AND lang = {:l}`,
			dbx.Params{"r": "Timing fixed by hand (" + describe(fix) + ").", "f": fileID, "l": sc.Language})
	}
	_ = store.Record(s.App.DB(), fc.title.ID, s.episodeIDs(fc), "subtitles",
		fmt.Sprintf("%s subtitles of %s moved %s", langName(sc.Language), fc.label(), describe(fix)),
		map[string]any{"file": fileID, "lang": sc.Language, "offset_ms": fix.OffsetMS, "from_fps": fix.FromFPS, "to_fps": fix.ToFPS})
	s.fixed(fileID)
	return sc.Path, nil
}

// describe says a fix in words: "1.8 s later", "0.5 s earlier and from 25 to 23.976 fps".
func describe(f subtext.Fix) string {
	var parts []string
	if f.OffsetMS != 0 {
		secs := strconv.FormatFloat(float64(abs(f.OffsetMS))/1000, 'f', -1, 64)
		if f.OffsetMS > 0 {
			parts = append(parts, secs+" s later")
		} else {
			parts = append(parts, secs+" s earlier")
		}
	}
	if f.FromFPS != 0 {
		parts = append(parts, fmt.Sprintf("from %g to %g fps", f.FromFPS, f.ToFPS))
	}
	return strings.Join(parts, " and ")
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
