// @file decide.go
// @description Decides which releases to grab. Every candidate gets a decision with one plain sentence that people
// read in the app, so a reason names the fact that ruled ("Skipped: German audio only.") and never an internal
// rule. The first failing check gives the reason; temporary ones (minimum age) are checked last, so a release
// that is only waiting will be grabbed later. Accepted releases rank by quality, revision, the profile's codec
// preference, preferred score, season-pack coverage, indexer priority, then recency.
//
// Besides accepted and skipped there is a third outcome, held: a release that passes every check but whose size or
// posting date the indexer does not give yet, so the safety checks (safety.go) could not run. Held releases are
// never grabbed on their own; the next RSS sync or search decides again. A person may still take one by hand.
// Used by: the search and RSS sync jobs, the interactive search route.
package decide

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"reel/internal/parse"
)

// Candidate is one release from an indexer.
type Candidate struct {
	GUID, IndexerID, IndexerName string
	IndexerPriority              int
	Release                      parse.Release
	Size                         int64
	PublishedAt                  time.Time
	Grabs                        int
	// Password is set when the indexer marks the release as passworded.
	Password bool
}

// Want is what is being searched for.
type Want struct {
	Kind             string
	Titles           []string
	Year             int
	OriginalLanguage string
	Season           int
	Episodes         []int
	SeasonPack       bool
	// AirDates are the wanted episodes of a daily show ("2024-11-12"); a dated release must name one of them.
	AirDates []string
	// AbsoluteEpisodes are the wanted episodes by absolute number, for anime released without a season.
	AbsoluteEpisodes []int
	RuntimeMinutes   int
	Current          *parse.Quality
	CurrentRevision  int
	Blocklisted      func(guid, releaseName string) bool
	// TurnedDown are the identities of files turned down for these episodes or this film; a candidate that is the
	// same release under another name is skipped.
	TurnedDown []Fingerprint
	Now        time.Time
	// AirTimes are when the wanted episodes aired (by episode number in Season), for the posted-before-air check.
	AirTimes map[int]time.Time
	// ReleasedAt is a film's earliest release; the posted-early check runs only while it is ahead.
	ReleasedAt time.Time
	// Recheck is when Reel decides on a held release again (the RSS interval); 15 minutes when zero.
	Recheck time.Duration
}

// Decision is the verdict on one candidate.
type Decision struct {
	Candidate
	Accepted bool
	// Held marks a release that passed every check but lacks a size or posting date; it is not grabbed on its own.
	Held   bool
	Score  int
	Reason string
	// codecRank is 1 for a codec the profile prefers, else 0; it ranks releases of the same quality.
	codecRank int
}

const mib = 1 << 20

// Evaluate decides every candidate: accepted ones first, best first, then held ones, then rejected ones, both in
// their given order.
func Evaluate(p Profile, w Want, cands []Candidate) []Decision {
	if w.Now.IsZero() {
		w.Now = time.Now()
	}
	var accepted, held, rejected []Decision
	for _, c := range cands {
		d := Decision{Candidate: c, Score: score(p, c.Release), codecRank: p.codecRank(c.Release.Codec)}
		if reason := reject(p, w, c); reason != "" {
			d.Reason = reason
			rejected = append(rejected, d)
			continue
		}
		if reason := holdReason(w, c); reason != "" {
			d.Held, d.Reason = true, reason
			held = append(held, d)
			continue
		}
		d.Accepted = true
		accepted = append(accepted, d)
	}
	sort.SliceStable(accepted, func(i, j int) bool {
		k, _ := firstDifference(w, accepted[i], accepted[j])
		return k > 0
	})
	for i := range accepted {
		if i == 0 {
			accepted[i].Reason = "Best match."
			continue
		}
		accepted[i].Reason = lowerReason(w, accepted[i], accepted[0])
	}
	return append(append(accepted, held...), rejected...)
}

func score(p Profile, r parse.Release) int {
	total := 0
	for _, pref := range p.Preferred {
		if matchTerm(pref.Term, r) {
			total += pref.Score
		}
	}
	return total
}

func reject(p Profile, w Want, c Candidate) string {
	r := c.Release
	film := w.Kind == "film"
	if w.Blocklisted != nil && w.Blocklisted(c.GUID, r.Raw) {
		return "Skipped: on the blocklist."
	}
	for _, f := range w.TurnedDown {
		if f.Matches(film, r, c.Size) {
			return "Skipped: it is the same release as one turned down."
		}
	}
	if strings.TrimSpace(r.Title) == "" {
		return "Skipped: the name could not be read."
	}
	if r.Sample {
		return "Skipped: it is a sample."
	}
	if r.Extras {
		return "Skipped: it is an extra, not the " + map[bool]string{true: "film", false: "episode"}[film] + "."
	}
	if !parse.TitleMatches(r.Title, w.Titles...) {
		return fmt.Sprintf("Skipped: the title does not match (%s).", r.Title)
	}
	if w.Year != 0 && r.Year != 0 && abs(r.Year-w.Year) > 1 {
		return fmt.Sprintf("Skipped: it is from %d, not %d.", r.Year, w.Year)
	}
	if reason := rejectEpisodes(w, r, film); reason != "" {
		return reason
	}
	if reason := safetyReason(w, c); reason != "" {
		return reason
	}
	q := r.Quality
	if !p.Allows(q) {
		return qualityReason(p, w, r)
	}
	if w.Current != nil {
		cur := *w.Current
		curRev := max(w.CurrentRevision, 1)
		fix := q.Rank == cur.Rank && r.Revision > curRev
		switch {
		case !p.Upgrades:
			return fmt.Sprintf("Skipped: you already have a file (%s) and upgrades are off.", cur.Name)
		case p.MeetsCutoff(cur) && !fix:
			return fmt.Sprintf("Skipped: the file you have (%s) already meets the quality goal.", cur.Name)
		case q.Rank < cur.Rank || (q.Rank == cur.Rank && !fix):
			return fmt.Sprintf("Skipped: not better than the file you have (%s).", cur.Name)
		}
	}
	if reason := languageReason(p, w, r); reason != "" {
		return reason
	}
	for _, t := range p.Blocked {
		if matchTerm(t, r) {
			return fmt.Sprintf("Skipped: contains '%s' (blocked).", strings.TrimSpace(t))
		}
	}
	for _, t := range p.Required {
		if !matchTerm(t, r) {
			return fmt.Sprintf("Skipped: does not contain '%s' (required).", strings.TrimSpace(t))
		}
	}
	if r.HardcodedSubs && !requiresSubs(p) {
		return "Skipped: it has subtitles burned into the picture."
	}
	if reason := sizeReason(p, w, c); reason != "" {
		return reason
	}
	if p.MinAge > 0 && !c.PublishedAt.IsZero() {
		if age := w.Now.Sub(c.PublishedAt); age < p.MinAge {
			return fmt.Sprintf("Skipped: posted %s ago; waiting %s.", duration(max(age, 0)), duration(p.MinAge))
		}
	}
	return ""
}

func rejectEpisodes(w Want, r parse.Release, film bool) string {
	isEpisode := r.Season >= 0 || r.AirDate != "" || len(r.Absolute) > 0
	if film {
		if isEpisode {
			return "Skipped: it is a series episode, not a film."
		}
		return ""
	}
	if !isEpisode {
		return "Skipped: no season or episode in the name."
	}
	wholeSeason := w.SeasonPack && len(w.Episodes) == 0
	switch {
	case r.AirDate != "":
		if !containsString(w.AirDates, r.AirDate) {
			return fmt.Sprintf("Skipped: the episode of %s is not wanted.", r.AirDate)
		}
	case r.Season < 0:
		for _, a := range r.Absolute {
			if !containsInt(w.AbsoluteEpisodes, a) {
				return fmt.Sprintf("Skipped: episode %d is not wanted.", a)
			}
		}
	case r.MultiSeason:
		if !containsInt(r.Seasons, w.Season) {
			return fmt.Sprintf("Skipped: it is for seasons %d to %d.", r.Seasons[0], r.Seasons[len(r.Seasons)-1])
		}
		if !w.SeasonPack {
			return "Skipped: it is a pack of several seasons; single episodes are wanted."
		}
	case r.Season != w.Season:
		if r.Season == 0 {
			return "Skipped: it is for the specials."
		}
		return fmt.Sprintf("Skipped: it is for season %d.", r.Season)
	case r.FullSeason:
		if !w.SeasonPack {
			return "Skipped: it is a whole-season pack; single episodes are wanted."
		}
	case len(r.Episodes) == 0:
		return "Skipped: no episode in the name."
	default:
		if wholeSeason {
			return ""
		}
		for _, e := range r.Episodes {
			if !containsInt(w.Episodes, e) {
				return fmt.Sprintf("Skipped: S%02dE%02d is not wanted.", r.Season, e)
			}
		}
	}
	return ""
}

func subject(w Want) string {
	if w.Kind == "film" {
		return "this film's"
	}
	return "this series'"
}

func qualityReason(p Profile, w Want, r parse.Release) string {
	q := r.Quality
	if q.Rank == 0 {
		return "Skipped: the quality could not be read."
	}
	lo, hi, ok := p.span()
	if !ok {
		return fmt.Sprintf("Skipped: %s profile allows no qualities.", subject(w))
	}
	label := func(other parse.Quality) string {
		if q.Resolution > 0 && other.Resolution > 0 && q.Resolution != other.Resolution {
			return strconv.Itoa(q.Resolution) + "p"
		}
		return q.Name
	}
	switch {
	case q.Rank > hi.Rank:
		return fmt.Sprintf("Skipped: %s is above %s quality.", label(hi), subject(w))
	case q.Rank < lo.Rank:
		return fmt.Sprintf("Skipped: %s is below %s quality.", label(lo), subject(w))
	}
	return fmt.Sprintf("Skipped: %s is not one of %s qualities.", q.Name, subject(w))
}

var languageNames = map[string]string{
	"en": "English", "de": "German", "fr": "French", "nl": "Dutch", "it": "Italian", "es": "Spanish",
	"ja": "Japanese", "ko": "Korean", "zh": "Chinese", "ru": "Russian", "pl": "Polish", "pt": "Portuguese",
	"sv": "Swedish", "da": "Danish", "no": "Norwegian", "fi": "Finnish", "hu": "Hungarian", "cs": "Czech",
	"tr": "Turkish", "hi": "Hindi", "el": "Greek", "he": "Hebrew", "ar": "Arabic", "th": "Thai", "uk": "Ukrainian",
}

// LanguageName is the English name of an ISO 639-1 code ("it" → "Italian"), or the code in capitals.
func LanguageName(code string) string {
	if n := languageNames[strings.ToLower(code)]; n != "" {
		return n
	}
	return strings.ToUpper(code)
}

// JoinAnd joins words as a sentence does ("English, Dutch and German").
func JoinAnd(words []string) string { return joinAnd(words) }

// AudioLanguages is what a release name says it is heard in, by the rule decisions use (original is the title's
// original language, "en" when unknown).
func AudioLanguages(r parse.Release, original string) []string { return audioLanguages(r, original) }

// audioLanguages is what a release is heard in. A name without a language tag is in the original language (the
// scene marks dubs, not originals); MULTi and DL add the original to the tagged dub; an untagged dub is English.
func audioLanguages(r parse.Release, original string) []string {
	langs := append([]string(nil), r.Languages...)
	if len(langs) == 0 && r.Dubbed {
		langs = append(langs, "en")
	}
	if r.Multi || len(langs) == 0 {
		langs = append(langs, original)
	}
	return langs
}

func languageReason(p Profile, w Want, r parse.Release) string {
	if len(p.Languages) == 0 {
		return ""
	}
	original := strings.ToLower(w.OriginalLanguage)
	if original == "" {
		original = "en"
	}
	heard := audioLanguages(r, original)
	for _, want := range p.Languages {
		want = strings.ToLower(strings.TrimSpace(want))
		if want == "original" {
			want = original
		}
		if containsString(heard, want) {
			return ""
		}
	}
	names := make([]string, 0, len(heard))
	for _, l := range heard {
		n := languageNames[l]
		if n == "" {
			n = strings.ToUpper(l)
		}
		if !containsString(names, n) {
			names = append(names, n)
		}
	}
	return "Skipped: " + joinAnd(names) + " audio only."
}

func requiresSubs(p Profile) bool {
	for _, t := range p.Required {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "hc" || strings.Contains(t, "sub") {
			return true
		}
	}
	return false
}

func sizeReason(p Profile, w Want, c Candidate) string {
	r := c.Release
	limit, ok := p.sizeLimit(r.Quality.Name)
	if !ok || c.Size <= 0 {
		return ""
	}
	runtime := w.RuntimeMinutes
	if runtime <= 0 {
		runtime = 45
		if w.Kind == "film" {
			runtime = 110
		}
	}
	count := 1
	switch {
	case w.Kind == "film" || r.AirDate != "":
	case r.MultiSeason:
		return "" // episode counts of other seasons are not known
	case r.FullSeason:
		if len(w.Episodes) == 0 {
			return ""
		}
		count = len(w.Episodes)
	case r.Season < 0:
		count = max(len(r.Absolute), 1)
	default:
		count = max(len(r.Episodes), 1)
	}
	minutes := float64(runtime * count)
	size := float64(c.Size)
	perMin := size / mib / minutes
	if limit.MaxMBPerMin > 0 && perMin > limit.MaxMBPerMin {
		a, b := sizePair(size, limit.MaxMBPerMin*minutes*mib)
		return fmt.Sprintf("Skipped: %s is above %s for %s.", a, b, r.Quality.Name)
	}
	if limit.MinMBPerMin > 0 && perMin < limit.MinMBPerMin {
		a, b := sizePair(size, limit.MinMBPerMin*minutes*mib)
		return fmt.Sprintf("Skipped: %s is below %s for %s.", a, b, r.Quality.Name)
	}
	return ""
}

// sizePair formats two byte counts so they never print the same: "4.9 GB" against "4 GB".
func sizePair(a, b float64) (string, string) {
	for digits := 1; digits <= 3; digits++ {
		sa, sb := formatSize(a, digits), formatSize(b, digits)
		if sa != sb || digits == 3 {
			return sa, sb
		}
	}
	return "", ""
}

func formatSize(bytes float64, digits int) string {
	if gb := bytes / (1 << 30); gb >= 1 {
		s := strconv.FormatFloat(gb, 'f', digits, 64)
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
		return s + " GB"
	}
	return strconv.FormatFloat(math.Round(bytes/mib), 'f', 0, 64) + " MB"
}

func duration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "under 1 min"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		h, m := int(d.Hours()), int(d.Minutes())%60
		if m == 0 {
			return fmt.Sprintf("%d h", h)
		}
		return fmt.Sprintf("%d h %d min", h, m)
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

func coversAll(w Want, r parse.Release) bool {
	if !w.SeasonPack {
		return false
	}
	if r.FullSeason || r.MultiSeason {
		return true
	}
	if len(w.Episodes) == 0 {
		return false
	}
	for _, e := range w.Episodes {
		if !containsInt(r.Episodes, e) {
			return false
		}
	}
	return true
}

type rankKey int

const (
	keyQuality rankKey = iota + 1
	keyRevision
	keyCodec
	keyScore
	keyPack
	keyIndexer
	keyPublished
)

// firstDifference compares two accepted decisions on the ranking ladder: +1 when a ranks above b, -1 below, 0
// equal, with the rung that decided it.
func firstDifference(w Want, a, b Decision) (int, rankKey) {
	cmp := func(x, y int64) int {
		switch {
		case x > y:
			return 1
		case x < y:
			return -1
		}
		return 0
	}
	steps := []struct {
		key  rankKey
		x, y int64
	}{
		{keyQuality, int64(a.Release.Quality.Rank), int64(b.Release.Quality.Rank)},
		{keyRevision, int64(a.Release.Revision), int64(b.Release.Revision)},
		{keyCodec, int64(a.codecRank), int64(b.codecRank)},
		{keyScore, int64(a.Score), int64(b.Score)},
		{keyPack, boolInt(coversAll(w, a.Release)), boolInt(coversAll(w, b.Release))},
		{keyIndexer, int64(-a.IndexerPriority), int64(-b.IndexerPriority)},
		{keyPublished, a.PublishedAt.UnixNano(), b.PublishedAt.UnixNano()},
	}
	for _, s := range steps {
		if c := cmp(s.x, s.y); c != 0 {
			return c, s.key
		}
	}
	return 0, 0
}

var sourceNames = map[parse.Source]string{
	parse.SourceCAM: "CAM", parse.SourceTelesync: "telesync", parse.SourceTelecine: "telecine",
	parse.SourceWorkprint: "workprint", parse.SourceDVD: "DVD", parse.SourceSDTV: "SDTV", parse.SourceHDTV: "HDTV",
	parse.SourceWEBRip: "WEBRip", parse.SourceWEBDL: "WEB-DL", parse.SourceBluray: "Blu-ray", parse.SourceRemux: "Remux",
}

func lowerReason(w Want, d, best Decision) string {
	_, key := firstDifference(w, best, d)
	const lead = "Accepted, ranked lower: "
	switch key {
	case keyQuality:
		q, bq := d.Release.Quality, best.Release.Quality
		switch {
		case q.Resolution > 0 && bq.Resolution > 0 && q.Resolution != bq.Resolution:
			return fmt.Sprintf("%s%dp below %dp.", lead, q.Resolution, bq.Resolution)
		case sourceNames[q.Source] != "" && sourceNames[bq.Source] != "":
			return fmt.Sprintf("%s%s below %s.", lead, sourceNames[q.Source], sourceNames[bq.Source])
		}
		return fmt.Sprintf("%s%s below %s.", lead, q.Name, bq.Name)
	case keyRevision:
		return lead + "the best match is a proper or repack."
	case keyCodec:
		return fmt.Sprintf("%s%s; the profile prefers H.265 or AV1.", lead, codecName(d.Release.Codec))
	case keyScore:
		return fmt.Sprintf("%sscores %d on preferred terms against %d.", lead, d.Score, best.Score)
	case keyPack:
		return lead + "a season pack covers every wanted episode."
	case keyIndexer:
		return fmt.Sprintf("%sfrom a lower-priority indexer (%s).", lead, d.IndexerName)
	case keyPublished:
		return lead + "an equal release was posted more recently."
	}
	return lead + "equal to the best match."
}

func joinAnd(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

func containsInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func containsString(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
