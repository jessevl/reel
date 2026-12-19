// @file naming.go
// @description Library folder and file names in the layout Jellyfin, Kodi, Plex and Infuse all parse: "Series (Year) [tmdbid-N]/Season 04/Series (Year) - S04E03 - Title [Quality].ext" and "Film (Year) [tmdbid-N]/Film (Year) {edition-X} [Quality].ext". Names must be safe on every filesystem a library may live on (ext4, NTFS over SMB, exFAT), so Clean removes Windows-reserved characters and trailing dots/spaces; file names stay at most 200 bytes so a full path fits common limits.
// Used by: the organizer (renames and moves on import) and subtitle downloads (sidecar names).
package naming

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxNameBytes caps a file name, leaving room under the usual 255-byte limit for
// sidecar suffixes (".en.forced.srt") and temp names.
const MaxNameBytes = 200

// Clean makes s safe as a single path component: "Star Wars: Andor" → "Star Wars - Andor",
// "10:30" → "10-30", reserved characters removed, whitespace collapsed, leading and
// trailing dots and spaces trimmed (a leading dot hides a file; a trailing one breaks
// Windows). Unicode letters are kept. The result may be empty.
func Clean(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		switch {
		case r == ':':
			if i+1 < len(rs) && unicode.IsSpace(rs[i+1]) {
				b.WriteString(" -")
			} else {
				b.WriteByte('-')
			}
		case strings.ContainsRune(`<>"/\|?*`, r):
		case r == utf8.RuneError, unicode.IsControl(r) && !unicode.IsSpace(r):
		case unicode.IsSpace(r):
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	return strings.Trim(out, ". ")
}

func titleOr(s string) string {
	if c := Clean(s); c != "" {
		return c
	}
	return "Untitled"
}

func withYear(title string, year int) string {
	if year > 0 {
		return fmt.Sprintf("%s (%d)", title, year)
	}
	return title
}

func folder(title string, year, tmdbID int) string {
	name := withYear(truncate(titleOr(title), MaxNameBytes-30), year)
	if tmdbID > 0 {
		name += fmt.Sprintf(" [tmdbid-%d]", tmdbID)
	}
	return name
}

// SeriesFolder is "Slow Horses (2022) [tmdbid-95480]"; the year and id are left out when 0.
func SeriesFolder(title string, year, tmdbID int) string {
	return folder(title, year, tmdbID)
}

// FilmFolder is "Conclave (2024) [tmdbid-974576]".
func FilmFolder(title string, year, tmdbID int) string {
	return folder(title, year, tmdbID)
}

// SeasonFolder is "Season 04", or "Specials" for season 0.
func SeasonFolder(n int) string {
	if n == 0 {
		return "Specials"
	}
	return fmt.Sprintf("Season %02d", n)
}

// EpisodeFile is "Slow Horses (2022) - S04E03 - Bad Tradecraft [WEBDL-1080p].mkv".
// Several episodes become "S04E03-E04" (first and last: a range players understand).
// ext includes the dot. A long episode title is shortened (then the series title) so
// the name stays within MaxNameBytes.
func EpisodeFile(series string, year, season int, episodes []int, epTitle, quality string, ext string) string {
	code := fmt.Sprintf("S%02d", season)
	switch len(episodes) {
	case 0:
	case 1:
		code += fmt.Sprintf("E%02d", episodes[0])
	default:
		lo, hi := episodes[0], episodes[0]
		for _, e := range episodes {
			lo, hi = min(lo, e), max(hi, e)
		}
		code += fmt.Sprintf("E%02d", lo)
		if hi != lo {
			code += fmt.Sprintf("-E%02d", hi)
		}
	}
	seriesName := titleOr(series)
	title := Clean(epTitle)
	tail := qualityTag(quality) + cleanExt(ext)
	build := func() string {
		name := withYear(seriesName, year) + " - " + code
		if title != "" {
			name += " - " + title
		}
		return name + tail
	}
	// A very long series name gives way first (to 100 bytes) so the episode title survives.
	if len(build()) > MaxNameBytes {
		seriesName = truncate(seriesName, 100)
	}
	if over := len(build()) - MaxNameBytes; over > 0 && title != "" {
		title = truncate(title, max(len(title)-over, 0))
	}
	if over := len(build()) - MaxNameBytes; over > 0 {
		seriesName = truncate(seriesName, max(len(seriesName)-over, 1))
	}
	return build()
}

// FilmFile is "Conclave (2024) [WEBDL-1080p].mkv", with an edition as
// "Blade Runner (1982) {edition-Final Cut} [Bluray-1080p].mkv".
func FilmFile(title string, year int, edition, quality, ext string) string {
	t := titleOr(title)
	ed := ""
	if e := Clean(edition); e != "" {
		// Braces are the edition delimiter; one inside would end it early.
		ed = " {edition-" + strings.NewReplacer("{", "", "}", "").Replace(e) + "}"
	}
	tail := ed + qualityTag(quality) + cleanExt(ext)
	if over := len(withYear(t, year)+tail) - MaxNameBytes; over > 0 {
		t = truncate(t, max(len(t)-over, 1))
	}
	return withYear(t, year) + tail
}

// SidecarSubtitle is the subtitle path next to a video: "<video base>.nl.srt",
// "<base>.en.forced.srt", "<base>.en.sdh.srt". lang is an ISO 639-1 code ("" for none).
func SidecarSubtitle(videoPath, lang string, forced, hi bool, ext string) string {
	base := strings.TrimSuffix(videoPath, filepath.Ext(videoPath))
	if l := strings.ToLower(Clean(lang)); l != "" {
		base += "." + l
	}
	if forced {
		base += ".forced"
	}
	if hi {
		base += ".sdh"
	}
	return base + cleanExt(ext)
}

func qualityTag(q string) string {
	q = strings.NewReplacer("[", "", "]", "").Replace(Clean(q))
	if q == "" {
		return ""
	}
	return " [" + q + "]"
}

func cleanExt(ext string) string {
	ext = Clean(strings.TrimPrefix(ext, "."))
	if ext == "" {
		return ""
	}
	return "." + strings.ToLower(ext)
}

// truncate shortens s to at most n bytes on a rune boundary, marking the cut with "…"
// and never leaving a trailing space or dot.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	const ellipsis = "…"
	cut := n - len(ellipsis)
	if cut <= 0 {
		cut = n
	}
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	out := strings.TrimRight(s[:cut], ". -")
	if cut < n && len(out)+len(ellipsis) <= n {
		out += ellipsis
	}
	return out
}
