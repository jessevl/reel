// @file quality.go
// @description The quality ladder. A quality's Name is stored in profiles and written into file names, so the names
// never change; Rank is the ladder position, used only to compare two qualities in the same build. A quality is made
// from a source and a resolution and nothing else, so two releases that say the same thing always rank the same.
// Used by: internal/parse (Parse), internal/decide (profiles, ranking, upgrades).
package parse

import "strings"

// Source is where a release was captured from, the half of a quality that is not the resolution.
type Source string

const (
	SourceUnknown   Source = ""
	SourceCAM       Source = "cam"
	SourceTelesync  Source = "telesync"
	SourceTelecine  Source = "telecine"
	SourceWorkprint Source = "workprint"
	SourceDVD       Source = "dvd"
	SourceSDTV      Source = "sdtv"
	SourceHDTV      Source = "hdtv"
	SourceWEBRip    Source = "webrip"
	SourceWEBDL     Source = "webdl"
	SourceBluray    Source = "bluray"
	SourceRemux     Source = "remux"
)

// Quality is one rung of the ladder.
type Quality struct {
	Name       string
	Source     Source
	Resolution int
	Rank       int
}

// Qualities is the ladder from worst to best; Rank equals the index.
var Qualities = ladder([]Quality{
	{Name: "Unknown"},
	{Name: "CAM", Source: SourceCAM},
	{Name: "TELESYNC", Source: SourceTelesync},
	{Name: "TELECINE", Source: SourceTelecine},
	{Name: "WORKPRINT", Source: SourceWorkprint},
	{Name: "SDTV", Source: SourceSDTV, Resolution: 480},
	{Name: "DVD", Source: SourceDVD, Resolution: 480},
	{Name: "WEBRip-480p", Source: SourceWEBRip, Resolution: 480},
	{Name: "WEBDL-480p", Source: SourceWEBDL, Resolution: 480},
	{Name: "Bluray-480p", Source: SourceBluray, Resolution: 480},
	{Name: "HDTV-720p", Source: SourceHDTV, Resolution: 720},
	{Name: "WEBRip-720p", Source: SourceWEBRip, Resolution: 720},
	{Name: "WEBDL-720p", Source: SourceWEBDL, Resolution: 720},
	{Name: "Bluray-720p", Source: SourceBluray, Resolution: 720},
	{Name: "HDTV-1080p", Source: SourceHDTV, Resolution: 1080},
	{Name: "WEBRip-1080p", Source: SourceWEBRip, Resolution: 1080},
	{Name: "WEBDL-1080p", Source: SourceWEBDL, Resolution: 1080},
	{Name: "Bluray-1080p", Source: SourceBluray, Resolution: 1080},
	{Name: "Remux-1080p", Source: SourceRemux, Resolution: 1080},
	{Name: "HDTV-2160p", Source: SourceHDTV, Resolution: 2160},
	{Name: "WEBRip-2160p", Source: SourceWEBRip, Resolution: 2160},
	{Name: "WEBDL-2160p", Source: SourceWEBDL, Resolution: 2160},
	{Name: "Bluray-2160p", Source: SourceBluray, Resolution: 2160},
	{Name: "Remux-2160p", Source: SourceRemux, Resolution: 2160},
})

func ladder(qs []Quality) []Quality {
	for i := range qs {
		qs[i].Rank = i
	}
	return qs
}

// QualityByName finds a rung by its name, ignoring case so hand-edited profiles still resolve.
func QualityByName(name string) (Quality, bool) {
	for _, q := range Qualities {
		if strings.EqualFold(q.Name, name) {
			return q, true
		}
	}
	return Quality{}, false
}

func mustQuality(name string) Quality {
	q, _ := QualityByName(name)
	return q
}

// qualityFor maps what a name says to a rung. A resolution without a source, or a source that does not fix the
// resolution on its own (web, Blu-ray), stays Unknown rather than guessing: a wrong guess grabs the wrong file.
func qualityFor(src Source, res int) Quality {
	band := func(prefix string) Quality {
		switch {
		case res == 2160:
			return mustQuality(prefix + "-2160p")
		case res == 1080:
			return mustQuality(prefix + "-1080p")
		case res == 720:
			return mustQuality(prefix + "-720p")
		case res > 0:
			return mustQuality(prefix + "-480p")
		}
		return Qualities[0]
	}
	switch src {
	case SourceCAM:
		return mustQuality("CAM")
	case SourceTelesync:
		return mustQuality("TELESYNC")
	case SourceTelecine:
		return mustQuality("TELECINE")
	case SourceWorkprint:
		return mustQuality("WORKPRINT")
	case SourceDVD:
		return mustQuality("DVD")
	case SourceSDTV:
		return mustQuality("SDTV")
	case SourceHDTV:
		switch res {
		case 2160:
			return mustQuality("HDTV-2160p")
		case 1080:
			return mustQuality("HDTV-1080p")
		case 720:
			return mustQuality("HDTV-720p")
		}
		return mustQuality("SDTV")
	case SourceWEBRip:
		return band("WEBRip")
	case SourceWEBDL:
		return band("WEBDL")
	case SourceBluray:
		return band("Bluray")
	case SourceRemux:
		switch {
		case res == 2160:
			return mustQuality("Remux-2160p")
		case res == 1080:
			return mustQuality("Remux-1080p")
		case res > 0:
			// There is no remux below 1080p; a disc copy at that size is a Blu-ray encode in practice.
			return band("Bluray")
		}
	}
	return Qualities[0]
}
