// @file caps.go
// @description Reads an indexer's capabilities (t=caps): which search types and ID parameters it supports, its
// categories, and its result limits. Search uses this to decide between an ID search and a text search, so a missing
// supportedParams on an available search type means "q only".
// Used by: indexer setup (test button) and the search planner.
package newznab

import (
	"context"
	"encoding/xml"
	"net/url"
	"strconv"
	"strings"
)

// SearchCap is one `<searching>` entry ("search", "tv-search", "movie-search", ...).
type SearchCap struct {
	Available bool
	// SupportedParams are lower-cased: q, season, ep, tvdbid, imdbid, tmdbid, rid, tvmazeid...
	SupportedParams []string
}

// Supports reports whether the search type takes param.
func (s SearchCap) Supports(param string) bool {
	param = strings.ToLower(param)
	for _, p := range s.SupportedParams {
		if p == param {
			return true
		}
	}
	return false
}

// Category is a newznab category with its subcategories.
type Category struct {
	ID      int
	Name    string
	Subcats []Category
}

// Caps is what t=caps reports.
type Caps struct {
	// Searching is keyed by the element name: "search", "tv-search", "movie-search", "audio-search", "book-search".
	Searching     map[string]SearchCap
	Categories    []Category
	LimitMax      int
	LimitDefault  int
	RetentionDays int
}

type capsDoc struct {
	Limits struct {
		Max     string `xml:"max,attr"`
		Default string `xml:"default,attr"`
	} `xml:"limits"`
	Retention struct {
		Days string `xml:"days,attr"`
	} `xml:"retention"`
	Searching struct {
		Entries []struct {
			XMLName         xml.Name
			Available       string `xml:"available,attr"`
			SupportedParams string `xml:"supportedParams,attr"`
		} `xml:",any"`
	} `xml:"searching"`
	Categories struct {
		List []capsCategory `xml:"category"`
	} `xml:"categories"`
}

type capsCategory struct {
	ID      string         `xml:"id,attr"`
	Name    string         `xml:"name,attr"`
	Subcats []capsCategory `xml:"subcat"`
}

// Caps fetches and parses ix's capabilities.
func (c *Client) Caps(ctx context.Context, ix Indexer) (Caps, error) {
	body, err := c.apiGet(ctx, ix, url.Values{"t": {"caps"}}, "caps")
	if err != nil {
		return Caps{}, err
	}
	return parseCaps(body)
}

func parseCaps(body []byte) (Caps, error) {
	var doc capsDoc
	if err := newDecoder(body).Decode(&doc); err != nil {
		return Caps{}, &wrapped{msg: "the indexer's capabilities could not be read: " + err.Error(), err: err}
	}
	caps := Caps{
		Searching:     map[string]SearchCap{},
		LimitMax:      atoi(doc.Limits.Max),
		LimitDefault:  atoi(doc.Limits.Default),
		RetentionDays: atoi(doc.Retention.Days),
	}
	for _, e := range doc.Searching.Entries {
		sc := SearchCap{Available: yes(e.Available)}
		for _, p := range strings.Split(e.SupportedParams, ",") {
			if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
				sc.SupportedParams = append(sc.SupportedParams, p)
			}
		}
		if sc.Available && len(sc.SupportedParams) == 0 {
			sc.SupportedParams = []string{"q"}
		}
		caps.Searching[strings.ToLower(e.XMLName.Local)] = sc
	}
	caps.Categories = convertCategories(doc.Categories.List)
	return caps, nil
}

// convertCategories drops entries whose id is not a number: they cannot be searched.
func convertCategories(in []capsCategory) []Category {
	var out []Category
	for _, c := range in {
		id, err := strconv.Atoi(strings.TrimSpace(c.ID))
		if err != nil {
			continue
		}
		out = append(out, Category{ID: id, Name: strings.TrimSpace(c.Name), Subcats: convertCategories(c.Subcats)})
	}
	return out
}

func yes(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "yes", "true", "1":
		return true
	}
	return false
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}
