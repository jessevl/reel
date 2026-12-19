// @file redact.go
// @description Masks API keys in URLs and messages before they reach an error string or a log. Indexer download links carry
// the user's key (`apikey=` on most indexers, `r=` on the nZEDb/nntmux family), and SABnzbd's `addurl` carries such a link
// URL-encoded inside its own query, so both the plain and the percent-encoded forms are masked.
// Used by: internal/newznab (every error that mentions a URL), internal/sabnzbd.
package newznab

import (
	"regexp"
	"strings"
)

// redacted replaces a secret value. It is plain ASCII so a masked URL still parses.
const redacted = "REDACTED"

var (
	// plainSecret matches name=value where the name follows a query separator (or the start, a quote, a space). The value
	// stops at the next separator or quote, so the rest of the URL survives and stays readable in the error.
	plainSecret = regexp.MustCompile(`(?i)((?:^|[?&;\s"'(,])(?:apikey|api_key|api-key|passkey|r)=)[^&#;\s"'<>)]+`)
	// encodedSecret matches the same names inside a percent-encoded URL (a link passed as a query value).
	encodedSecret = regexp.MustCompile(`(?i)((?:%3F|%26|%3B)(?:apikey|api_key|api-key|passkey|r)%3D)[^&#%\s"'<>)]+`)
)

// Redact masks apikey, api_key, api-key, passkey and r values anywhere in s (URLs, error text).
func Redact(s string) string {
	s = plainSecret.ReplaceAllString(s, "${1}"+redacted)
	return encodedSecret.ReplaceAllString(s, "${1}"+redacted)
}

// scrub redacts s and also removes a known key wherever it appears, because an indexer may echo the key outside a
// query parameter (in an error description, say). Keys shorter than four characters are left alone: replacing them
// would mangle ordinary text and they are not real keys.
func scrub(s, key string) string {
	s = Redact(s)
	if len(key) >= 4 {
		s = strings.ReplaceAll(s, key, redacted)
	}
	return s
}
