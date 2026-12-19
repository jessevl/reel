// @file people.go
// @description People and collections: a person's details with their combined credits (films and series, in front of
// and behind the camera) in one request, the biography in the fallback language when the first one has none, and a
// film collection with its parts. Both are cached like other detail reads (an hour).
// Used by: internal/discover (person pages, Finish the collection, Often works with).
package tmdb

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// Credit is one line of a person's combined credits: a role in a film or series. Character is set for cast, Job and
// Department for crew. MediaType is "movie" or "tv".
type Credit struct {
	ID               int     `json:"id"`
	MediaType        string  `json:"media_type"`
	Title            string  `json:"title,omitempty"`
	Name             string  `json:"name,omitempty"`
	OriginalTitle    string  `json:"original_title,omitempty"`
	OriginalName     string  `json:"original_name,omitempty"`
	Character        string  `json:"character,omitempty"`
	Job              string  `json:"job,omitempty"`
	Department       string  `json:"department,omitempty"`
	ReleaseDate      string  `json:"release_date,omitempty"`
	FirstAirDate     string  `json:"first_air_date,omitempty"`
	PosterPath       string  `json:"poster_path,omitempty"`
	BackdropPath     string  `json:"backdrop_path,omitempty"`
	VoteAverage      float64 `json:"vote_average"`
	VoteCount        int     `json:"vote_count"`
	Popularity       float64 `json:"popularity"`
	GenreIDs         []int   `json:"genre_ids,omitempty"`
	EpisodeCount     int     `json:"episode_count,omitempty"`
	Order            int     `json:"order"`
	OriginalLanguage string  `json:"original_language,omitempty"`
}

// DisplayTitle is the film's title or the series' name.
func (c Credit) DisplayTitle() string {
	if c.Title != "" {
		return c.Title
	}
	return c.Name
}

// Date is the release or first-air date.
func (c Credit) Date() string {
	if c.ReleaseDate != "" {
		return c.ReleaseDate
	}
	return c.FirstAirDate
}

// Kind is "series", "film" or "".
func (c Credit) Kind() string {
	switch c.MediaType {
	case "tv":
		return "series"
	case "movie":
		return "film"
	}
	return ""
}

// CombinedCredits are a person's roles in front of the camera (Cast) and behind it (Crew).
type CombinedCredits struct {
	Cast []Credit `json:"cast"`
	Crew []Credit `json:"crew"`
}

// Person is a person's details with their credits.
type Person struct {
	ID                 int             `json:"id"`
	Name               string          `json:"name"`
	Biography          string          `json:"biography"`
	Birthday           string          `json:"birthday"`
	Deathday           string          `json:"deathday"`
	PlaceOfBirth       string          `json:"place_of_birth"`
	KnownForDepartment string          `json:"known_for_department"`
	ProfilePath        string          `json:"profile_path"`
	Gender             int             `json:"gender"`
	Popularity         float64         `json:"popularity"`
	IMDBID             string          `json:"imdb_id"`
	Homepage           string          `json:"homepage"`
	AlsoKnownAs        []string        `json:"also_known_as"`
	Credits            CombinedCredits `json:"combined_credits"`
}

// Person fetches a person with their combined credits. A biography that is blank in the client's language is read in
// the fallback language (one extra request, cached as well).
func (c *Client) Person(ctx context.Context, id int) (Person, error) {
	if id <= 0 {
		return Person{}, fmt.Errorf("tmdb: invalid person id %d", id)
	}
	path := "/person/" + strconv.Itoa(id)
	p := c.langParams()
	p.Set("append_to_response", "combined_credits")
	var out Person
	if err := c.get(ctx, path, p, ttlDetails, &out); err != nil {
		return Person{}, err
	}
	for i := range out.Credits.Cast {
		fillCreditTitle(&out.Credits.Cast[i])
	}
	for i := range out.Credits.Crew {
		fillCreditTitle(&out.Credits.Crew[i])
	}
	if c.useFallback() && blank(out.Biography) {
		var fb struct {
			Biography string `json:"biography"`
		}
		if err := c.get(ctx, path, url.Values{"language": {c.fallbackLanguage()}}, ttlDetails, &fb); err == nil {
			fill(&out.Biography, fb.Biography)
		}
	}
	return out, nil
}

// fillCreditTitle uses the original title when TMDB has no translated one.
func fillCreditTitle(c *Credit) {
	if c.MediaType == "movie" {
		fill(&c.Title, c.OriginalTitle)
	} else {
		fill(&c.Name, c.OriginalName)
	}
}

// CollectionDetails is a film collection ("Dune", "Blade Runner") with its parts.
type CollectionDetails struct {
	ID           int      `json:"id"`
	Name         string   `json:"name"`
	Overview     string   `json:"overview"`
	PosterPath   string   `json:"poster_path"`
	BackdropPath string   `json:"backdrop_path"`
	Parts        []Result `json:"parts"`
}

// Collection fetches a film collection with its parts (films), oldest first as TMDB does not promise an order.
func (c *Client) Collection(ctx context.Context, id int) (CollectionDetails, error) {
	if id <= 0 {
		return CollectionDetails{}, fmt.Errorf("tmdb: invalid collection id %d", id)
	}
	var out CollectionDetails
	if err := c.get(ctx, "/collection/"+strconv.Itoa(id), c.langParams(), ttlDetails, &out); err != nil {
		return CollectionDetails{}, err
	}
	for i := range out.Parts {
		out.Parts[i].MediaType = "movie"
	}
	sortParts(out.Parts)
	return out, nil
}

// sortParts orders parts by release date; parts without a date (announced) go last.
func sortParts(parts []Result) {
	for i := 1; i < len(parts); i++ {
		for j := i; j > 0 && partBefore(parts[j], parts[j-1]); j-- {
			parts[j], parts[j-1] = parts[j-1], parts[j]
		}
	}
}

func partBefore(a, b Result) bool {
	switch {
	case a.ReleaseDate == "":
		return false
	case b.ReleaseDate == "":
		return true
	}
	return a.ReleaseDate < b.ReleaseDate
}
