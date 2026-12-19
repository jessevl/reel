// @file master_test.go
// @description The master playlist and its subtitle renditions: unique names, the selected track listed as forced in the sound's language, the one-file subtitle playlist, the names accepted for subtitle files, and the timestamp header.
// Used by: go test.
package stream

import (
	"strings"
	"testing"
	"time"
)

func TestMasterPlaylist(t *testing.T) {
	names := UniqueNames([]string{"English (in file)", "English (in file)", `Tur"kish`, ""})
	want := []string{"English (in file)", "English (in file) 2", "Tur'kish", "Subtitles"}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("name %d = %q, want %q", i, names[i], want[i])
		}
	}
	got := string(MasterPlaylist(0, []SubRendition{{ID: "e6", Name: names[0], Language: "eng"}, {ID: "s0", Name: names[1], Language: "und", HI: true}}, ""))
	for _, part := range []string{
		`#EXT-X-MEDIA:TYPE=SUBTITLES,GROUP-ID="subs",NAME="English (in file)",LANGUAGE="eng",DEFAULT=NO,AUTOSELECT=YES,FORCED=NO,URI="sub_e6.m3u8"`,
		`NAME="English (in file) 2",DEFAULT=NO,AUTOSELECT=YES,FORCED=NO,CHARACTERISTICS=`,
		"#EXT-X-STREAM-INF:BANDWIDTH=8000000,SUBTITLES=\"subs\"\nindex.m3u8\n",
	} {
		if !strings.Contains(got, part) {
			t.Errorf("master lacks %q:\n%s", part, got)
		}
	}
	if bare := string(MasterPlaylist(5_000_000, nil, "")); !strings.HasSuffix(bare, "#EXT-X-STREAM-INF:BANDWIDTH=5000000\nindex.m3u8\n") {
		t.Errorf("master without subtitles:\n%s", bare)
	}
}

func TestMasterPlaylistSelected(t *testing.T) {
	subs := []SubRendition{{ID: "e6", Name: "English", Language: "en"}, {ID: "e7", Name: "Nederlands", Language: "nl"}}
	got := string(MasterPlaylist(0, subs, "e7"))
	for _, part := range []string{
		`#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="sound",NAME="Sound",LANGUAGE="en",DEFAULT=YES,AUTOSELECT=YES`,
		`NAME="Nederlands",LANGUAGE="en",DEFAULT=YES,AUTOSELECT=YES,FORCED=YES,URI="sub_e7.m3u8"`,
		`NAME="English",LANGUAGE="en",DEFAULT=NO,AUTOSELECT=YES,FORCED=NO`,
		`#EXT-X-STREAM-INF:BANDWIDTH=8000000,AUDIO="sound",SUBTITLES="subs"`,
	} {
		if !strings.Contains(got, part) {
			t.Errorf("master lacks %q:\n%s", part, got)
		}
	}
	// A track that is not there changes nothing: no forced track, no sound group.
	if plain := string(MasterPlaylist(0, subs, "s9")); strings.Contains(plain, "FORCED=YES") || strings.Contains(plain, "TYPE=AUDIO") {
		t.Errorf("an unknown selection changed the playlist:\n%s", plain)
	}
}

func TestSubtitlePlaylistAndFile(t *testing.T) {
	pl := string(SubtitlePlaylist("e6", 1234500*time.Millisecond))
	for _, part := range []string{"#EXT-X-TARGETDURATION:1235\n", "#EXTINF:1234.500,\nsub_e6.vtt\n#EXT-X-ENDLIST\n"} {
		if !strings.Contains(pl, part) {
			t.Errorf("playlist lacks %q:\n%s", part, pl)
		}
	}
	if tr, ext, ok := SubFile("sub_e6.vtt"); !ok || tr != "e6" || ext != "vtt" {
		t.Errorf("SubFile = %q %q %v", tr, ext, ok)
	}
	for _, bad := range []string{"sub_p1f.vtt", "sub_../x.vtt", "index.m3u8", "sub_e6.mp4"} {
		if _, _, ok := SubFile(bad); ok {
			t.Errorf("SubFile accepted %q", bad)
		}
	}
}

func TestHLSVTT(t *testing.T) {
	got := string(HLSVTT([]byte("WEBVTT\r\n\r\n00:00:01.000 --> 00:00:02.000\r\nHi\r\n")))
	if !strings.HasPrefix(got, "WEBVTT\nX-TIMESTAMP-MAP=MPEGTS:0,LOCAL:00:00:00.000\n\n00:00:01.000 --> 00:00:02.000\nHi") {
		t.Errorf("got:\n%s", got)
	}
	if again := string(HLSVTT([]byte(got))); again != got {
		t.Errorf("not stable:\n%s", again)
	}
}
