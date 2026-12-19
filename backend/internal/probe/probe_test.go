// @file probe_test.go
// @description Parses recorded ffprobe output (testdata/*.json) through a fake Runner so the rules hold without ffprobe installed; one test runs the real binary and skips when it is missing.
package probe

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func fixtureRunner(t *testing.T, name string) Runner {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return func(ctx context.Context, bin string, args ...string) ([]byte, error) {
		if bin != "ffprobe" {
			t.Errorf("binary = %q", bin)
		}
		return data, nil
	}
}

func probeFixture(t *testing.T, fixture, path string) Info {
	t.Helper()
	p := &Prober{Run: fixtureRunner(t, fixture)}
	info, err := p.Probe(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestProbeMKVHDR10TrueHD(t *testing.T) {
	info := probeFixture(t, "mkv_hevc_hdr10_truehd.json", "/m/Dune.mkv")
	if info.Path != "/m/Dune.mkv" || info.Container != "mkv" || info.FormatName != "matroska,webm" {
		t.Fatalf("format = %q %q %q", info.Path, info.Container, info.FormatName)
	}
	if info.Duration != 9801123*time.Millisecond || info.Size != 76235415234 || info.Bitrate != 62225421 {
		t.Errorf("duration/size/bitrate = %v %d %d", info.Duration, info.Size, info.Bitrate)
	}
	want := &Video{Index: 0, Codec: "hevc", Profile: "Main 10", PixFmt: "yuv420p10le", Width: 3840, Height: 1600, BitDepth: 10, FPS: 24000.0 / 1001, HDR: "hdr10", Bitrate: 58731220}
	if !reflect.DeepEqual(info.Video, want) {
		t.Errorf("video = %+v", info.Video)
	}
	if len(info.Audio) != 3 {
		t.Fatalf("audio = %d", len(info.Audio))
	}
	a := info.Audio[0]
	if a.Index != 0 || a.StreamIndex != 1 || a.Codec != "truehd" || a.Language != "en" || a.Channels != 8 || !a.Default || a.Commentary || a.Bitrate != 4893102 {
		t.Errorf("audio 0 = %+v", a)
	}
	if b := info.Audio[1]; b.Index != 1 || b.StreamIndex != 2 || b.Language != "de" || b.Bitrate != 640000 || b.Layout != "5.1(side)" {
		t.Errorf("audio 1 = %+v", b)
	}
	if c := info.Audio[2]; !c.Commentary || c.StreamIndex != 3 {
		t.Errorf("audio 2 = %+v", c)
	}
	if len(info.Subtitles) != 3 {
		t.Fatalf("subtitles = %d", len(info.Subtitles))
	}
	if s := info.Subtitles[0]; s.TextBased || s.Codec != "hdmv_pgs_subtitle" || s.StreamIndex != 4 {
		t.Errorf("pgs = %+v", s)
	}
	if s := info.Subtitles[1]; !s.TextBased || !s.Forced || s.Language != "en" || s.Index != 1 {
		t.Errorf("forced srt = %+v", s)
	}
	if s := info.Subtitles[2]; !s.HearingImpaired || s.Language != "nl" || s.Forced {
		t.Errorf("sdh srt = %+v", s)
	}
	wantCh := []Chapter{{0, 512 * time.Second, "Chapter 01"}, {512 * time.Second, 1203500 * time.Millisecond, "Chapter 02"}}
	if !reflect.DeepEqual(info.Chapters, wantCh) {
		t.Errorf("chapters = %+v", info.Chapters)
	}
	if r := info.Resolution(); r != 2160 {
		t.Errorf("resolution = %d", r)
	}
	if s := info.Summary(); s != "HEVC 2160p HDR10 · TrueHD 7.1 · 3 subtitles" {
		t.Errorf("summary = %q", s)
	}
}

func TestProbeMP4(t *testing.T) {
	info := probeFixture(t, "mp4_h264_aac.json", "/m/a.mp4")
	if info.Container != "mp4" {
		t.Errorf("container = %q", info.Container)
	}
	// The cover art (attached_pic mjpeg) must not replace the film's video.
	if info.Video == nil || info.Video.Codec != "h264" || info.Video.BitDepth != 8 || info.Video.FPS != 25 || info.Video.HDR != "" {
		t.Fatalf("video = %+v", info.Video)
	}
	if len(info.Audio) != 1 || info.Audio[0].Language != "nl" || info.Audio[0].Profile != "LC" {
		t.Errorf("audio = %+v", info.Audio)
	}
	if len(info.Chapters) != 0 || len(info.Subtitles) != 0 {
		t.Errorf("chapters/subs = %v %v", info.Chapters, info.Subtitles)
	}
	if s := info.Summary(); s != "H.264 1080p · AAC stereo" {
		t.Errorf("summary = %q", s)
	}
}

func TestProbeMKVDTSASS(t *testing.T) {
	info := probeFixture(t, "mkv_h264_dts_ass.json", "/m/Perfect Blue.mkv")
	if info.Container != "mkv" {
		t.Errorf("container = %q", info.Container)
	}
	// avg_frame_rate "0/0" falls back to r_frame_rate; BPS-eng gives the bitrate.
	if v := info.Video; v.FPS < 23.97 || v.FPS > 23.98 || v.Bitrate != 10234567 {
		t.Errorf("video = %+v", v)
	}
	if r := info.Resolution(); r != 1080 {
		t.Errorf("scope 1920x800 resolution = %d", r)
	}
	if a := info.Audio[0]; a.Codec != "dts" || a.Language != "ja" || a.Profile != "DTS-HD MA" {
		t.Errorf("audio = %+v", a)
	}
	// The font attachment is not a subtitle.
	if len(info.Subtitles) != 1 || !info.Subtitles[0].TextBased || info.Subtitles[0].Language != "en" || !info.Subtitles[0].Default {
		t.Errorf("subs = %+v", info.Subtitles)
	}
	if s := info.Summary(); s != "H.264 1080p · DTS-HD MA 5.1 · 1 subtitle" {
		t.Errorf("summary = %q", s)
	}
}

func TestProbeAVI(t *testing.T) {
	info := probeFixture(t, "avi_xvid_mp3.json", "/m/old.rip.avi")
	if info.Container != "avi" || info.Video.Codec != "mpeg4" || info.Audio[0].Codec != "mp3" || info.Audio[0].Language != "" {
		t.Errorf("info = %+v", info)
	}
	if r := info.Resolution(); r != 480 {
		t.Errorf("resolution = %d", r)
	}
	if s := info.Summary(); s != "MPEG-4 Part 2 480p · MP3 stereo" {
		t.Errorf("summary = %q", s)
	}
}

func TestProbeWebMKeepsWebM(t *testing.T) {
	info := probeFixture(t, "mkv_h264_dts_ass.json", "/m/clip.webm")
	if info.Container != "webm" {
		t.Errorf("container = %q", info.Container)
	}
}

func TestProbeArgsAndErrors(t *testing.T) {
	var gotArgs []string
	p := &Prober{FFprobe: "/usr/bin/ffprobe", Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name != "/usr/bin/ffprobe" {
			t.Errorf("name = %q", name)
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Error("no timeout on context")
		}
		gotArgs = args
		return nil, errors.New("exit status 1: Invalid data found")
	}}
	_, err := p.Probe(context.Background(), "/m/x.mkv")
	if err == nil || !strings.Contains(err.Error(), "x.mkv") || !strings.Contains(err.Error(), "Invalid data") {
		t.Errorf("err = %v", err)
	}
	want := []string{"-v", "error", "-print_format", "json", "-show_format", "-show_streams", "-show_chapters", "/m/x.mkv"}
	if !reflect.DeepEqual(gotArgs, want) {
		t.Errorf("args = %q", gotArgs)
	}
	p.Run = func(context.Context, string, ...string) ([]byte, error) { return []byte("not json"), nil }
	if _, err := p.Probe(context.Background(), "/m/x.mkv"); err == nil {
		t.Error("bad json accepted")
	}
}

func TestHDRDetection(t *testing.T) {
	cases := []struct {
		transfer string
		dovi     bool
		want     string
	}{
		{"smpte2084", false, "hdr10"},
		{"arib-std-b67", false, "hlg"},
		{"smpte2084", true, "dv-hdr10"},
		{"", true, "dv"},
		{"bt709", false, ""},
	}
	for _, c := range cases {
		s := rawStream{CodecName: "hevc", ColorTransfer: c.transfer}
		if c.dovi {
			s.SideDataList = append(s.SideDataList, struct {
				SideDataType string `json:"side_data_type"`
			}{"DOVI configuration record"})
		}
		if got := parseVideo(s).HDR; got != c.want {
			t.Errorf("%q dovi=%v: %q, want %q", c.transfer, c.dovi, got, c.want)
		}
	}
}

func TestResolution(t *testing.T) {
	cases := []struct{ w, h, want int }{
		{3840, 2160, 2160}, {3840, 1600, 2160}, {3996, 2160, 2160},
		{1920, 1080, 1080}, {1920, 800, 1080}, {1440, 1080, 1080},
		{1280, 720, 720}, {1280, 536, 720}, {960, 720, 720},
		{720, 576, 576}, {720, 480, 480}, {640, 352, 480},
		{0, 0, 0},
	}
	for _, c := range cases {
		if got := (Info{Video: &Video{Width: c.w, Height: c.h}}).Resolution(); got != c.want {
			t.Errorf("%dx%d = %d, want %d", c.w, c.h, got, c.want)
		}
	}
	if (Info{}).Resolution() != 0 {
		t.Error("no video should be 0")
	}
}

func TestLanguage(t *testing.T) {
	cases := map[string]string{
		"eng": "en", "dut": "nl", "nld": "nl", "ger": "de", "deu": "de", "fre": "fr", "fra": "fr",
		"spa": "es", "ita": "it", "jpn": "ja", "kor": "ko", "und": "", "": "", "EN": "en",
		"en-US": "en", "pt_BR": "pt", "nl": "nl", "xyz": "xyz",
	}
	for in, want := range cases {
		if got := Language(in); got != want {
			t.Errorf("Language(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTextSubtitle(t *testing.T) {
	for _, c := range []string{"subrip", "ass", "ssa", "mov_text", "webvtt", "text"} {
		if !TextSubtitle(c) {
			t.Errorf("%s should be text", c)
		}
	}
	for _, c := range []string{"hdmv_pgs_subtitle", "dvd_subtitle", "dvb_subtitle"} {
		if TextSubtitle(c) {
			t.Errorf("%s should be image", c)
		}
	}
}

func TestProbeRealFFprobe(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
	// No media fixtures are checked in; the real binary must at least report a clear error.
	_, err := (&Prober{}).Probe(context.Background(), filepath.Join(t.TempDir(), "missing.mkv"))
	if err == nil {
		t.Error("probing a missing file succeeded")
	}
}
