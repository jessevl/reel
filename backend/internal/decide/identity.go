// @file identity.go
// @description What a release is, apart from what it is called. A Fingerprint is the identity of a file somebody
// turned down (the episodes or film year, source, resolution, codec, release group, size); Matches says whether an
// indexer's candidate is that same release under another name. A file Reel did not grab has no release name the
// indexers know, so the exact-name blocklist cannot stop it coming back; the fingerprint can. Different groups,
// sources, resolutions or codecs never match, so good different releases still pass.
// Used by: decide.go (the turned-down check), internal/acquire (stored on the blocklist), internal/problems.
package decide

import (
	"strings"

	"reel/internal/parse"
)

// Fingerprint is the identity of a turned-down release. Zero fields are unknown.
type Fingerprint struct {
	Season     int    `json:"season,omitempty"`
	Episodes   []int  `json:"episodes,omitempty"`
	AirDate    string `json:"air_date,omitempty"`
	Year       int    `json:"year,omitempty"`
	Edition    string `json:"edition,omitempty"`
	Source     string `json:"source,omitempty"`
	Resolution int    `json:"resolution,omitempty"`
	Codec      string `json:"codec,omitempty"`
	Group      string `json:"group,omitempty"`
	Proper     bool   `json:"proper,omitempty"`
	Size       int64  `json:"size,omitempty"`
}

// Size window used when the group is unknown on either side: a Usenet post is the video plus repair data, so it is
// a little larger than the file, never much smaller. The bounds are in percent of the file's size.
const (
	sizeLowPct  = 98
	sizeHighPct = 110
)

// FingerprintOf reads a release name into a fingerprint; size is the file's size when known. The caller may fill
// what the name lacks (season and episodes from the library, resolution and codec from ffprobe).
func FingerprintOf(r parse.Release, size int64) Fingerprint {
	f := Fingerprint{
		Year: r.Year, Edition: strings.ToLower(strings.TrimSpace(r.Edition)), Source: string(r.Source), Resolution: r.Resolution,
		Codec: r.Codec, Group: strings.ToLower(strings.TrimSpace(r.Group)), Proper: r.Proper || r.Repack || r.Revision > 1, Size: size,
	}
	if r.Season >= 0 {
		f.Season = r.Season
	}
	f.Episodes = append([]int(nil), r.Episodes...)
	f.AirDate = r.AirDate
	return f
}

// Usable says whether the fingerprint knows enough to recognise a release: its scope (episodes, an air date or a
// film), a resolution, and either a group or a size.
func (f Fingerprint) Usable() bool {
	return f.Resolution > 0 && (f.Group != "" || f.Size > 0)
}

// Matches says whether the candidate (its parsed name and its size on the indexer) is the release the fingerprint
// describes. film tells which scope to compare.
func (f Fingerprint) Matches(film bool, r parse.Release, size int64) bool {
	if !f.Usable() {
		return false
	}
	if film {
		if r.Season >= 0 || r.AirDate != "" || len(r.Episodes) > 0 {
			return false
		}
		if f.Year != 0 && r.Year != 0 && f.Year != r.Year {
			return false
		}
		if f.Edition != strings.ToLower(strings.TrimSpace(r.Edition)) {
			return false
		}
	} else {
		if f.AirDate != "" || r.AirDate != "" {
			if f.AirDate != r.AirDate {
				return false
			}
		} else if r.Season != f.Season || r.FullSeason || r.MultiSeason || !sameInts(f.Episodes, r.Episodes) || len(f.Episodes) == 0 {
			return false
		}
	}
	if r.Resolution != f.Resolution {
		return false
	}
	if f.Source != "" && r.Source != "" && f.Source != string(r.Source) {
		return false
	}
	if f.Codec != "" && r.Codec != "" && f.Codec != r.Codec {
		return false
	}
	// A PROPER or REPACK is a fix of a release; it is not the one turned down unless that was one too.
	if (r.Proper || r.Repack || r.Revision > 1) && !f.Proper {
		return false
	}
	g := strings.ToLower(strings.TrimSpace(r.Group))
	if f.Group != "" && g != "" {
		return f.Group == g
	}
	// One side does not name its group: only a size that fits tells the same release from another.
	if f.Size <= 0 || size <= 0 {
		return false
	}
	return size*100 >= f.Size*sizeLowPct && size*100 <= f.Size*sizeHighPct
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for _, x := range a {
		if !containsInt(b, x) {
			return false
		}
	}
	return true
}
