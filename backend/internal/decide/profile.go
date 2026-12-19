// @file profile.go
// @description Quality profiles: which qualities a title may have, when to stop upgrading, size bounds per quality,
// required, blocked and preferred terms, and accepted audio languages. Quality names are the parse ladder's names,
// so a profile is plain data that can be stored and edited; ranking always comes from the ladder, never from the
// order a profile lists its qualities in.
// Used by: internal/decide (Evaluate), the settings and search routes.
package decide

import (
	"strings"
	"time"

	"reel/internal/parse"
)

// SizeLimit bounds a file's size in megabytes per minute of runtime; 0 means no bound.
type SizeLimit struct {
	MinMBPerMin, MaxMBPerMin float64
}

// Pref scores a release that matches Term. A term is a word or phrase found in the release name (case and
// separators ignored, whole words only), or a fact: "group:NTb", "service:ATVP", "hdr:dv", "codec:h265",
// "audio:atmos", "source:webdl", "edition:Extended", "lang:de".
type Pref struct {
	Term  string
	Score int
}

// Profile is a set of rules for choosing releases.
type Profile struct {
	ID, Name  string
	Qualities []string
	Cutoff    string
	Sizes     map[string]SizeLimit
	Required  []string
	Blocked   []string
	Languages []string
	Preferred []Pref
	Upgrades  bool
	MinAge    time.Duration
	// Codec is CodecAny or CodecEfficient: among releases of the same quality, prefer H.265 or AV1 over H.264 (and
	// older), still taking H.264 when nothing else is posted. It never outranks quality or a proper, and never
	// starts an upgrade of a file that already meets the profile.
	Codec string
}

// Codec preferences of a profile.
const (
	CodecAny       = "any"
	CodecEfficient = "efficient"
)

// EfficientCodecs are the codecs a profile with CodecEfficient prefers: smaller files at the same picture.
var EfficientCodecs = []string{"h265", "av1"}

// NormalCodec returns a valid codec preference: CodecEfficient, else CodecAny.
func NormalCodec(c string) string {
	if c == CodecEfficient {
		return CodecEfficient
	}
	return CodecAny
}

func (p Profile) codecRank(codec string) int {
	if NormalCodec(p.Codec) != CodecEfficient {
		return 0
	}
	for _, c := range EfficientCodecs {
		if codec == c {
			return 1
		}
	}
	return 0
}

// codecName is a codec as people write it.
func codecName(c string) string {
	switch c {
	case "h265":
		return "H.265"
	case "h264":
		return "H.264"
	case "av1":
		return "AV1"
	case "xvid":
		return "XviD"
	case "mpeg2":
		return "MPEG-2"
	case "":
		return "codec not named"
	}
	return c
}

// DefaultSizes holds the size bounds used when a profile does not set its own, in MB per minute. A 45 minute
// WEBDL-1080p episode may be 180 MB to 5.7 GB; anything outside that is a fake, a mislabel or a sample.
var DefaultSizes = map[string]SizeLimit{
	"Unknown":      {0, 2000},
	"CAM":          {1, 25},
	"TELESYNC":     {1, 25},
	"TELECINE":     {1, 25},
	"WORKPRINT":    {1, 25},
	"SDTV":         {2, 50},
	"DVD":          {2, 100},
	"WEBRip-480p":  {2, 100},
	"WEBDL-480p":   {2, 100},
	"Bluray-480p":  {2, 100},
	"HDTV-720p":    {3, 125},
	"WEBRip-720p":  {3, 130},
	"WEBDL-720p":   {3, 130},
	"Bluray-720p":  {4, 130},
	"HDTV-1080p":   {4, 130},
	"WEBRip-1080p": {4, 130},
	"WEBDL-1080p":  {4, 130},
	"Bluray-1080p": {4, 155},
	"Remux-1080p":  {35, 1000},
	"HDTV-2160p":   {35, 350},
	"WEBRip-2160p": {35, 350},
	"WEBDL-2160p":  {35, 350},
	"Bluray-2160p": {35, 500},
	"Remux-2160p":  {100, 2000},
}

// DefaultProfiles returns the profiles a new install starts with; the first one is the default.
func DefaultProfiles() []Profile {
	hd1080 := []string{"HDTV-1080p", "WEBRip-1080p", "WEBDL-1080p", "Bluray-1080p"}
	var anyQ []string
	for _, q := range parse.Qualities {
		switch q.Name {
		case "CAM", "TELESYNC", "TELECINE", "WORKPRINT":
		default:
			anyQ = append(anyQ, q.Name)
		}
	}
	return []Profile{
		{ID: "hd-1080p", Name: "HD-1080p", Qualities: hd1080, Cutoff: "WEBDL-1080p", Upgrades: true, Codec: CodecEfficient},
		{ID: "hd-720p-1080p", Name: "HD-720p/1080p", Qualities: append([]string{"HDTV-720p", "WEBRip-720p", "WEBDL-720p", "Bluray-720p"}, hd1080...), Cutoff: "WEBDL-1080p", Upgrades: true, Codec: CodecEfficient},
		{ID: "ultra-hd", Name: "Ultra-HD", Qualities: []string{"HDTV-2160p", "WEBRip-2160p", "WEBDL-2160p", "Bluray-2160p", "Remux-2160p"}, Cutoff: "WEBDL-2160p", Upgrades: true, Codec: CodecEfficient},
		{ID: "any", Name: "Any", Qualities: anyQ, Cutoff: "WEBDL-1080p", Upgrades: true, Codec: CodecEfficient},
	}
}

// Allows reports whether the profile lists the quality.
func (p Profile) Allows(q parse.Quality) bool {
	for _, n := range p.Qualities {
		if strings.EqualFold(n, q.Name) {
			return true
		}
	}
	return false
}

// MeetsCutoff reports whether a file of this quality needs no upgrade. Without a valid cutoff the best allowed
// quality is the goal.
func (p Profile) MeetsCutoff(q parse.Quality) bool {
	c, ok := p.cutoff()
	return ok && q.Rank >= c.Rank
}

func (p Profile) cutoff() (parse.Quality, bool) {
	if q, ok := parse.QualityByName(p.Cutoff); ok {
		return q, true
	}
	_, hi, ok := p.span()
	return hi, ok
}

// span is the lowest and highest allowed quality.
func (p Profile) span() (lo, hi parse.Quality, ok bool) {
	for _, n := range p.Qualities {
		q, found := parse.QualityByName(n)
		if !found {
			continue
		}
		if !ok || q.Rank < lo.Rank {
			lo = q
		}
		if !ok || q.Rank > hi.Rank {
			hi = q
		}
		ok = true
	}
	return lo, hi, ok
}

func (p Profile) sizeLimit(name string) (SizeLimit, bool) {
	if l, ok := p.Sizes[name]; ok {
		return l, true
	}
	l, ok := DefaultSizes[name]
	return l, ok
}
