// @file subtext.go
// @description Subtitle text that came from outside: unpacking a site's answer (a subtitle, or the subtitle entries of
// a zip, with caps against zip bombs and entries that leave the archive), reading its bytes as UTF-8 (BOMs, UTF-16,
// else Windows-1252) and telling its format (SRT, WebVTT, ASS, SSA).
// Used by: internal/subtitles (saving a downloaded subtitle, the timing fix).
//
// Adapted from HolyArrs (AGPL-3.0), app/backend/internal/subtitles/subtext/clean.go. Reel keeps to the standard
// library, so UTF-32 is not read and Windows-1252 is decoded by hand. Everything happens in memory under size caps.
package subtext

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Caps on how much is read.
const (
	MaxText       = 5 << 20  // bytes in one subtitle
	MaxArchive    = 8 << 20  // bytes in one download
	MaxEntries    = 50       // entries in one zip
	MaxUnpacked   = 20 << 20 // bytes in all unpacked entries together
	MaxEntryRatio = 100      // unpacked to packed size, per entry
)

// Errors.
var (
	ErrTooBig      = errors.New("subtitle is too big")
	ErrArchive     = errors.New("archive refused")
	ErrNotSubtitle = errors.New("not a subtitle")
)

// Formats Reel reads and writes as text.
const (
	SRT = "srt"
	VTT = "vtt"
	ASS = "ass"
	SSA = "ssa"
)

// Entry is one subtitle found in a download.
type Entry struct {
	Name   string // base name of the archive entry, for choosing only, never a path
	Format string
	Data   []byte
}

// Unpack returns the subtitles in a download: the download itself when it is a subtitle, or the subtitle entries of
// a zip. RAR, 7z and gzip are refused. nameHint is the site's file name, used when the bytes do not tell the format.
func Unpack(data []byte, nameHint string) ([]Entry, error) {
	if len(data) > MaxArchive {
		return nil, ErrTooBig
	}
	switch {
	case bytes.HasPrefix(data, []byte("PK\x03\x04")), bytes.HasPrefix(data, []byte("PK\x05\x06")):
		return unzip(data)
	case bytes.HasPrefix(data, []byte("Rar!")), bytes.HasPrefix(data, []byte("7z\xBC\xAF\x27\x1C")):
		return nil, fmt.Errorf("%w: RAR and 7z are not opened", ErrArchive)
	case bytes.HasPrefix(data, []byte{0x1F, 0x8B}):
		return nil, fmt.Errorf("%w: gzip is not opened", ErrArchive)
	}
	if len(data) > MaxText {
		return nil, ErrTooBig
	}
	f := FormatOf(nameHint)
	if f == "" {
		f = Sniff(data)
	}
	if f == "" {
		return nil, ErrNotSubtitle
	}
	return []Entry{{Name: path.Base(strings.ReplaceAll(nameHint, `\`, "/")), Format: f, Data: data}}, nil
}

// FormatOf is the format named by a file name's extension, or "".
func FormatOf(name string) string {
	switch strings.ToLower(path.Ext(strings.ReplaceAll(name, `\`, "/"))) {
	case ".srt":
		return SRT
	case ".vtt":
		return VTT
	case ".ass":
		return ASS
	case ".ssa":
		return SSA
	}
	return ""
}

// Sniff guesses the format from the first bytes of text.
func Sniff(b []byte) string {
	head := strings.ToLower(string(b[:min(len(b), 4096)]))
	switch {
	case strings.Contains(head, "[script info]") && strings.Contains(head, "v4+"):
		return ASS
	case strings.Contains(head, "[script info]"):
		return SSA
	case strings.HasPrefix(strings.TrimLeft(head, "\xef\xbb\xbf \r\n"), "webvtt"):
		return VTT
	case strings.Contains(head, "-->"):
		return SRT
	}
	return ""
}

// unzip reads the subtitle entries of a zip in memory. An entry that is a link, holds "..", is absolute or names a
// drive refuses the whole archive; so do too many entries, an entry too large or too compressed, or too much in all.
func unzip(data []byte) ([]Entry, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrArchive, err)
	}
	if len(zr.File) > MaxEntries {
		return nil, fmt.Errorf("%w: more than %d entries", ErrArchive, MaxEntries)
	}
	var out []Entry
	var total int64
	for _, zf := range zr.File {
		name := strings.ReplaceAll(zf.Name, `\`, "/")
		if strings.HasPrefix(name, "/") || strings.Contains(name, ":") || zf.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: entry %q leaves the archive", ErrArchive, zf.Name)
		}
		for _, part := range strings.Split(name, "/") {
			if part == ".." {
				return nil, fmt.Errorf("%w: entry %q leaves the archive", ErrArchive, zf.Name)
			}
		}
		if zf.FileInfo().IsDir() {
			continue
		}
		f := FormatOf(name)
		if f == "" {
			continue
		}
		if zf.UncompressedSize64 > MaxText || (zf.CompressedSize64 > 0 && zf.UncompressedSize64/zf.CompressedSize64 > MaxEntryRatio) {
			return nil, fmt.Errorf("%w: entry %q unpacks too big", ErrArchive, zf.Name)
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrArchive, err)
		}
		// Header sizes can lie, so read at most one byte past the cap.
		b, err := io.ReadAll(io.LimitReader(rc, MaxText+1))
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrArchive, err)
		}
		if len(b) > MaxText || (zf.CompressedSize64 > 0 && uint64(len(b))/max(zf.CompressedSize64, 1) > MaxEntryRatio) {
			return nil, fmt.Errorf("%w: entry %q unpacks too big", ErrArchive, zf.Name)
		}
		if total += int64(len(b)); total > MaxUnpacked {
			return nil, fmt.Errorf("%w: unpacks to more than %d bytes", ErrArchive, MaxUnpacked)
		}
		out = append(out, Entry{Name: path.Base(name), Format: f, Data: b})
	}
	if len(out) == 0 {
		return nil, ErrNotSubtitle
	}
	return out, nil
}

// Clean turns subtitle bytes into UTF-8 text with LF line ends and no byte-order mark, NUL or other control
// characters (tab and LF stay). A UTF-8 or UTF-16 mark is honoured, valid UTF-8 is kept, anything else is read as
// Windows-1252. Text without a timed cue is refused.
func Clean(b []byte, format string) (string, error) {
	if len(b) > MaxText {
		return "", ErrTooBig
	}
	text := decode(b)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var sb strings.Builder
	sb.Grow(len(text))
	for _, r := range text {
		switch {
		case r == '\t' || r == '\n':
		case r < 0x20 || r == 0x7F || (r >= 0x80 && r < 0xA0) || r == utf8.RuneError || r == 0xFEFF:
			continue
		}
		sb.WriteRune(r)
	}
	out := sb.String()
	if !hasCue(out, format) {
		return "", ErrNotSubtitle
	}
	return out, nil
}

func decode(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return string(b[3:])
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return utf16Text(b[2:], false)
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return utf16Text(b[2:], true)
	case utf8.Valid(b):
		return string(b)
	}
	return windows1252(b)
}

func utf16Text(b []byte, bigEndian bool) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if bigEndian {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
		}
	}
	return string(utf16.Decode(u))
}

// cp1252 is Windows-1252's 0x80–0x9F block; the rest of the code page equals Latin-1. Older European subtitles are
// nearly always in it, so it is the best guess for bytes that are not UTF-8.
var cp1252 = [32]rune{
	'€', 0x81, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0x8d, 'Ž', 0x8f,
	0x90, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0x9d, 'ž', 'Ÿ',
}

func windows1252(in []byte) string {
	var sb strings.Builder
	sb.Grow(len(in) + len(in)/8)
	for _, c := range in {
		switch {
		case c < 0x80:
			sb.WriteByte(c)
		case c < 0xa0:
			sb.WriteRune(cp1252[c-0x80])
		default:
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}

// hasCue reports whether text holds at least one timed cue.
func hasCue(text, format string) bool {
	if format == ASS || format == SSA {
		for line := range strings.Lines(text) {
			if strings.HasPrefix(strings.TrimSpace(line), "Dialogue:") {
				return true
			}
		}
		return false
	}
	for line := range strings.Lines(text) {
		if _, _, ok := cueTimes(line); ok {
			return true
		}
	}
	return false
}
