// @file gestdown.go
// @description Gestdown (api.gestdown.info): Addic7ed's series subtitles as JSON, no key and no Addic7ed account.
// Series only: the show is found by name (or its TVDB number), then the episode's subtitles per language; only
// completed subtitles are offered. A download is the subtitle itself (SRT).
// Used by: internal/outside, internal/subtitles.
//
// Adapted from HolyArrs (AGPL-3.0), app/backend/internal/subtitles/sites/adapters.go (gestdown).
package subsites

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
)

// GestdownURL is the API's address.
const GestdownURL = "https://api.gestdown.info"

// Gestdown is the Gestdown client.
type Gestdown struct{ c *client }

// NewGestdown returns a client for base (GestdownURL when empty); h may be nil.
func NewGestdown(base, userAgent string, h *http.Client) (*Gestdown, error) {
	if base == "" {
		base = GestdownURL
	}
	c, err := newClient(base, userAgent, h)
	if err != nil {
		return nil, err
	}
	return &Gestdown{c: c}, nil
}

type gdShow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	TVDbID int    `json:"tvDbId"`
}

type gdSub struct {
	SubtitleID      string `json:"subtitleId"`
	Version         string `json:"version"`
	Completed       bool   `json:"completed"`
	HearingImpaired bool   `json:"hearingImpaired"`
	Corrected       bool   `json:"corrected"`
	DownloadURI     string `json:"downloadUri"`
	DownloadCount   int    `json:"downloadCount"`
}

// langNames are the English language names Gestdown expects.
var langNames = map[string]string{"en": "English", "es": "Spanish", "fr": "French", "de": "German", "it": "Italian", "pt": "Portuguese",
	"nl": "Dutch", "pl": "Polish", "ro": "Romanian", "ru": "Russian", "sv": "Swedish", "tr": "Turkish", "el": "Greek", "he": "Hebrew",
	"hu": "Hungarian", "cs": "Czech", "da": "Danish", "fi": "Finnish", "no": "Norwegian", "ar": "Arabic", "bg": "Bulgarian", "hr": "Croatian",
	"sr": "Serbian", "sl": "Slovenian", "ca": "Catalan", "ja": "Japanese", "ko": "Korean", "zh": "Chinese (Simplified)"}

// Search lists the completed subtitles of one episode. Films are not on the site.
func (g *Gestdown) Search(ctx context.Context, q Query) ([]Candidate, error) {
	if q.Kind != "episode" || q.Title == "" || q.Season <= 0 || q.Episode <= 0 {
		return nil, nil
	}
	body, err := g.c.get(ctx, "/shows/search/"+url.PathEscape(q.Title), "application/json", maxSearchBody, true)
	if err != nil || body == nil {
		return nil, err
	}
	var shows struct {
		Shows []gdShow `json:"shows"`
	}
	if err := json.Unmarshal(body, &shows); err != nil {
		return nil, unreadable("show search", err)
	}
	var show *gdShow
	byID := false
	for i, s := range shows.Shows {
		if q.TVDBID > 0 && s.TVDbID == q.TVDBID {
			show, byID = &shows.Shows[i], true
			break
		}
		if show == nil && SameName(s.Name, q.Title) {
			show = &shows.Shows[i]
		}
	}
	if show == nil {
		return nil, nil
	}
	var out []Candidate
	for _, lang := range q.Languages {
		name := langNames[lang]
		if name == "" {
			continue
		}
		p := "/subtitles/get/" + url.PathEscape(show.ID) + "/" + strconv.Itoa(q.Season) + "/" + strconv.Itoa(q.Episode) + "/" + url.PathEscape(name)
		body, err := g.c.get(ctx, p, "application/json", maxSearchBody, true)
		if err != nil {
			return out, err
		}
		if body == nil {
			continue
		}
		var res struct {
			Matching []gdSub `json:"matchingSubtitles"`
			Episode  struct {
				Season int `json:"season"`
				Number int `json:"number"`
			} `json:"episode"`
		}
		if err := json.Unmarshal(body, &res); err != nil {
			return out, unreadable("subtitle list", err)
		}
		season, episode := res.Episode.Season, res.Episode.Number
		if season == 0 {
			season, episode = q.Season, q.Episode
		}
		for _, s := range res.Matching {
			if !s.Completed || s.SubtitleID == "" || s.DownloadURI == "" {
				continue
			}
			out = append(out, Candidate{Site: "gestdown", ID: s.SubtitleID, Language: lang, HearingImpaired: s.HearingImpaired,
				Releases: []string{show.Name + ".S" + two(season) + "E" + two(episode) + "." + s.Version}, Title: show.Name,
				Season: season, Episode: episode, MatchedByID: byID, Corrected: s.Corrected, Downloads: s.DownloadCount, Link: s.DownloadURI})
		}
	}
	return out, nil
}

// Download fetches a candidate's subtitle.
func (g *Gestdown) Download(ctx context.Context, c Candidate) ([]byte, error) {
	link := c.Link
	if link == "" {
		link = "/subtitles/download/" + url.PathEscape(c.ID)
	}
	return g.c.get(ctx, link, "", maxDownloadBody, false)
}
