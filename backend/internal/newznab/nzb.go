// @file nzb.go
// @description Downloads an NZB from an item's link and makes sure it is one before it goes to SABnzbd. Indexers answer
// a bad grab in several ways: a newznab `<error>` with HTTP 200 (quota, missing item), an HTML login or Cloudflare page,
// or a gzip file; only a document whose first element is `<nzb>` is accepted.
// Rules: the link holds the API key, so errors carry only Redact(link); the body is capped at 30 MB (also after gunzip);
// the returned filename is a bare base name, safe to pass on as a job name.
// Used by: the grab service.
package newznab

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"unicode"
)

// FetchNZB downloads the NZB at link. filename comes from Content-Disposition, else from the link's path when it ends
// in .nzb, else it is "" and the caller should name the job from the item title.
func (c *Client) FetchNZB(ctx context.Context, link string) (data []byte, filename string, err error) {
	u, perr := url.Parse(strings.TrimSpace(link))
	if perr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, "", fmt.Errorf("not an http(s) download link: %q", Redact(link))
	}
	resp, body, err := c.fetch(ctx, u.String(), NZBTimeout, maxNZBBody, "application/x-nzb, application/xml;q=0.9, */*;q=0.1", "")
	if err != nil {
		return nil, "", err
	}
	if bytes.HasPrefix(body, []byte{0x1f, 0x8b}) {
		if body, err = gunzip(body); err != nil {
			return nil, "", err
		}
	}
	if !isNZB(body) {
		return nil, "", notNZB(resp, body)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, "", statusError(resp, body, "")
	}
	filename = filenameFromDisposition(resp.Header.Get("Content-Disposition"))
	if filename == "" {
		final := u
		if resp.Request != nil && resp.Request.URL != nil {
			final = resp.Request.URL
		}
		filename = filenameFromPath(final.Path)
	}
	return body, filename, nil
}

// notNZB explains a body that is not an NZB, as precisely as the body allows.
func notNZB(resp *http.Response, body []byte) error {
	if root, _ := rootElement(body); root == "error" {
		if e := parseError(body, ""); e != nil {
			return e
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return statusError(resp, body, "")
	}
	if looksHTML(body) {
		return &wrapped{msg: "the indexer answered with a web page instead of an NZB", err: ErrNotNZB}
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return &wrapped{msg: "the indexer answered with an empty file instead of an NZB", err: ErrNotNZB}
	}
	return &wrapped{msg: fmt.Sprintf("%s (it starts with %q)", ErrNotNZB.Error(), snippet(body, "")), err: ErrNotNZB}
}

func gunzip(body []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: a broken gzip file", ErrNotNZB)
	}
	defer zr.Close()
	out, err := readCapped(zr, maxNZBBody)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// isNZB reports whether the first element of body is <nzb>, allowing a BOM, whitespace, the XML declaration, a doctype
// (with or without an internal subset) and comments before it.
func isNZB(body []byte) bool {
	s := strings.ToLower(string(bytes.TrimPrefix(body[:min(len(body), 4096)], utf8BOM)))
	for {
		s = strings.TrimLeftFunc(s, unicode.IsSpace)
		var end string
		switch {
		case strings.HasPrefix(s, "<?"):
			end = "?>"
		case strings.HasPrefix(s, "<!--"):
			end = "-->"
		case strings.HasPrefix(s, "<!"):
			end = ">"
			if lb, gt := strings.Index(s, "["), strings.Index(s, ">"); lb >= 0 && lb < gt {
				end = "]>"
			}
		default:
			if !strings.HasPrefix(s, "<nzb") {
				return false
			}
			if len(s) == 4 {
				return true
			}
			c := s[4]
			return c == '>' || c == '/' || c == ' ' || c == '\t' || c == '\r' || c == '\n'
		}
		i := strings.Index(s, end)
		if i < 0 {
			return false
		}
		s = s[i+len(end):]
	}
}

// filenameFromDisposition reads filename (or the RFC 5987 filename*) from a Content-Disposition header.
func filenameFromDisposition(cd string) string {
	if cd == "" {
		return ""
	}
	_, params, err := mime.ParseMediaType(cd)
	if err != nil {
		return ""
	}
	return safeFilename(params["filename"])
}

// filenameFromPath takes the last segment of a link path when it names an .nzb. nZEDb-style links put the query after
// "&" in the path ("/getnzb/abc.nzb&i=1&r=KEY"), so the segment is cut at the first "&" or ";" before the key can leak
// into a job name.
func filenameFromPath(p string) string {
	seg := path.Base(p)
	if i := strings.IndexAny(seg, "&;"); i >= 0 {
		seg = seg[:i]
	}
	if !strings.HasSuffix(strings.ToLower(seg), ".nzb") {
		return ""
	}
	return safeFilename(seg)
}

// safeFilename keeps the base name only and drops control characters and quotes, so a hostile header cannot steer a
// path or break a form field.
func safeFilename(name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	name = path.Base(strings.TrimSpace(name))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '"' {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "." || name == "/" || name == ".." {
		return ""
	}
	return Redact(name)
}
