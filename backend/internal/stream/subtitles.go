// @file subtitles.go
// @description Text subtitles to WebVTT, the only format <track>, hls.js and the Cast receiver all render. SRT and ASS files in the wild are messy (BOMs, CRLF, missing numbers, Windows-1252, styling codes), so conversion is forgiving: what can't be shown is dropped, never the cue. Only <i>, <b> and <u> survive; ASS override blocks, positioning codes and vector drawings are removed. Image subtitles (PGS, VobSub) are out of scope: they need OCR.
// Used by: the subtitle routes (sidecar files, and embedded tracks via ExtractArgs + ffmpeg).
package stream

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ErrNoCues is returned when an input has no subtitle cues at all, which usually means
// it isn't the format it claims to be.
var ErrNoCues = errors.New("no subtitle cues found")

type cue struct {
	start, end time.Duration
	text       string
}

// timing matches "00:01:02,500 --> 00:01:04,000" with commas or dots, short
// millisecond fields and optional hours; trailing SRT coordinates are ignored.
var timing = regexp.MustCompile(`^\s*((?:\d+:)?\d{1,2}:\d{1,2}[,.]\d{1,3})\s*-->\s*((?:\d+:)?\d{1,2}:\d{1,2}[,.]\d{1,3})`)

// SRTToVTT converts SubRip to WebVTT.
func SRTToVTT(in []byte) ([]byte, error) {
	lines := strings.Split(normalizeText(in), "\n")
	var cues []cue
	var cur *cue
	var text []string
	flush := func() {
		if cur == nil {
			return
		}
		// Drop trailing blank lines and the next cue's number (a digits-only line after a blank one).
		for len(text) > 0 && strings.TrimSpace(text[len(text)-1]) == "" {
			text = text[:len(text)-1]
		}
		if n := len(text); n > 0 && isDigits(text[n-1]) && (n == 1 || strings.TrimSpace(text[n-2]) == "") {
			text = text[:n-1]
		}
		var kept []string
		for _, l := range text {
			if l = cleanSRTLine(l); l != "" {
				kept = append(kept, l)
			}
		}
		if len(kept) > 0 {
			cur.text = strings.Join(kept, "\n")
			cues = append(cues, *cur)
		}
		cur, text = nil, nil
	}
	for _, line := range lines {
		if m := timing.FindStringSubmatch(line); m != nil {
			start, err1 := parseClock(m[1])
			end, err2 := parseClock(m[2])
			if err1 == nil && err2 == nil {
				flush()
				cur = &cue{start: start, end: end}
				continue
			}
		}
		if cur != nil {
			text = append(text, line)
		}
	}
	flush()
	if len(cues) == 0 {
		return nil, ErrNoCues
	}
	return writeVTT(cues), nil
}

var (
	assOverride = regexp.MustCompile(`\{[^}]*\}`)
	assDrawing  = regexp.MustCompile(`\\p[1-9]`)
	tagPattern  = regexp.MustCompile(`<[^<>]*>`)
	keptTag     = regexp.MustCompile(`^</?[ibu]>$`)
)

func cleanSRTLine(l string) string {
	// SRT files borrow ASS codes ({\an8}, {\i1}); WebVTT has no syntax for them.
	l = assOverride.ReplaceAllString(l, "")
	return strings.TrimSpace(escapeCueText(l))
}

// escapeCueText keeps <i>, <b>, <u>, drops other tags (<font color=...>) and escapes the
// characters WebVTT treats as markup.
func escapeCueText(s string) string {
	var b strings.Builder
	for s != "" {
		loc := tagPattern.FindStringIndex(s)
		if loc == nil {
			b.WriteString(escapeText(s))
			break
		}
		b.WriteString(escapeText(s[:loc[0]]))
		if tag := strings.ToLower(strings.ReplaceAll(s[loc[0]:loc[1]], " ", "")); keptTag.MatchString(tag) {
			b.WriteString(tag)
		}
		s = s[loc[1]:]
	}
	return b.String()
}

func escapeText(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// ASSToVTT converts SubStation Alpha / Advanced SSA dialogue to WebVTT, ignoring styles.
func ASSToVTT(in []byte) ([]byte, error) {
	lines := strings.Split(normalizeText(in), "\n")
	// The [Events] Format line names the columns; this is the spec's default order.
	format := []string{"layer", "start", "end", "style", "name", "marginl", "marginr", "marginv", "effect", "text"}
	inEvents := false
	var cues []cue
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inEvents = strings.EqualFold(line, "[Events]")
			continue
		}
		if !inEvents {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "format":
			format = format[:0:0]
			for _, f := range strings.Split(value, ",") {
				format = append(format, strings.ToLower(strings.TrimSpace(f)))
			}
		case "dialogue":
			fields := strings.SplitN(strings.TrimSpace(value), ",", len(format))
			if len(fields) != len(format) {
				continue
			}
			var start, end time.Duration
			var text string
			var err1, err2 error
			for i, name := range format {
				switch name {
				case "start":
					start, err1 = parseClock(strings.TrimSpace(fields[i]))
				case "end":
					end, err2 = parseClock(strings.TrimSpace(fields[i]))
				case "text":
					text = fields[i]
				}
			}
			if err1 != nil || err2 != nil || end <= start {
				continue
			}
			if text = assText(text); text != "" {
				cues = append(cues, cue{start: start, end: end, text: text})
			}
		}
	}
	if len(cues) == 0 {
		return nil, ErrNoCues
	}
	// ASS files list events by layer or style, not time; players need time order.
	sort.SliceStable(cues, func(i, j int) bool { return cues[i].start < cues[j].start })
	return writeVTT(cues), nil
}

func assText(s string) string {
	// Vector drawings ({\p1}m 0 0 l ...) are shapes, not words.
	for _, block := range assOverride.FindAllString(s, -1) {
		if assDrawing.MatchString(block) {
			return ""
		}
	}
	s = assOverride.ReplaceAllString(s, "")
	s = strings.NewReplacer(`\N`, "\n", `\n`, "\n", `\h`, " ").Replace(s)
	var kept []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(escapeText(l)); l != "" {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "\n")
}

// ExtractArgs is ffmpeg's argument list (without the binary) for converting an embedded
// text subtitle stream to WebVTT on stdout.
func ExtractArgs(path string, streamIndex int) []string {
	return []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-i", path, "-map", fmt.Sprintf("0:%d", streamIndex), "-f", "webvtt", "-"}
}

// OffsetVTT shifts every cue by `by` (negative moves earlier). A remux session that starts
// at StartAt has its clock at 0 there, so its subtitles are shifted by -StartAt. Cues that
// end before 0 are dropped; cues straddling 0 start at 0.
func OffsetVTT(in []byte, by time.Duration) []byte {
	lines := strings.Split(normalizeText(in), "\n")
	var out []string
	skip := false
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if skip {
			if strings.TrimSpace(line) == "" {
				skip = false
				out = append(out, line)
			}
			continue
		}
		start, end, rest, ok := vttTiming(line)
		if !ok {
			out = append(out, line)
			continue
		}
		start, end = start+by, end+by
		if end <= 0 {
			// Drop the cue: its identifier line (if any) went out already, so take it back.
			if n := len(out); n > 0 && strings.TrimSpace(out[n-1]) != "" {
				out = out[:n-1]
			}
			skip = true
			continue
		}
		start = max(start, 0)
		out = append(out, formatVTTTime(start)+" --> "+formatVTTTime(end)+rest)
	}
	return []byte(strings.Join(out, "\n"))
}

var vttTimingLine = regexp.MustCompile(`^\s*((?:\d+:)?\d{1,2}:\d{2}\.\d{3})\s+-->\s+((?:\d+:)?\d{1,2}:\d{2}\.\d{3})(.*)$`)

func vttTiming(line string) (start, end time.Duration, rest string, ok bool) {
	m := vttTimingLine.FindStringSubmatch(line)
	if m == nil {
		return 0, 0, "", false
	}
	start, err1 := parseClock(m[1])
	end, err2 := parseClock(m[2])
	if err1 != nil || err2 != nil {
		return 0, 0, "", false
	}
	return start, end, m[3], true
}

func writeVTT(cues []cue) []byte {
	var b bytes.Buffer
	b.WriteString("WEBVTT\n")
	for _, c := range cues {
		b.WriteString("\n")
		b.WriteString(formatVTTTime(c.start))
		b.WriteString(" --> ")
		b.WriteString(formatVTTTime(c.end))
		b.WriteString("\n")
		b.WriteString(c.text)
		b.WriteString("\n")
	}
	return b.Bytes()
}

func formatVTTTime(d time.Duration) string {
	ms := d.Milliseconds()
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

// parseClock reads "H:MM:SS,mmm", "HH:MM:SS.mmm", "MM:SS.mmm" and ASS's "H:MM:SS.cc".
// The fraction is a decimal fraction, so ".5", ".50" and ".500" are all half a second.
func parseClock(s string) (time.Duration, error) {
	s = strings.Replace(s, ",", ".", 1)
	main, frac, _ := strings.Cut(s, ".")
	parts := strings.Split(main, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, fmt.Errorf("bad time %q", s)
	}
	var total int64
	for _, p := range parts {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("bad time %q", s)
		}
		total = total*60 + n
	}
	d := time.Duration(total) * time.Second
	if frac != "" {
		if len(frac) > 3 {
			frac = frac[:3]
		}
		n, err := strconv.Atoi(frac)
		if err != nil {
			return 0, fmt.Errorf("bad time %q", s)
		}
		for i := len(frac); i < 3; i++ {
			n *= 10
		}
		d += time.Duration(n) * time.Millisecond
	}
	return d, nil
}

// normalizeText strips a BOM, repairs Windows-1252 text and turns CRLF/CR into LF.
func normalizeText(in []byte) string {
	in = bytes.TrimPrefix(in, []byte("\xef\xbb\xbf"))
	s := string(in)
	if !utf8.ValidString(s) {
		s = decodeWindows1252(in)
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// cp1252 is Windows-1252's 0x80–0x9F block; the rest of the code page equals Latin-1.
// Older European subtitle files are nearly always in it, so it is the best guess for
// bytes that aren't UTF-8.
var cp1252 = [32]rune{
	'€', 0x81, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0x8d, 'Ž', 0x8f,
	0x90, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0x9d, 'ž', 'Ÿ',
}

func decodeWindows1252(in []byte) string {
	var b strings.Builder
	b.Grow(len(in) + len(in)/8)
	for _, c := range in {
		switch {
		case c < 0x80:
			b.WriteByte(c)
		case c < 0xa0:
			b.WriteRune(cp1252[c-0x80])
		default:
			b.WriteRune(rune(c))
		}
	}
	return b.String()
}

func isDigits(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
