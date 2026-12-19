// @file parse.go
// @description Turns a release or file name into structured facts. Pure and forgiving: any input returns a Release
// and nothing panics. The title is everything before the first marker (episode, year, resolution, source, codec);
// every other fact is read only after the title, so words in a title ("The French Dispatch", "Cam") never become
// tags. When a source cannot settle the resolution the quality stays Unknown instead of guessing.
// Used by: internal/parse (ParsePath), internal/decide, the indexer search and the library import.
package parse

import (
	"regexp"
	"strconv"
	"strings"
)

// Release is what a name says about itself.
type Release struct {
	Raw           string
	Title         string
	Year          int
	Season        int
	Episodes      []int
	FullSeason    bool
	MultiSeason   bool
	Seasons       []int
	AirDate       string
	Absolute      []int
	Quality       Quality
	Source        Source
	Resolution    int
	Codec         string
	HDR           string
	Audio         string
	Atmos         bool
	Channels      string
	Languages     []string
	Multi         bool
	Dubbed        bool
	HardcodedSubs bool
	Group         string
	Proper        bool
	Repack        bool
	Revision      int
	Edition       string
	Service       string
	Sample        bool
	Extras        bool
}

var (
	reExtension   = regexp.MustCompile(`(?i)\.(mkv|mp4|m4v|avi|wmv|mov|mpg|mpeg|m2ts|webm|iso|nzb|par2|nfo|srt|rar)$`)
	reJunkSuffix  = regexp.MustCompile(`(?i)-(obfuscated|scrambled|postbot|xpost|asrequested|alternativetorequested|rakuv[a-z0-9]*|buymore|sample)$`)
	reSiteTag     = regexp.MustCompile(`(?i)\s*\[(rartv|rarbg|eztv|ettv|tgx|eztv\.re|publichd|ion10|xpost)\]$`)
	reGroupTag    = regexp.MustCompile(`^(.*-[A-Za-z0-9]+)\s*\[([^\]]*)\]$`)
	rePlexExtra   = regexp.MustCompile(`(?i)-(trailer|featurette|behindthescenes|deleted|interview|scene|short|other|extra)$`)
	reCRC         = regexp.MustCompile(`\s*\[[0-9A-Fa-f]{8}\]$`)
	reIDTag       = regexp.MustCompile(`(?i)[\[{](?:tmdbid|tmdb|imdbid|imdb|tvdbid|tvdb)[-=][^\]}]*[\]}]`)
	rePlexEdition = regexp.MustCompile(`(?i)\{edition-([^}]*)\}`)
	reLeadGroup   = regexp.MustCompile(`^\[([^\]]+)\]\s*`)
	reHash        = regexp.MustCompile(`^(?:[A-Za-z0-9]{12,}|[0-9a-fA-F-]{32,40})$`)

	reSxE          = regexp.MustCompile(`\bs(\d{1,4}) ?e(\d{1,4})`)
	reSeasonWords  = regexp.MustCompile(`\b(?:season|staffel|saison|seizoen|temporada) ?(\d{1,2}) ?(?:episode|folge|episodio|aflevering|afl) ?(\d{1,3})\b`)
	reNxN          = regexp.MustCompile(`\b(\d{1,2})x(\d{2,3})\b`)
	reMultiSeason  = regexp.MustCompile(`\bs(\d{1,2})(?: ?- ?s|-)(\d{1,2})\b|\b(?:seasons?|staffel|saison) ?(\d{1,2}) ?(?:-|to|bis) ?(\d{1,2})\b`)
	reFullSeason   = regexp.MustCompile(`\bs(\d{1,2})\b|\b(?:season|staffel|saison|seizoen|temporada) ?(\d{1,2})\b`)
	reDaily        = regexp.MustCompile(`\b((?:19|20)\d\d)[ -](\d\d)[ -](\d\d)\b`)
	reAbsolute     = regexp.MustCompile(`(?:^| )- ?(\d{1,4})(?:v(\d))?(?: ?- ?(\d{1,4}))?\b`)
	reYear         = regexp.MustCompile(`\b(19\d\d|20[0-3]\d)\b`)
	reResolution   = regexp.MustCompile(`\b(?:(2160|1080|720|576|540|480|360)[pi]|\d{3,4}x(2160|1080|720|576|480)|(4k|uhd))\b`)
	reStrongMarker = regexp.MustCompile(`\b(?:blu ?-?ray|bluray|bdrip|brrip|bdremux|remux|web ?-?dl|webdl|web ?-?rip|webrip|webcap|hdtv|pdtv|sdtv|dsr|tvrip|hdtvrip|dvdrip|dvd|dvd5|dvd9|dvdr|dvdscr|hdcam|camrip|telesync|hdts|telecine|hdtc|workprint|hdrip|x ?264|x ?265|h ?264|h ?265|hevc|xvid|divx|avc)\b`)

	reVersion = regexp.MustCompile(`\b(?:\d{1,4})?v([234])\b`)
	reReal    = regexp.MustCompile(`\breal (?:proper|repack)\b`)
	reSecond  = regexp.MustCompile(`\b(?:proper|repack)2\b`)
	reProper  = regexp.MustCompile(`\bproper\b`)
	reRepack  = regexp.MustCompile(`\b(?:repack|rerip)\d?\b`)
	reSample  = regexp.MustCompile(`\bsample\b`)
	reExtras  = regexp.MustCompile(`\b(?:trailer|trailers|featurette|featurettes|behind the scenes|behindthescenes|deleted scenes|deleted|making of|bonus|interview|interviews|extras)\b`)
	reAtmos   = regexp.MustCompile(`\batmos\b|\bddpa\d`)
	reChannel = regexp.MustCompile(`(?:^|[^0-9])([1-8]) ([01])\b|\b([268])ch\b`)
)

type pattern struct {
	value string
	re    *regexp.Regexp
}

func patterns(pairs ...string) []pattern {
	out := make([]pattern, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, pattern{pairs[i], regexp.MustCompile(pairs[i+1])})
	}
	return out
}

// Order is priority: the first source that matches wins, so a remux beats the Blu-ray tag beside it and a web rip
// beats the bare "WEB" that a rip name also contains.
var sourcePatterns = patterns(
	string(SourceRemux), `\b(?:remux|bdremux)\b`,
	string(SourceBluray), `\b(?:blu ?-?ray|bluray|bdrip|brrip|bd|bd25|bd50|bdmv|bdiso|hddvd)\b`,
	string(SourceWEBRip), `\b(?:web ?-?rip|webrip|webcap|web-?cap|web-?dlrip|webdlrip|hdrip)\b`,
	string(SourceWEBDL), `\b(?:web ?-?dl|webdl|web|webhd|itunes|ituneshd)\b`,
	string(SourceHDTV), `\b(?:hdtv|pdtv|dsr|dsrip|tvrip|satrip|dtvrip|hdtvrip|ahdtv|uhdtv)\b`,
	string(SourceSDTV), `\bsdtv\b`,
	string(SourceDVD), `\b(?:dvd ?rip|dvdrip|dvd|dvd5|dvd9|dvdr|r5|dvdscr|dvd ?scr)\b`,
	string(SourceWorkprint), `\bworkprint\b`,
	string(SourceTelecine), `\b(?:tc|telecine|hdtc)\b`,
	string(SourceTelesync), `\b(?:ts|telesync|hdts|pdvd|tsrip)\b`,
	string(SourceCAM), `\b(?:cam|hdcam|cam ?rip|camrip)\b`,
)

var codecPatterns = patterns(
	"h265", `\b(?:x ?265|h ?265|hevc)\b`,
	"av1", `\bav1\b`,
	"h264", `\b(?:x ?264|h ?264|avc)\b`,
	"xvid", `\b(?:xvid|divx)\b`,
	"mpeg2", `\bmpeg ?2\b`,
)

// Best first: a name that lists several tracks is described by its best one.
var audioPatterns = patterns(
	"truehd", `\btrue ?hd\b`,
	"dts-x", `\bdts ?-?x\b`,
	"dts-hd", `\bdts ?-?hd\b|\bdts ?-?ma\b`,
	"dts", `\bdts\b`,
	"eac3", `\b(?:eac3|e-?ac-?3|ddp|dd\+|ddplus|dd ?plus|ddpa)`,
	"ac3", `\b(?:ac3|ac-3|dd\d|dd\b|dolby ?digital\b)`,
	"flac", `\bflac`,
	"aac", `\baac`,
	"opus", `\bopus\b`,
	"mp3", `\bmp3\b`,
)

var editionPatterns = patterns(
	"Director's Cut", `\bdirector'?s? ?cut\b`,
	"Extended", `\bextended\b`,
	"Unrated", `\bunrated\b`,
	"Theatrical", `\btheatrical\b`,
	"IMAX", `\bimax\b`,
	"Remastered", `\bremaster(?:ed)?\b`,
	"Criterion", `\bcriterion\b`,
)

var (
	reDV         = regexp.MustCompile(`\b(?:dv|dovi|dolby ?vision)\b`)
	reHDR10Plus  = regexp.MustCompile(`\bhdr10(?:\+|plus| plus)`)
	reHDR10      = regexp.MustCompile(`\bhdr(?:10)?\b`)
	reHLG        = regexp.MustCompile(`\bhlg\b`)
	notAGroup    = set("dl", "hd", "rip", "ma", "x", "es", "web", "hdr", "sub", "subs", "dub", "audio", "cut", "dts", "ac3")
	hcTokens     = set("hc", "korsub", "korsubs", "hcsub", "hcsubs", "hardsub", "hardsubs", "hardsubbed", "subbed")
	subTokens    = set("sub", "subs", "subbed", "subtitles", "subtitle", "subtitled")
	plexExtras   = set("trailer", "featurette", "behindthescenes", "deleted", "interview", "scene", "short", "other", "extra")
	multiTokens  = set("multi", "dual", "dl")
	countryWords = set("us", "uk", "au", "nz", "ca", "gb", "ie")
)

var langTokens = map[string]string{
	"german": "de", "ger": "de", "deutsch": "de",
	"french": "fr", "truefrench": "fr", "vff": "fr", "vfq": "fr", "vf": "fr", "vf2": "fr", "fre": "fr",
	"dutch": "nl", "nl": "nl", "flemish": "nl", "vlaams": "nl",
	"ita": "it", "italian": "it",
	"spanish": "es", "esp": "es", "spa": "es", "castellano": "es", "latino": "es",
	"english": "en", "eng": "en",
	"japanese": "ja", "jap": "ja", "jpn": "ja",
	"korean": "ko", "kor": "ko",
	"chinese": "zh", "mandarin": "zh", "cantonese": "zh",
	"russian": "ru", "rus": "ru",
	"polish": "pl", "pl": "pl",
	"portuguese": "pt",
	"swedish":    "sv", "swe": "sv",
	"danish":    "da",
	"norwegian": "no",
	"finnish":   "fi",
	"hungarian": "hu", "hun": "hu",
	"czech": "cs", "cze": "cs",
	"turkish":   "tr",
	"hindi":     "hi",
	"greek":     "el",
	"hebrew":    "he",
	"arabic":    "ar",
	"thai":      "th",
	"ukrainian": "uk", "ukr": "uk",
}

// Streaming tags. Words that are also common in titles (max, stan) are only read after the title anyway.
var serviceTokens = map[string]string{
	"amzn": "AMZN", "nf": "NF", "atvp": "ATVP", "atv": "ATV", "dsnp": "DSNP", "hmax": "HMAX", "max": "MAX",
	"hulu": "HULU", "pcok": "PCOK", "pmtp": "PMTP", "ip": "iP", "stan": "STAN", "cr": "CR", "vdl": "VDL",
	"videoland": "VIDEOLAND", "dscp": "DSCP", "crav": "CRAV", "sho": "SHO", "stz": "STZ", "roku": "ROKU",
	"nlz": "NLZ", "skst": "SKST", "tvnz": "TVNZ", "cbc": "CBC", "itvx": "ITVX", "all4": "ALL4", "my5": "MY5",
	"funi": "FUNI", "hidive": "HIDIVE", "vrv": "VRV", "bcore": "BCORE", "aubc": "AUBC", "10play": "10PLAY",
}

// Words that may sit between the title and the first strong marker ("Film.German.DL.1080p"). They are trimmed off
// the end of a title, but only when no year marks the title's end, so "The French Connection 1971" keeps its word.
var weakWords = func() map[string]bool {
	m := set("multi", "dual", "dl", "vostfr", "subbed", "dubbed", "extended", "unrated", "theatrical", "imax",
		"remastered", "criterion", "director's", "directors", "cut", "edition", "uncut", "proper", "repack", "real",
		"rerip", "internal", "limited", "complete", "readnfo", "nfofix", "hc", "korsub", "10bit", "hdr", "hdr10",
		"dv", "atmos", "amzn", "nf", "atvp", "dsnp", "hmax", "pcok", "pmtp", "dscp", "crav")
	for k := range langTokens {
		m[k] = true
	}
	return m
}()

func set(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

// Parse reads a release name or a file name.
func Parse(name string) Release {
	r := Release{Raw: name, Season: -1, Revision: 1, Quality: Qualities[0]}
	s := strings.TrimSpace(name)
	for {
		t := reExtension.ReplaceAllString(s, "")
		t = strings.TrimSpace(reSiteTag.ReplaceAllString(t, ""))
		// "-NTb[rartv]": a tag after the group. "S01E01-E02 [1080p]" is not one, so tags that carry a quality stay.
		if m := reGroupTag.FindStringSubmatch(t); m != nil && !reResolution.MatchString(lower(m[2])) {
			t = m[1]
		}
		if rePlexExtra.MatchString(t) {
			r.Extras = true
			t = rePlexExtra.ReplaceAllString(t, "")
		}
		if m := reJunkSuffix.FindStringSubmatch(t); m != nil {
			if strings.EqualFold(m[1], "sample") {
				r.Sample = true
			}
			t = t[:len(t)-len(m[0])]
		}
		if t == s {
			break
		}
		s = t
	}
	if m := rePlexEdition.FindStringSubmatchIndex(s); m != nil {
		r.Edition = normalizeEdition(s[m[2]:m[3]])
		s = s[:m[0]] + " " + s[m[1]:]
	}
	s = strings.TrimSpace(reIDTag.ReplaceAllString(s, " "))

	fansub := false
	if m := reLeadGroup.FindStringSubmatch(s); m != nil && len(m[0]) < len(s) {
		r.Group = strings.TrimSpace(m[1])
		s = s[len(m[0]):]
		fansub = true
		s = strings.TrimSpace(reCRC.ReplaceAllString(s, ""))
	}
	if s == "" || isObfuscated(s) {
		return r
	}

	body, group := splitGroup(s)
	a := analyze(body, fansub)
	if group != "" && !a.marked {
		// "Spider-Man" is not a release by "Man": a group only follows a name that has release markers.
		body, group = s, ""
		a = analyze(body, fansub)
	}
	if group != "" {
		switch lg := lower(group); {
		case plexExtras[lg]:
			r.Extras = true
		case lg == "sample":
			r.Sample = true
		case r.Group == "":
			r.Group = group
		}
	}
	a.fill(&r, fansub)
	return r
}

// isObfuscated spots posting hashes ("a7f3c9e1b2d44f0e9a8b7c6d"), which carry no title worth reading.
func isObfuscated(s string) bool {
	if !reHash.MatchString(s) {
		return false
	}
	letters, digits := 0, 0
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			digits++
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			letters++
		}
	}
	return letters > 0 && digits > 0
}

func splitGroup(s string) (body, group string) {
	i := strings.LastIndexByte(s, '-')
	if i <= 0 || i == len(s)-1 {
		return s, ""
	}
	g := s[i+1:]
	if strings.ContainsAny(g, " ._[](){}") || len(g) > 30 || notAGroup[lower(g)] || isDigits(g) {
		return s, ""
	}
	lg := lower(g)
	if reSxE.MatchString(lg) || reNxN.MatchString(lg) || (lg[0] == 'e' && isDigits(lg[1:])) {
		return s, ""
	}
	if !strings.ContainsAny(s[:i], " ._") {
		return s, ""
	}
	return strings.TrimRight(s[:i], " "), g
}

type analysis struct {
	disp, low string
	titleEnd  int
	yearAt    int
	year      int
	marked    bool
	season    int
	episodes  []int
	full      bool
	multi     bool
	seasons   []int
	airDate   string
	absolute  []int
	revisionV int
}

// analyze finds where the title ends and reads the episode markers. disp keeps the name's own letters for the
// title; low is an ASCII-lowercased copy with separators turned to spaces and the same byte offsets, so a match
// position in one is valid in the other.
func analyze(s string, fansub bool) analysis {
	disp := []byte(s)
	low := []byte(s)
	for i, c := range disp {
		switch c {
		case '.', '_':
			disp[i], low[i] = ' ', ' '
		case '[', ']', '(', ')', '{', '}':
			disp[i], low[i] = ' ', ' '
		case ',', ':', ';', '!', '?':
			low[i] = ' '
		default:
			if c >= 'A' && c <= 'Z' {
				low[i] = c + 32
			}
		}
	}
	a := analysis{disp: string(disp), low: string(low), season: -1, yearAt: -1}
	l := a.low
	strong := len(l)
	mark := func(at int) {
		if at >= 0 && at < strong {
			strong = at
		}
	}

	switch {
	case a.sxe(l, mark):
	case a.seasonWords(l, mark):
	case a.nxn(l, mark):
	case a.multiSeason(l, mark):
	case a.fullSeason(l, fansub, mark):
	case a.daily(l, mark):
	case a.absoluteOnly(l, fansub, mark):
	}
	if m := reResolution.FindStringIndex(l); m != nil {
		mark(m[0])
	}
	if m := reStrongMarker.FindStringIndex(l); m != nil {
		mark(m[0])
	}
	a.marked = strong < len(l)

	// The year is the last year-shaped number before the first other marker, and never the whole title: that is
	// what keeps "Blade Runner 2049 2017", "2001 A Space Odyssey 1968" and "1923 S02E01" right.
	if a.airDate == "" {
		for _, m := range reYear.FindAllStringSubmatchIndex(l, -1) {
			if m[0] >= strong {
				break
			}
			if strings.TrimSpace(strings.Trim(strings.TrimSpace(a.disp[:m[0]]), "-")) == "" {
				continue
			}
			a.yearAt = m[0]
			a.year, _ = strconv.Atoi(l[m[2]:m[3]])
		}
	}
	if a.yearAt >= 0 {
		a.titleEnd = a.yearAt
		a.marked = true
	} else {
		a.titleEnd = strong
		a.trimWeak()
	}
	return a
}

func (a *analysis) trimWeak() {
	for {
		head := strings.TrimRight(a.disp[:a.titleEnd], " -")
		i := strings.LastIndexByte(head, ' ')
		if i < 0 {
			return
		}
		word := lower(strings.Trim(head[i+1:], "-"))
		if !weakWords[word] || strings.TrimSpace(head[:i]) == "" {
			return
		}
		a.titleEnd = i + 1
		a.marked = true
	}
}

func (a *analysis) sxe(l string, mark func(int)) bool {
	m := reSxE.FindStringSubmatchIndex(l)
	if m == nil {
		return false
	}
	a.season = atoi(l[m[2]:m[3]])
	a.episodes = []int{atoi(l[m[4]:m[5]])}
	a.episodes, a.revisionV = episodeTail(l, m[1], a.episodes, false)
	mark(m[0])
	return true
}

func (a *analysis) seasonWords(l string, mark func(int)) bool {
	m := reSeasonWords.FindStringSubmatchIndex(l)
	if m == nil {
		return false
	}
	a.season = atoi(l[m[2]:m[3]])
	a.episodes = []int{atoi(l[m[4]:m[5]])}
	mark(m[0])
	return true
}

func (a *analysis) nxn(l string, mark func(int)) bool {
	for _, m := range reNxN.FindAllStringSubmatchIndex(l, -1) {
		ep := atoi(l[m[4]:m[5]])
		if ep == 264 || ep == 265 {
			continue // "5.1x264", not season 1 episode 264
		}
		a.season = atoi(l[m[2]:m[3]])
		a.episodes, a.revisionV = episodeTail(l, m[1], []int{ep}, true)
		mark(m[0])
		return true
	}
	return false
}

func (a *analysis) multiSeason(l string, mark func(int)) bool {
	m := reMultiSeason.FindStringSubmatch(l)
	if m == nil {
		return false
	}
	from, to := atoi(m[1]), atoi(m[2])
	if m[1] == "" {
		from, to = atoi(m[3]), atoi(m[4])
	}
	if to <= from || to-from > 60 {
		return false
	}
	for s := from; s <= to; s++ {
		a.seasons = append(a.seasons, s)
	}
	a.multi = true
	a.season = from
	mark(reMultiSeason.FindStringIndex(l)[0])
	return true
}

func (a *analysis) fullSeason(l string, fansub bool, mark func(int)) bool {
	m := reFullSeason.FindStringSubmatchIndex(l)
	if m == nil {
		return false
	}
	g := 2
	if m[2] < 0 {
		g = 4
	}
	a.season = atoi(l[m[g]:m[g+1]])
	mark(m[0])
	// Fansubs write "Show S2 - 05": a season plus an episode number counted within it.
	if fansub {
		if am := reAbsolute.FindStringSubmatchIndex(l[m[1]:]); am != nil {
			a.episodes = []int{atoi(l[m[1]+am[2] : m[1]+am[3]])}
			if am[4] >= 0 {
				a.revisionV = atoi(l[m[1]+am[4] : m[1]+am[5]])
			}
			return true
		}
	}
	a.full = true
	return true
}

func (a *analysis) daily(l string, mark func(int)) bool {
	for _, m := range reDaily.FindAllStringSubmatchIndex(l, -1) {
		mo, d := atoi(l[m[4]:m[5]]), atoi(l[m[6]:m[7]])
		if mo < 1 || mo > 12 || d < 1 || d > 31 || strings.TrimSpace(a.disp[:m[0]]) == "" {
			continue
		}
		a.airDate = l[m[2]:m[3]] + "-" + l[m[4]:m[5]] + "-" + l[m[6]:m[7]]
		mark(m[0])
		return true
	}
	return false
}

func (a *analysis) absoluteOnly(l string, fansub bool, mark func(int)) bool {
	for _, m := range reAbsolute.FindAllStringSubmatchIndex(l, -1) {
		n := atoi(l[m[2]:m[3]])
		// Outside fansub names " - 2019" is a year, not episode 2019.
		if !fansub && n >= 1900 && n < 2040 {
			continue
		}
		if strings.TrimSpace(a.disp[:m[0]]) == "" {
			continue
		}
		a.absolute = []int{n}
		if m[6] >= 0 {
			if to := atoi(l[m[6]:m[7]]); to > n && to-n <= 2000 {
				for e := n + 1; e <= to; e++ {
					a.absolute = append(a.absolute, e)
				}
			}
		}
		if m[4] >= 0 {
			a.revisionV = atoi(l[m[4]:m[5]])
		}
		mark(m[0])
		return true
	}
	return false
}

// episodeTail reads what follows a first episode: "e02e03", "-e03", "-03", "-1x03", and a "v2" version. A dash
// means a range, so "S01E01-E03" is three episodes.
func episodeTail(l string, p int, eps []int, nxn bool) ([]int, int) {
	version := 0
	for p < len(l) {
		q := p
		dash := false
		if l[q] == '-' {
			dash = true
			q++
		}
		if nxn && dash {
			// "1x01-1x02" repeats the season.
			j := q
			for j < len(l) && isDigit(l[j]) {
				j++
			}
			if j < len(l) && l[j] == 'x' && j > q {
				q = j + 1
			}
		} else if q < len(l) && l[q] == 'e' {
			q++
		} else if !dash && q+2 < len(l) && l[q] == ' ' && l[q+1] == 'e' && isDigit(l[q+2]) {
			q += 2 // "S01E01.E02"
		} else if !dash {
			break
		}
		j := q
		for j < len(l) && isDigit(l[j]) {
			j++
		}
		if j == q || j-q > 4 || (j < len(l) && isAlpha(l[j]) && l[j] != 'e' && l[j] != 'v') {
			break
		}
		n := atoi(l[q:j])
		last := eps[len(eps)-1]
		if dash && n > last && n-last <= 200 {
			for e := last + 1; e <= n; e++ {
				eps = append(eps, e)
			}
		} else if !dash && n != last {
			eps = append(eps, n)
		} else if n <= last {
			break
		}
		p = j
	}
	if p+1 < len(l) && l[p] == 'v' && l[p+1] >= '2' && l[p+1] <= '4' && (p+2 == len(l) || !isAlnum(l[p+2])) {
		version = int(l[p+1] - '0')
	}
	return eps, version
}

func (a analysis) fill(r *Release, fansub bool) {
	r.Title = cleanTitle(a.disp[:a.titleEnd])
	if a.airDate == "" {
		r.Year = a.year
	}
	r.Season = a.season
	r.Episodes = a.episodes
	r.FullSeason = a.full
	r.MultiSeason = a.multi
	r.Seasons = a.seasons
	r.AirDate = a.airDate
	r.Absolute = a.absolute
	if r.MultiSeason {
		r.FullSeason = false
	}

	f := a.low[a.titleEnd:]
	if m := reResolution.FindStringSubmatch(f); m != nil {
		switch {
		case m[1] != "":
			r.Resolution = atoi(m[1])
		case m[2] != "":
			r.Resolution = atoi(m[2])
		default:
			r.Resolution = 2160
		}
		if r.Resolution == 540 || r.Resolution == 360 {
			r.Resolution = 480
		}
	}
	for _, p := range sourcePatterns {
		if p.re.MatchString(f) {
			r.Source = Source(p.value)
			break
		}
	}
	tokens := strings.FieldsFunc(f, func(c rune) bool { return c == ' ' || c == '-' })
	for _, t := range tokens {
		if svc, ok := serviceTokens[t]; ok {
			r.Service = svc
			break
		}
	}
	if r.Source == SourceUnknown && (r.Service != "" || (fansub && r.Resolution > 0)) {
		// A streaming tag means a web download; fansub groups that name no source rip streams too.
		r.Source = SourceWEBDL
	}
	if r.Source == SourceHDTV && r.Resolution < 720 {
		r.Source = SourceSDTV
	}
	r.Quality = qualityFor(r.Source, r.Resolution)

	r.Codec = first(codecPatterns, f)
	r.Audio = first(audioPatterns, f)
	r.Atmos = reAtmos.MatchString(f)
	if m := reChannel.FindStringSubmatch(f); m != nil {
		switch {
		case m[3] == "2":
			r.Channels = "2.0"
		case m[3] == "6":
			r.Channels = "5.1"
		case m[3] == "8":
			r.Channels = "7.1"
		default:
			if c := m[1] + "." + m[2]; c == "1.0" || c == "2.0" || c == "2.1" || c == "5.1" || c == "6.1" || c == "7.1" {
				r.Channels = c
			}
		}
	}
	dv := reDV.MatchString(f)
	switch {
	case dv && (reHDR10Plus.MatchString(f) || reHDR10.MatchString(f)):
		r.HDR = "dv-hdr10"
	case dv:
		r.HDR = "dv"
	case reHDR10Plus.MatchString(f):
		r.HDR = "hdr10plus"
	case reHDR10.MatchString(f):
		r.HDR = "hdr10"
	case reHLG.MatchString(f):
		r.HDR = "hlg"
	}
	if r.Edition == "" {
		r.Edition = first(editionPatterns, f)
	}

	r.Proper = reProper.MatchString(f)
	r.Repack = reRepack.MatchString(f)
	switch {
	case reReal.MatchString(f) || reSecond.MatchString(f):
		r.Revision = 3
	case r.Proper || r.Repack:
		r.Revision = 2
	}
	if a.revisionV > r.Revision {
		r.Revision = a.revisionV
	}
	if m := reVersion.FindStringSubmatch(f); m != nil && atoi(m[1]) > r.Revision {
		r.Revision = atoi(m[1])
	}

	r.Sample = r.Sample || reSample.MatchString(f)
	r.Extras = r.Extras || reExtras.MatchString(f)

	seen := map[string]bool{}
	for i, t := range tokens {
		next := ""
		if i+1 < len(tokens) {
			next = tokens[i+1]
		}
		switch {
		case t == "dl" && i > 0 && tokens[i-1] == "web":
		case subTokens[next] && (multiTokens[t] || langTokens[t] != ""):
			// "NLsubs", "GER.SUBS", "MULTi.SUBS": subtitles, not audio.
		case multiTokens[t]:
			r.Multi = true
		case langTokens[t] != "":
			if code := langTokens[t]; !seen[code] {
				seen[code] = true
				r.Languages = append(r.Languages, code)
			}
		case t == "dubbed" || t == "dub":
			r.Dubbed = true
		}
		if hcTokens[t] {
			r.HardcodedSubs = true
		}
		if t == "dual" && next == "audio" {
			r.Multi = true
		}
	}
}

func first(ps []pattern, s string) string {
	for _, p := range ps {
		if p.re.MatchString(s) {
			return p.value
		}
	}
	return ""
}

func normalizeEdition(s string) string {
	l := strings.ToLower(strings.TrimSpace(s))
	if v := first(editionPatterns, l); v != "" {
		return v
	}
	return strings.TrimSpace(s)
}

func cleanTitle(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.Trim(s, " -")
	return strings.TrimSpace(s)
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isAlnum(c byte) bool { return isDigit(c) || isAlpha(c) }

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}
