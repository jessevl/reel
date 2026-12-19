// @file plan.go
// @description Decides how a file reaches a given screen: play it as is ("direct"), repackage it into HLS with stream copy ("remux"), or say plainly that it can't play here ("unplayable"). The picture is never re-encoded, but audio may be: when the wanted audio track's codec can't play on the client (DTS, TrueHD, ...) or can't go into fMP4 HLS, the remux converts just that track to AAC (Plan.AudioConvert). Rules: the audio track is picked first (preferred language > default > any non-commentary, whatever its codec); direct only when the container, video and that track all play and the track is the file's first (browsers can't switch tracks reliably); remux needs HLS (native, hls.js or a Chromecast) and a video codec that fits in fragmented MP4; the audio is copied when the client plays the codec and fMP4 carries it, else converted when the client plays AAC. Image subtitles and HDR never block playback; HDR on an SDR screen is mentioned in the reason.
// Used by: the playback route (plan per request) and Manager.Open / RemuxArgs.
package stream

import (
	"strings"

	"reel/internal/probe"
)

// ClientCaps is what the browser (or cast receiver) reports it can play.
type ClientCaps struct {
	Containers []string // "mp4", "webm", "mkv" (only when the client lists it), "hls"
	Video      []string // "h264", "hevc", "av1", "vp9"
	Audio      []string // "aac", "mp3", "opus", "flac", "ac3", "eac3", "vorbis"
	HDR        bool
	NativeHLS  bool // Safari, iOS, Chromecast
	MSE        bool // can run hls.js
	Cast       bool // planning for a Chromecast Default Media Receiver
}

// Method is how a file is delivered.
type Method string

const (
	Direct     Method = "direct"
	Remux      Method = "remux"
	Unplayable Method = "unplayable"
)

// Plan is the decision for one file on one client.
type Plan struct {
	Method      Method
	VideoStream int    // absolute stream index of the picture (skips cover art when remuxing)
	AudioStream int    // absolute stream index to use; -1 = none/default
	Reason      string // one plain sentence (or two) for the player info panel
	VideoCodec  string
	AudioCodec  string
	Container   string // what the client receives: "mp4", "webm", "mkv" when direct, "hls" when remuxed, the source container when unplayable
	HLS         bool   // the client loads an HLS playlist
	// AudioConvert: the remux re-encodes the chosen audio track to AAC (video is still copied).
	AudioConvert  bool
	AudioChannels int // channels of the source track, to pick the AAC layout
}

// hlsVideo and hlsAudio are the codecs ffmpeg's fMP4 HLS muxer can carry by stream copy
// and players accept there. DTS, TrueHD and Vorbis are left out: mp4 support for them is
// experimental in ffmpeg and no browser decodes them from HLS anyway.
var (
	hlsVideo = map[string]bool{"h264": true, "hevc": true, "av1": true, "vp9": true}
	hlsAudio = map[string]bool{"aac": true, "mp3": true, "opus": true, "flac": true, "ac3": true, "eac3": true, "alac": true}
)

// offline and noConvert end the "can't play" sentences: video is never converted,
// audio only when the device plays AAC.
const (
	offline   = " and Reel doesn't convert video. Open it in VLC or Infuse."
	noConvert = " and Reel can't convert it for this device. Open it in VLC or Infuse."
)

// Decide plans playback of info on a client with caps, preferring audio in preferredAudioLang.
func Decide(info probe.Info, caps ClientCaps, preferredAudioLang string) Plan {
	plan := Plan{Method: Unplayable, AudioStream: -1, Container: info.Container}
	who := "This browser"
	if caps.Cast {
		who = "This Chromecast"
	}
	if info.Video == nil {
		plan.Reason = "This file has no video stream."
		return plan
	}
	v := info.Video
	plan.VideoStream = v.Index
	plan.VideoCodec = v.Codec
	if !listed(caps.Video, v.Codec) {
		plan.Reason = who + " can't play " + probe.CodecName(v.Codec, v.Profile) + " video" + offline
		return plan
	}
	lang := probe.Language(preferredAudioLang)
	hasAudio := len(info.Audio) > 0

	// Direct play.
	container := directContainer(info.Container)
	containerOK := container != "" && listed(caps.Containers, container)
	if caps.Cast && container == "mkv" {
		// The Default Media Receiver has no Matroska demuxer, whatever the sender's browser can do.
		containerOK = false
	}
	var want *probe.Audio
	if hasAudio {
		w := wantedAudio(info.Audio, lang)
		want = &w
	}
	if containerOK && (want == nil || (listed(caps.Audio, want.Codec) && want.Index == 0)) {
		plan.Method = Direct
		plan.Container = container
		plan.Reason = "Plays as is."
		setAudio(&plan, want)
		return withHDRNote(plan, v, caps)
	}

	// Remux to HLS: copy the audio when the client plays it and fMP4 carries it, else convert it to AAC.
	convert := false
	if want != nil && !(listed(caps.Audio, want.Codec) && hlsAudio[alias(want.Codec)]) {
		if !CanConvertAudio(want.Codec, caps) {
			plan.Reason = who + " can't play " + probe.CodecName(want.Codec, want.Profile) + " audio" + noConvert
			return plan
		}
		convert = true
	}
	if !caps.NativeHLS && !caps.MSE && !caps.Cast {
		plan.Reason = who + " can't play " + containerName(info.Container) + " files or HLS" + noConvert
		return plan
	}
	if !hlsVideo[v.Codec] {
		plan.Reason = probe.CodecName(v.Codec, v.Profile) + " video can't be repackaged as HLS" + offline
		return plan
	}
	plan.Method = Remux
	plan.Container = "hls"
	plan.HLS = true
	setAudio(&plan, want)
	if convert {
		plan.AudioConvert = true
		plan.Reason = convertReason(*want)
	} else if containerOK {
		plan.Reason = "The chosen audio track isn't the file's first, so it is repackaged as HLS; nothing is re-encoded."
	} else {
		plan.Reason = containerName(info.Container) + " is repackaged as HLS; nothing is re-encoded."
	}
	return withHDRNote(plan, v, caps)
}

// pickAudio applies the track order: preferred language, then default, then any;
// commentary is never picked on its own.
func pickAudio(tracks []probe.Audio, lang string, ok func(codec string) bool) *probe.Audio {
	var def, first *probe.Audio
	for i := range tracks {
		t := &tracks[i]
		if t.Commentary || !ok(t.Codec) {
			continue
		}
		if lang != "" && t.Language == lang {
			return t
		}
		if t.Default && def == nil {
			def = t
		}
		if first == nil {
			first = t
		}
	}
	if def != nil {
		return def
	}
	return first
}

// wantedAudio is the track the viewer would get if every codec played; it names the
// codec in the "can't play" sentence.
func wantedAudio(tracks []probe.Audio, lang string) probe.Audio {
	if t := pickAudio(tracks, lang, func(string) bool { return true }); t != nil {
		return *t
	}
	return tracks[0]
}

func setAudio(plan *Plan, a *probe.Audio) {
	if a == nil {
		return
	}
	plan.AudioStream = a.StreamIndex
	plan.AudioCodec = a.Codec
	plan.AudioChannels = a.Channels
}

// CanConvertAudio reports whether a track of codec can be re-encoded to AAC for this
// client: the client plays AAC and the codec is a real one ffmpeg can read.
func CanConvertAudio(codec string, caps ClientCaps) bool {
	return codec != "" && codec != "none" && listed(caps.Audio, "aac")
}

func convertReason(a probe.Audio) string {
	return probe.CodecName(a.Codec, a.Profile) + " audio can't play on this device, so the audio is converted to AAC; the picture is not re-encoded."
}

// UseAudio switches plan to a track the person picked: repackaged as HLS, the track
// copied when the client plays it and fMP4 carries it, else converted to AAC. It reports
// false (plan untouched) when neither is possible.
func UseAudio(plan *Plan, a probe.Audio, caps ClientCaps) bool {
	convert := !(listed(caps.Audio, a.Codec) && hlsAudio[alias(a.Codec)])
	if convert && !CanConvertAudio(a.Codec, caps) {
		return false
	}
	setAudio(plan, &a)
	plan.Method = Remux
	plan.HLS = true
	plan.Container = "hls"
	plan.AudioConvert = convert
	if convert {
		plan.Reason = convertReason(a)
	} else {
		plan.Reason = "The chosen audio track is repackaged as HLS; nothing is re-encoded."
	}
	return true
}

func withHDRNote(plan Plan, v *probe.Video, caps ClientCaps) Plan {
	if v.HDR != "" && !caps.HDR {
		plan.Reason += " HDR shows as SDR on this screen and may look dim."
	}
	return plan
}

// directContainer is the name a client would list for the file's container, or "" when
// no browser plays it directly (AVI, MPEG-TS).
func directContainer(c string) string {
	switch c {
	case "mp4", "m4v", "mov":
		return "mp4"
	case "webm":
		return "webm"
	case "mkv":
		return "mkv"
	}
	return ""
}

func containerName(c string) string {
	switch c {
	case "webm":
		return "WebM"
	case "":
		return "This"
	}
	return strings.ToUpper(c)
}

// listed reports whether a caps list contains name, accepting the spellings browsers'
// capability strings and ffprobe use for the same thing.
func listed(list []string, name string) bool {
	name = alias(name)
	for _, x := range list {
		if alias(x) == name {
			return true
		}
	}
	return false
}

func alias(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "h265", "hev1", "hvc1":
		return "hevc"
	case "avc", "avc1":
		return "h264"
	case "ec3", "ec-3", "e-ac-3":
		return "eac3"
	case "ac-3":
		return "ac3"
	case "mp4a":
		return "aac"
	case "matroska":
		return "mkv"
	case "m4v", "mov":
		return "mp4"
	}
	return s
}
