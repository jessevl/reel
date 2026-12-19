// @file master.go
// @description The HLS master playlist of a remux session and its subtitle renditions. A player that fetches the stream itself and draws its own picture (an Apple TV over AirPlay) only shows subtitles that are part of the stream, so the master lists every text track as a SUBTITLES rendition: a one-segment WebVTT playlist beside the session's video playlist. Rules: names are unique (the player and the TV's own menu tell tracks apart by NAME); nothing is marked forced, and only a track asked for by id (?sub=, the TV route) is the default, otherwise the player picks; the video playlist stays index.m3u8, which hls.js and the Cast receiver keep using directly.
// Used by: internal/play (serveHLS builds these for master.m3u8, sub_<track>.m3u8 and sub_<track>.vtt).
package stream

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// SubRendition is one subtitle track in a master playlist.
type SubRendition struct {
	ID       string // "s0", "e3": the playlist is sub_<ID>.m3u8
	Name     string // unique, shown in the TV's subtitle menu
	Language string
	HI       bool
}

var subName = regexp.MustCompile(`^sub_([se][0-9]{1,4})\.(m3u8|vtt)$`)

// SubFile splits "sub_e3.m3u8" into the track id and the extension.
func SubFile(name string) (track, ext string, ok bool) {
	m := subName.FindStringSubmatch(name)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// UniqueNames makes labels distinct by numbering repeats ("English", "English 2").
func UniqueNames(labels []string) []string {
	seen := map[string]int{}
	out := make([]string, len(labels))
	for i, l := range labels {
		l = strings.TrimSpace(strings.NewReplacer(`"`, "'", "\n", " ", "\r", " ").Replace(l))
		if l == "" {
			l = "Subtitles"
		}
		seen[l]++
		if n := seen[l]; n > 1 {
			l = fmt.Sprintf("%s %d", l, n)
		}
		out[i] = l
	}
	return out
}

// MasterPlaylist lists the session's one video playlist (index.m3u8) with its subtitle renditions.
// bandwidth is the file's bit rate (bits per second); a guess is used when it is unknown.
//
// selected is the track id a TV started by Reel must show, or "". Nothing a sender can say makes an
// Apple TV switch an ordinary subtitle on (it follows its own settings), but it always shows a forced
// subtitle in the language of the sound. So the selected track is listed as forced and in the sound's
// language, and the sound is named with that language; the other tracks stay ordinary, for the TV's menu.
func MasterPlaylist(bandwidth int64, subs []SubRendition, selected string) []byte {
	if bandwidth <= 0 {
		bandwidth = 8_000_000
	}
	const soundLang = "en"
	forced := false
	for _, s := range subs {
		forced = forced || (selected != "" && s.ID == selected)
	}
	var b bytes.Buffer
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-INDEPENDENT-SEGMENTS\n")
	if forced {
		fmt.Fprintf(&b, "#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"sound\",NAME=\"Sound\",LANGUAGE=\"%s\",DEFAULT=YES,AUTOSELECT=YES\n", soundLang)
	}
	for _, s := range subs {
		fmt.Fprintf(&b, `#EXT-X-MEDIA:TYPE=SUBTITLES,GROUP-ID="subs",NAME="%s"`, s.Name)
		switch lang := cleanLang(s.Language); {
		case forced && s.ID == selected:
			fmt.Fprintf(&b, `,LANGUAGE="%s",DEFAULT=YES,AUTOSELECT=YES,FORCED=YES`, soundLang)
		case lang != "":
			fmt.Fprintf(&b, `,LANGUAGE="%s",DEFAULT=NO,AUTOSELECT=YES,FORCED=NO`, lang)
		default:
			b.WriteString(",DEFAULT=NO,AUTOSELECT=YES,FORCED=NO")
		}
		if s.HI {
			b.WriteString(`,CHARACTERISTICS="public.accessibility.transcribes-spoken-dialog,public.accessibility.describes-music-and-sound"`)
		}
		fmt.Fprintf(&b, ",URI=\"sub_%s.m3u8\"\n", s.ID)
	}
	fmt.Fprintf(&b, "#EXT-X-STREAM-INF:BANDWIDTH=%d", bandwidth)
	if forced {
		b.WriteString(`,AUDIO="sound"`)
	}
	if len(subs) > 0 {
		b.WriteString(`,SUBTITLES="subs"`)
	}
	b.WriteString("\nindex.m3u8\n")
	return b.Bytes()
}

var langCode = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

func cleanLang(l string) string {
	if l == "und" || !langCode.MatchString(l) {
		return ""
	}
	return l
}

// SubtitlePlaylist is the media playlist of one subtitle track: a single WebVTT file covering
// the rest of the film (duration is what the session still has to play).
func SubtitlePlaylist(track string, duration time.Duration) []byte {
	secs := duration.Seconds()
	if secs < 1 {
		secs = 1
	}
	return []byte(fmt.Sprintf("#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:0\n#EXT-X-PLAYLIST-TYPE:VOD\n#EXTINF:%.3f,\nsub_%s.vtt\n#EXT-X-ENDLIST\n",
		int(math.Ceil(secs)), secs, track))
}

// HLSVTT adds the X-TIMESTAMP-MAP header HLS wants on a WebVTT segment: cue time 0 is the
// stream's time 0 (the session's fMP4 starts its clock there).
func HLSVTT(vtt []byte) []byte {
	const stamp = "X-TIMESTAMP-MAP=MPEGTS:0,LOCAL:00:00:00.000"
	text := normalizeText(vtt)
	if strings.Contains(text, "X-TIMESTAMP-MAP") {
		return []byte(text)
	}
	head, rest, _ := strings.Cut(text, "\n")
	if !strings.HasPrefix(head, "WEBVTT") {
		return []byte("WEBVTT\n" + stamp + "\n\n" + text)
	}
	return []byte(head + "\n" + stamp + "\n" + rest)
}
