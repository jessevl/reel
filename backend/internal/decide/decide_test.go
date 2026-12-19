// @file decide_test.go
// @description Table tests for Evaluate: every case lists the decisions in the order they must come back, each as
// "guid: reason". A reason that starts with neither "Skipped" nor "Held" marks an accepted release.
package decide

import (
	"strings"
	"testing"
	"time"

	"reel/internal/parse"
)

var now = time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)

const gib = int64(1 << 30)

func cand(guid, name string, opts ...func(*Candidate)) Candidate {
	c := Candidate{GUID: guid, IndexerID: "a", IndexerName: "Indexer A", IndexerPriority: 25,
		Release: parse.Parse(name), Size: 2 * gib, PublishedAt: now.Add(-3 * time.Hour)}
	for _, o := range opts {
		o(&c)
	}
	return c
}

func size(b int64) func(*Candidate)        { return func(c *Candidate) { c.Size = b } }
func passworded(c *Candidate)              { c.Password = true }
func undated(c *Candidate)                 { c.PublishedAt = time.Time{} }
func ago(d time.Duration) func(*Candidate) { return func(c *Candidate) { c.PublishedAt = now.Add(-d) } }
func indexer(name string, prio int) func(*Candidate) {
	return func(c *Candidate) { c.IndexerName, c.IndexerPriority = name, prio }
}

func profile(id string) Profile {
	for _, p := range DefaultProfiles() {
		if p.ID == id {
			return p
		}
	}
	panic(id)
}

func with(p Profile, f func(*Profile)) Profile {
	f(&p)
	return p
}

func series(f ...func(*Want)) Want {
	w := Want{Kind: "series", Titles: []string{"Slow Horses"}, Year: 2022, OriginalLanguage: "en", Season: 4,
		Episodes: []int{6}, Now: now}
	for _, o := range f {
		o(&w)
	}
	return w
}

func film(f ...func(*Want)) Want {
	w := Want{Kind: "film", Titles: []string{"Dune Part Two", "Dune: Part Two"}, Year: 2024, OriginalLanguage: "en", Now: now}
	for _, o := range f {
		o(&w)
	}
	return w
}

func quality(name string) *parse.Quality {
	q, ok := parse.QualityByName(name)
	if !ok {
		panic(name)
	}
	return &q
}

const ep = "Slow.Horses.S04E06.1080p.ATVP.WEB-DL.DDP5.1.H.264-NTb"

func TestEvaluate(t *testing.T) {
	hd := profile("hd-1080p")
	hd720 := profile("hd-720p-1080p")
	cases := []struct {
		name   string
		p      Profile
		w      Want
		cands  []Candidate
		expect []string
	}{
		{"a single good release is the best match", hd, series(), []Candidate{cand("a", ep)},
			[]string{"a: Best match."}},
		{"2160p is above an HD profile", hd, series(), []Candidate{cand("a", "Slow.Horses.S04E06.2160p.ATVP.WEB-DL.DV.H.265-FLUX", size(6*gib))},
			[]string{"a: Skipped: 2160p is above this series' quality."}},
		{"720p is below an HD profile", hd, series(), []Candidate{cand("a", "Slow.Horses.S04E06.720p.ATVP.WEB-DL.H.264-NTb", size(gib))},
			[]string{"a: Skipped: 720p is below this series' quality."}},
		{"a film says film", hd, film(), []Candidate{cand("a", "Dune.Part.Two.2024.2160p.WEB-DL.H.265", size(20*gib))},
			[]string{"a: Skipped: 2160p is above this film's quality."}},
		{"same resolution below the lowest names the quality", with(hd, func(p *Profile) { p.Qualities = []string{"WEBDL-1080p", "Bluray-1080p"} }), series(),
			[]Candidate{cand("a", "Slow.Horses.S04E06.1080p.HDTV.x264-GRP")},
			[]string{"a: Skipped: HDTV-1080p is below this series' quality."}},
		{"a gap in the profile", with(hd, func(p *Profile) { p.Qualities = []string{"HDTV-1080p", "Bluray-1080p"} }), series(),
			[]Candidate{cand("a", ep)},
			[]string{"a: Skipped: WEBDL-1080p is not one of this series' qualities."}},
		{"unknown quality", hd, series(), []Candidate{cand("a", "Slow.Horses.S04E06.1080p.x265-GRP")},
			[]string{"a: Skipped: the quality could not be read."}},
		{"unknown quality allowed by Any", profile("any"), series(), []Candidate{cand("a", "Slow.Horses.S04E06.1080p.x265-GRP")},
			[]string{"a: Best match."}},
		{"Any refuses a cam", profile("any"), film(), []Candidate{cand("a", "Dune.Part.Two.2024.HDCAM.x264", size(gib))},
			[]string{"a: Skipped: CAM is not one of this film's qualities."}},
		{"German audio only", with(hd, func(p *Profile) { p.Languages = []string{"en"} }), series(),
			[]Candidate{cand("a", "Slow.Horses.S04E06.GERMAN.1080p.WEB.H264-GRP")},
			[]string{"a: Skipped: German audio only."}},
		{"German DL carries the original", with(hd, func(p *Profile) { p.Languages = []string{"en"} }), series(),
			[]Candidate{cand("a", "Slow.Horses.S04E06.GERMAN.DL.1080p.WEB.H264-GRP")},
			[]string{"a: Best match."}},
		{"a German film in German with en and original", with(hd, func(p *Profile) { p.Languages = []string{"en", "original"} }),
			Want{Kind: "film", Titles: []string{"Das Boot"}, Year: 1981, OriginalLanguage: "de", Now: now},
			[]Candidate{cand("a", "Das.Boot.1981.GERMAN.1080p.BluRay.x264-GRP"), cand("b", "Das.Boot.1981.1080p.BluRay.x264-GRP"), cand("c", "Das.Boot.1981.FRENCH.1080p.BluRay.x264-GRP")},
			[]string{"a: Best match.", "b: Accepted, ranked lower: equal to the best match.", "c: Skipped: French audio only."}},
		{"an English series in German with only en", with(hd, func(p *Profile) { p.Languages = []string{"en", "original"} }), series(),
			[]Candidate{cand("a", "Slow.Horses.S04E06.GERMAN.1080p.WEB.H264-GRP"), cand("b", "Slow.Horses.S04E06.ITA.FRENCH.1080p.WEB.H264-GRP")},
			[]string{"a: Skipped: German audio only.", "b: Skipped: Italian and French audio only."}},
		{"size above a custom limit", with(hd, func(p *Profile) {
			p.Sizes = map[string]SizeLimit{"WEBDL-1080p": {MaxMBPerMin: 64}}
		}), series(func(w *Want) { w.RuntimeMinutes = 64 }),
			[]Candidate{cand("a", ep, size(49*gib/10))},
			[]string{"a: Skipped: 4.9 GB is above 4 GB for WEBDL-1080p."}},
		{"size below the default", hd, series(), []Candidate{cand("a", ep, size(100<<20))},
			[]string{"a: Skipped: 100 MB is below 180 MB for WEBDL-1080p."}},
		{"unknown size is held, not grabbed", hd, series(), []Candidate{cand("a", ep, size(0)), cand("b", "Slow.Horses.S04E06.720p.WEB.H264-GRP", size(0))},
			[]string{"a: Held: the indexer has no size yet. Reel looks again in 15 minutes.", "b: Skipped: 720p is below this series' quality."}},
		{"blocklist", hd, series(func(w *Want) {
			w.Blocklisted = func(guid, name string) bool { return guid == "a" }
		}), []Candidate{cand("a", ep), cand("b", ep)},
			[]string{"b: Best match.", "a: Skipped: on the blocklist."}},
		{"another season", hd, series(), []Candidate{cand("a", "Slow.Horses.S03E06.1080p.WEB.H264-GRP")},
			[]string{"a: Skipped: it is for season 3."}},
		{"specials", hd, series(), []Candidate{cand("a", "Slow.Horses.S00E01.1080p.WEB.H264-GRP")},
			[]string{"a: Skipped: it is for the specials."}},
		{"an episode that is not wanted", hd, series(), []Candidate{cand("a", "Slow.Horses.S04E05.1080p.WEB.H264-GRP")},
			[]string{"a: Skipped: S04E05 is not wanted."}},
		{"a title that does not match", hd, series(func(w *Want) { w.Titles = []string{"The Office", "The Office US"} }),
			[]Candidate{cand("a", "The.Office.UK.S04E06.1080p.WEB.H264-GRP"), cand("b", "The.Office.US.S04E06.1080p.WEB.H264-GRP")},
			[]string{"b: Best match.", "a: Skipped: the title does not match (The Office UK)."}},
		{"a series year far off", hd, series(func(w *Want) { w.Titles = []string{"Shogun"}; w.Year = 1980 }),
			[]Candidate{cand("a", "Shogun.2024.S04E06.1080p.WEB.H264-GRP")},
			[]string{"a: Skipped: it is from 2024, not 1980."}},
		{"a film year one off is fine", hd, film(), []Candidate{cand("a", "Dune.Part.Two.2023.1080p.WEB-DL.H264"), cand("b", "Dune.Part.Two.2021.1080p.WEB-DL.H264")},
			[]string{"a: Best match.", "b: Skipped: it is from 2021, not 2024."}},
		{"an episode is not a film", hd, film(), []Candidate{cand("a", "Dune.Part.Two.S01E01.1080p.WEB-DL.H264")},
			[]string{"a: Skipped: it is a series episode, not a film."}},
		{"a series needs an episode", hd, series(), []Candidate{cand("a", "Slow.Horses.2022.1080p.WEB-DL.H264")},
			[]string{"a: Skipped: no season or episode in the name."}},
		{"upgrade from 720p", hd720, series(func(w *Want) { w.Current = quality("WEBDL-720p") }),
			[]Candidate{cand("a", "Slow.Horses.S04E06.720p.WEB.H264-GRP", size(gib)), cand("b", ep), cand("c", "Slow.Horses.S04E06.720p.HDTV.x264-GRP", size(gib))},
			[]string{"b: Best match.", "a: Skipped: not better than the file you have (WEBDL-720p).", "c: Skipped: not better than the file you have (WEBDL-720p)."}},
		{"a proper of the file you have, under the cutoff", hd720, series(func(w *Want) { w.Current = quality("WEBDL-720p"); w.CurrentRevision = 1 }),
			[]Candidate{cand("a", "Slow.Horses.S04E06.PROPER.720p.WEB.H264-GRP", size(gib))},
			[]string{"a: Best match."}},
		{"the cutoff is met", hd, series(func(w *Want) { w.Current = quality("WEBDL-1080p") }),
			[]Candidate{cand("a", "Slow.Horses.S04E06.1080p.BluRay.x264-GRP", size(3*gib))},
			[]string{"a: Skipped: the file you have (WEBDL-1080p) already meets the quality goal."}},
		{"a repack of the file you have past the cutoff", hd, series(func(w *Want) { w.Current = quality("WEBDL-1080p") }),
			[]Candidate{cand("a", "Slow.Horses.S04E06.REPACK.1080p.WEB.H264-GRP"), cand("b", ep)},
			[]string{"a: Best match.", "b: Skipped: the file you have (WEBDL-1080p) already meets the quality goal."}},
		{"upgrades off", with(hd720, func(p *Profile) { p.Upgrades = false }), series(func(w *Want) { w.Current = quality("WEBDL-720p") }),
			[]Candidate{cand("a", ep)},
			[]string{"a: Skipped: you already have a file (WEBDL-720p) and upgrades are off."}},
		{"blocked term", with(hd, func(p *Profile) { p.Blocked = []string{"HC"} }), series(),
			[]Candidate{cand("a", "Slow.Horses.S04E06.HC.1080p.WEBRip.x264-GRP"), cand("b", "Slow.Horses.S04E06.HCSUB.1080p.WEBRip.x264-GRP")},
			[]string{"a: Skipped: contains 'HC' (blocked).", "b: Skipped: it has subtitles burned into the picture."}},
		{"hardcoded subs when required", with(hd, func(p *Profile) { p.Required = []string{"KORSUB"} }), series(),
			[]Candidate{cand("a", "Slow.Horses.S04E06.KORSUB.1080p.WEBRip.x264-GRP")},
			[]string{"a: Best match."}},
		{"a required term", with(hd, func(p *Profile) { p.Required = []string{"group:NTb", "DDP5.1"} }), series(),
			[]Candidate{cand("a", ep), cand("b", "Slow.Horses.S04E06.1080p.WEB.H264-GGEZ"), cand("c", "Slow.Horses.S04E06.1080p.WEB.AAC.H264-NTb")},
			[]string{"a: Best match.", "b: Skipped: does not contain 'group:NTb' (required).", "c: Skipped: does not contain 'DDP5.1' (required)."}},
		{"minimum age", with(hd, func(p *Profile) { p.MinAge = 30 * time.Minute }), series(),
			[]Candidate{cand("a", ep, ago(12*time.Minute)), cand("b", ep, ago(31*time.Minute)), cand("c", ep, ago(2*time.Hour+5*time.Minute))},
			[]string{"b: Best match.", "c: Accepted, ranked lower: an equal release was posted more recently.", "a: Skipped: posted 12 min ago; waiting 30 min."}},
		{"samples, extras and unreadable names", hd, series(),
			[]Candidate{cand("a", "Slow.Horses.S04E06.1080p.WEB.H264-GRP-sample"), cand("b", "Slow.Horses.S04E06.Featurette.1080p.WEB.H264-GRP"), cand("c", "a7f3c9e1b2d44f0e9a8b7c6d5e4f3a2b")},
			[]string{"a: Skipped: it is a sample.", "b: Skipped: it is an extra, not the episode.", "c: Skipped: the name could not be read."}},
		{"a season pack in an episode search", hd, series(), []Candidate{cand("a", "Slow.Horses.S04.1080p.WEB.H264-GRP", size(12*gib))},
			[]string{"a: Skipped: it is a whole-season pack; single episodes are wanted."}},
		{"a season pack is preferred in a season search", hd, series(func(w *Want) { w.SeasonPack = true; w.Episodes = []int{1, 2, 3, 4, 5, 6} }),
			[]Candidate{cand("a", ep), cand("b", "Slow.Horses.S04.1080p.WEB-DL.H264-GRP", size(12*gib)), cand("c", "Slow.Horses.S04E07.1080p.WEB.H264-GRP")},
			[]string{"b: Best match.", "a: Accepted, ranked lower: a season pack covers every wanted episode.", "c: Skipped: S04E07 is not wanted."}},
		{"a season pack too small for its episodes", hd, series(func(w *Want) { w.SeasonPack = true; w.Episodes = []int{1, 2, 3, 4, 5, 6} }),
			[]Candidate{cand("a", "Slow.Horses.S04.1080p.WEB-DL.H264-GRP", size(gib))},
			[]string{"a: Skipped: 1 GB is below 1.1 GB for WEBDL-1080p."}},
		{"a whole season wanted takes single episodes too", hd, series(func(w *Want) { w.SeasonPack = true; w.Episodes = nil }),
			[]Candidate{cand("a", "Slow.Horses.S04E09.1080p.WEB.H264-GRP"), cand("b", "Slow.Horses.S04.1080p.WEB-DL.H264-GRP", size(20*gib))},
			[]string{"b: Best match.", "a: Accepted, ranked lower: a season pack covers every wanted episode."}},
		{"a multi-season pack", hd, series(func(w *Want) { w.SeasonPack = true; w.Episodes = nil }),
			[]Candidate{cand("a", "Slow.Horses.S01-S04.1080p.WEB.H264-GRP", size(60*gib)), cand("b", "Slow.Horses.S01-S03.1080p.WEB.H264-GRP", size(60*gib))},
			[]string{"a: Best match.", "b: Skipped: it is for seasons 1 to 3."}},
		{"multi-episode releases need every episode wanted", hd, series(func(w *Want) { w.Episodes = []int{6, 7} }),
			[]Candidate{cand("a", "Slow.Horses.S04E06E07.1080p.WEB.H264-GRP", size(4*gib)), cand("b", "Slow.Horses.S04E05-E06.1080p.WEB.H264-GRP", size(4*gib))},
			[]string{"a: Best match.", "b: Skipped: S04E05 is not wanted."}},
		{"WEBRip ranks below WEB-DL", with(hd, func(p *Profile) {}), series(),
			[]Candidate{cand("a", "Slow.Horses.S04E06.1080p.WEBRip.x264-GRP"), cand("b", ep)},
			[]string{"b: Best match.", "a: Accepted, ranked lower: WEBRip below WEB-DL."}},
		{"720p ranks below 1080p", hd720, series(),
			[]Candidate{cand("a", "Slow.Horses.S04E06.720p.WEB.H264-GRP", size(gib)), cand("b", ep)},
			[]string{"b: Best match.", "a: Accepted, ranked lower: 720p below 1080p."}},
		{"a proper ranks first", hd, series(),
			[]Candidate{cand("a", ep), cand("b", "Slow.Horses.S04E06.PROPER.1080p.WEB.H264-GRP")},
			[]string{"b: Best match.", "a: Accepted, ranked lower: the best match is a proper or repack."}},
		{"preferred terms", with(hd, func(p *Profile) {
			p.Codec = CodecAny
			p.Preferred = []Pref{{"group:NTb", 50}, {"service:ATVP", 10}, {"x265", -20}, {"hdr:dv", 5}}
		}), series(),
			[]Candidate{cand("a", "Slow.Horses.S04E06.1080p.WEB.x265-GRP"), cand("b", ep), cand("c", "Slow.Horses.S04E06.1080p.ATVP.WEB-DL.H.264-FLUX")},
			[]string{"b: Best match.", "c: Accepted, ranked lower: scores 10 on preferred terms against 60.", "a: Accepted, ranked lower: scores -20 on preferred terms against 60."}},
		{"an efficient codec wins at the same quality", hd, series(),
			[]Candidate{cand("a", ep), cand("b", "Slow.Horses.S04E06.1080p.ATVP.WEB-DL.DDP5.1.H.265-FLUX"), cand("c", "Slow.Horses.S04E06.1080p.ATVP.WEB-DL.DDP5.1.AV1-GRP")},
			[]string{"b: Best match.", "c: Accepted, ranked lower: equal to the best match.", "a: Accepted, ranked lower: H.264; the profile prefers H.265 or AV1."}},
		{"H.264 is still taken when it is all there is", hd, series(), []Candidate{cand("a", ep)},
			[]string{"a: Best match."}},
		{"a codec never beats a better quality", hd, series(),
			[]Candidate{cand("a", "Slow.Horses.S04E06.1080p.HDTV.x265-GRP"), cand("b", "Slow.Horses.S04E06.1080p.BluRay.x264-GRP")},
			[]string{"b: Best match.", "a: Accepted, ranked lower: HDTV below Blu-ray."}},
		{"a codec ranks above preferred terms", with(hd, func(p *Profile) { p.Preferred = []Pref{{"group:NTb", 50}} }), series(),
			[]Candidate{cand("a", ep), cand("b", "Slow.Horses.S04E06.1080p.ATVP.WEB-DL.DDP5.1.H.265-FLUX")},
			[]string{"b: Best match.", "a: Accepted, ranked lower: H.264; the profile prefers H.265 or AV1."}},
		{"no codec preference: equal", with(hd, func(p *Profile) { p.Codec = CodecAny }), series(),
			[]Candidate{cand("a", ep), cand("b", "Slow.Horses.S04E06.1080p.ATVP.WEB-DL.DDP5.1.H.265-FLUX")},
			[]string{"a: Best match.", "b: Accepted, ranked lower: equal to the best match."}},
		{"a codec does not start an upgrade", hd, series(func(w *Want) { w.Current = quality("WEBDL-1080p") }),
			[]Candidate{cand("a", "Slow.Horses.S04E06.1080p.ATVP.WEB-DL.DDP5.1.H.265-FLUX")},
			[]string{"a: Skipped: the file you have (WEBDL-1080p) already meets the quality goal."}},
		{"indexer priority breaks ties", hd, series(),
			[]Candidate{cand("a", ep, indexer("Indexer B", 30)), cand("b", ep, indexer("Indexer A", 10))},
			[]string{"b: Best match.", "a: Accepted, ranked lower: from a lower-priority indexer (Indexer B)."}},
		{"identical releases keep their order", hd, series(),
			[]Candidate{cand("a", ep), cand("b", ep)},
			[]string{"a: Best match.", "b: Accepted, ranked lower: equal to the best match."}},
		{"daily shows by air date", hd, Want{Kind: "series", Titles: []string{"The Daily Show"}, Year: 1996, AirDates: []string{"2024-11-12"}, Now: now},
			[]Candidate{cand("a", "The.Daily.Show.2024.11.12.Jon.Stewart.1080p.WEB.h264-EDITH", size(gib)), cand("b", "The.Daily.Show.2024.11.13.Guest.1080p.WEB.h264-EDITH", size(gib))},
			[]string{"a: Best match.", "b: Skipped: the episode of 2024-11-13 is not wanted."}},
		{"anime by absolute number", hd, Want{Kind: "series", Titles: []string{"One Piece"}, Season: 21, Episodes: []int{1071}, AbsoluteEpisodes: []int{1071}, OriginalLanguage: "ja", Now: now},
			[]Candidate{cand("a", "[SubsPlease] One Piece - 1071 (1080p) [ABCD1234].mkv", size(gib)), cand("b", "[SubsPlease] One Piece - 1072 (1080p) [ABCD1234].mkv", size(gib))},
			[]string{"a: Best match.", "b: Skipped: episode 1072 is not wanted."}},
		{"rejected keep their given order", hd, series(),
			[]Candidate{cand("z", "Slow.Horses.S03E06.1080p.WEB.H264-GRP"), cand("y", "Slow.Horses.S02E06.1080p.WEB.H264-GRP"), cand("x", ep)},
			[]string{"x: Best match.", "z: Skipped: it is for season 3.", "y: Skipped: it is for season 2."}},
		{"remux sizes", profile("ultra-hd"), film(),
			[]Candidate{cand("a", "Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.DV.HDR10.HEVC.TrueHD.7.1.Atmos-FGT", size(70*gib)), cand("b", "Dune.Part.Two.2024.2160p.WEB-DL.DDP5.1.Atmos.DV.H.265-FLUX", size(20*gib)), cand("c", "Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.HEVC-FGT", size(5*gib))},
			[]string{"a: Best match.", "b: Accepted, ranked lower: WEB-DL below Remux.", "c: Skipped: 5 GB is below 10.7 GB for Remux-2160p."}},
	}
	if len(cases) < 30 {
		t.Fatalf("want at least 30 cases, have %d", len(cases))
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Evaluate(c.p, c.w, c.cands)
			if len(got) != len(c.cands) {
				t.Fatalf("got %d decisions for %d candidates", len(got), len(c.cands))
			}
			lines := make([]string, len(got))
			for i, d := range got {
				lines[i] = d.GUID + ": " + d.Reason
				if d.Accepted == (strings.HasPrefix(d.Reason, "Skipped") || strings.HasPrefix(d.Reason, "Held")) {
					t.Errorf("%s: accepted=%v does not fit its reason", d.GUID, d.Accepted)
				}
				if d.Held != strings.HasPrefix(d.Reason, "Held") {
					t.Errorf("%s: held=%v does not fit its reason", d.GUID, d.Held)
				}
			}
			if strings.Join(lines, "\n") != strings.Join(c.expect, "\n") {
				t.Errorf("got\n  %s\nwant\n  %s", strings.Join(lines, "\n  "), strings.Join(c.expect, "\n  "))
			}
		})
	}
}

func TestScoreIsSetOnRejectedToo(t *testing.T) {
	p := with(profile("hd-1080p"), func(p *Profile) { p.Preferred = []Pref{{"group:NTb", 7}} })
	got := Evaluate(p, series(), []Candidate{cand("a", "Slow.Horses.S03E06.1080p.ATVP.WEB-DL.H.264-NTb")})
	if got[0].Accepted || got[0].Score != 7 {
		t.Fatalf("%+v", got[0])
	}
}

func TestProfiles(t *testing.T) {
	ps := DefaultProfiles()
	ids := []string{"hd-1080p", "hd-720p-1080p", "ultra-hd", "any"}
	if len(ps) != len(ids) {
		t.Fatalf("%d profiles", len(ps))
	}
	for i, p := range ps {
		if p.ID != ids[i] || p.Name == "" || !p.Upgrades {
			t.Errorf("profile %d: %+v", i, p)
		}
		for _, n := range append(p.Qualities, p.Cutoff) {
			if _, ok := parse.QualityByName(n); !ok {
				t.Errorf("%s: unknown quality %q", p.ID, n)
			}
		}
		if c, _ := parse.QualityByName(p.Cutoff); !p.Allows(c) {
			t.Errorf("%s: the cutoff must be allowed", p.ID)
		}
	}
	for _, q := range parse.Qualities {
		if _, ok := DefaultSizes[q.Name]; !ok {
			t.Errorf("no default size for %s", q.Name)
		}
	}
	anyP := ps[3]
	for _, n := range []string{"CAM", "TELESYNC", "TELECINE", "WORKPRINT"} {
		if anyP.Allows(*quality(n)) {
			t.Errorf("Any allows %s", n)
		}
	}
	if !anyP.Allows(*quality("Remux-2160p")) || !anyP.Allows(*quality("SDTV")) {
		t.Error("Any must allow the rest")
	}
	hd := ps[0]
	if hd.MeetsCutoff(*quality("WEBRip-1080p")) || !hd.MeetsCutoff(*quality("WEBDL-1080p")) || !hd.MeetsCutoff(*quality("Bluray-1080p")) {
		t.Error("HD-1080p cutoff")
	}
	noCutoff := Profile{Qualities: []string{"WEBDL-720p", "Bluray-1080p"}}
	if noCutoff.MeetsCutoff(*quality("WEBDL-720p")) || !noCutoff.MeetsCutoff(*quality("Bluray-1080p")) {
		t.Error("without a cutoff the best allowed quality is the goal")
	}
	if (Profile{}).MeetsCutoff(*quality("Remux-2160p")) {
		t.Error("an empty profile has no goal")
	}
	if !(Profile{Qualities: []string{"webdl-1080p"}}).Allows(*quality("WEBDL-1080p")) {
		t.Error("Allows ignores case")
	}
}

func TestMatchTerm(t *testing.T) {
	r := parse.Parse("Slow.Horses.S04E06.2160p.ATVP.WEB-DL.DDP5.1.Atmos.DV.HDR10.H.265-NTb")
	for _, c := range []struct {
		term string
		want bool
	}{
		{"ATVP", true}, {"atvp", true}, {"WEB-DL", true}, {"web dl", true}, {"web.dl", true}, {"DDP5.1", true},
		{"DDP5", true}, {"DDP", false}, {"Horses", true}, {"Horse", false}, {"slow horses", true},
		{"group:ntb", true}, {"group:FLUX", false}, {"service:ATVP", true}, {"service:NF", false},
		{"hdr:dv", true}, {"hdr:hdr10", true}, {"hdr:hlg", false}, {"codec:h265", true}, {"codec:x265", true},
		{"codec:h264", false}, {"audio:atmos", true}, {"audio:eac3", true}, {"audio:truehd", false},
		{"source:webdl", true}, {"lang:de", false}, {"", false}, {"  ", false}, {"DTS:X", false},
	} {
		if got := matchTerm(c.term, r); got != c.want {
			t.Errorf("matchTerm(%q) = %v, want %v", c.term, got, c.want)
		}
	}
	if !matchTerm("HC", parse.Parse("Film.2024.HC.1080p.WEBRip")) || matchTerm("HC", parse.Parse("Film.2024.HCSUB.1080p.WEBRip")) {
		t.Error("HC must match as a whole word")
	}
	if !matchTerm("DTS:X", parse.Parse("Film.2024.1080p.BluRay.DTS:X.7.1-GRP")) {
		t.Error("an unknown prefix is a plain term")
	}
}

func TestFormatting(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		want string
	}{
		{30 * time.Second, "under 1 min"}, {12 * time.Minute, "12 min"}, {time.Hour, "1 h"},
		{90 * time.Minute, "1 h 30 min"}, {72 * time.Hour, "3 days"},
	} {
		if got := duration(c.d); got != c.want {
			t.Errorf("duration(%v) = %q, want %q", c.d, got, c.want)
		}
	}
	if a, b := sizePair(4.96*float64(gib), 5*float64(gib)); a == b {
		t.Errorf("sizePair must tell them apart: %s %s", a, b)
	}
	if got := joinAnd([]string{"German", "French", "Italian"}); got != "German, French and Italian" {
		t.Error(got)
	}
}

// aired sets when the wanted episodes aired, by number.
func aired(at map[int]time.Time) func(*Want) { return func(w *Want) { w.AirTimes = at } }

func TestSafetyChecks(t *testing.T) {
	hd := profile("hd-1080p")
	anyP := profile("any")
	cases := []struct {
		name   string
		p      Profile
		w      Want
		cands  []Candidate
		expect []string
	}{
		{"passworded", hd, series(), []Candidate{cand("a", ep, passworded), cand("b", ep)},
			[]string{"b: Best match.", "a: Skipped: the indexer marks it passworded."}},
		{"a program at the end of the name", hd, series(),
			[]Candidate{cand("a", "Slow.Horses.S04E06.1080p.WEB-DL.H.265-RlsGrp.exe"), cand("b", "Slow.Horses.S04E06.1080p.WEB.H264-GRP.mkv.scr")},
			[]string{"a: Skipped: the post holds a program (.exe), not only video.", "b: Skipped: the post holds a program (.scr), not only video."}},
		{"a program in a quoted subject", hd, series(), []Candidate{cand("a", `Slow.Horses.S04E06.1080p.WEB.H264-GRP "Slow.Horses.S04E06.mkv.EXE" yEnc`)},
			[]string{"a: Skipped: the post holds a program (.exe), not only video."}},
		{"bat inside a word is not a program", anyP, Want{Kind: "film", Titles: []string{"The Batman"}, Year: 2022, OriginalLanguage: "en", Now: now},
			[]Candidate{cand("a", "The.Batman.2022.1080p.WEB-DL.H264-GRP", size(4*gib))},
			[]string{"a: Best match."}},
		{"posted well before the episode aired", hd, series(aired(map[int]time.Time{6: now.Add(-3*time.Hour + 32*time.Hour)})),
			[]Candidate{cand("a", ep)},
			[]string{"a: Skipped: posted 32 hours before the episode aired. Most likely a fake."}},
		{"days before the episode aired", hd, series(aired(map[int]time.Time{6: now.Add(5 * 24 * time.Hour)})),
			[]Candidate{cand("a", ep)},
			[]string{"a: Skipped: posted 5 days before the episode aired. Most likely a fake."}},
		{"within the 24-hour grace", hd, series(aired(map[int]time.Time{6: now.Add(20 * time.Hour)})),
			[]Candidate{cand("a", ep)},
			[]string{"a: Best match."}},
		{"posted after it aired", hd, series(aired(map[int]time.Time{6: now.Add(-48 * time.Hour)})),
			[]Candidate{cand("a", ep)},
			[]string{"a: Best match."}},
		{"a season pack before the last episode aired", hd,
			series(func(w *Want) { w.SeasonPack = true; w.Episodes = []int{5, 6} }, aired(map[int]time.Time{5: now.Add(-7 * 24 * time.Hour), 6: now.Add(3 * 24 * time.Hour)})),
			[]Candidate{cand("a", "Slow.Horses.S04.1080p.WEB-DL.H264-GRP", size(6*gib))},
			[]string{"a: Skipped: posted 3 days before the last episode aired. Most likely a fake."}},
		{"a daily show posted before its date", hd, Want{Kind: "series", Titles: []string{"The Daily Show"}, Year: 1996, AirDates: []string{"2026-11-16"}, Now: now},
			[]Candidate{cand("a", "The.Daily.Show.2026.11.16.Guest.1080p.WEB.h264-EDITH", size(gib))},
			[]string{"a: Skipped: posted 39 hours before the episode aired. Most likely a fake."}},
		{"a film not out anywhere yet", hd, film(func(w *Want) { w.ReleasedAt = now.Add(12 * 24 * time.Hour) }),
			[]Candidate{cand("a", "Dune.Part.Two.2024.1080p.WEB-DL.H264", size(8*gib))},
			[]string{"a: Skipped: posted 12 days before the film comes out. Most likely a fake."}},
		{"a film that is out is not checked", hd, film(func(w *Want) { w.ReleasedAt = now.Add(-200 * 24 * time.Hour) }),
			[]Candidate{cand("a", "Dune.Part.Two.2024.1080p.WEB-DL.H264", size(8*gib), ago(400*24*time.Hour))},
			[]string{"a: Best match."}},
		{"far too small for the runtime", anyP, series(func(w *Want) { w.RuntimeMinutes = 50 }),
			[]Candidate{cand("a", "Slow.Horses.S04E06.1080p.WEB-DL.x265-GRP", size(38<<20)), cand("b", "Slow.Horses.S04E06.1080p.WEB-DL.x265-GRP", size(300<<20))},
			[]string{"b: Best match.", "a: Skipped: 38 MB is far too small for a 50 minute episode."}},
		{"too small for a double episode", anyP, series(func(w *Want) { w.RuntimeMinutes = 50; w.Episodes = []int{6, 7} }),
			[]Candidate{cand("a", "Slow.Horses.S04E06E07.1080p.WEB-DL.x265-GRP", size(80<<20))},
			[]string{"a: Skipped: 80 MB is far too small for 2 episodes of 50 minutes."}},
		{"too small for a film of unknown length", anyP, film(),
			[]Candidate{cand("a", "Dune.Part.Two.2024.1080p.WEB-DL.H264", size(12<<20))},
			[]string{"a: Skipped: 12 MB is far too small for a film."}},
		{"no posting date is held", hd, series(), []Candidate{cand("a", ep, undated), cand("b", ep)},
			[]string{"b: Best match.", "a: Held: the indexer has no posting date yet. Reel looks again in 15 minutes."}},
		{"held says the RSS interval", hd, series(func(w *Want) { w.Recheck = time.Hour }), []Candidate{cand("a", ep, size(0))},
			[]string{"a: Held: the indexer has no size yet. Reel looks again in 1 hour."}},
		{"a skip outranks a hold", hd, series(), []Candidate{cand("a", ep, size(0), passworded)},
			[]string{"a: Skipped: the indexer marks it passworded."}},
		{"held come after accepted and before skipped", hd, series(),
			[]Candidate{cand("a", "Slow.Horses.S03E06.1080p.WEB.H264-GRP"), cand("b", ep, size(0)), cand("c", ep)},
			[]string{"c: Best match.", "b: Held: the indexer has no size yet. Reel looks again in 15 minutes.", "a: Skipped: it is for season 3."}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Evaluate(c.p, c.w, c.cands)
			lines := make([]string, len(got))
			for i, d := range got {
				lines[i] = d.GUID + ": " + d.Reason
				if d.Held != strings.HasPrefix(d.Reason, "Held") || (d.Held && d.Accepted) {
					t.Errorf("%s: held=%v accepted=%v does not fit its reason", d.GUID, d.Held, d.Accepted)
				}
			}
			if strings.Join(lines, "\n") != strings.Join(c.expect, "\n") {
				t.Errorf("got\n  %s\nwant\n  %s", strings.Join(lines, "\n  "), strings.Join(c.expect, "\n  "))
			}
		})
	}
}
