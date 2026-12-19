// @file path_test.go
// @description Tests reading file paths: folder facts fill what the file name lacks, and folder ids are read.
package parse

import "testing"

func TestParsePath(t *testing.T) {
	for _, c := range []struct{ path, want string }{
		{"/media/tv/Slow Horses (2022) [tmdbid-95480]/Season 04/S04E03.mkv", "title=Slow Horses | year=2022 | s=4 | e=3"},
		{"/media/tv/Slow Horses (2022)/Season 04/Slow Horses - S04E03 - Hello Goodbye [WEBDL-1080p].mkv", "title=Slow Horses | s=4 | e=3 | q=WEBDL-1080p | year=2022"},
		{"/media/tv/Doctor Who (2005)/Specials/Doctor Who - S00E150.mkv", "title=Doctor Who | s=0 | e=150 | year=2005"},
		{"/media/tv/Show/Season 2/05.mkv", "title=05 | s=2"},
		{"/media/films/Film (2024)/film.mkv", "title=Film | year=2024 | s=-1"},
		{"/media/films/Dune Part Two (2024) {tmdb-693134}/Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.DV.HEVC-FGT.mkv", "title=Dune Part Two | year=2024 | q=Remux-2160p"},
		{"/downloads/complete/Slow.Horses.S04E03.1080p.ATVP.WEB-DL.DDP5.1.H.264-NTb/a7f3c9e1b2d44f0e9a8b.mkv", "title=Slow Horses | s=4 | e=3 | q=WEBDL-1080p | group=NTb | svc=ATVP"},
		{"/downloads/complete/Slow.Horses.S04E03.1080p.ATVP.WEB-DL.DDP5.1.H.264-NTb/slow.horses.s04e03.mkv", "title=Slow Horses | s=4 | e=3 | q=WEBDL-1080p | group=NTb"},
		{"/downloads/Film.2024.1080p.BluRay.x264-GRP/Sample/film.2024.sample.mkv", "title=film | sample=true"},
		{"/media/films/Film (2024)/Featurettes/Making the film.mkv", "title=Making the film | extras=true"},
		{`D:\Media\TV\Slow Horses (2022)\Season 4\S04E03.mkv`, "title=Slow Horses | s=4 | e=3 | year=2022"},
		{"S04E03.mkv", "title= | s=4 | e=3"},
		{"", "title= | s=-1"},
		{"/", "title="},
	} {
		r := ParsePath(c.path)
		if r.Raw != c.path {
			t.Errorf("%q: Raw = %q", c.path, r.Raw)
		}
		checkSpec(t, c.path, r, c.want)
	}
}

func TestFolderIDs(t *testing.T) {
	for _, c := range []struct {
		in   string
		tmdb int
		imdb string
		tvdb int
	}{
		{"Slow Horses (2022) [tmdbid-95480]", 95480, "", 0},
		{"Film (2024) {tmdb-123}", 123, "", 0},
		{"Film (2024) [imdbid-tt1234567]", 0, "tt1234567", 0},
		{"Film (2024) {imdb-tt7654321}", 0, "tt7654321", 0},
		{"Show (2020) [tvdbid-1] [tmdbid-2] [imdbid-tt3]", 2, "tt3", 1},
		{"Show [TVDBID=42]", 0, "", 42},
		{"Show (2020)", 0, "", 0},
		{"Show tmdbid-5", 0, "", 0},
	} {
		tm, im, tv := FolderIDs(c.in)
		if tm != c.tmdb || im != c.imdb || tv != c.tvdb {
			t.Errorf("FolderIDs(%q) = %d %q %d, want %d %q %d", c.in, tm, im, tv, c.tmdb, c.imdb, c.tvdb)
		}
	}
}

// FuzzParse holds the one promise every input gets: Parse and ParsePath return without panicking and with
// sane shapes. The seeds run as part of go test.
func FuzzParse(f *testing.F) {
	for _, c := range golden {
		f.Add(c.name)
	}
	for _, s := range []string{"S01E01-E9999", "s1e1e1e1e1", "1x01-1x00", "- 9999-1", "[", "]", "{edition-}", "a-b",
		"Show.S01-S99", "Show.2024.00.00", "ÅÄÖ.S01E01", "\x00\xff", "S01E01v9", "Show - 01-"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r := Parse(s)
		if r.Season < -1 || r.Revision < 1 || r.Quality.Name == "" || len(r.Episodes) > 1000 {
			t.Fatalf("Parse(%q) = %+v", s, r)
		}
		_ = ParsePath("/a/" + s + "/b/" + s)
	})
}
