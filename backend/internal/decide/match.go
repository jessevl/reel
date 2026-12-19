// @file match.go
// @description Term matching for required, blocked and preferred terms. A plain term is found in the release name
// as whole words, with case and the separators people swap freely (dot, dash, underscore, space) ignored, so "HC"
// blocks "Film.2024.HC.1080p" but not "Film.2024.HCSUB". A known "key:value" prefix asks about a parsed fact.
// Used by: internal/decide (Evaluate).
package decide

import (
	"strings"

	"reel/internal/parse"
)

func matchTerm(term string, r parse.Release) bool {
	t := strings.TrimSpace(term)
	if t == "" {
		return false
	}
	if k, v, ok := strings.Cut(t, ":"); ok {
		v = strings.ToLower(strings.TrimSpace(v))
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "group":
			return strings.EqualFold(r.Group, v)
		case "service":
			return strings.EqualFold(r.Service, v)
		case "hdr":
			for _, part := range strings.Split(r.HDR, "-") {
				if part != "" && part == v {
					return true
				}
			}
			return r.HDR != "" && r.HDR == v
		case "codec":
			return r.Codec != "" && r.Codec == codecAlias(v)
		case "audio":
			if v == "atmos" {
				return r.Atmos
			}
			return r.Audio != "" && r.Audio == v
		case "source":
			return r.Source != "" && string(r.Source) == v
		case "edition":
			return r.Edition != "" && strings.EqualFold(r.Edition, v)
		case "lang", "language":
			for _, l := range r.Languages {
				if l == v {
					return true
				}
			}
			return false
		}
	}
	return containsWords(r.Raw, t)
}

func codecAlias(v string) string {
	switch v {
	case "x265", "hevc", "h.265":
		return "h265"
	case "x264", "avc", "h.264":
		return "h264"
	}
	return v
}

func flatten(s string) string {
	b := []byte(strings.ToLower(s))
	for i, c := range b {
		switch c {
		case '.', '_', '-', '[', ']', '(', ')':
			b[i] = ' '
		}
	}
	return strings.Join(strings.Fields(string(b)), " ")
}

func containsWords(raw, term string) bool {
	h, n := flatten(raw), flatten(term)
	if n == "" {
		return false
	}
	for from := 0; from <= len(h)-len(n); {
		i := strings.Index(h[from:], n)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(n)
		if (i == 0 || !isWordByte(h[i-1]) || !isWordByte(n[0])) && (end == len(h) || !isWordByte(h[end]) || !isWordByte(n[len(n)-1])) {
			return true
		}
		from = i + 1
	}
	return false
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c >= 0x80
}
