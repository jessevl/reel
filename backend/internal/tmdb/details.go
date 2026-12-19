// @file details.go
// @description Series, season and film details with everything a detail page needs in one request
// (append_to_response), plus the language fallback: the household's language first, and only when an overview or name comes back blank
// (or as TMDB's "Aflevering 5" placeholder) one extra request in the fallback language for that object, filling blanks
// only. A name equal to the original name is not blank: it is TMDB's honest answer for an untranslated title.
// Used by: library and discovery detail views, the request flow.
package tmdb

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const (
	tvAppend    = "external_ids,content_ratings,credits,recommendations,similar,videos,watch/providers,images,alternative_titles"
	movieAppend = "external_ids,release_dates,credits,recommendations,similar,videos,watch/providers,images,alternative_titles"
)

type altTitle struct {
	Title string `json:"title"`
}

// altTitles covers both shapes: TV answers {results: [...]}, movies {titles: [...]}.
type altTitles struct {
	Results []altTitle `json:"results"`
	Titles  []altTitle `json:"titles"`
}

func (a altTitles) flatten() []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range append(a.Results, a.Titles...) {
		if t.Title != "" && !seen[t.Title] {
			seen[t.Title] = true
			out = append(out, t.Title)
		}
	}
	return out
}

type videoList struct {
	Results []Video `json:"results"`
}

type providerMap struct {
	Results map[string]Providers `json:"results"`
}

// tvWire decodes TMDB's TV answer: the outer fields shadow the embedded ones of the same JSON name (encoding/json
// prefers the shallower field), so wrapped parts land here and are flattened into TV.
type tvAlias TV
type tvWire struct {
	tvAlias
	ContentRatings struct {
		Results []ContentRating `json:"results"`
	} `json:"content_ratings"`
	Videos            videoList   `json:"videos"`
	WatchProviders    providerMap `json:"watch/providers"`
	AlternativeTitles altTitles   `json:"alternative_titles"`
}

type movieAlias Movie
type movieWire struct {
	movieAlias
	ReleaseDates struct {
		Results []struct {
			ISO31661     string        `json:"iso_3166_1"`
			ReleaseDates []ReleaseDate `json:"release_dates"`
		} `json:"results"`
	} `json:"release_dates"`
	Videos            videoList   `json:"videos"`
	WatchProviders    providerMap `json:"watch/providers"`
	AlternativeTitles altTitles   `json:"alternative_titles"`
}

func (c *Client) mediaParams(appendTo string) url.Values {
	p := c.langParams()
	p.Set("append_to_response", appendTo)
	p.Set("include_image_language", joinUnique(c.iso639(), "en", "null"))
	p.Set("include_video_language", joinUnique(c.iso639(), "en"))
	return p
}

func joinUnique(parts ...string) string {
	var out []string
	for _, p := range parts {
		dup := p == ""
		for _, o := range out {
			dup = dup || o == p
		}
		if !dup {
			out = append(out, p)
		}
	}
	return strings.Join(out, ",")
}

// TV fetches a series with its appended parts.
func (c *Client) TV(ctx context.Context, id int) (TV, error) {
	if id <= 0 {
		return TV{}, fmt.Errorf("tmdb: invalid tv id %d", id)
	}
	path := "/tv/" + strconv.Itoa(id)
	var w tvWire
	if err := c.get(ctx, path, c.mediaParams(tvAppend), ttlDetails, &w); err != nil {
		return TV{}, err
	}
	tv := TV(w.tvAlias)
	tv.ContentRatings = w.ContentRatings.Results
	tv.Videos = w.Videos.Results
	tv.WatchProviders = w.WatchProviders.Results
	tv.AlternativeTitles = w.AlternativeTitles.flatten()
	tv.Recommendations.setMediaType("tv")
	tv.Similar.setMediaType("tv")

	if c.useFallback() && (blank(tv.Name) || blank(tv.Overview)) {
		var fb TV
		// Best effort: a failed fallback leaves the first answer as it is.
		if err := c.get(ctx, path, url.Values{"language": {c.fallbackLanguage()}}, ttlDetails, &fb); err == nil {
			fill(&tv.Name, fb.Name)
			fill(&tv.Overview, fb.Overview)
			fill(&tv.Tagline, fb.Tagline)
			for i := range tv.Seasons {
				for _, s := range fb.Seasons {
					if s.SeasonNumber == tv.Seasons[i].SeasonNumber {
						fill(&tv.Seasons[i].Overview, s.Overview)
					}
				}
			}
			fillEpisode(tv.NextEpisodeToAir, fb.NextEpisodeToAir)
			fillEpisode(tv.LastEpisodeToAir, fb.LastEpisodeToAir)
		}
	}
	return tv, nil
}

// Season fetches one season with its episodes.
func (c *Client) Season(ctx context.Context, tvID, n int) (Season, error) {
	if tvID <= 0 || n < 0 {
		return Season{}, fmt.Errorf("tmdb: invalid season %d of tv %d", n, tvID)
	}
	path := "/tv/" + strconv.Itoa(tvID) + "/season/" + strconv.Itoa(n)
	var s Season
	if err := c.get(ctx, path, c.langParams(), ttlDetails, &s); err != nil {
		return Season{}, err
	}
	if s.EpisodeCount == 0 {
		s.EpisodeCount = len(s.Episodes)
	}
	need := false
	for _, e := range s.Episodes {
		need = need || blank(e.Overview) || placeholderName(e.Name)
	}
	if need && c.useFallback() {
		var fb Season
		if err := c.get(ctx, path, url.Values{"language": {c.fallbackLanguage()}}, ttlDetails, &fb); err == nil {
			fill(&s.Overview, fb.Overview)
			byNumber := map[int]*Episode{}
			for i := range fb.Episodes {
				byNumber[fb.Episodes[i].EpisodeNumber] = &fb.Episodes[i]
			}
			for i := range s.Episodes {
				fillEpisode(&s.Episodes[i], byNumber[s.Episodes[i].EpisodeNumber])
			}
		}
	}
	return s, nil
}

// Movie fetches a film with its appended parts.
func (c *Client) Movie(ctx context.Context, id int) (Movie, error) {
	if id <= 0 {
		return Movie{}, fmt.Errorf("tmdb: invalid movie id %d", id)
	}
	path := "/movie/" + strconv.Itoa(id)
	var w movieWire
	if err := c.get(ctx, path, c.mediaParams(movieAppend), ttlDetails, &w); err != nil {
		return Movie{}, err
	}
	m := Movie(w.movieAlias)
	if len(w.ReleaseDates.Results) > 0 {
		m.ReleaseDates = map[string][]ReleaseDate{}
		for _, r := range w.ReleaseDates.Results {
			m.ReleaseDates[strings.ToUpper(r.ISO31661)] = r.ReleaseDates
		}
	}
	m.Videos = w.Videos.Results
	m.WatchProviders = w.WatchProviders.Results
	m.AlternativeTitles = w.AlternativeTitles.flatten()
	if m.IMDBID == "" {
		m.IMDBID = m.ExternalIDs.IMDBID
	}
	m.Recommendations.setMediaType("movie")
	m.Similar.setMediaType("movie")

	if c.useFallback() && (blank(m.Title) || blank(m.Overview)) {
		var fb Movie
		if err := c.get(ctx, path, url.Values{"language": {c.fallbackLanguage()}}, ttlDetails, &fb); err == nil {
			fill(&m.Title, fb.Title)
			fill(&m.Overview, fb.Overview)
			fill(&m.Tagline, fb.Tagline)
		}
	}
	return m, nil
}

func (c *Client) useFallback() bool {
	return !strings.EqualFold(c.fallbackLanguage(), c.language())
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func fill(dst *string, src string) {
	if blank(*dst) && !blank(src) {
		*dst = src
	}
}

// fillEpisode fills blank text; a placeholder name is swapped only for a real one.
func fillEpisode(dst, src *Episode) {
	if dst == nil || src == nil {
		return
	}
	fill(&dst.Overview, src.Overview)
	if (blank(dst.Name) || placeholderName(dst.Name)) && !blank(src.Name) && !placeholderName(src.Name) {
		dst.Name = src.Name
	}
}

// placeholderRe matches the generic names TMDB returns when an episode has no translation ("Aflevering 5").
var placeholderRe = regexp.MustCompile(`(?i)^\s*(aflevering|episode|épisode|episodio|episódio|folge|afsnit|avsnitt|jakso|odcinek)\s+\d+\s*$`)

func placeholderName(s string) bool { return blank(s) || placeholderRe.MatchString(s) }
