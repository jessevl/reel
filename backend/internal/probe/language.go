// @file language.go
// @description Normalizes stream language tags to ISO 639-1 so the player can match a user's preferred language ("nl") against what MKV/MP4 files carry ("dut", "nld", "nl-NL"). Unknown codes pass through lowercased rather than being dropped, so nothing is lost; "und" and friends become "" (no language).
// Used by: probe.Parse; internal/stream and naming use the normalized codes.
package probe

import "strings"

// iso6392 maps ISO 639-2 (bibliographic and terminology) codes to ISO 639-1 for the
// languages releases actually carry.
var iso6392 = map[string]string{
	"eng": "en", "dut": "nl", "nld": "nl", "ger": "de", "deu": "de", "fre": "fr", "fra": "fr",
	"spa": "es", "ita": "it", "jpn": "ja", "kor": "ko", "chi": "zh", "zho": "zh", "por": "pt",
	"rus": "ru", "swe": "sv", "nor": "no", "nob": "nb", "nno": "nn", "dan": "da", "fin": "fi",
	"pol": "pl", "cze": "cs", "ces": "cs", "slo": "sk", "slk": "sk", "hun": "hu", "rum": "ro",
	"ron": "ro", "gre": "el", "ell": "el", "tur": "tr", "ara": "ar", "heb": "he", "hin": "hi",
	"tha": "th", "vie": "vi", "ind": "id", "may": "ms", "msa": "ms", "ukr": "uk", "bul": "bg",
	"hrv": "hr", "srp": "sr", "slv": "sl", "est": "et", "lav": "lv", "lit": "lt", "ice": "is",
	"isl": "is", "per": "fa", "fas": "fa", "cat": "ca", "baq": "eu", "eus": "eu", "glg": "gl",
	"wel": "cy", "cym": "cy", "gle": "ga", "fil": "tl", "tgl": "tl", "tam": "ta", "tel": "te",
	"ben": "bn", "urd": "ur", "afr": "af", "fry": "fy", "lat": "la", "mac": "mk", "mkd": "mk",
	"alb": "sq", "sqi": "sq", "bos": "bs", "geo": "ka", "kat": "ka", "arm": "hy", "hye": "hy",
	"kur": "ku", "mal": "ml", "mar": "mr", "kan": "kn", "khm": "km", "lao": "lo", "mon": "mn",
	"nep": "ne", "sin": "si", "swa": "sw", "yid": "yi", "ltz": "lb", "bel": "be", "kaz": "kk",
	"aze": "az", "uzb": "uz", "epo": "eo",
}

// Language returns an ISO 639-1 code for a stream's language tag, or "" when the
// track has no meaningful language.
func Language(tag string) string {
	t := strings.ToLower(strings.TrimSpace(tag))
	// "en-US", "pt_BR": the region does not matter for matching.
	if i := strings.IndexAny(t, "-_"); i > 0 {
		t = t[:i]
	}
	switch t {
	case "", "und", "unk", "zxx", "mis", "mul", "qaa", "none":
		return ""
	}
	if two, ok := iso6392[t]; ok {
		return two
	}
	return t
}
