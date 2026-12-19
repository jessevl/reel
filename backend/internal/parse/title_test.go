// @file title_test.go
// @description Tests title normalizing and matching, including the country-qualifier rule.
package parse

import "testing"

func TestNormalizeTitle(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Slow Horses", "slow horses"},
		{"The Office", "office"},
		{"A Quiet Place", "quiet place"},
		{"An Officer and a Gentleman", "officer and a gentleman"},
		{"Law & Order", "law and order"},
		{"Amélie", "amelie"},
		{"Shōgun", "shogun"},
		{"Pokémon", "pokemon"},
		{"Marvel's Agents of S.H.I.E.L.D.", "marvels agents of shield"},
		{"Marvels Agents of S H I E L D", "marvels agents of shield"},
		{"Mission: Impossible – Dead Reckoning", "mission impossible dead reckoning"},
		{"Dune (2021)", "dune"},
		{"9-1-1", "9 1 1"},
		{"  The   Bear  ", "bear"},
		{"The", "the"},
		{"Ocean’s Eleven", "oceans eleven"},
		{"Blade Runner 2049", "blade runner 2049"},
		{"Æon Flux", "aeon flux"},
		{"Straße", "strasse"},
		{"", ""},
	} {
		if got := NormalizeTitle(c.in); got != c.want {
			t.Errorf("NormalizeTitle(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTitleMatches(t *testing.T) {
	for _, c := range []struct {
		release string
		cands   []string
		want    bool
	}{
		{"Slow Horses", []string{"Slow Horses"}, true},
		{"slow horses", []string{"Slow Horses"}, true},
		{"Marvels Agents of S H I E L D", []string{"Marvel's Agents of S.H.I.E.L.D."}, true},
		{"Shrinking US", []string{"Shrinking"}, true},
		{"Doctor Who 2005", []string{"Doctor Who"}, true},
		{"The Office UK", []string{"The Office", "The Office US"}, false},
		{"The Office US", []string{"The Office", "The Office US"}, true},
		{"The Office UK", []string{"The Office"}, true},
		{"Slow Horses UK", []string{"Fast Horses"}, false},
		{"Shogun", []string{"Shōgun", "Shogun 2024"}, true},
		{"La Casa de Papel", []string{"Money Heist", "La Casa de Papel"}, true},
		{"Slow", []string{"Slow Horses"}, false},
		{"", []string{""}, false},
		{"Slow Horses", nil, false},
		{"Shrinking FR", []string{"Shrinking"}, false},
	} {
		if got := TitleMatches(c.release, c.cands...); got != c.want {
			t.Errorf("TitleMatches(%q, %q) = %v, want %v", c.release, c.cands, got, c.want)
		}
	}
}
