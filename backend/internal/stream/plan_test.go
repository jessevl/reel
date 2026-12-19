// @file plan_test.go
// @description Decide's rules on the probe fixtures' shapes: direct, remux and unplayable per browser and Chromecast, audio track choice, and the reasons the player shows.
package stream

import (
	"strings"
	"testing"

	"reel/internal/probe"
)

var (
	chrome = ClientCaps{
		Containers: []string{"mp4", "webm"},
		Video:      []string{"h264", "vp9", "av1"},
		Audio:      []string{"aac", "mp3", "opus", "flac", "vorbis"},
		MSE:        true,
	}
	safari = ClientCaps{
		Containers: []string{"mp4", "hls"},
		Video:      []string{"h264", "hevc"},
		Audio:      []string{"aac", "mp3", "flac", "ac3", "eac3"},
		HDR:        true,
		NativeHLS:  true,
	}
	chromecast = ClientCaps{
		Containers: []string{"mp4", "webm", "mkv", "hls"},
		Video:      []string{"h264", "hevc", "vp9"},
		Audio:      []string{"aac", "mp3", "opus", "flac"},
		Cast:       true,
	}
	noHLS = ClientCaps{Containers: []string{"mp4"}, Video: []string{"h264"}, Audio: []string{"aac"}}
)

func mkvHDR() probe.Info {
	return probe.Info{
		Container: "mkv",
		Video:     &probe.Video{Index: 0, Codec: "hevc", HDR: "hdr10", Width: 3840, Height: 1600},
		Audio: []probe.Audio{
			{Index: 0, StreamIndex: 1, Codec: "truehd", Language: "en", Default: true, Channels: 8},
			{Index: 1, StreamIndex: 2, Codec: "eac3", Language: "de"},
			{Index: 2, StreamIndex: 3, Codec: "eac3", Language: "en", Commentary: true},
		},
		Subtitles: []probe.Subtitle{{Codec: "hdmv_pgs_subtitle"}},
	}
}

func mp4() probe.Info {
	return probe.Info{
		Container: "mp4",
		Video:     &probe.Video{Index: 0, Codec: "h264"},
		Audio: []probe.Audio{
			{Index: 0, StreamIndex: 1, Codec: "aac", Language: "en", Default: true},
			{Index: 1, StreamIndex: 2, Codec: "aac", Language: "nl"},
		},
	}
}

func TestDecideDirectMP4(t *testing.T) {
	p := Decide(mp4(), chrome, "en")
	if p.Method != Direct || p.AudioStream != 1 || p.Container != "mp4" || p.HLS || p.Reason != "Plays as is." {
		t.Errorf("plan = %+v", p)
	}
	if p.VideoCodec != "h264" || p.AudioCodec != "aac" {
		t.Errorf("codecs = %q %q", p.VideoCodec, p.AudioCodec)
	}
}

func TestDecideSecondTrackNeedsRemux(t *testing.T) {
	p := Decide(mp4(), chrome, "nl")
	if p.Method != Remux || p.AudioStream != 2 || !p.HLS || p.Container != "hls" {
		t.Fatalf("plan = %+v", p)
	}
	if !strings.Contains(p.Reason, "isn't the file's first") || !strings.Contains(p.Reason, "nothing is re-encoded") {
		t.Errorf("reason = %q", p.Reason)
	}
	// Preferred language given as ISO 639-2 matches too.
	if p := Decide(mp4(), chrome, "dut"); p.AudioStream != 2 {
		t.Errorf("dut → %+v", p)
	}
}

func TestDecideMKVOnSafari(t *testing.T) {
	// German E-AC-3 plays on Safari and goes into HLS as it is.
	p := Decide(mkvHDR(), safari, "de")
	if p.Method != Remux || p.AudioStream != 2 || p.AudioCodec != "eac3" || p.VideoCodec != "hevc" || p.AudioConvert {
		t.Fatalf("plan = %+v", p)
	}
	if p.Reason != "MKV is repackaged as HLS; nothing is re-encoded." {
		t.Errorf("reason = %q", p.Reason)
	}
}

func TestDecideConvertsAudio(t *testing.T) {
	// The preferred English track is TrueHD 7.1: Safari can't play it, so it is converted
	// (video copied) instead of falling back to the German track.
	p := Decide(mkvHDR(), safari, "en")
	if p.Method != Remux || p.AudioStream != 1 || !p.AudioConvert || !p.HLS || p.AudioChannels != 8 || p.VideoCodec != "hevc" {
		t.Fatalf("plan = %+v", p)
	}
	if !strings.HasPrefix(p.Reason, "TrueHD audio can't play on this device, so the audio is converted to AAC") {
		t.Errorf("reason = %q", p.Reason)
	}
	// DTS in MKV on Chrome, which lists no DTS.
	info := probe.Info{
		Container: "mkv",
		Video:     &probe.Video{Codec: "h264"},
		Audio:     []probe.Audio{{StreamIndex: 1, Codec: "dts", Language: "ja", Default: true, Channels: 6}},
	}
	if p := Decide(info, chrome, "en"); p.Method != Remux || !p.AudioConvert || p.AudioStream != 1 {
		t.Errorf("dts = %+v", p)
	}
	// A converted track in an MP4 is still not direct play.
	info.Container = "mp4"
	if p := Decide(info, chrome, ""); p.Method != Remux || !p.AudioConvert {
		t.Errorf("dts in mp4 = %+v", p)
	}
	// Vorbis plays in Chrome but can't go into fMP4 HLS: converted too.
	info.Container = "mkv"
	info.Audio[0].Codec = "vorbis"
	if p := Decide(info, chrome, ""); p.Method != Remux || !p.AudioConvert {
		t.Errorf("vorbis = %+v", p)
	}
	// A playable track is never converted.
	if p := Decide(mp4(), chrome, "nl"); p.AudioConvert {
		t.Errorf("aac converted: %+v", p)
	}
}

func TestUseAudio(t *testing.T) {
	info := mkvHDR()
	p := Decide(info, safari, "de")
	if !UseAudio(&p, info.Audio[0], safari) || p.AudioStream != 1 || !p.AudioConvert || p.Method != Remux {
		t.Errorf("truehd = %+v", p)
	}
	if !UseAudio(&p, info.Audio[1], safari) || p.AudioStream != 2 || p.AudioConvert {
		t.Errorf("eac3 = %+v", p)
	}
	noAAC := ClientCaps{Containers: []string{"mp4"}, Video: []string{"h264"}, Audio: []string{"mp3"}, MSE: true}
	if UseAudio(&p, probe.Audio{StreamIndex: 4, Codec: "dts"}, noAAC) || p.AudioStream != 2 {
		t.Errorf("no aac changed plan: %+v", p)
	}
}

func TestDecideHDRNote(t *testing.T) {
	caps := safari
	caps.HDR = false
	p := Decide(mkvHDR(), caps, "")
	if !strings.HasSuffix(p.Reason, " HDR shows as SDR on this screen and may look dim.") {
		t.Errorf("reason = %q", p.Reason)
	}
	sdr := mp4()
	if p := Decide(sdr, caps, ""); strings.Contains(p.Reason, "HDR") {
		t.Errorf("SDR reason = %q", p.Reason)
	}
}

func TestDecideUnplayableAudio(t *testing.T) {
	// A client that can't play AAC can't be given converted audio either.
	info := probe.Info{
		Container: "mkv",
		Video:     &probe.Video{Codec: "h264"},
		Audio:     []probe.Audio{{StreamIndex: 1, Codec: "dts", Language: "ja", Default: true}},
	}
	caps := chrome
	caps.Audio = []string{"mp3", "opus"}
	p := Decide(info, caps, "en")
	if p.Method != Unplayable || p.AudioStream != -1 {
		t.Fatalf("plan = %+v", p)
	}
	if p.Reason != "This browser can't play DTS audio and Reel can't convert it for this device. Open it in VLC or Infuse." {
		t.Errorf("reason = %q", p.Reason)
	}
}

func TestDecideCommentaryNeverChosen(t *testing.T) {
	info := mkvHDR()
	info.Audio = info.Audio[:1]
	info.Audio = append(info.Audio, probe.Audio{Index: 1, StreamIndex: 2, Codec: "aac", Commentary: true, Language: "en"})
	if p := Decide(info, chrome, "en"); p.Method != Unplayable {
		t.Errorf("plan = %+v", p)
	}
}

func TestDecideUnplayableVideo(t *testing.T) {
	avi := probe.Info{
		Container: "avi",
		Video:     &probe.Video{Codec: "mpeg4", Profile: "Advanced Simple Profile"},
		Audio:     []probe.Audio{{StreamIndex: 1, Codec: "mp3"}},
	}
	p := Decide(avi, chrome, "")
	if p.Method != Unplayable || p.Reason != "This browser can't play MPEG-4 Part 2 video and Reel doesn't convert video. Open it in VLC or Infuse." {
		t.Errorf("plan = %+v", p)
	}
	if p := Decide(mkvHDR(), chrome, ""); p.Method != Unplayable || !strings.Contains(p.Reason, "HEVC video") {
		t.Errorf("hevc on chrome = %+v", p)
	}
	if p := Decide(probe.Info{Container: "mkv"}, chrome, ""); p.Method != Unplayable {
		t.Errorf("no video = %+v", p)
	}
}

func TestDecideNoHLS(t *testing.T) {
	info := probe.Info{Container: "mkv", Video: &probe.Video{Codec: "h264"}, Audio: []probe.Audio{{StreamIndex: 1, Codec: "aac"}}}
	p := Decide(info, noHLS, "")
	if p.Method != Unplayable || p.Reason != "This browser can't play MKV files or HLS and Reel can't convert it for this device. Open it in VLC or Infuse." {
		t.Errorf("plan = %+v", p)
	}
}

func TestDecideMKVListed(t *testing.T) {
	info := probe.Info{Container: "mkv", Video: &probe.Video{Codec: "h264"}, Audio: []probe.Audio{{StreamIndex: 1, Codec: "aac"}}}
	caps := chrome
	caps.Containers = append(caps.Containers, "mkv")
	if p := Decide(info, caps, ""); p.Method != Direct || p.Container != "mkv" {
		t.Errorf("listed mkv = %+v", p)
	}
	// A Chromecast never plays MKV directly, even when the sender lists it.
	p := Decide(info, chromecast, "")
	if p.Method != Remux || p.Reason != "MKV is repackaged as HLS; nothing is re-encoded." {
		t.Errorf("cast mkv = %+v", p)
	}
}

func TestDecideCast(t *testing.T) {
	// AC-3 only counts on a Chromecast when it is listed; otherwise it is converted to AAC.
	info := probe.Info{Container: "mp4", Video: &probe.Video{Codec: "h264"}, Audio: []probe.Audio{{StreamIndex: 1, Codec: "ac3"}}}
	if p := Decide(info, chromecast, ""); p.Method != Remux || !p.AudioConvert {
		t.Errorf("cast ac3 = %+v", p)
	}
	caps := chromecast
	caps.Audio = append(caps.Audio, "ac3")
	if p := Decide(info, caps, ""); p.Method != Direct {
		t.Errorf("cast ac3 listed = %+v", p)
	}
}

func TestDecideNoAudioAndAliases(t *testing.T) {
	info := probe.Info{Container: "webm", Video: &probe.Video{Index: 0, Codec: "vp9"}}
	if p := Decide(info, chrome, ""); p.Method != Direct || p.AudioStream != -1 {
		t.Errorf("silent webm = %+v", p)
	}
	caps := ClientCaps{Containers: []string{"MP4"}, Video: []string{"avc1", "h265"}, Audio: []string{"mp4a", "ec-3"}, NativeHLS: true}
	hevc := probe.Info{Container: "mkv", Video: &probe.Video{Codec: "hevc"}, Audio: []probe.Audio{{StreamIndex: 1, Codec: "eac3"}}}
	if p := Decide(hevc, caps, ""); p.Method != Remux || p.AudioStream != 1 {
		t.Errorf("aliases = %+v", p)
	}
}
