// @file probe.go
// @description Runs ffprobe on a media file and turns its JSON into the facts Reel plans playback and names files with: container, video codec/HDR/resolution, audio and subtitle tracks, chapters. Every exec goes through Prober.Run so tests feed fixture output and ffprobe is only needed in the Docker image. Languages come out as ISO 639-1 where a mapping exists ("eng" → "en", "und" → "").
// Used by: internal/stream (Decide), library scanning and the player info panel.
package probe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Video is the main picture stream (cover art is skipped).
type Video struct {
	Index    int // absolute stream index
	Codec    string
	Profile  string
	PixFmt   string
	Width    int
	Height   int
	BitDepth int
	FPS      float64
	HDR      string // "", "hdr10", "hlg", "dv", "dv-hdr10"
	Bitrate  int64
}

// Audio is one audio track.
type Audio struct {
	Index       int // index among audio streams (0 = first audio track)
	StreamIndex int // absolute stream index, as ffmpeg's -map 0:<n> wants it
	Codec       string
	Profile     string
	Language    string
	Title       string
	Layout      string
	Channels    int
	Default     bool
	Commentary  bool
	Bitrate     int64
}

// Subtitle is one embedded subtitle track.
type Subtitle struct {
	Index           int // index among subtitle streams
	StreamIndex     int // absolute stream index
	Codec           string
	Language        string
	Title           string
	Forced          bool
	Default         bool
	HearingImpaired bool
	TextBased       bool // false for bitmap formats (PGS, VobSub, DVB): those can't become WebVTT without OCR
}

// Chapter is one chapter marker.
type Chapter struct {
	Start time.Duration
	End   time.Duration
	Title string
}

// Info is everything Reel keeps from one ffprobe run.
type Info struct {
	Path       string
	FormatName string // ffprobe's raw format_name, e.g. "matroska,webm"
	Container  string // "mkv", "mp4", "avi", "ts", "webm", or ffprobe's first format name
	Duration   time.Duration
	Size       int64
	Bitrate    int64
	Video      *Video
	Audio      []Audio
	Subtitles  []Subtitle
	Chapters   []Chapter
}

// Runner runs a command and returns its stdout. Tests swap it for fixture output.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// ExecRunner is the default Runner. ffprobe's stderr is folded into the error because
// "-v error" makes it the only explanation of why a file could not be read.
func ExecRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return out, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return out, err
	}
	return out, nil
}

// Prober runs ffprobe. The zero value works: "ffprobe" on PATH, real exec, 30 s timeout.
type Prober struct {
	FFprobe string
	Run     Runner
	Timeout time.Duration
}

// Probe reads a file's streams, format and chapters.
func (p *Prober) Probe(ctx context.Context, path string) (Info, error) {
	bin := p.FFprobe
	if bin == "" {
		bin = "ffprobe"
	}
	run := p.Run
	if run == nil {
		run = ExecRunner
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	out, err := run(ctx, bin, Args(path)...)
	if err != nil {
		return Info{}, fmt.Errorf("probe %s: %w", filepath.Base(path), err)
	}
	info, err := Parse(out)
	if err != nil {
		return Info{}, fmt.Errorf("probe %s: %w", filepath.Base(path), err)
	}
	info.Path = path
	if info.Container == "webm" && !strings.EqualFold(filepath.Ext(path), ".webm") {
		// ffprobe names Matroska and WebM alike ("matroska,webm"); only the extension
		// tells a browser-safe .webm from an .mkv.
		info.Container = "mkv"
	}
	return info, nil
}

// Args is ffprobe's argument list for path (without the binary name).
func Args(path string) []string {
	return []string{"-v", "error", "-print_format", "json", "-show_format", "-show_streams", "-show_chapters", path}
}

// ffprobe JSON shapes; numbers that ffprobe prints as strings stay strings here.
type rawOutput struct {
	Streams  []rawStream  `json:"streams"`
	Format   rawFormat    `json:"format"`
	Chapters []rawChapter `json:"chapters"`
}

type rawStream struct {
	Index            int               `json:"index"`
	CodecName        string            `json:"codec_name"`
	CodecType        string            `json:"codec_type"`
	Profile          string            `json:"profile"`
	Width            int               `json:"width"`
	Height           int               `json:"height"`
	PixFmt           string            `json:"pix_fmt"`
	BitsPerRawSample string            `json:"bits_per_raw_sample"`
	ColorTransfer    string            `json:"color_transfer"`
	RFrameRate       string            `json:"r_frame_rate"`
	AvgFrameRate     string            `json:"avg_frame_rate"`
	Channels         int               `json:"channels"`
	ChannelLayout    string            `json:"channel_layout"`
	BitRate          string            `json:"bit_rate"`
	Disposition      map[string]int    `json:"disposition"`
	Tags             map[string]string `json:"tags"`
	SideDataList     []struct {
		SideDataType string `json:"side_data_type"`
	} `json:"side_data_list"`
}

type rawFormat struct {
	FormatName string `json:"format_name"`
	Duration   string `json:"duration"`
	Size       string `json:"size"`
	BitRate    string `json:"bit_rate"`
}

type rawChapter struct {
	StartTime string            `json:"start_time"`
	EndTime   string            `json:"end_time"`
	Tags      map[string]string `json:"tags"`
}

// Parse turns ffprobe's JSON (as produced by Args) into Info. Path is left empty.
func Parse(data []byte) (Info, error) {
	var raw rawOutput
	if err := json.Unmarshal(data, &raw); err != nil {
		return Info{}, fmt.Errorf("read ffprobe json: %w", err)
	}
	info := Info{
		FormatName: raw.Format.FormatName,
		Container:  containerOf(raw.Format.FormatName),
		Duration:   seconds(raw.Format.Duration),
		Size:       atoi64(raw.Format.Size),
		Bitrate:    atoi64(raw.Format.BitRate),
	}
	for _, s := range raw.Streams {
		switch s.CodecType {
		case "video":
			// MP4 cover art and MKV thumbnails show up as video streams; they are not the film.
			if s.Disposition["attached_pic"] == 1 || info.Video != nil {
				continue
			}
			info.Video = parseVideo(s)
		case "audio":
			title := tag(s.Tags, "title")
			info.Audio = append(info.Audio, Audio{
				Index:       len(info.Audio),
				StreamIndex: s.Index,
				Codec:       s.CodecName,
				Profile:     s.Profile,
				Language:    Language(tag(s.Tags, "language")),
				Title:       title,
				Layout:      s.ChannelLayout,
				Channels:    s.Channels,
				Default:     s.Disposition["default"] == 1,
				Commentary:  s.Disposition["comment"] == 1 || strings.Contains(strings.ToLower(title), "commentary"),
				Bitrate:     streamBitrate(s),
			})
		case "subtitle":
			title := tag(s.Tags, "title")
			lower := strings.ToLower(title)
			info.Subtitles = append(info.Subtitles, Subtitle{
				Index:       len(info.Subtitles),
				StreamIndex: s.Index,
				Codec:       s.CodecName,
				Language:    Language(tag(s.Tags, "language")),
				Title:       title,
				// Many releases only mark forced/SDH tracks in the title, not the disposition.
				Forced:          s.Disposition["forced"] == 1 || strings.Contains(lower, "forced"),
				Default:         s.Disposition["default"] == 1,
				HearingImpaired: s.Disposition["hearing_impaired"] == 1 || containsWord(lower, "sdh") || strings.Contains(lower, "hearing impaired"),
				TextBased:       TextSubtitle(s.CodecName),
			})
		}
	}
	for _, c := range raw.Chapters {
		info.Chapters = append(info.Chapters, Chapter{
			Start: seconds(c.StartTime),
			End:   seconds(c.EndTime),
			Title: tag(c.Tags, "title"),
		})
	}
	return info, nil
}

func parseVideo(s rawStream) *Video {
	v := &Video{
		Index:    s.Index,
		Codec:    s.CodecName,
		Profile:  s.Profile,
		PixFmt:   s.PixFmt,
		Width:    s.Width,
		Height:   s.Height,
		BitDepth: bitDepth(s),
		FPS:      rate(s.AvgFrameRate),
		Bitrate:  streamBitrate(s),
	}
	if v.FPS == 0 {
		v.FPS = rate(s.RFrameRate)
	}
	dovi := false
	for _, sd := range s.SideDataList {
		if strings.EqualFold(sd.SideDataType, "DOVI configuration record") {
			dovi = true
		}
	}
	pq := s.ColorTransfer == "smpte2084"
	switch {
	case dovi && pq:
		v.HDR = "dv-hdr10"
	case dovi:
		// Profile 5 has no HDR10 base layer: only Dolby Vision screens show it right.
		v.HDR = "dv"
	case pq:
		v.HDR = "hdr10"
	case s.ColorTransfer == "arib-std-b67":
		v.HDR = "hlg"
	}
	return v
}

// TextSubtitle reports whether a subtitle codec is text that can be converted to WebVTT.
func TextSubtitle(codec string) bool {
	switch codec {
	case "subrip", "srt", "ass", "ssa", "mov_text", "webvtt", "text":
		return true
	}
	return false
}

// containerOf maps ffprobe's format_name to Reel's short container names.
// "matroska,webm" comes back as "webm"; Probe narrows that by extension.
func containerOf(formatName string) string {
	names := strings.Split(formatName, ",")
	has := func(n string) bool {
		for _, x := range names {
			if x == n {
				return true
			}
		}
		return false
	}
	switch {
	case has("matroska"):
		return "webm"
	case has("mp4") || has("mov"):
		return "mp4"
	case has("avi"):
		return "avi"
	case has("mpegts"):
		return "ts"
	case has("webm"):
		return "webm"
	}
	return names[0]
}

func bitDepth(s rawStream) int {
	if n, err := strconv.Atoi(s.BitsPerRawSample); err == nil && n > 0 {
		return n
	}
	switch {
	case strings.Contains(s.PixFmt, "12"):
		return 12
	case strings.Contains(s.PixFmt, "10"):
		return 10
	case s.PixFmt == "":
		return 0
	}
	return 8
}

// streamBitrate prefers ffprobe's bit_rate, then the BPS tag mkvmerge writes (MKV streams have no bit_rate).
func streamBitrate(s rawStream) int64 {
	if n := atoi64(s.BitRate); n > 0 {
		return n
	}
	if n := atoi64(tag(s.Tags, "BPS")); n > 0 {
		return n
	}
	return atoi64(tag(s.Tags, "BPS-eng"))
}

// tag reads a tag case-insensitively: MKV writes "language", some muxers "LANGUAGE".
func tag(tags map[string]string, key string) string {
	if v, ok := tags[key]; ok {
		return v
	}
	for k, v := range tags {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return ""
}

func containsWord(s, word string) bool {
	for _, f := range strings.FieldsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		if f == word {
			return true
		}
	}
	return false
}

func rate(s string) float64 {
	num, den, ok := strings.Cut(s, "/")
	n, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0
	}
	if !ok {
		return n
	}
	d, err := strconv.ParseFloat(den, 64)
	if err != nil || d == 0 {
		return 0
	}
	return n / d
}

func seconds(s string) time.Duration {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return 0
	}
	return time.Duration(f * float64(time.Second)).Round(time.Millisecond)
}

func atoi64(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return n
}
