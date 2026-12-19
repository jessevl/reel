// @file path.go
// @description Reads a file path in a library or download folder. The file name speaks first; parent folders only
// fill what it lacks (title, year, season, quality), walking up through season, extras and sample folders and
// stopping at the first title folder, so "/media/tv" above it never leaks in. An obfuscated file inside a release
// folder takes the folder's whole reading.
// Used by: the library scan and the download import.
package parse

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	reTMDB         = regexp.MustCompile(`(?i)[\[{]tmdb(?:id)?[-=](\d+)[\]}]`)
	reIMDB         = regexp.MustCompile(`(?i)[\[{]imdb(?:id)?[-=](tt\d+)[\]}]`)
	reTVDB         = regexp.MustCompile(`(?i)[\[{]tvdb(?:id)?[-=](\d+)[\]}]`)
	reSeasonFolder = regexp.MustCompile(`(?i)^(?:season|staffel|saison|seizoen|temporada|series|s)[ ._-]*(\d{1,4})$`)
	extrasFolders  = set("extras", "featurettes", "behind the scenes", "deleted scenes", "trailers", "interviews",
		"shorts", "scenes", "other", "bonus")
)

// FolderIDs reads the database ids that media servers put in folder names: "[tmdbid-123]", "{tmdb-123}",
// "[imdbid-tt123]", "{imdb-tt123}", "[tvdbid-1]".
func FolderIDs(s string) (tmdb int, imdb string, tvdb int) {
	if m := reTMDB.FindStringSubmatch(s); m != nil {
		tmdb, _ = strconv.Atoi(m[1])
	}
	if m := reIMDB.FindStringSubmatch(s); m != nil {
		imdb = strings.ToLower(m[1])
	}
	if m := reTVDB.FindStringSubmatch(s); m != nil {
		tvdb, _ = strconv.Atoi(m[1])
	}
	return tmdb, imdb, tvdb
}

// ParsePath reads a file path.
func ParsePath(path string) Release {
	parts := strings.FieldsFunc(path, func(c rune) bool { return c == '/' || c == '\\' })
	if len(parts) == 0 {
		r := Parse("")
		r.Raw = path
		return r
	}
	r := Parse(parts[len(parts)-1])
	r.Raw = path
	folderSeason := -1
	for i := len(parts) - 2; i >= 0; i-- {
		dir := strings.TrimSpace(parts[i])
		ld := strings.ToLower(dir)
		if m := reSeasonFolder.FindStringSubmatch(dir); m != nil {
			if folderSeason < 0 {
				folderSeason, _ = strconv.Atoi(m[1])
			}
			continue
		}
		if ld == "specials" {
			if folderSeason < 0 {
				folderSeason = 0
			}
			continue
		}
		if ld == "sample" || ld == "samples" {
			r.Sample = true
			continue
		}
		if extrasFolders[ld] {
			r.Extras = true
			continue
		}
		fillFromFolder(&r, Parse(dir), i == len(parts)-2)
		break
	}
	if r.Season < 0 && r.AirDate == "" && folderSeason >= 0 {
		r.Season = folderSeason
	}
	return r
}

func fillFromFolder(r *Release, d Release, parent bool) {
	if d.Title == "" {
		return
	}
	// An obfuscated file in its release folder: the folder is the release.
	if parent && r.Title == "" && r.Season < 0 && len(r.Episodes) == 0 && r.AirDate == "" && d.Quality.Rank > 0 {
		raw, sample, extras := r.Raw, r.Sample, r.Extras
		*r = d
		r.Raw, r.Sample, r.Extras = raw, r.Sample || sample, r.Extras || extras
		return
	}
	if r.Title == "" || (r.Year == 0 && NormalizeTitle(r.Title) == NormalizeTitle(d.Title)) {
		r.Title = d.Title
	}
	if r.Year == 0 && NormalizeTitle(r.Title) == NormalizeTitle(d.Title) {
		r.Year = d.Year
	}
	if r.Season < 0 && r.AirDate == "" && d.Season >= 0 && !d.MultiSeason {
		r.Season = d.Season
	}
	if parent && r.Quality.Rank == 0 && d.Quality.Rank > 0 {
		r.Quality, r.Source, r.Resolution = d.Quality, d.Source, d.Resolution
		r.Codec, r.HDR, r.Audio, r.Atmos, r.Channels = or(r.Codec, d.Codec), or(r.HDR, d.HDR), or(r.Audio, d.Audio), r.Atmos || d.Atmos, or(r.Channels, d.Channels)
		r.Group, r.Service, r.Edition = or(r.Group, d.Group), or(r.Service, d.Service), or(r.Edition, d.Edition)
		if len(r.Languages) == 0 {
			r.Languages = d.Languages
		}
		r.Multi = r.Multi || d.Multi
		if d.Revision > r.Revision {
			r.Revision, r.Proper, r.Repack = d.Revision, d.Proper, d.Repack
		}
	}
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
