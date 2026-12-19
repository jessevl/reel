// @file podnapisi.go
// @description Podnapisi (podnapisi.net): films and series, no key. A search is JSON (one call per language, by the
// title's name and year, plus season and episode for an episode); a download is a zip with the subtitle in it.
// Used by: internal/outside, internal/subtitles.
//
// Adapted from HolyArrs (AGPL-3.0), app/backend/internal/subtitles/sites/adapters.go (podnapisi).
package subsites

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// PodnapisiURL is the site's address.
const PodnapisiURL = "https://www.podnapisi.net"

// Podnapisi is the Podnapisi client.
type Podnapisi struct{ c *client }

// NewPodnapisi returns a client for base (PodnapisiURL when empty); h may be nil.
func NewPodnapisi(base, userAgent string, h *http.Client) (*Podnapisi, error) {
	if base == "" {
		base = PodnapisiURL
	}
	c, err := newClient(base, userAgent, h)
	if err != nil {
		return nil, err
	}
	return &Podnapisi{c: c}, nil
}

type pnSub struct {
	ID       string   `json:"id"`
	Language string   `json:"language"`
	Flags    []string `json:"flags"`
	Releases []string `json:"releases"`
	Download string   `json:"download"`
	FPS      float64  `json:"fps"`
	Movie    struct {
		Title       string `json:"title"`
		Year        int    `json:"year"`
		EpisodeInfo struct {
			Season  int `json:"season"`
			Episode int `json:"episode"`
		} `json:"episode_info"`
		Providers []string `json:"providers"`
	} `json:"movie"`
	Stats struct {
		Downloads int `json:"downloads"`
	} `json:"stats"`
	Author struct {
		Trusted bool `json:"trusted"`
	} `json:"author"`
}

// Search lists the subtitles the site has for q, one call per language.
func (p *Podnapisi) Search(ctx context.Context, q Query) ([]Candidate, error) {
	if q.Title == "" {
		return nil, nil
	}
	v := url.Values{}
	v.Set("keywords", q.Title)
	if q.Year > 0 {
		v.Set("year", strconv.Itoa(q.Year))
	}
	if q.Kind == "episode" {
		v.Set("movie_type", "tv-series")
		v.Set("seasons", strconv.Itoa(q.Season))
		v.Set("episodes", strconv.Itoa(q.Episode))
	} else {
		v.Set("movie_type", "movie")
	}
	var out []Candidate
	for _, lang := range q.Languages {
		v.Set("language", lang)
		body, err := p.c.get(ctx, "/subtitles/search/advanced?"+v.Encode(), "application/json", maxSearchBody, true)
		if err != nil {
			return out, err
		}
		if body == nil {
			continue
		}
		var res struct {
			Data []pnSub `json:"data"`
		}
		if err := json.Unmarshal(body, &res); err != nil {
			return out, unreadable("search", err)
		}
		for _, s := range res.Data {
			if s.ID == "" || s.Download == "" {
				continue
			}
			if s.Language != "" && !strings.EqualFold(s.Language, lang) {
				continue // the site answered in another language
			}
			c := Candidate{Site: "podnapisi", ID: s.ID, Language: lang, Releases: s.Releases, Title: s.Movie.Title, Year: s.Movie.Year,
				Trusted: s.Author.Trusted, FPS: s.FPS, Downloads: s.Stats.Downloads, Link: s.Download}
			for _, f := range s.Flags {
				switch f {
				case "hearing_impaired":
					c.HearingImpaired = true
				case "foreign_only":
					c.Forced = true
				}
			}
			if q.Kind == "episode" {
				c.Season, c.Episode = s.Movie.EpisodeInfo.Season, s.Movie.EpisodeInfo.Episode
			}
			for _, pr := range s.Movie.Providers {
				if (q.IMDBID != "" && pr == "imdb:"+q.IMDBID) || (q.TMDBID > 0 && pr == "tmdb:"+strconv.Itoa(q.TMDBID)) {
					c.MatchedByID = true
				}
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// Download fetches a candidate's file (usually a zip).
func (p *Podnapisi) Download(ctx context.Context, c Candidate) ([]byte, error) {
	link := c.Link
	if link == "" {
		link = "/subtitles/" + url.PathEscape(c.ID) + "/download"
	}
	return p.c.get(ctx, link, "", maxDownloadBody, false)
}
