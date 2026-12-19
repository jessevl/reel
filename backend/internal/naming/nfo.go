// @file nfo.go
// @description Kodi-format NFO files (tvshow.nfo, <episode>.nfo, <film>.nfo) written beside the media so Jellyfin, Kodi, Plex (with its NFO agent) and Infuse identify items without guessing. IDs go out both as <uniqueid type=... default="true"> (Kodi 17+) and as the older <tmdbid>/<imdbid>/<tvdbid> tags Jellyfin still reads. encoding/xml does the escaping; empty fields are left out rather than written blank, because an empty <plot/> can overwrite a scraper's text.
// Used by: the organizer after a rename or import.
package naming

import (
	"encoding/xml"
	"strconv"
)

// IDs are the external ids of a show, episode or film; zero values are omitted.
type IDs struct {
	TMDB int
	IMDB string
	TVDB int
}

// ShowNFO is tvshow.nfo.
type ShowNFO struct {
	Title, OriginalTitle, Plot, Premiered, Status, Studio string
	Year                                                  int
	Genres                                                []string
	Rating                                                float64
	IDs                                                   IDs
}

// EpisodeNFO is the .nfo beside an episode file.
type EpisodeNFO struct {
	Show, Title, Plot, Aired string
	Season, Episode          int
	IDs                      IDs
}

// MovieNFO is the .nfo beside a film file.
type MovieNFO struct {
	Title, OriginalTitle, Plot, Tagline, Premiered string
	Year, Runtime                                  int // Runtime in minutes
	Genres                                         []string
	Rating                                         float64
	IDs                                            IDs
	Edition                                        string
}

type uniqueID struct {
	Type    string `xml:"type,attr"`
	Default string `xml:"default,attr,omitempty"`
	Value   string `xml:",chardata"`
}

type idTags struct {
	UniqueIDs []uniqueID `xml:"uniqueid"`
	TMDBID    string     `xml:"tmdbid,omitempty"`
	IMDBID    string     `xml:"imdbid,omitempty"`
	TVDBID    string     `xml:"tvdbid,omitempty"`
}

// tags orders the ids so the default is the one Reel trusts most: TMDB (Reel's own
// source), then the preferred fallback for the kind (TVDB for series, IMDb for films).
func (ids IDs) tags(series bool) idTags {
	type id struct{ kind, value string }
	tmdb, imdb, tvdb := id{"tmdb", ""}, id{"imdb", ids.IMDB}, id{"tvdb", ""}
	if ids.TMDB > 0 {
		tmdb.value = strconv.Itoa(ids.TMDB)
	}
	if ids.TVDB > 0 {
		tvdb.value = strconv.Itoa(ids.TVDB)
	}
	order := []id{tmdb, imdb, tvdb}
	if series {
		order = []id{tmdb, tvdb, imdb}
	}
	t := idTags{TMDBID: tmdb.value, IMDBID: imdb.value, TVDBID: tvdb.value}
	for _, i := range order {
		if i.value == "" {
			continue
		}
		u := uniqueID{Type: i.kind, Value: i.value}
		if len(t.UniqueIDs) == 0 {
			u.Default = "true"
		}
		t.UniqueIDs = append(t.UniqueIDs, u)
	}
	return t
}

func rating(r float64) string {
	if r <= 0 {
		return ""
	}
	return strconv.FormatFloat(r, 'f', 1, 64)
}

func number(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func marshal(v any) []byte {
	out, err := xml.MarshalIndent(v, "", "  ")
	if err != nil {
		// Only plain strings and numbers go in, which always marshal.
		panic("naming: marshal nfo: " + err.Error())
	}
	doc := append([]byte(xml.Header), out...)
	return append(doc, '\n')
}

// XML renders tvshow.nfo.
func (n ShowNFO) XML() []byte {
	return marshal(struct {
		XMLName       xml.Name `xml:"tvshow"`
		Title         string   `xml:"title"`
		OriginalTitle string   `xml:"originaltitle,omitempty"`
		Plot          string   `xml:"plot,omitempty"`
		Premiered     string   `xml:"premiered,omitempty"`
		Year          string   `xml:"year,omitempty"`
		Status        string   `xml:"status,omitempty"`
		Studio        string   `xml:"studio,omitempty"`
		Genres        []string `xml:"genre"`
		Rating        string   `xml:"rating,omitempty"`
		idTags
	}{
		Title: n.Title, OriginalTitle: n.OriginalTitle, Plot: n.Plot, Premiered: n.Premiered,
		Year: number(n.Year), Status: n.Status, Studio: n.Studio, Genres: n.Genres,
		Rating: rating(n.Rating), idTags: n.IDs.tags(true),
	})
}

// XML renders an episode .nfo.
func (n EpisodeNFO) XML() []byte {
	return marshal(struct {
		XMLName   xml.Name `xml:"episodedetails"`
		Title     string   `xml:"title"`
		ShowTitle string   `xml:"showtitle,omitempty"`
		Season    int      `xml:"season"`
		Episode   int      `xml:"episode"`
		Plot      string   `xml:"plot,omitempty"`
		Aired     string   `xml:"aired,omitempty"`
		idTags
	}{
		Title: n.Title, ShowTitle: n.Show, Season: n.Season, Episode: n.Episode,
		Plot: n.Plot, Aired: n.Aired, idTags: n.IDs.tags(true),
	})
}

// XML renders a film .nfo.
func (n MovieNFO) XML() []byte {
	return marshal(struct {
		XMLName       xml.Name `xml:"movie"`
		Title         string   `xml:"title"`
		OriginalTitle string   `xml:"originaltitle,omitempty"`
		Plot          string   `xml:"plot,omitempty"`
		Tagline       string   `xml:"tagline,omitempty"`
		Premiered     string   `xml:"premiered,omitempty"`
		Year          string   `xml:"year,omitempty"`
		Runtime       string   `xml:"runtime,omitempty"`
		Genres        []string `xml:"genre"`
		Rating        string   `xml:"rating,omitempty"`
		Edition       string   `xml:"edition,omitempty"`
		idTags
	}{
		Title: n.Title, OriginalTitle: n.OriginalTitle, Plot: n.Plot, Tagline: n.Tagline,
		Premiered: n.Premiered, Year: number(n.Year), Runtime: number(n.Runtime), Genres: n.Genres,
		Rating: rating(n.Rating), Edition: n.Edition, idTags: n.IDs.tags(false),
	})
}
