// @file types.go
// @description The TMDB shapes Reel keeps. JSON tags follow TMDB's names so the frontend reads familiar fields; parts
// that TMDB wraps in {results: ...} (videos, content ratings, providers, release dates, alternative titles) are kept
// flattened. Release names on Usenet are matched against titles and alternative titles, so those stay complete.
// Used by: internal/tmdb callers (discovery, library, the request flow).
package tmdb

import (
	"strconv"
	"strings"
)

type Genre struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Company struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	LogoPath      string `json:"logo_path"`
	OriginCountry string `json:"origin_country"`
}

type ExternalIDs struct {
	IMDBID string `json:"imdb_id"`
	TVDBID int    `json:"tvdb_id"`
}

type Cast struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Character   string `json:"character"`
	ProfilePath string `json:"profile_path"`
	Order       int    `json:"order"`
}

type Crew struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Job         string `json:"job"`
	Department  string `json:"department"`
	ProfilePath string `json:"profile_path"`
}

// Creator is one of a series' creators (TV's created_by).
type Creator struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	ProfilePath string `json:"profile_path"`
}

type Credits struct {
	Cast []Cast `json:"cast"`
	Crew []Crew `json:"crew"`
}

// Video is a trailer or clip; Site is usually "YouTube", Type "Trailer", "Teaser", "Clip", "Featurette".
type Video struct {
	Key      string `json:"key"`
	Site     string `json:"site"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	ISO6391  string `json:"iso_639_1"`
	Official bool   `json:"official"`
	// PublishedAt is when the video went up ("2024-12-11T17:00:00.000Z").
	PublishedAt string `json:"published_at"`
}

type Image struct {
	FilePath    string  `json:"file_path"`
	ISO6391     string  `json:"iso_639_1"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	VoteAverage float64 `json:"vote_average"`
}

type Images struct {
	Logos     []Image `json:"logos"`
	Posters   []Image `json:"posters"`
	Backdrops []Image `json:"backdrops"`
}

type Provider struct {
	ID              int    `json:"provider_id"`
	Name            string `json:"provider_name"`
	LogoPath        string `json:"logo_path"`
	DisplayPriority int    `json:"display_priority"`
}

// Providers is one region's offer (JustWatch data); Link is TMDB's watch page for that region.
type Providers struct {
	Link     string     `json:"link"`
	Flatrate []Provider `json:"flatrate,omitempty"`
	Rent     []Provider `json:"rent,omitempty"`
	Buy      []Provider `json:"buy,omitempty"`
	Free     []Provider `json:"free,omitempty"`
	Ads      []Provider `json:"ads,omitempty"`
}

// Result is one row of any paged list. MediaType is filled in by typed endpoints (search/tv, discover/movie, ...)
// where TMDB leaves it out, so Kind always works.
type Result struct {
	ID                 int     `json:"id"`
	MediaType          string  `json:"media_type"`
	Title              string  `json:"title,omitempty"`
	Name               string  `json:"name,omitempty"`
	OriginalTitle      string  `json:"original_title,omitempty"`
	OriginalName       string  `json:"original_name,omitempty"`
	OriginalLanguage   string  `json:"original_language,omitempty"`
	Overview           string  `json:"overview,omitempty"`
	PosterPath         string  `json:"poster_path,omitempty"`
	BackdropPath       string  `json:"backdrop_path,omitempty"`
	ProfilePath        string  `json:"profile_path,omitempty"`
	ReleaseDate        string  `json:"release_date,omitempty"`
	FirstAirDate       string  `json:"first_air_date,omitempty"`
	VoteAverage        float64 `json:"vote_average"`
	Popularity         float64 `json:"popularity"`
	VoteCount          int     `json:"vote_count"`
	GenreIDs           []int   `json:"genre_ids,omitempty"`
	Adult              bool    `json:"adult"`
	KnownForDepartment string  `json:"known_for_department,omitempty"`
}

// DisplayTitle is the movie title or the series/person name.
func (r Result) DisplayTitle() string {
	if r.Title != "" {
		return r.Title
	}
	return r.Name
}

// Year is the release or first-air year, 0 when unknown.
func (r Result) Year() int {
	d := r.ReleaseDate
	if d == "" {
		d = r.FirstAirDate
	}
	return yearOf(d)
}

// Kind maps TMDB's media type to Reel's words: "series", "film", or "" for people and unknowns.
func (r Result) Kind() string {
	switch r.MediaType {
	case "tv":
		return "series"
	case "movie":
		return "film"
	case "":
		// Lists without media_type: only movies carry original_title / release_date.
		if r.OriginalTitle != "" || r.ReleaseDate != "" {
			return "film"
		}
		if r.OriginalName != "" || r.FirstAirDate != "" {
			return "series"
		}
	}
	return ""
}

func yearOf(date string) int {
	if len(date) < 4 {
		return 0
	}
	y, err := strconv.Atoi(date[:4])
	if err != nil {
		return 0
	}
	return y
}

type Page struct {
	Page         int      `json:"page"`
	TotalPages   int      `json:"total_pages"`
	TotalResults int      `json:"total_results"`
	Results      []Result `json:"results"`
}

func (p *Page) setMediaType(mt string) {
	for i := range p.Results {
		if p.Results[i].MediaType == "" {
			p.Results[i].MediaType = mt
		}
	}
}

type Episode struct {
	ID            int     `json:"id"`
	EpisodeNumber int     `json:"episode_number"`
	SeasonNumber  int     `json:"season_number"`
	Name          string  `json:"name"`
	Overview      string  `json:"overview"`
	AirDate       string  `json:"air_date"`
	StillPath     string  `json:"still_path"`
	Runtime       int     `json:"runtime"`
	VoteAverage   float64 `json:"vote_average"`
}

type SeasonSummary struct {
	ID           int    `json:"id"`
	SeasonNumber int    `json:"season_number"`
	EpisodeCount int    `json:"episode_count"`
	Name         string `json:"name"`
	Overview     string `json:"overview"`
	AirDate      string `json:"air_date"`
	PosterPath   string `json:"poster_path"`
}

type Season struct {
	SeasonSummary
	Episodes []Episode `json:"episodes"`
}

type ContentRating struct {
	ISO31661 string `json:"iso_3166_1"`
	Rating   string `json:"rating"`
}

type TV struct {
	ID               int             `json:"id"`
	Name             string          `json:"name"`
	OriginalName     string          `json:"original_name"`
	OriginalLanguage string          `json:"original_language"`
	Overview         string          `json:"overview"`
	Tagline          string          `json:"tagline"`
	FirstAirDate     string          `json:"first_air_date"`
	LastAirDate      string          `json:"last_air_date"`
	Status           string          `json:"status"`
	Type             string          `json:"type"`
	Homepage         string          `json:"homepage"`
	PosterPath       string          `json:"poster_path"`
	BackdropPath     string          `json:"backdrop_path"`
	InProduction     bool            `json:"in_production"`
	Genres           []Genre         `json:"genres"`
	Networks         []Company       `json:"networks"`
	EpisodeRunTime   []int           `json:"episode_run_time"`
	NumberOfSeasons  int             `json:"number_of_seasons"`
	NumberOfEpisodes int             `json:"number_of_episodes"`
	VoteAverage      float64         `json:"vote_average"`
	VoteCount        int             `json:"vote_count"`
	Seasons          []SeasonSummary `json:"seasons"`
	NextEpisodeToAir *Episode        `json:"next_episode_to_air"`
	LastEpisodeToAir *Episode        `json:"last_episode_to_air"`
	OriginCountry    []string        `json:"origin_country"`
	CreatedBy        []Creator       `json:"created_by"`

	// append_to_response parts, flattened.
	ExternalIDs       ExternalIDs          `json:"external_ids"`
	ContentRatings    []ContentRating      `json:"content_ratings"`
	Credits           Credits              `json:"credits"`
	Recommendations   Page                 `json:"recommendations"`
	Similar           Page                 `json:"similar"`
	Videos            []Video              `json:"videos"`
	WatchProviders    map[string]Providers `json:"watch_providers"`
	Images            Images               `json:"images"`
	AlternativeTitles []string             `json:"alternative_titles"`
}

// Certification is the content rating for region ("NL" gives Kijkwijzer: AL, 6, 9, 12, 14, 16, 18), "" if none.
func (t TV) Certification(region string) string {
	for _, r := range t.ContentRatings {
		if strings.EqualFold(r.ISO31661, region) && r.Rating != "" {
			return r.Rating
		}
	}
	return ""
}

// ReleaseDate.Type: 1 premiere, 2 theatrical (limited), 3 theatrical, 4 digital, 5 physical, 6 TV.
type ReleaseDate struct {
	Certification string `json:"certification"`
	ReleaseDate   string `json:"release_date"`
	Type          int    `json:"type"`
	Note          string `json:"note,omitempty"`
}

const (
	ReleasePremiere = 1 + iota
	ReleaseTheatricalLimited
	ReleaseTheatrical
	ReleaseDigital
	ReleasePhysical
	ReleaseTV
)

type Collection struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	PosterPath   string `json:"poster_path"`
	BackdropPath string `json:"backdrop_path"`
}

type Movie struct {
	ID                  int         `json:"id"`
	Title               string      `json:"title"`
	OriginalTitle       string      `json:"original_title"`
	OriginalLanguage    string      `json:"original_language"`
	Overview            string      `json:"overview"`
	Tagline             string      `json:"tagline"`
	ReleaseDate         string      `json:"release_date"`
	Status              string      `json:"status"`
	Homepage            string      `json:"homepage"`
	PosterPath          string      `json:"poster_path"`
	BackdropPath        string      `json:"backdrop_path"`
	IMDBID              string      `json:"imdb_id"`
	Runtime             int         `json:"runtime"`
	Genres              []Genre     `json:"genres"`
	VoteAverage         float64     `json:"vote_average"`
	VoteCount           int         `json:"vote_count"`
	Collection          *Collection `json:"belongs_to_collection"`
	ProductionCompanies []Company   `json:"production_companies"`

	// append_to_response parts, flattened.
	ExternalIDs       ExternalIDs              `json:"external_ids"`
	ReleaseDates      map[string][]ReleaseDate `json:"release_dates"`
	Credits           Credits                  `json:"credits"`
	Recommendations   Page                     `json:"recommendations"`
	Similar           Page                     `json:"similar"`
	Videos            []Video                  `json:"videos"`
	WatchProviders    map[string]Providers     `json:"watch_providers"`
	Images            Images                   `json:"images"`
	AlternativeTitles []string                 `json:"alternative_titles"`
}

// DigitalRelease is the earliest digital (type 4) date in region, else the earliest anywhere, as "YYYY-MM-DD".
// Reel waits for it before searching Usenet for a film still in cinemas.
func (m Movie) DigitalRelease(region string) string {
	if d := earliest(m.ReleaseDates[strings.ToUpper(region)], ReleaseDigital); d != "" {
		return d
	}
	best := ""
	for _, rds := range m.ReleaseDates {
		if d := earliest(rds, ReleaseDigital); d != "" && (best == "" || d < best) {
			best = d
		}
	}
	return best
}

func earliest(rds []ReleaseDate, typ int) string {
	best := ""
	for _, rd := range rds {
		if rd.Type != typ || len(rd.ReleaseDate) < 10 {
			continue
		}
		if d := rd.ReleaseDate[:10]; best == "" || d < best {
			best = d
		}
	}
	return best
}

// Certification is the region's rating, preferring the theatrical one (what the box says), "" if none.
func (m Movie) Certification(region string) string {
	rds := m.ReleaseDates[strings.ToUpper(region)]
	for _, typ := range []int{ReleaseTheatrical, ReleaseDigital, ReleasePhysical, ReleaseTV, ReleaseTheatricalLimited, ReleasePremiere} {
		for _, rd := range rds {
			if rd.Type == typ && rd.Certification != "" {
				return rd.Certification
			}
		}
	}
	return ""
}
