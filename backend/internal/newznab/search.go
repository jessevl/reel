// @file search.go
// @description Searches (t=search, tvsearch, movie) and the RSS-style "recent" listing, and turns newznab RSS items into
// Items. Indexers disagree on details, so parsing is forgiving: size comes from the size attr or the enclosure length,
// dates come in several RFC 822 variants, IMDb ids come with or without "tt", seasons as "4" or "S04".
// Rules: IMDb ids are sent as digits only (what most indexers expect) and returned as "tt" + at least 7 digits; an
// item without a download link is dropped, since nothing can be done with it.
// Used by: the search and RSS-sync services.
package newznab

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Search types.
const (
	TypeSearch   = "search"
	TypeTVSearch = "tvsearch"
	TypeMovie    = "movie"
)

// Query is one search. Zero fields are left out of the request.
type Query struct {
	// Type is "search" (default), "tvsearch" or "movie".
	Type string
	Q    string
	// Season and Episode are strings because daily shows search by date ("2024", "11/12").
	Season, Episode string
	TVDBID, TMDBID  int
	// IMDBID is "tt1234567"; it is sent as digits.
	IMDBID string
	// Cats defaults to the indexer's series categories for tvsearch, film categories for movie, both for search.
	Cats          []int
	Offset, Limit int
}

// Item is one release from an indexer.
type Item struct {
	GUID, Title string
	// Link downloads the NZB. It contains the API key: never put it in an error or a log unredacted.
	Link        string
	Size        int64
	PublishedAt time.Time
	Categories  []int
	Grabs       int
	Files       int
	// Password is set when the indexer flags the release as passworded (password attr 1 or 2).
	Password             bool
	InfoURL, CommentsURL string
	TVDBID, TMDBID       int
	// IMDBID is normalized to "tt" + digits.
	IMDBID string
	// Season and Episode are as given, with "S04"/"E05" reduced to "4"/"5".
	Season, Episode        string
	UsenetDate             time.Time
	IndexerID, IndexerName string
}

// Page is one page of results with the indexer's paging info from `<newznab:response offset total>`.
type Page struct {
	Items []Item
	// Offset and Total are -1 when the indexer did not send them.
	Offset, Total int
}

// Search runs q against ix and returns the items of the first page asked for.
func (c *Client) Search(ctx context.Context, ix Indexer, q Query) ([]Item, error) {
	p, err := c.SearchPage(ctx, ix, q)
	return p.Items, err
}

// SearchPage is Search with the paging info, for callers that walk offsets.
func (c *Client) SearchPage(ctx context.Context, ix Indexer, q Query) (Page, error) {
	params, err := searchParams(ix, q)
	if err != nil {
		return Page{}, err
	}
	body, err := c.apiGet(ctx, ix, params, "rss")
	if err != nil {
		return Page{}, err
	}
	return parseFeed(body, ix)
}

// Recent lists the newest items in cats (the indexer's "RSS feed": t=search without q), newest first. limit 0 leaves
// the indexer's default.
func (c *Client) Recent(ctx context.Context, ix Indexer, cats []int, limit int) ([]Item, error) {
	p, err := c.SearchPage(ctx, ix, Query{Type: TypeSearch, Cats: cats, Limit: limit})
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(p.Items, func(a, b Item) int { return b.PublishedAt.Compare(a.PublishedAt) })
	return p.Items, nil
}

func searchParams(ix Indexer, q Query) (url.Values, error) {
	t := strings.ToLower(strings.TrimSpace(q.Type))
	cats := q.Cats
	switch t {
	case "", TypeSearch:
		t = TypeSearch
		if len(cats) == 0 {
			cats = append(slices.Clone(ix.seriesCats()), ix.filmCats()...)
		}
	case TypeTVSearch:
		if len(cats) == 0 {
			cats = ix.seriesCats()
		}
	case TypeMovie:
		if len(cats) == 0 {
			cats = ix.filmCats()
		}
	default:
		return nil, fmt.Errorf("unknown search type %q", q.Type)
	}
	v := url.Values{"t": {t}, "extended": {"1"}}
	if s := strings.TrimSpace(q.Q); s != "" {
		v.Set("q", s)
	}
	if s := strings.TrimSpace(q.Season); s != "" {
		v.Set("season", s)
	}
	if s := strings.TrimSpace(q.Episode); s != "" {
		v.Set("ep", s)
	}
	if q.TVDBID > 0 {
		v.Set("tvdbid", strconv.Itoa(q.TVDBID))
	}
	if q.TMDBID > 0 {
		v.Set("tmdbid", strconv.Itoa(q.TMDBID))
	}
	if id := imdbDigits(q.IMDBID); id != "" {
		v.Set("imdbid", id)
	}
	v.Set("cat", joinInts(cats))
	if q.Offset > 0 {
		v.Set("offset", strconv.Itoa(q.Offset))
	}
	if q.Limit > 0 {
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	return v, nil
}

type rssFeed struct {
	Channel struct {
		Response struct {
			Offset string `xml:"offset,attr"`
			Total  string `xml:"total,attr"`
		} `xml:"response"`
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title     string `xml:"title"`
	GUID      string `xml:"guid"`
	Link      string `xml:"link"`
	Comments  string `xml:"comments"`
	PubDate   string `xml:"pubDate"`
	Enclosure struct {
		URL    string `xml:"url,attr"`
		Length string `xml:"length,attr"`
	} `xml:"enclosure"`
	// Attrs match newznab:attr and torznab:attr alike: only the local name is compared.
	Attrs []struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	} `xml:"attr"`
}

func parseFeed(body []byte, ix Indexer) (Page, error) {
	var feed rssFeed
	if err := newDecoder(body).Decode(&feed); err != nil {
		return Page{}, &wrapped{msg: ix.label() + ": the results could not be read: " + err.Error(), err: err}
	}
	page := Page{Offset: intOr(feed.Channel.Response.Offset, -1), Total: intOr(feed.Channel.Response.Total, -1)}
	for _, ri := range feed.Channel.Items {
		if it, ok := convertItem(ri, ix); ok {
			page.Items = append(page.Items, it)
		}
	}
	return page, nil
}

func convertItem(ri rssItem, ix Indexer) (Item, bool) {
	attrs := map[string][]string{}
	for _, a := range ri.Attrs {
		name := strings.ToLower(strings.TrimSpace(a.Name))
		attrs[name] = append(attrs[name], strings.TrimSpace(a.Value))
	}
	first := func(names ...string) string {
		for _, n := range names {
			if v := attrs[n]; len(v) > 0 && v[0] != "" {
				return v[0]
			}
		}
		return ""
	}

	it := Item{
		GUID:        strings.TrimSpace(ri.GUID),
		Title:       strings.TrimSpace(ri.Title),
		Link:        strings.TrimSpace(ri.Link),
		CommentsURL: strings.TrimSpace(ri.Comments),
		PublishedAt: parseDate(ri.PubDate),
		Grabs:       atoi(first("grabs")),
		Files:       atoi(first("files")),
		TVDBID:      atoi(first("tvdbid")),
		TMDBID:      atoi(first("tmdbid", "tmdb")),
		IMDBID:      normalizeIMDB(first("imdb", "imdbid")),
		Season:      trimMarker(first("season"), 'S'),
		Episode:     trimMarker(first("episode"), 'E'),
		UsenetDate:  parseDate(first("usenetdate")),
		IndexerID:   ix.ID,
		IndexerName: ix.Name,
	}
	if it.Link == "" {
		it.Link = strings.TrimSpace(ri.Enclosure.URL)
	}
	if it.Link == "" || it.Title == "" {
		return Item{}, false
	}
	if it.GUID == "" {
		it.GUID = it.Link
	}
	it.Size, _ = strconv.ParseInt(first("size"), 10, 64)
	if it.Size <= 0 {
		it.Size, _ = strconv.ParseInt(strings.TrimSpace(ri.Enclosure.Length), 10, 64)
	}
	switch first("password") {
	case "1", "2":
		it.Password = true
	}
	for _, v := range attrs["category"] {
		if n, err := strconv.Atoi(v); err == nil && !slices.Contains(it.Categories, n) {
			it.Categories = append(it.Categories, n)
		}
	}
	it.InfoURL = first("info", "infourl")
	if it.InfoURL == "" && it.CommentsURL != "" {
		it.InfoURL = strings.TrimSuffix(it.CommentsURL, "#comments")
	}
	if it.InfoURL == "" && (strings.HasPrefix(it.GUID, "http://") || strings.HasPrefix(it.GUID, "https://")) && it.GUID != it.Link {
		it.InfoURL = it.GUID
	}
	return it, true
}

// dateLayouts covers RFC 1123 with numeric and named zones, single-digit days, missing weekdays and seconds, and the
// ISO forms a few indexers use in attrs.
var dateLayouts = []string{
	time.RFC1123Z,
	time.RFC1123,
	"Mon, 2 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04:05 MST",
	"Mon, 02 Jan 2006 15:04 -0700",
	"Mon, 2 Jan 2006 15:04 -0700",
	"2 Jan 2006 15:04:05 -0700",
	"02 Jan 2006 15:04:05 -0700",
	"2 Jan 2006 15:04:05 MST",
	"Mon, 2 Jan 2006 15:04:05 -0700 (MST)",
	time.RFC3339,
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
}

// parseDate returns the zero time for an empty or unreadable date rather than failing the item.
func parseDate(s string) time.Time {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return time.Time{}
	}
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
		return time.Unix(n, 0).UTC()
	}
	return time.Time{}
}

// imdbDigits turns "tt0944947" (or "0944947") into "0944947"; anything without digits becomes "".
func imdbDigits(s string) string {
	s = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "tt")
	if s == "" || strings.Trim(s, "0123456789") != "" || strings.Trim(s, "0") == "" {
		return ""
	}
	return s
}

// normalizeIMDB returns "tt" + digits padded to 7, the form IMDb uses, or "" for 0 and junk.
func normalizeIMDB(s string) string {
	d := imdbDigits(s)
	if d == "" {
		return ""
	}
	if len(d) < 7 {
		d = strings.Repeat("0", 7-len(d)) + d
	}
	return "tt" + d
}

// trimMarker reduces "S04" to "4" and "E05" to "5"; other forms (daily "11/12", "2024") are returned as given.
func trimMarker(s string, marker byte) string {
	if len(s) > 1 && (s[0] == marker || s[0] == marker+'a'-'A') && strings.Trim(s[1:], "0123456789") == "" {
		s = s[1:]
	}
	if s != "" && strings.Trim(s, "0123456789") == "" {
		if t := strings.TrimLeft(s, "0"); t != "" {
			return t
		}
		return "0"
	}
	return s
}

func intOr(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}
