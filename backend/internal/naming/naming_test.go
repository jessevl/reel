// @file naming_test.go
// @description Golden names for the awkward titles libraries actually hold (unicode, colons, slashes, question marks, trailing dots), the 200-byte cap, NFO XML and the file guards.
package naming

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestClean(t *testing.T) {
	cases := map[string]string{
		"Shōgun":                     "Shōgun",
		"Star Wars: Andor":           "Star Wars - Andor",
		"10:30 Train":                "10-30 Train",
		"AC/DC: Let There Be Rock":   "ACDC - Let There Be Rock",
		"What If...?":                "What If",
		"Mr. Robot":                  "Mr. Robot",
		"S.W.A.T.":                   "S.W.A.T",
		`Who "Is" <It>? | *Now*\`:    "Who Is It Now",
		"  Lots   of\tspace  ":       "Lots of space",
		".hidden":                    "hidden",
		"Amélie":                     "Amélie",
		"千と千尋の神隠し":                   "千と千尋の神隠し",
		"Line\nbreak\x00":            "Line break",
		"???":                        "",
		"Mission: Impossible – 2023": "Mission - Impossible – 2023",
	}
	for in, want := range cases {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFolders(t *testing.T) {
	cases := []struct{ got, want string }{
		{SeriesFolder("Slow Horses", 2022, 95480), "Slow Horses (2022) [tmdbid-95480]"},
		{SeriesFolder("Shōgun", 2024, 126308), "Shōgun (2024) [tmdbid-126308]"},
		{SeriesFolder("Star Wars: Andor", 2022, 83867), "Star Wars - Andor (2022) [tmdbid-83867]"},
		{SeriesFolder("Mr. Robot", 0, 62560), "Mr. Robot [tmdbid-62560]"},
		{SeriesFolder("Untagged", 2020, 0), "Untagged (2020)"},
		{SeriesFolder("???", 2020, 1), "Untitled (2020) [tmdbid-1]"},
		{FilmFolder("Conclave", 2024, 974576), "Conclave (2024) [tmdbid-974576]"},
		{FilmFolder("AC/DC: Let There Be Rock", 1980, 42), "ACDC - Let There Be Rock (1980) [tmdbid-42]"},
		{SeasonFolder(4), "Season 04"},
		{SeasonFolder(12), "Season 12"},
		{SeasonFolder(0), "Specials"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}

func TestEpisodeFile(t *testing.T) {
	cases := []struct{ got, want string }{
		{EpisodeFile("Slow Horses", 2022, 4, []int{3}, "Bad Tradecraft", "WEBDL-1080p", ".mkv"),
			"Slow Horses (2022) - S04E03 - Bad Tradecraft [WEBDL-1080p].mkv"},
		{EpisodeFile("Slow Horses", 2022, 4, []int{3, 4}, "Bad Tradecraft", "WEBDL-1080p", ".mkv"),
			"Slow Horses (2022) - S04E03-E04 - Bad Tradecraft [WEBDL-1080p].mkv"},
		{EpisodeFile("Shōgun", 2024, 1, []int{5, 3, 4}, "Broken to the Fist", "", "mkv"),
			"Shōgun (2024) - S01E03-E05 - Broken to the Fist.mkv"},
		{EpisodeFile("Star Wars: Andor", 2022, 1, []int{1}, "Kassa", "Bluray-2160p", ".MKV"),
			"Star Wars - Andor (2022) - S01E01 - Kassa [Bluray-2160p].mkv"},
		{EpisodeFile("Mr. Robot", 2015, 2, []int{1}, "eps2.0_unm4sk-pt1.tc", "WEBDL-720p", ".mp4"),
			"Mr. Robot (2015) - S02E01 - eps2.0_unm4sk-pt1.tc [WEBDL-720p].mp4"},
		{EpisodeFile("Who's Asking?", 0, 0, []int{1}, "", "", ".mkv"),
			"Who's Asking - S00E01.mkv"},
		{EpisodeFile("One Piece", 1999, 1, []int{1071}, "Luffy's Peak", "HDTV-1080p", ".mkv"),
			"One Piece (1999) - S01E1071 - Luffy's Peak [HDTV-1080p].mkv"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got  %q\nwant %q", c.got, c.want)
		}
	}
}

func TestLongNamesTruncated(t *testing.T) {
	title := strings.Repeat("Ōkami no ", 40)
	name := EpisodeFile("Slow Horses", 2022, 4, []int{3}, title, "WEBDL-1080p", ".mkv")
	if len(name) > MaxNameBytes || !utf8.ValidString(name) {
		t.Fatalf("len %d valid %v: %q", len(name), utf8.ValidString(name), name)
	}
	if !strings.HasPrefix(name, "Slow Horses (2022) - S04E03 - Ōkami no") || !strings.HasSuffix(name, "… [WEBDL-1080p].mkv") {
		t.Errorf("name = %q", name)
	}
	long := strings.Repeat("Very Long Series Name ", 20)
	name = EpisodeFile(long, 2022, 1, []int{1}, "Pilot", "WEBDL-1080p", ".mkv")
	if len(name) > MaxNameBytes || !strings.HasSuffix(name, "… (2022) - S01E01 - Pilot [WEBDL-1080p].mkv") {
		t.Errorf("long series = %d %q", len(name), name)
	}
	film := FilmFile(strings.Repeat("ß", 150), 2001, "Director's Cut", "Bluray-1080p", ".mkv")
	if len(film) > MaxNameBytes || !utf8.ValidString(film) || !strings.HasSuffix(film, "(2001) {edition-Director's Cut} [Bluray-1080p].mkv") {
		t.Errorf("film = %d %q", len(film), film)
	}
}

func TestFilmFile(t *testing.T) {
	cases := []struct{ got, want string }{
		{FilmFile("Conclave", 2024, "", "WEBDL-1080p", ".mkv"), "Conclave (2024) [WEBDL-1080p].mkv"},
		{FilmFile("Blade Runner", 1982, "Final Cut", "Bluray-1080p", ".mkv"), "Blade Runner (1982) {edition-Final Cut} [Bluray-1080p].mkv"},
		{FilmFile("Star Wars: Episode IV – A New Hope", 1977, "", "", ".mp4"), "Star Wars - Episode IV – A New Hope (1977).mp4"},
		{FilmFile("What If...?", 0, "{Odd}", "", ".mkv"), "What If {edition-Odd}.mkv"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got  %q\nwant %q", c.got, c.want)
		}
	}
}

func TestSidecarSubtitle(t *testing.T) {
	v := "/lib/Films/Conclave (2024) [tmdbid-974576]/Conclave (2024) [WEBDL-1080p].mkv"
	base := strings.TrimSuffix(v, ".mkv")
	cases := []struct{ got, want string }{
		{SidecarSubtitle(v, "nl", false, false, ".srt"), base + ".nl.srt"},
		{SidecarSubtitle(v, "en", true, false, ".srt"), base + ".en.forced.srt"},
		{SidecarSubtitle(v, "en", false, true, "srt"), base + ".en.sdh.srt"},
		{SidecarSubtitle(v, "", false, false, ".vtt"), base + ".vtt"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got  %q\nwant %q", c.got, c.want)
		}
	}
}

func TestShowNFO(t *testing.T) {
	got := string(ShowNFO{
		Title: "Slow Horses", Plot: "Agents & <rejects>", Premiered: "2022-04-01", Status: "Continuing",
		Studio: "Apple TV+", Year: 2022, Genres: []string{"Drama", "Crime"}, Rating: 8.04,
		IDs: IDs{TMDB: 95480, IMDB: "tt5875444", TVDB: 393483},
	}.XML())
	want := `<?xml version="1.0" encoding="UTF-8"?>
<tvshow>
  <title>Slow Horses</title>
  <plot>Agents &amp; &lt;rejects&gt;</plot>
  <premiered>2022-04-01</premiered>
  <year>2022</year>
  <status>Continuing</status>
  <studio>Apple TV+</studio>
  <genre>Drama</genre>
  <genre>Crime</genre>
  <rating>8.0</rating>
  <uniqueid type="tmdb" default="true">95480</uniqueid>
  <uniqueid type="tvdb">393483</uniqueid>
  <uniqueid type="imdb">tt5875444</uniqueid>
  <tmdbid>95480</tmdbid>
  <imdbid>tt5875444</imdbid>
  <tvdbid>393483</tvdbid>
</tvshow>
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestEpisodeNFO(t *testing.T) {
	got := string(EpisodeNFO{Show: "Shōgun", Title: "Anjin", Aired: "2024-02-27", Season: 1, Episode: 1, IDs: IDs{TVDB: 123}}.XML())
	want := `<?xml version="1.0" encoding="UTF-8"?>
<episodedetails>
  <title>Anjin</title>
  <showtitle>Shōgun</showtitle>
  <season>1</season>
  <episode>1</episode>
  <aired>2024-02-27</aired>
  <uniqueid type="tvdb" default="true">123</uniqueid>
  <tvdbid>123</tvdbid>
</episodedetails>
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestMovieNFO(t *testing.T) {
	got := string(MovieNFO{
		Title: "Blade Runner", Year: 1982, Runtime: 117, Edition: "Final Cut", Tagline: `Man has made his match... now it's his problem`,
		IDs: IDs{IMDB: "tt0083658"},
	}.XML())
	want := `<?xml version="1.0" encoding="UTF-8"?>
<movie>
  <title>Blade Runner</title>
  <tagline>Man has made his match... now it&#39;s his problem</tagline>
  <year>1982</year>
  <runtime>117</runtime>
  <edition>Final Cut</edition>
  <uniqueid type="imdb" default="true">tt0083658</uniqueid>
  <imdbid>tt0083658</imdbid>
</movie>
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tvshow.nfo")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	st, _ := os.Stat(path)
	if string(data) != "new" || st.Mode().Perm() != 0o644 {
		t.Errorf("content %q mode %v", data, st.Mode())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("temp files left: %v", entries)
	}
	if err := WriteFileAtomic(filepath.Join(dir, "missing", "x.nfo"), []byte("x"), 0o644); err == nil {
		t.Error("write into a missing directory succeeded")
	}
}

func TestWithin(t *testing.T) {
	cases := []struct {
		root, path string
		want       bool
	}{
		{"/lib", "/lib/Films/a.mkv", true},
		{"/lib/", "/lib/Films", true},
		{"/lib", "/lib", false},
		{"/lib", "/lib/../etc/passwd", false},
		{"/lib", "/lib/Films/../../etc", false},
		{"/lib", "/library/x", false},
		{"/lib", "/lib/..hidden", true},
		{"/lib", "/lib/a/./b/../c", true},
		{"/lib", "lib/a", false},
		{"", "/lib/a", false},
		{"/", "/anything", true},
	}
	for _, c := range cases {
		if got := Within(c.root, c.path); got != c.want {
			t.Errorf("Within(%q, %q) = %v, want %v", c.root, c.path, got, c.want)
		}
	}
}
