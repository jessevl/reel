// @file summary.go
// @description Human-facing descriptions of probed files: resolution class (a 1920x800 scope film is still 1080p, so width counts as much as height), codec display names and the one-line summary in the library ("HEVC 2160p HDR10 · TrueHD 7.1 · 3 subtitles").
// Used by: library views, the player info panel and internal/stream reasons (CodecName).
package probe

import (
	"fmt"
	"strings"
)

// Resolution classes the picture as 2160, 1080, 720, 576 or 480 (0 without video).
// Both dimensions count: cropped scope films keep the width of their class but lose
// height, and 4:3 transfers keep the height but lose width.
func (i Info) Resolution() int {
	if i.Video == nil || (i.Video.Width == 0 && i.Video.Height == 0) {
		return 0
	}
	w, h := i.Video.Width, i.Video.Height
	switch {
	case w >= 3200 || h >= 1800:
		return 2160
	case w >= 1700 || h >= 900:
		return 1080
	case w >= 1100 || h >= 650:
		return 720
	case h > 500:
		return 576
	}
	return 480
}

// Summary is the one-line description, e.g. "HEVC 2160p HDR10 · TrueHD 7.1 · 3 subtitles".
// The audio part describes the default track (or the first).
func (i Info) Summary() string {
	var parts []string
	if v := i.Video; v != nil {
		s := CodecName(v.Codec, v.Profile)
		if r := i.Resolution(); r > 0 {
			s += fmt.Sprintf(" %dp", r)
		}
		if h := HDRName(v.HDR); h != "" {
			s += " " + h
		}
		parts = append(parts, s)
	}
	if len(i.Audio) > 0 {
		a := i.Audio[0]
		for _, t := range i.Audio {
			if t.Default {
				a = t
				break
			}
		}
		s := CodecName(a.Codec, a.Profile)
		if l := channelsName(a.Channels, a.Layout); l != "" {
			s += " " + l
		}
		parts = append(parts, s)
	}
	switch n := len(i.Subtitles); n {
	case 0:
	case 1:
		parts = append(parts, "1 subtitle")
	default:
		parts = append(parts, fmt.Sprintf("%d subtitles", n))
	}
	return strings.Join(parts, " · ")
}

// CodecName is the display name for an ffprobe codec name; the profile tells DTS-HD MA from plain DTS.
func CodecName(codec, profile string) string {
	switch codec {
	case "hevc":
		return "HEVC"
	case "h264":
		return "H.264"
	case "av1":
		return "AV1"
	case "vp9":
		return "VP9"
	case "vp8":
		return "VP8"
	case "mpeg4":
		return "MPEG-4 Part 2"
	case "mpeg2video":
		return "MPEG-2"
	case "vc1":
		return "VC-1"
	case "truehd":
		return "TrueHD"
	case "eac3":
		return "E-AC-3"
	case "ac3":
		return "AC-3"
	case "dts":
		switch {
		case strings.Contains(profile, "DTS:X"):
			return "DTS:X"
		case strings.Contains(profile, "MA"):
			return "DTS-HD MA"
		case strings.Contains(profile, "HD"):
			return "DTS-HD"
		}
		return "DTS"
	case "aac":
		return "AAC"
	case "mp3":
		return "MP3"
	case "flac":
		return "FLAC"
	case "opus":
		return "Opus"
	case "vorbis":
		return "Vorbis"
	case "alac":
		return "ALAC"
	}
	if strings.HasPrefix(codec, "pcm_") {
		return "PCM"
	}
	return strings.ToUpper(codec)
}

// HDRName is the display name for Video.HDR.
func HDRName(hdr string) string {
	switch hdr {
	case "hdr10":
		return "HDR10"
	case "hlg":
		return "HLG"
	case "dv", "dv-hdr10":
		return "Dolby Vision"
	}
	return ""
}

func channelsName(channels int, layout string) string {
	switch channels {
	case 0:
		return ""
	case 1:
		return "mono"
	case 2:
		return "stereo"
	case 6:
		return "5.1"
	case 8:
		return "7.1"
	}
	if layout != "" {
		return strings.TrimSuffix(layout, "(side)")
	}
	return fmt.Sprintf("%dch", channels)
}
