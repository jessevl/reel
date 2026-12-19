// @file session_test.go
// @description Remux sessions with a fake ffmpeg that writes HLS files: argument list, reuse, waiting for files, path safety, LRU eviction, idle sweep and shutdown. One test runs real ffmpeg and skips when it is missing.
package stream

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeProc struct {
	once   sync.Once
	exit   chan error
	killed bool
	mu     sync.Mutex
}

func (p *fakeProc) Wait() error { return <-p.exit }
func (p *fakeProc) Kill() error {
	p.mu.Lock()
	p.killed = true
	p.mu.Unlock()
	p.once.Do(func() { p.exit <- errors.New("signal: killed") })
	return nil
}
func (p *fakeProc) finish(err error) { p.once.Do(func() { p.exit <- err }) }
func (p *fakeProc) wasKilled() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.killed
}

// fakeFFmpeg records starts; write decides what the "remux" puts in outDir.
type fakeFFmpeg struct {
	mu    sync.Mutex
	procs []*fakeProc
	args  [][]string
	write func(outDir string)
}

func (f *fakeFFmpeg) start(ctx context.Context, name string, args ...string) (Process, error) {
	p := &fakeProc{exit: make(chan error, 1)}
	f.mu.Lock()
	f.procs = append(f.procs, p)
	f.args = append(f.args, args)
	f.mu.Unlock()
	if f.write != nil {
		f.write(filepath.Dir(args[len(args)-1]))
	}
	return p, nil
}

func writeHLS(dir string) {
	os.WriteFile(filepath.Join(dir, "init.mp4"), []byte("init"), 0o644)
	os.WriteFile(filepath.Join(dir, "seg_00000.m4s"), []byte("segment0"), 0o644)
	os.WriteFile(filepath.Join(dir, "index.m3u8"), []byte("#EXTM3U\n#EXT-X-PLAYLIST-TYPE:EVENT\n#EXT-X-MAP:URI=\"init.mp4\"\n#EXTINF:6.0,\nseg_00000.m4s\n"), 0o644)
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newManager(t *testing.T, f *fakeFFmpeg) (*Manager, *clock) {
	c := &clock{t: time.Unix(1_800_000_000, 0)}
	m := &Manager{Dir: t.TempDir(), Start: f.start, Now: c.now, wait: 300 * time.Millisecond, poll: 5 * time.Millisecond}
	t.Cleanup(m.Shutdown)
	return m, c
}

var remuxPlan = Plan{Method: Remux, VideoStream: 0, AudioStream: 2, VideoCodec: "hevc", AudioCodec: "eac3", HLS: true}

func TestRemuxArgs(t *testing.T) {
	got := RemuxArgs("/media/Dune.mkv", remuxPlan, 90500*time.Millisecond, "/data/stream/abc")
	want := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-readrate", "3", "-readrate_initial_burst", "90",
		"-noaccurate_seek", "-ss", "90.500",
		"-i", "/media/Dune.mkv",
		"-map", "0:0", "-map", "0:2",
		"-c", "copy", "-tag:v", "hvc1",
		"-max_muxing_queue_size", "4096", "-avoid_negative_ts", "make_zero",
		"-f", "hls", "-hls_time", "6", "-hls_list_size", "0", "-hls_playlist_type", "event",
		"-hls_segment_type", "fmp4", "-hls_fmp4_init_filename", "init.mp4",
		"-hls_segment_filename", "/data/stream/abc/seg_%05d.m4s",
		"-hls_flags", "independent_segments+temp_file", "-start_number", "0",
		"/data/stream/abc/index.m3u8",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("args =\n%q\nwant\n%q", got, want)
	}
	h264 := Plan{Method: Remux, VideoStream: 1, AudioStream: -1, VideoCodec: "h264"}
	got = RemuxArgs("/m/a.mkv", h264, 0, "/o")
	for _, a := range got {
		if a == "-ss" || a == "-tag:v" {
			t.Errorf("unexpected %s in %q", a, got)
		}
	}
	if got[8] != "-i" || got[10] != "-map" || got[11] != "0:1" || got[13] != "0:a:0?" {
		t.Errorf("h264 args = %q", got)
	}
}

func TestRemuxArgsConvertAudio(t *testing.T) {
	plan := Plan{Method: Remux, VideoStream: 0, AudioStream: 1, VideoCodec: "h264", AudioCodec: "truehd", AudioChannels: 8, AudioConvert: true, HLS: true}
	got := strings.Join(RemuxArgs("/media/Dune.mkv", plan, 30*time.Second, "/o"), " ")
	for _, want := range []string{"-ss 30.000", "-map 0:0 -map 0:1", "-c:v copy -c:a aac -b:a 384k -ac 6", "-af aresample=async=1", "-f hls"} {
		if !strings.Contains(got, want) {
			t.Errorf("args lack %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "-c copy") {
		t.Errorf("audio conversion still copies everything: %s", got)
	}
	plan.AudioChannels = 2
	if got := strings.Join(RemuxArgs("/m/a.mkv", plan, 0, "/o"), " "); !strings.Contains(got, "-b:a 192k") || strings.Contains(got, "-ac ") {
		t.Errorf("stereo args = %s", got)
	}
	plan.AudioChannels = 4
	if got := strings.Join(RemuxArgs("/m/a.mkv", plan, 0, "/o"), " "); !strings.Contains(got, "-ac 2") {
		t.Errorf("4ch args = %s", got)
	}
}

func TestSessionKeepsConvertedApart(t *testing.T) {
	f := &fakeFFmpeg{write: writeHLS}
	m, _ := newManager(t, f)
	copyPlan := remuxPlan
	conv := remuxPlan
	conv.AudioConvert = true
	a, err := m.Open("file1", "/media/Dune.mkv", copyPlan, 0)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := m.Open("file1", "/media/Dune.mkv", conv, 0)
	c, _ := m.Open("file1", "/media/Dune.mkv", conv, 5*time.Second)
	if a.ID == b.ID || b.ID != c.ID || len(f.args) != 2 {
		t.Errorf("sessions: copy %s, convert %s, convert again %s, ffmpeg runs %d", a.ID, b.ID, c.ID, len(f.args))
	}
}

// A TV that Reel commands gets a session of its own: a browser that leaves closes the one it shared
// with other browsers, and that must never be the one a TV is playing from.
func TestSessionOfAnOwnerIsNotShared(t *testing.T) {
	f := &fakeFFmpeg{write: writeHLS}
	m, _ := newManager(t, f)
	browser, err := m.Open("file1", "/media/Dune.mkv", remuxPlan, 0)
	if err != nil {
		t.Fatal(err)
	}
	tv, _ := m.OpenFor("tv:living", "file1", "/media/Dune.mkv", remuxPlan, 0)
	again, _ := m.OpenFor("tv:living", "file1", "/media/Dune.mkv", remuxPlan, 3*time.Second)
	if tv.ID == browser.ID || again.ID != tv.ID || len(f.args) != 2 {
		t.Fatalf("sessions: browser %s, tv %s, tv again %s, ffmpeg runs %d", browser.ID, tv.ID, again.ID, len(f.args))
	}
	m.Close(browser.ID)
	if _, ok := m.Get(tv.ID); !ok || f.procs[1].wasKilled() {
		t.Error("closing the browser's session ended the TV's")
	}
}

// An unfinished playlist is served with a start at 0, once; anything that is not a playlist is left alone.
func TestPlaylistStartsAtTheBeginning(t *testing.T) {
	f := &fakeFFmpeg{write: writeHLS}
	m, _ := newManager(t, f)
	s, _ := m.Open("f", "/m/a.mkv", remuxPlan, 0)
	w := httptest.NewRecorder()
	m.ServeHLS(w, httptest.NewRequest("GET", "/", nil), s.ID, "index.m3u8")
	body, _ := io.ReadAll(w.Result().Body)
	if !strings.HasPrefix(string(body), "#EXTM3U\n#EXT-X-START:TIME-OFFSET=0\n#EXT-X-PLAYLIST-TYPE:EVENT\n") || !strings.HasSuffix(string(body), "seg_00000.m4s\n") {
		t.Errorf("playlist = %q", body)
	}
	if again := fromTheStart(body); string(again) != string(body) {
		t.Errorf("tag added twice: %q", again)
	}
	if got := fromTheStart([]byte("not a playlist")); string(got) != "not a playlist" {
		t.Errorf("changed %q", got)
	}
}

// The pace: ffmpeg is never stopped and reads a few times faster than real time after a head start, so an
// unfinished playlist keeps growing (an Apple TV ends a stream whose playlist stands still).
func TestRemuxArgsReadAtASteadyPace(t *testing.T) {
	args := RemuxArgs("/m/a.mkv", remuxPlan, 0, "/o")
	at := func(name string) int {
		for i, a := range args {
			if a == name {
				return i
			}
		}
		return -1
	}
	rate, burst, in := at("-readrate"), at("-readrate_initial_burst"), at("-i")
	if rate < 0 || burst < 0 || rate > in || burst > in || args[rate+1] != strconv.Itoa(ReadRate) || args[burst+1] != "90" {
		t.Errorf("args = %q", args)
	}
	if ReadRate < 2 {
		t.Errorf("ReadRate = %d: a segment must be added more often than a player reloads the playlist", ReadRate)
	}
	if _, pauses := any(&execProcess{}).(interface{ Pause() error }); pauses {
		t.Error("ffmpeg can be stopped again: the playlist would stand still")
	}
}

func TestSessionLifecycle(t *testing.T) {
	f := &fakeFFmpeg{write: writeHLS}
	m, clk := newManager(t, f)
	s, err := m.Open("file1", "/media/Dune.mkv", remuxPlan, 37*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if s.StartAt != 30*time.Second || s.FileID != "file1" || s.AudioStream != 2 || len(s.ID) != 32 {
		t.Errorf("session = %+v", s)
	}
	if f.args[0][9] != "-ss" || f.args[0][10] != "30.000" {
		t.Errorf("ffmpeg started at %q", f.args[0][8:11])
	}

	// Same file, track and bucket: reused.
	clk.add(time.Minute)
	again, err := m.Open("file1", "/media/Dune.mkv", remuxPlan, 39*time.Second)
	if err != nil || again.ID != s.ID || len(f.procs) != 1 || !again.LastSeen.Equal(clk.now()) {
		t.Errorf("reuse: %+v %v (starts %d)", again, err, len(f.procs))
	}
	// Different bucket: a new ffmpeg.
	other, _ := m.Open("file1", "/media/Dune.mkv", remuxPlan, 0)
	if other.ID == s.ID || len(f.procs) != 2 {
		t.Errorf("new bucket reused %s", other.ID)
	}

	for name, ct := range map[string]string{"index.m3u8": "application/vnd.apple.mpegurl", "init.mp4": "video/mp4", "seg_00000.m4s": "video/iso.segment"} {
		w := httptest.NewRecorder()
		m.ServeHLS(w, httptest.NewRequest("GET", "/", nil), s.ID, name)
		if w.Code != 200 || w.Header().Get("Content-Type") != ct || w.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Errorf("%s: %d %v", name, w.Code, w.Header())
		}
	}

	// A finished remux stays reusable; a failed one does not.
	f.procs[0].finish(nil)
	waitFor(t, func() bool { g, _ := m.Get(s.ID); return g.Done })
	if g, _ := m.Get(s.ID); g.Err != nil {
		t.Errorf("finished session err = %v", g.Err)
	}
	if r, _ := m.Open("file1", "/media/Dune.mkv", remuxPlan, 30*time.Second); r.ID != s.ID {
		t.Error("finished session not reused")
	}
	f.procs[1].finish(errors.New("exit status 1: broken"))
	waitFor(t, func() bool { g, _ := m.Get(other.ID); return g.Done })
	if g, _ := m.Get(other.ID); g.Err == nil {
		t.Error("failure not recorded")
	}
	if r, _ := m.Open("file1", "/media/Dune.mkv", remuxPlan, 0); r.ID == other.ID {
		t.Error("failed session reused")
	}

	m.Close(s.ID)
	if _, ok := m.Get(s.ID); ok {
		t.Error("closed session still listed")
	}
	if _, err := os.Stat(filepath.Join(m.Dir, s.ID)); !os.IsNotExist(err) {
		t.Errorf("closed session dir remains: %v", err)
	}
	w := httptest.NewRecorder()
	m.ServeHLS(w, httptest.NewRequest("GET", "/", nil), s.ID, "index.m3u8")
	if w.Code != 404 {
		t.Errorf("closed session served %d", w.Code)
	}
}

func TestServeHLSWaitsForFiles(t *testing.T) {
	f := &fakeFFmpeg{}
	m, _ := newManager(t, f)
	m.wait = 5 * time.Second
	s, err := m.Open("f", "/m/a.mkv", remuxPlan, 0)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(m.Dir, s.ID)
	// An empty playlist (no segment yet) must not be served.
	os.WriteFile(filepath.Join(dir, "index.m3u8"), []byte("#EXTM3U\n"), 0o644)
	go func() {
		time.Sleep(50 * time.Millisecond)
		writeHLS(dir)
	}()
	w := httptest.NewRecorder()
	m.ServeHLS(w, httptest.NewRequest("GET", "/", nil), s.ID, "index.m3u8")
	body, _ := io.ReadAll(w.Result().Body)
	if w.Code != 200 || !reflect.DeepEqual(w.Header().Get("Cache-Control"), "no-cache") || len(body) == 0 {
		t.Errorf("playlist: %d %q", w.Code, body)
	}

	// A segment that never comes: 404 once the wait runs out.
	m.wait = 50 * time.Millisecond
	w = httptest.NewRecorder()
	m.ServeHLS(w, httptest.NewRequest("GET", "/", nil), s.ID, "seg_00001.m4s")
	if w.Code != 404 {
		t.Errorf("missing segment = %d", w.Code)
	}
	// When ffmpeg exits, waiting stops at once.
	m.wait = 10 * time.Second
	f.procs[0].finish(nil)
	start := time.Now()
	w = httptest.NewRecorder()
	m.ServeHLS(w, httptest.NewRequest("GET", "/", nil), s.ID, "seg_00009.m4s")
	if w.Code != 404 || time.Since(start) > 2*time.Second {
		t.Errorf("after exit = %d in %v", w.Code, time.Since(start))
	}
}

func TestServeHLSRejectsBadNames(t *testing.T) {
	f := &fakeFFmpeg{write: writeHLS}
	m, _ := newManager(t, f)
	s, _ := m.Open("f", "/m/a.mkv", remuxPlan, 0)
	os.WriteFile(filepath.Join(m.Dir, "secret.txt"), []byte("x"), 0o644)
	for _, name := range []string{"../secret.txt", "..%2fsecret.txt", "seg_1.m4s", "index.m3u8/..", "/etc/passwd", "", "seg_00000.m4s.tmp"} {
		w := httptest.NewRecorder()
		m.ServeHLS(w, httptest.NewRequest("GET", "/", nil), s.ID, name)
		if w.Code != 404 {
			t.Errorf("%q = %d", name, w.Code)
		}
	}
	w := httptest.NewRecorder()
	m.ServeHLS(w, httptest.NewRequest("GET", "/", nil), "../"+s.ID, "index.m3u8")
	if w.Code != 404 {
		t.Errorf("bad session id = %d", w.Code)
	}
	w = httptest.NewRecorder()
	m.ServeHLS(w, httptest.NewRequest("OPTIONS", "/", nil), s.ID, "index.m3u8")
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("preflight = %d", w.Code)
	}
}

func TestSessionEvictionAndSweep(t *testing.T) {
	f := &fakeFFmpeg{write: writeHLS}
	m, clk := newManager(t, f)
	m.MaxSessions = 2
	m.IdleTimeout = 3 * time.Minute
	a, _ := m.Open("a", "/m/a.mkv", remuxPlan, 0)
	clk.add(time.Second)
	b, _ := m.Open("b", "/m/b.mkv", remuxPlan, 0)
	clk.add(time.Second)
	// Touch a so b is the least recently used.
	m.ServeHLS(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil), a.ID, "index.m3u8")
	clk.add(time.Second)
	c, _ := m.Open("c", "/m/c.mkv", remuxPlan, 0)
	if _, ok := m.Get(b.ID); ok {
		t.Error("LRU session b survived")
	}
	if !f.procs[1].wasKilled() {
		t.Error("evicted ffmpeg not killed")
	}
	if _, ok := m.Get(a.ID); !ok {
		t.Error("recently used session a evicted")
	}
	if g, _ := m.Get(b.ID); g.Err != nil {
		t.Error("eviction recorded as failure")
	}

	// An orphan directory from a previous run, and an unrelated one that must stay.
	orphan := filepath.Join(m.Dir, "0123456789abcdef0123456789abcdef")
	keep := filepath.Join(m.Dir, "not-a-session")
	os.Mkdir(orphan, 0o755)
	os.Mkdir(keep, 0o755)
	old := clk.now().Add(-time.Hour)
	os.Chtimes(orphan, old, old)
	os.Chtimes(keep, old, old)

	clk.add(2 * time.Minute)
	m.ServeHLS(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil), c.ID, "index.m3u8")
	clk.add(2 * time.Minute)
	m.Sweep()
	if _, ok := m.Get(a.ID); ok {
		t.Error("idle session a not swept")
	}
	if _, ok := m.Get(c.ID); !ok {
		t.Error("active session c swept")
	}
	if _, err := os.Stat(filepath.Join(m.Dir, a.ID)); !os.IsNotExist(err) {
		t.Error("swept session dir remains")
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Error("orphan dir remains")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("unrelated dir removed")
	}

	m.Shutdown()
	if _, ok := m.Get(c.ID); ok {
		t.Error("shutdown left a session")
	}
	if _, err := os.Stat(filepath.Join(m.Dir, c.ID)); !os.IsNotExist(err) {
		t.Error("shutdown left files")
	}
}

func TestOpenErrors(t *testing.T) {
	m := &Manager{Dir: t.TempDir(), Start: func(context.Context, string, ...string) (Process, error) {
		return nil, errors.New("exec: \"ffmpeg\": executable file not found")
	}}
	if _, err := m.Open("f", "/m/a.mkv", remuxPlan, 0); err == nil {
		t.Error("start failure not reported")
	}
	if entries, _ := os.ReadDir(m.Dir); len(entries) != 0 {
		t.Errorf("failed start left %d dirs", len(entries))
	}
	if _, err := m.Open("f", "/m/a.mkv", Plan{Method: Direct}, 0); err == nil {
		t.Error("direct plan opened a session")
	}
}

func TestRealFFmpegStartsAndStops(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	m := &Manager{Dir: t.TempDir()}
	defer m.Shutdown()
	s, err := m.Open("f", filepath.Join(t.TempDir(), "missing.mkv"), remuxPlan, 0)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { g, _ := m.Get(s.ID); return g.Done })
	if g, _ := m.Get(s.ID); g.Err == nil {
		t.Error("remuxing a missing file succeeded")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(2 * time.Millisecond)
	}
}
