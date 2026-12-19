// @file facts.go
// @description What the server knows about a file before anyone reports it: the languages its audio tracks are in
// (from ffprobe, kept in files.media_info), what the release name claims (by the rule decisions use: a name without a
// language tag is in the original language), its subtitles, and one sentence for the report form ("This file has
// Italian audio only; the release name said English."). Often that names the problem before anyone types.
// Used by: problems.go (stored with each report, the blocklist reason), routes.go (GET /v1/problems/facts/{fileId}).
package problems

import (
	"path/filepath"
	"strings"

	"reel/internal/decide"
	"reel/internal/parse"
	"reel/internal/probe"
	"reel/internal/store"
)

// Facts is what Reel knows about a file's languages.
type Facts struct {
	FileID  string `json:"file_id"`
	Release string `json:"release"`
	// Probed is false while ffprobe has not looked inside the file; the rest is then empty.
	Probed bool `json:"probed"`
	// Audio is the languages of the audio tracks (ISO 639-1), commentary left out; AudioUnknown counts tracks
	// without a language tag.
	Audio        []string `json:"audio"`
	AudioUnknown int      `json:"audio_unknown"`
	// Claimed is what the release name says it is heard in; ByName is false when the name names no language and the
	// title's original language is assumed.
	Claimed   []string `json:"claimed"`
	ByName    bool     `json:"claimed_by_name"`
	Subtitles []string `json:"subtitles"`
	// Mismatch is set when none of the audio languages is one the release name claimed.
	Mismatch bool `json:"mismatch"`
	// Sentence is for the report form; Short is the fact alone ("Italian audio only."), set on a mismatch.
	Sentence string `json:"sentence"`
	Short    string `json:"short"`
}

// releaseOf is the release a file came from: its recorded release name, else its file name.
func releaseOf(f store.File) string {
	if f.ReleaseName != "" {
		return f.ReleaseName
	}
	return strings.TrimSuffix(filepath.Base(f.Path), filepath.Ext(f.Path))
}

// FactsOf works out the facts of a file of a title.
func FactsOf(f store.File, t store.Title) Facts {
	out := Facts{FileID: f.ID, Release: releaseOf(f), Audio: []string{}, Claimed: []string{}, Subtitles: []string{}}
	original := strings.ToLower(t.OriginalLanguage)
	if original == "" {
		original = "en"
	}
	r := parse.Parse(out.Release)
	out.ByName = len(r.Languages) > 0 || r.Dubbed
	for _, l := range decide.AudioLanguages(r, original) {
		out.Claimed = appendNew(out.Claimed, l)
	}
	for _, sc := range f.SidecarList() {
		if sc.Language != "" {
			out.Subtitles = appendNew(out.Subtitles, sc.Language)
		}
	}
	var info probe.Info
	store.Decode(f.MediaInfo, &info)
	for _, s := range info.Subtitles {
		if l := probe.Language(s.Language); l != "" {
			out.Subtitles = appendNew(out.Subtitles, l)
		}
	}
	if len(info.Audio) == 0 {
		return out
	}
	out.Probed = true
	for _, a := range info.Audio {
		if a.Commentary {
			continue
		}
		if l := probe.Language(a.Language); l != "" {
			out.Audio = appendNew(out.Audio, l)
		} else {
			out.AudioUnknown++
		}
	}
	if len(out.Audio) == 0 {
		out.Sentence = "The audio tracks of this file do not say their language."
		return out
	}
	heard := names(out.Audio)
	match := false
	for _, l := range out.Audio {
		if contains(out.Claimed, l) {
			match = true
		}
	}
	// Unlabelled tracks might be the claimed language: no mismatch then.
	if !match && out.AudioUnknown == 0 {
		out.Mismatch = true
		only := heard + " audio"
		if len(out.Audio) == 1 {
			only += " only"
		}
		out.Short = only + "."
		claim := "the release name said " + names(out.Claimed)
		if !out.ByName {
			claim = "its original language is " + names(out.Claimed)
		}
		out.Sentence = "This file has " + only + "; " + claim + "."
		return out
	}
	out.Sentence = "This file has " + heard + " audio."
	return out
}

func names(codes []string) string {
	out := make([]string, len(codes))
	for i, c := range codes {
		out[i] = decide.LanguageName(c)
	}
	return decide.JoinAnd(out)
}

func appendNew(list []string, v string) []string {
	if contains(list, v) {
		return list
	}
	return append(list, v)
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// IdentityOf is what the file is, for the blocklist's same-release check: the release name read by the parser, then
// what the name lacks filled in from the library (the season and episodes the file is attached to; -1 for a film)
// and from ffprobe (resolution from the picture's width, the codec), plus the file's size.
func IdentityOf(f store.File, release string, season int, episodes []int) decide.Fingerprint {
	r := parse.Parse(release)
	fp := decide.FingerprintOf(r, f.Size)
	if season >= 0 {
		fp.Season, fp.Episodes = season, episodes
	}
	var info probe.Info
	store.Decode(f.MediaInfo, &info)
	if v := info.Video; v != nil {
		if fp.Resolution == 0 {
			fp.Resolution = resolutionOfWidth(v.Width)
		}
		if fp.Codec == "" {
			fp.Codec = codecName(v.Codec)
		}
	}
	if fp.Size == 0 && info.Size > 0 {
		fp.Size = info.Size
	}
	return fp
}

// resolutionOfWidth names the usual resolution of a picture's width (a 1080p film is often 1920x800).
func resolutionOfWidth(w int) int {
	switch {
	case w >= 3000:
		return 2160
	case w >= 1800:
		return 1080
	case w >= 1200:
		return 720
	case w >= 600:
		return 480
	}
	return 0
}

// codecName maps ffprobe's codec name to the names the release parser uses.
func codecName(c string) string {
	switch strings.ToLower(c) {
	case "hevc", "h265":
		return "h265"
	case "h264", "avc":
		return "h264"
	case "av1":
		return "av1"
	case "mpeg4":
		return "xvid"
	case "mpeg2video":
		return "mpeg2"
	}
	return ""
}
