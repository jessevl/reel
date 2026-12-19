// @file mask.go
// @description The masker every log line passes through before it is kept: indexer links (newznab.Redact), key=value
// and JSON secrets (API keys, passwords, tokens), Authorization and Api-Key headers, bearer tokens, and the literal
// secrets Reel holds (the settings' keys, the indexers' keys) wherever they appear.
// Used by: Book.Add (messages and details).
//
// A detail whose key names a secret ("password", "api_key", "authorization", ...) is masked whole.
package logbook

import (
	"regexp"
	"strings"

	"reel/internal/newznab"
)

// Mask is what a secret reads as in the log (the same as settings.Mask).
const Mask = "••••••••"

var (
	// keyValue: name=value, name: value and "name":"value" where the name is a secret's.
	keyValue = regexp.MustCompile(`(?i)\b((?:api[_-]?key|apikey|passkey|password|passwd|pwd|token|access_token|refresh_token|client_secret|secret)(?:\s*[=:]\s*|"\s*:\s*"))([^\s&"',;<>)]+)`)
	// header: Authorization: Bearer xyz, Authorization=Basic xyz.
	header = regexp.MustCompile(`(?i)\b(authorization\s*[:=]\s*)((?:bearer|basic|token)\s+)?[^\s,;"']+`)
	// bearer: a bearer token on its own.
	bearer = regexp.MustCompile(`(?i)\b(bearer\s+)[A-Za-z0-9._~+/=-]{8,}`)
)

// secretKeyWords are detail keys whose value is masked whole.
var secretKeyWords = []string{"password", "passwd", "api_key", "apikey", "api-key", "passkey", "secret", "token", "authorization", "cookie"}

func secretKey(key string) bool {
	k := strings.ToLower(key)
	for _, w := range secretKeyWords {
		if strings.Contains(k, w) {
			return true
		}
	}
	return false
}

// MaskText masks the secrets in s by their shape (no literal secrets): for code that builds a line itself.
func MaskText(s string) string {
	s = newznab.Redact(s)
	s = keyValue.ReplaceAllString(s, "${1}"+Mask)
	s = header.ReplaceAllString(s, "${1}${2}"+Mask)
	s = bearer.ReplaceAllString(s, "${1}"+Mask)
	return s
}

// maskWith masks by shape, then every literal secret of at least six characters (shorter ones would mangle text).
func maskWith(s string, literals []string) string {
	s = MaskText(s)
	for _, lit := range literals {
		if len(lit) >= 6 && strings.Contains(s, lit) {
			s = strings.ReplaceAll(s, lit, Mask)
		}
	}
	return s
}
