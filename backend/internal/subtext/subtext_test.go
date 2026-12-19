// @file subtext_test.go
// @description Tests for subtitle text: zips (subtitle entries kept, entries that leave the archive refused),
// encodings (UTF-8 BOM, UTF-16, Windows-1252), and timing fixes on SRT, WebVTT and ASS (offset, frame rate, limits).
package subtext

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"
)

const srt = "1\n00:00:01,000 --> 00:00:02,500\nHallo.\n\n2\n00:01:00,000 --> 00:01:02,000\n<i>Dag.</i>\n"

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUnpackZipKeepsSubtitleEntries(t *testing.T) {
	data := zipOf(t, map[string]string{"Film.2010.nl.srt": srt, "readme.txt": "hi", "sub/Film.ass": "[Script Info]\nScriptType: v4.00+\n"})
	got, err := Unpack(data, "x.zip")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d entries, want 2 (srt and ass)", len(got))
	}
	for _, e := range got {
		if strings.Contains(e.Name, "/") {
			t.Errorf("entry name %q keeps a folder", e.Name)
		}
	}
}

func TestUnpackRefusesEntriesThatLeave(t *testing.T) {
	data := zipOf(t, map[string]string{"../evil.srt": srt})
	if _, err := Unpack(data, ""); !errors.Is(err, ErrArchive) {
		t.Fatalf("err = %v, want ErrArchive", err)
	}
	if _, err := Unpack([]byte("Rar!\x1a\x07"), "a.rar"); !errors.Is(err, ErrArchive) {
		t.Fatalf("rar: err = %v", err)
	}
}

func TestUnpackPlainSubtitle(t *testing.T) {
	got, err := Unpack([]byte(srt), "")
	if err != nil || len(got) != 1 || got[0].Format != SRT {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := Unpack([]byte("<html>nope</html>"), ""); !errors.Is(err, ErrNotSubtitle) {
		t.Fatalf("html: err = %v", err)
	}
}

func TestCleanEncodings(t *testing.T) {
	// "Één" in Windows-1252 is 0xC9 0xE9 0x6E.
	latin := []byte("1\r\n00:00:01,000 --> 00:00:02,000\r\n\xc9\xe9n \x93ding\x94\r\n")
	got, err := Clean(latin, SRT)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "Één “ding”") || strings.Contains(got, "\r") {
		t.Errorf("1252 text = %q", got)
	}
	// UTF-16 little endian with its mark.
	var u16 []byte
	u16 = append(u16, 0xFF, 0xFE)
	for _, r := range "1\n00:00:01,000 --> 00:00:02,000\nÉén\n" {
		u16 = append(u16, byte(r), byte(r>>8))
	}
	if got, err := Clean(u16, SRT); err != nil || !strings.Contains(got, "Één") {
		t.Errorf("utf-16: %q, %v", got, err)
	}
	if _, err := Clean([]byte("no cues here"), SRT); !errors.Is(err, ErrNotSubtitle) {
		t.Errorf("no cues: err = %v", err)
	}
}

func TestRetimeSRTOffsetAndFrameRate(t *testing.T) {
	got, err := Retime(srt, SRT, Fix{OffsetMS: 1800})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "00:00:02,800 --> 00:00:04,300") || !strings.Contains(got, "<i>Dag.</i>") {
		t.Errorf("offset:\n%s", got)
	}
	// 25 → 23.976 stretches: one minute becomes 62.562 s.
	got, err = Retime(srt, SRT, Fix{FromFPS: 25, ToFPS: 23.976})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "00:01:02,563 --> ") {
		t.Errorf("frame rate:\n%s", got)
	}
	// Times never go below zero.
	got, _ = Retime(srt, SRT, Fix{OffsetMS: -5000})
	if !strings.Contains(got, "00:00:00,000 --> 00:00:00,000") {
		t.Errorf("negative:\n%s", got)
	}
}

func TestRetimeVTTKeepsSettings(t *testing.T) {
	vtt := "WEBVTT\n\n00:01.000 --> 00:02.000 line:90%\nHoi\n"
	got, err := Retime(vtt, VTT, Fix{OffsetMS: -500})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "00:00:00.500 --> 00:00:01.500 line:90%") || !strings.HasPrefix(got, "WEBVTT") {
		t.Errorf("vtt:\n%s", got)
	}
}

func TestRetimeASS(t *testing.T) {
	ass := "[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Hallo, wereld\n"
	got, err := Retime(ass, ASS, Fix{OffsetMS: 250})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "Dialogue: 0,0:00:01.25,0:00:02.25,Default,,0,0,0,,Hallo, wereld") {
		t.Errorf("ass:\n%s", got)
	}
}

func TestFixLimits(t *testing.T) {
	for _, f := range []Fix{{}, {OffsetMS: MaxOffsetMS + 1}, {FromFPS: 25}, {FromFPS: 500, ToFPS: 25}} {
		if err := f.Check(); !errors.Is(err, ErrBadFix) {
			t.Errorf("%+v: err = %v", f, err)
		}
	}
}
