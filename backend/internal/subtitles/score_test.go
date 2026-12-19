// @file score_test.go
// @description Tests the score of a subtitle candidate: a hash match, the same release group and source, another
// release, another frame rate, machine translation, hearing-impaired cues, the refusals (forced, another title,
// another episode) and the pass marks (70 film, 90 episode), with the reason sentence for each.
package subtitles

import (
	"strings"
	"testing"
)

func TestScore(t *testing.T) {
	ep := Video{Kind: "episode", Titles: []string{"Severance"}, Year: 2022, Season: 2, Episode: 7, FPS: 23.976,
		ReleaseName: "Severance.S02E07.1080p.ATVP.WEB-DL.DDP5.1.H.265-NTb.mkv"}
	film := Video{Kind: "film", Titles: []string{"The Lantern"}, Year: 2010, FPS: 23.976,
		ReleaseName: "The.Lantern.2010.1080p.BluRay.x264-GRP.mkv"}
	cases := []struct {
		name     string
		v        Video
		c        Candidate
		min, max int
		pass     bool
		refused  bool
		reason   string
		tag      string
	}{
		{"hash match", ep, Candidate{HashMatch: true, MatchedByID: true}, 100, 100, true, false, "exact file (hash match)", ""},
		{"hash match with HI cues", ep, Candidate{HashMatch: true, HearingImpaired: true}, 98, 98, true, false, "hash match", "Hearing impaired"},
		{"same group and source", ep, Candidate{MatchedByID: true, Releases: []string{"Severance.S02E07.Chikhai.Bardo.1080p.ATVP.WEB-DL-NTb"}}, 90, 99, true, false, "Same release group and source.", ""},
		{"other release", ep, Candidate{Title: "Severance", Season: 2, Episode: 7, Releases: []string{"Severance.S02E07.720p.HDTV.x264-ETHEL"}}, 60, 89, false, false, "Different release; may need a timing fix. Below the pass mark", ""},
		{"other frame rate", ep, Candidate{MatchedByID: true, FPS: 25, Releases: []string{"Severance.S02E07.WEBRip.x264-ION10"}}, 0, 89, false, false, "Different release and frame rate (25).", ""},
		{"machine translated", film, Candidate{MatchedByID: true, Machine: true, Releases: []string{"The.Lantern.2010.1080p.BluRay.x264-GRP"}}, 70, 85, true, false, "exact release", "Machine translated"},
		{"film exact release", film, Candidate{MatchedByID: true, Releases: []string{"The.Lantern.2010.1080p.BluRay.x264-GRP"}}, 95, 100, true, false, "Made for this exact release.", ""},
		{"film other release", film, Candidate{Title: "The Lantern", Year: 2010, Releases: []string{"The.Lantern.2010.720p.WEB.x264-OTHER"}}, 40, 69, false, false, "Different release", ""},
		{"forced", film, Candidate{Forced: true, HashMatch: true}, 0, 0, false, true, "foreign parts", "Forced"},
		{"another title", film, Candidate{Title: "The Lantern Returns"}, 0, 0, false, true, "another title", ""},
		{"another episode", ep, Candidate{Title: "Severance", Season: 2, Episode: 8}, 0, 0, false, true, "another episode (S02E08)", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Score(c.v, c.c, PassMark(c.v.Kind, 0, 0))
			t.Logf("%d %v %s", s.Score, s.Tags, s.Reason)
			if s.Score < c.min || s.Score > c.max {
				t.Errorf("score %d, want %d–%d (%s)", s.Score, c.min, c.max, s.Reason)
			}
			if s.Pass != c.pass || s.Refused != c.refused {
				t.Errorf("pass %v refused %v, want %v %v", s.Pass, s.Refused, c.pass, c.refused)
			}
			if !strings.Contains(s.Reason, c.reason) {
				t.Errorf("reason %q lacks %q", s.Reason, c.reason)
			}
			if c.tag != "" && !strings.Contains(strings.Join(s.Tags, ","), c.tag) {
				t.Errorf("tags %v lack %q", s.Tags, c.tag)
			}
		})
	}
}

func TestPassMarks(t *testing.T) {
	if PassMark("film", 0, 0) != 70 || PassMark("episode", 0, 0) != 90 || PassMark("film", 60, 95) != 60 || PassMark("episode", 60, 95) != 95 {
		t.Error("pass marks")
	}
}

func TestClearlyBetter(t *testing.T) {
	if clearlyBetter(Scored{Score: 80}, 75) || !clearlyBetter(Scored{Score: 85}, 75) || !clearlyBetter(Scored{Score: 97, Candidate: Candidate{HashMatch: true}}, 92) {
		t.Error("clearly better")
	}
}
