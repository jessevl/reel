// @file identity_test.go
// @description Tests the same-release check: a turned-down file's fingerprint recognises its release under another
// name (by group, or by a fitting size when a group is unknown), and lets different groups, sources, resolutions,
// codecs, episodes, years, editions and fixes through.
// Used by: go test.
package decide

import (
	"strings"
	"testing"

	"reel/internal/parse"
)

func print(name string, size int64, f ...func(*Fingerprint)) Fingerprint {
	fp := FingerprintOf(parse.Parse(name), size)
	for _, o := range f {
		o(&fp)
	}
	return fp
}

func TestFingerprintRecognisesTheSameReleaseUnderAnotherName(t *testing.T) {
	const ep = "Slow.Horses.S04E06.1080p.WEB-DL.DDP5.1.H.264-NTb"
	byGroup := print("Slow Horses - S04E06 - Hello [WEBDL-1080p][h264]-NTb", 0)
	noGroup := print("Slow Horses - S04E06 - Hello", 2*gib, func(f *Fingerprint) { f.Resolution, f.Codec = 1080, "h264" })
	filmPrint := print("Dune.Part.Two.2024.1080p.BluRay.x264-SPARKS", 0)
	filmNoGroup := print("Dune Part Two (2024)", 8*gib, func(f *Fingerprint) { f.Resolution = 1080 })

	for _, tc := range []struct {
		name string
		fp   Fingerprint
		film bool
		cand string
		size int64
		want bool
	}{
		{"same group and quality, other name", byGroup, false, ep, 2 * gib, true},
		{"group is case-blind", byGroup, false, "slow.horses.s04e06.1080p.web-dl.h264-ntb", gib, true},
		{"another group", byGroup, false, "Slow.Horses.S04E06.1080p.WEB-DL.H264-GRP", 2 * gib, false},
		{"another resolution", byGroup, false, "Slow.Horses.S04E06.720p.WEB-DL.H264-NTb", 2 * gib, false},
		{"another source", byGroup, false, "Slow.Horses.S04E06.1080p.BluRay.H264-NTb", 2 * gib, false},
		{"another codec", byGroup, false, "Slow.Horses.S04E06.1080p.WEB-DL.H265-NTb", 2 * gib, false},
		{"another episode", byGroup, false, "Slow.Horses.S04E05.1080p.WEB-DL.H264-NTb", 2 * gib, false},
		{"another season", byGroup, false, "Slow.Horses.S03E06.1080p.WEB-DL.H264-NTb", 2 * gib, false},
		{"a season pack", byGroup, false, "Slow.Horses.S04.1080p.WEB-DL.H264-NTb", 2 * gib, false},
		{"a proper of it is a fix, not the same", byGroup, false, "Slow.Horses.S04E06.PROPER.1080p.WEB-DL.H264-NTb", 2 * gib, false},
		{"no group, a size that fits", noGroup, false, "Slow.Horses.S04E06.1080p.WEB-DL.H264-GRP", 2*gib + gib/20, true},
		{"no group, a size that is far off", noGroup, false, "Slow.Horses.S04E06.1080p.WEB-DL.H264-GRP", 3 * gib, false},
		{"no group, much smaller", noGroup, false, "Slow.Horses.S04E06.1080p.WEB-DL.H264-GRP", gib, false},
		{"no group, candidate size unknown", noGroup, false, "Slow.Horses.S04E06.1080p.WEB-DL.H264-GRP", 0, false},
		{"no group, a different resolution at the same size", noGroup, false, "Slow.Horses.S04E06.2160p.WEB-DL.H264-GRP", 2 * gib, false},
		{"film, same release", filmPrint, true, "Dune.Part.Two.2024.1080p.BluRay.x264-SPARKS", 8 * gib, true},
		{"film, another group", filmPrint, true, "Dune.Part.Two.2024.1080p.BluRay.x264-YIFY", 8 * gib, false},
		{"film, another year", filmPrint, true, "Dune.Part.Two.2021.1080p.BluRay.x264-SPARKS", 8 * gib, false},
		{"film, another edition", filmPrint, true, "Dune.Part.Two.2024.Extended.1080p.BluRay.x264-SPARKS", 8 * gib, false},
		{"film, an episode is not it", filmPrint, true, "Dune.S01E01.1080p.BluRay.x264-SPARKS", 8 * gib, false},
		{"film without a group, by size", filmNoGroup, true, "Dune.Part.Two.2024.1080p.WEB-DL.H265-ABC", 8*gib + gib/10, true},
		{"film without a group, another size", filmNoGroup, true, "Dune.Part.Two.2024.1080p.WEB-DL.H265-ABC", 14 * gib, false},
	} {
		got := tc.fp.Matches(tc.film, parse.Parse(tc.cand), tc.size)
		if got != tc.want {
			t.Errorf("%s: Matches = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAFingerprintThatKnowsTooLittleMatchesNothing(t *testing.T) {
	for _, fp := range []Fingerprint{
		{},
		{Season: 4, Episodes: []int{6}, Group: "ntb"},     // no resolution
		{Season: 4, Episodes: []int{6}, Resolution: 1080}, // no group and no size
		print("Slow Horses S04E06 1080p", 0),              // same
	} {
		if fp.Usable() || fp.Matches(false, parse.Parse("Slow.Horses.S04E06.1080p.WEB-DL.H264-NTb"), 2*gib) {
			t.Errorf("%+v should match nothing", fp)
		}
	}
}

func TestADailyShowIsMatchedByItsAirDate(t *testing.T) {
	fp := print("Late.Show.2024.11.12.1080p.WEB.H264-GRP", 0)
	if !fp.Matches(false, parse.Parse("Late.Show.2024.11.12.1080p.WEB.H264-GRP"), gib) {
		t.Error("the same dated release was not matched")
	}
	if fp.Matches(false, parse.Parse("Late.Show.2024.11.13.1080p.WEB.H264-GRP"), gib) {
		t.Error("another day matched")
	}
}

func TestEvaluateSkipsAReleaseTurnedDownUnderAnotherName(t *testing.T) {
	turned := print("Slow Horses - S04E06 - Hello [WEBDL-1080p]-NTb", 0)
	w := series(func(w *Want) { w.TurnedDown = []Fingerprint{turned} })
	ds := Evaluate(profile("hd-1080p"), w, []Candidate{
		cand("a", "Slow.Horses.S04E06.1080p.WEB-DL.H264-NTb"),
		cand("b", "Slow.Horses.S04E06.1080p.WEB-DL.H264-GRP"),
	})
	if len(ds) != 2 || ds[0].GUID != "b" || !ds[0].Accepted {
		t.Fatalf("decisions: %+v", ds)
	}
	if ds[1].GUID != "a" || !strings.Contains(ds[1].Reason, "same release as one turned down") {
		t.Errorf("the turned-down release: %q", ds[1].Reason)
	}
}
