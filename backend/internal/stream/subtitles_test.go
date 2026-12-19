// @file subtitles_test.go
// @description SRT/ASS to WebVTT on the messy files found in the wild, cue shifting and the ffmpeg extraction arguments.
package stream

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestSRTToVTT(t *testing.T) {
	in := "\xef\xbb\xbf1\r\n00:00:01,000 --> 00:00:03,500\r\n{\\an8}<i>Hello</i> & <font color=\"#fff\">welcome</font>\r\n\r\n2\r\n00:00:04,000 --> 00:00:05,000 X1:10 X2:20\r\nTwo\r\nlines <b>bold</b>\r\n\r\n"
	got, err := SRTToVTT([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	want := "WEBVTT\n\n00:00:01.000 --> 00:00:03.500\n<i>Hello</i> &amp; welcome\n\n00:00:04.000 --> 00:00:05.000\nTwo\nlines <b>bold</b>\n"
	if string(got) != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestSRTMessy(t *testing.T) {
	// No numbering, dots instead of commas, short fractions, a blank line inside a cue,
	// a cue whose text is a number, bare CR line endings, an empty cue and "-->" in text.
	in := "00:00:01.5 --> 00:00:02.25\rFirst\r\r00:00:03,000 --> 00:00:04,000\nPart one\n\npart two\n\n7\n00:00:05,000 --> 00:00:06,000\n1984\n\n8\n00:00:07,000 --> 00:00:08,000\n\n9\n00:00:09,000 --> 1:00:10,000\nwait --> what\n"
	got, err := SRTToVTT([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	want := "WEBVTT\n\n" +
		"00:00:01.500 --> 00:00:02.250\nFirst\n\n" +
		"00:00:03.000 --> 00:00:04.000\nPart one\npart two\n\n" +
		"00:00:05.000 --> 00:00:06.000\n1984\n\n" +
		"00:00:09.000 --> 01:00:10.000\nwait --&gt; what\n"
	if string(got) != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestSRTWindows1252(t *testing.T) {
	// "Café – “ja”" in Windows-1252.
	in := []byte("1\n00:00:01,000 --> 00:00:02,000\nCaf\xe9 \x96 \x93ja\x94\n")
	got, err := SRTToVTT(in)
	if err != nil {
		t.Fatal(err)
	}
	want := "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nCafé – “ja”\n"
	if string(got) != want {
		t.Errorf("got %q", got)
	}
	if _, err := SRTToVTT([]byte("just some text\n")); !errors.Is(err, ErrNoCues) {
		t.Errorf("no cues: %v", err)
	}
}

func TestASSToVTT(t *testing.T) {
	in := `[Script Info]
Title: Test
ScriptType: v4.00+

[V4+ Styles]
Format: Name, Fontname, Fontsize
Style: Default,Arial,20

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:05.00,0:00:07.50,Default,,0,0,0,,Second line, with a comma
Dialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,{\an8\b1}First{\b0}\Nline two\hend
Comment: 0,0:00:02.00,0:00:03.00,Default,,0,0,0,,not shown
Dialogue: 1,0:00:02.00,0:00:09.00,Sign,,0,0,0,,{\p1}m 0 0 l 100 0 100 100{\p0}
Dialogue: 0,0:00:10.00,0:00:11.00,Default,,0,0,0,,a < b
`
	got, err := ASSToVTT([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	want := "WEBVTT\n\n" +
		"00:00:01.000 --> 00:00:03.000\nFirst\nline two end\n\n" +
		"00:00:05.000 --> 00:00:07.500\nSecond line, with a comma\n\n" +
		"00:00:10.000 --> 00:00:11.000\na &lt; b\n"
	if string(got) != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestASSCustomFormat(t *testing.T) {
	// Older SSA files order columns differently; the Format line decides.
	in := "[Events]\r\nFormat: Marked, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\r\nDialogue: Marked=0,0:01:00.10,0:01:02.00,*Default,NTP,0000,0000,0000,!Effect,Old style\r\n"
	got, err := ASSToVTT([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "WEBVTT\n\n00:01:00.100 --> 00:01:02.000\nOld style\n" {
		t.Errorf("got %q", got)
	}
}

func TestOffsetVTT(t *testing.T) {
	in := "WEBVTT\n\nintro\n00:00:05.000 --> 00:00:08.000\nGone\n\n00:00:09.000 --> 00:00:12.000 line:10%\nStraddles\n\ncue-3\n00:01:00.000 --> 00:01:02.500\nLater\n"
	got := string(OffsetVTT([]byte(in), -10*time.Second))
	want := "WEBVTT\n\n\n00:00:00.000 --> 00:00:02.000 line:10%\nStraddles\n\ncue-3\n00:00:50.000 --> 00:00:52.500\nLater\n"
	if got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	if got := string(OffsetVTT([]byte("WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nx\n"), time.Hour)); got != "WEBVTT\n\n01:00:01.000 --> 01:00:02.000\nx\n" {
		t.Errorf("forward = %q", got)
	}
}

func TestExtractArgs(t *testing.T) {
	got := ExtractArgs("/m/a.mkv", 5)
	want := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-i", "/m/a.mkv", "-map", "0:5", "-f", "webvtt", "-"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q", got)
	}
}
