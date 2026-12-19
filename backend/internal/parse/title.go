// @file title.go
// @description Title comparison. Release names drop punctuation, accents and articles in different ways
// ("Marvels.Agents.of.S.H.I.E.L.D", "Pokemon"), so both sides are reduced to the same plain form before comparing.
// A trailing country or year in a release title ("Shrinking US", "Doctor Who 2005") is tolerated, unless a
// candidate names a different country: "The Office UK" never matches a show whose aliases say "The Office US".
// Used by: internal/decide (title checks), the library import.
package parse

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	reTrailingParenYear = regexp.MustCompile(`\s*\((?:19|20)\d\d\)\s*$`)
	reYearWord          = regexp.MustCompile(`^(?:19|20)\d\d$`)
)

var foldMap = map[rune]string{
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'ä': "a", 'å': "a", 'ā': "a", 'ă': "a", 'ą': "a",
	'æ': "ae", 'ç': "c", 'ć': "c", 'č': "c", 'ď': "d", 'đ': "d", 'ð': "d",
	'è': "e", 'é': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ę': "e", 'ě': "e", 'ğ': "g",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i", 'ī': "i", 'ı': "i", 'ł': "l", 'ñ': "n", 'ń': "n", 'ň': "n",
	'ò': "o", 'ó': "o", 'ô': "o", 'õ': "o", 'ö': "o", 'ø': "o", 'ō': "o", 'ő': "o", 'œ': "oe",
	'ř': "r", 'ś': "s", 'š': "s", 'ş': "s", 'ș': "s", 'ß': "ss", 'ť': "t", 'ţ': "t", 'ț': "t", 'þ': "th",
	'ù': "u", 'ú': "u", 'û': "u", 'ü': "u", 'ū': "u", 'ů': "u", 'ű': "u", 'ý': "y", 'ÿ': "y",
	'ź': "z", 'ż': "z", 'ž': "z",
}

// NormalizeTitle reduces a title to the form used for comparing: lower case, "&" as "and", no accents, no
// punctuation, no leading article and no trailing "(year)". Runs of single letters are joined so "S.H.I.E.L.D."
// and "SHIELD" agree.
func NormalizeTitle(s string) string {
	s = reTrailingParenYear.ReplaceAllString(strings.TrimSpace(s), "")
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if f, ok := foldMap[r]; ok {
			b.WriteString(f)
			continue
		}
		switch {
		case r == '&':
			b.WriteString(" and ")
		case r == '\'' || r == '’' || r == '`' || r == 'ʼ':
			// "Marvel's" and "Marvels" are the same title.
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case unicode.Is(unicode.Mn, r):
			// A combining accent left over from a decomposed letter.
		default:
			b.WriteByte(' ')
		}
	}
	words := strings.Fields(b.String())
	var out []string
	for i := 0; i < len(words); i++ {
		if isSingleLetter(words[i]) && i+1 < len(words) && isSingleLetter(words[i+1]) {
			run := words[i]
			for i+1 < len(words) && isSingleLetter(words[i+1]) {
				i++
				run += words[i]
			}
			out = append(out, run)
			continue
		}
		out = append(out, words[i])
	}
	if len(out) > 1 && (out[0] == "the" || out[0] == "a" || out[0] == "an") {
		out = out[1:]
	}
	return strings.Join(out, " ")
}

func isSingleLetter(w string) bool {
	r := []rune(w)
	return len(r) == 1 && unicode.IsLetter(r[0])
}

// TitleMatches reports whether a release title names one of the candidates.
func TitleMatches(releaseTitle string, candidates ...string) bool {
	rt := NormalizeTitle(releaseTitle)
	if rt == "" {
		return false
	}
	norm := make([]string, 0, len(candidates))
	for _, c := range candidates {
		if n := NormalizeTitle(c); n != "" {
			norm = append(norm, n)
		}
	}
	for _, n := range norm {
		if n == rt {
			return true
		}
	}
	i := strings.LastIndexByte(rt, ' ')
	if i < 0 {
		return false
	}
	base, qual := rt[:i], rt[i+1:]
	if !countryWords[qual] && !reYearWord.MatchString(qual) {
		return false
	}
	for _, n := range norm {
		if j := strings.LastIndexByte(n, ' '); j >= 0 && n[:j] == base && n[j+1:] != qual &&
			(countryWords[n[j+1:]] || reYearWord.MatchString(n[j+1:])) {
			return false
		}
	}
	for _, n := range norm {
		if n == base {
			return true
		}
	}
	return false
}
