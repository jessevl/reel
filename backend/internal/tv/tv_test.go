// @file tv_test.go
// @description The TV service with a fake TV session and a fake planner: the address a TV is given, sealed devices, play at a position, progress, pause, seek and subtitle change as restarts, the next episode, a stop on the TV, and failures as sentences.
// Used by: go test.
package tv

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"reel/internal/airplay"
	"reel/internal/play"
	"reel/internal/settings"
	"reel/internal/testutil"
)

func TestAddress(t *testing.T) {
	for _, c := range []struct{ override, scheme, host, want string }{
		{"", "https", "reel.local", "http://reel.local"},
		{"", "https", "192.168.1.20:3014", "http://192.168.1.20:3014"},
		{"", "https", "nas", "http://nas"},
		{"", "https", "reel.example.com", "https://reel.example.com"},
		{"", "http", "reel.example.com", "http://reel.example.com"},
		{"http://10.0.0.5:3014/", "https", "reel.example.com", "http://10.0.0.5:3014"},
	} {
		if got := Address(c.override, c.scheme, c.host); got != c.want {
			t.Errorf("Address(%q, %q, %q) = %q, want %q", c.override, c.scheme, c.host, got, c.want)
		}
	}
	if got := Sweep("192.168.1.47"); len(got) != 1 || got[0].String() != "192.168.1.0/24" {
		t.Errorf("Sweep of a home address = %v", got)
	}
	if got := Sweep("8.8.8.8"); got != nil {
		t.Errorf("Sweep of a public address = %v", got)
	}
}

// fakeRemote is a TV session: it records what it was told and plays what the test says.
type fakeRemote struct {
	mu      sync.Mutex
	url     string
	start   time.Duration
	rates   []float64
	pb      airplay.Playback
	done    chan struct{}
	closed  bool
	failure error
}

func (f *fakeRemote) Play(url string, start time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.url, f.start = url, start
	return f.failure
}
func (f *fakeRemote) SetRate(r float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rates = append(f.rates, r)
	return nil
}
func (f *fakeRemote) Refresh() error { return nil }
func (f *fakeRemote) Playback() airplay.Playback {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pb
}
func (f *fakeRemote) set(pb airplay.Playback) {
	f.mu.Lock()
	f.pb = pb
	f.mu.Unlock()
}
func (f *fakeRemote) Done() <-chan struct{} { return f.done }
func (f *fakeRemote) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.closed {
		f.closed = true
		close(f.done)
	}
}

type saved struct {
	episode  string
	position float64
}

// fakePlanner plans every file as a 600 s remux whose session starts 4 s before the asked start.
type fakePlanner struct {
	mu      sync.Mutex
	plans   []play.PlanRequest
	saves   []saved
	refuse  *play.PlanError
	touched int
}

func (f *fakePlanner) Plan(_ context.Context, _, _, fileID string, req play.PlanRequest) (play.PlanResponse, *play.PlanError) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuse != nil {
		return play.PlanResponse{}, f.refuse
	}
	f.plans = append(f.plans, req)
	res := play.PlanResponse{
		Method: "remux", HLS: true, Duration: 600, StartAt: max(0, req.Start-4), SessionID: "sess-" + fileID,
		MasterURL: "/stream/hls/tok/sess-" + fileID + "/master.m3u8",
		Item:      play.Item{TitleID: "title", EpisodeID: req.EpisodeID, FileID: fileID},
		Subtitles: []play.Track{{ID: "e2", Label: "English"}, {ID: "e3", Label: "Nederlands", Default: true}},
	}
	if fileID == "file1" {
		res.Next = &play.Item{TitleID: "title", EpisodeID: "ep2", FileID: "file2"}
	}
	return res, nil
}
func (f *fakePlanner) SaveProgress(_, _, episodeID string, position, _ float64, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saves = append(f.saves, saved{episodeID, position})
	return nil
}
func (f *fakePlanner) Touch(string) {
	f.mu.Lock()
	f.touched++
	f.mu.Unlock()
}
func (f *fakePlanner) lastSave() (saved, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.saves) == 0 {
		return saved{}, false
	}
	return f.saves[len(f.saves)-1], true
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func setup(t *testing.T) (*Service, *fakePlanner, func() *fakeRemote) {
	t.Helper()
	app := testutil.NewApp(t)
	planner := &fakePlanner{}
	s := New(settings.New(app, "test-secret"), planner)
	s.Tick = 2 * time.Millisecond
	var mu sync.Mutex
	var remotes []*fakeRemote
	s.Dial = func(context.Context, string, airplay.Credentials) (Remote, error) {
		r := &fakeRemote{done: make(chan struct{})}
		mu.Lock()
		remotes = append(remotes, r)
		mu.Unlock()
		return r, nil
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	creds := airplay.Credentials{DeviceKey: pub, Seed: priv.Seed(), DeviceID: []byte("tv"), ClientID: []byte("reel")}
	if err := s.saveDevices([]Device{{ID: "living", Name: "Living Room", Address: "192.168.1.46:7000", DeviceID: "0A:42", Credentials: creds.String()}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Shutdown)
	return s, planner, func() *fakeRemote {
		mu.Lock()
		defer mu.Unlock()
		return remotes[len(remotes)-1]
	}
}

func TestDevicesAreSealed(t *testing.T) {
	s, _, _ := setup(t)
	if list := s.Devices(); len(list) != 1 || list[0].Name != "Living Room" || list[0].Credentials == "" {
		t.Fatalf("devices read back as %+v", list)
	}
	if shown := s.Settings.All("system")["tv.devices"]; shown != settings.Mask {
		t.Errorf("the settings API shows tv.devices as %v", shown)
	}
	if err := s.Forget("living"); err != nil || len(s.Devices()) != 0 {
		t.Fatalf("forget: %v, %d left", err, len(s.Devices()))
	}
}

func TestPlaySeekAndNextEpisode(t *testing.T) {
	s, planner, remote := setup(t)
	ctx := context.Background()
	now, err := s.Start(ctx, "living", "user1", "Jelle", "http://reel.local", Request{FileID: "file1", EpisodeID: "ep1", Start: 100})
	if err != nil {
		t.Fatal(err)
	}
	if now.State != airplay.StateLoading || now.Position != 100 || now.Subtitle != "e3" || now.Device != "Living Room" {
		t.Fatalf("after start: %+v", now)
	}
	r := remote()
	if r.url != "http://reel.local/stream/hls/tok/sess-file1/master.m3u8?sub=e3" || r.start != 4*time.Second {
		t.Fatalf("the TV was sent %q at %v", r.url, r.start)
	}

	// The TV reports stream time; the page gets media time (the session began at 96 s).
	r.set(airplay.Playback{State: airplay.StatePlaying, Position: 44 * time.Second, Rate: 0})
	waitFor(t, "playing at 140 s", func() bool { n, _ := s.Now("living"); return n.State == airplay.StatePlaying && n.Position == 140 })
	waitFor(t, "progress saved", func() bool { sv, ok := planner.lastSave(); return ok && sv == saved{"ep1", 140} })

	if _, err := s.Do(ctx, "living", Control{Action: "pause"}); err != nil {
		t.Fatal(err)
	}
	if len(r.rates) != 1 || r.rates[0] != 0 {
		t.Fatalf("pause sent rates %v", r.rates)
	}

	// Seeking starts the stream again at the new place, keeping the subtitle; the old session is closed quietly.
	now, err = s.Do(ctx, "living", Control{Action: "seek", Position: 300})
	if err != nil {
		t.Fatal(err)
	}
	r2 := remote()
	if r2 == r || !r.closed || r2.start != 4*time.Second || !strings.HasSuffix(r2.url, "?sub=e3") || now.State != airplay.StateLoading || now.Position != 300 {
		t.Fatalf("after seek: closed=%v start=%v url=%q now=%+v", r.closed, r2.start, r2.url, now)
	}
	if last := planner.plans[len(planner.plans)-1]; last.Start != 300 || last.EpisodeID != "ep1" {
		t.Fatalf("seek planned %+v", last)
	}

	// Subtitles off: again a restart, at the place the TV is.
	r2.set(airplay.Playback{State: airplay.StatePlaying, Position: 14 * time.Second})
	waitFor(t, "playing at 310 s", func() bool { n, _ := s.Now("living"); return n.Position == 310 })
	if _, err := s.Do(ctx, "living", Control{Action: "subtitle", Subtitle: ""}); err != nil {
		t.Fatal(err)
	}
	r3 := remote()
	if strings.Contains(r3.url, "?sub=") || planner.plans[len(planner.plans)-1].Start != 310 {
		t.Fatalf("subtitles off sent %q from %v", r3.url, planner.plans[len(planner.plans)-1].Start)
	}

	// The episode ends: it is marked watched and the next one starts on the same TV.
	r3.set(airplay.Playback{State: airplay.StatePlaying, Position: 290 * time.Second})
	waitFor(t, "playing at 596 s", func() bool { n, _ := s.Now("living"); return n.Position == 596 })
	r3.set(airplay.Playback{State: airplay.StateEnded})
	waitFor(t, "the next episode", func() bool { n, _ := s.Now("living"); return n.FileID == "file2" && n.EpisodeID == "ep2" })
	planner.mu.Lock()
	watched := false
	for _, sv := range planner.saves {
		watched = watched || sv == saved{"ep1", 600}
	}
	planner.mu.Unlock()
	if !watched {
		t.Errorf("the finished episode was not saved as watched: %v", planner.saves)
	}

	// Stopped with the TV's own remote: Reel notices and keeps the position.
	r4 := remote()
	r4.set(airplay.Playback{State: airplay.StatePlaying, Position: 50 * time.Second})
	waitFor(t, "playing the next episode", func() bool { n, _ := s.Now("living"); return n.State == airplay.StatePlaying && n.Position == 50 })
	r4.Close()
	waitFor(t, "stopped", func() bool { n, _ := s.Now("living"); return n.State == airplay.StateStopped })
	if sv, _ := planner.lastSave(); sv != (saved{"ep2", 50}) {
		t.Errorf("last save %v", sv)
	}
	if _, err := s.Do(ctx, "living", Control{Action: "pause"}); err == nil {
		t.Error("pausing a stopped TV succeeded")
	}
}

// An Apple TV that loses the stream says the item played to its end. Minutes into an episode that is not
// the end: nothing is marked watched, the next episode does not start, the stream starts again where it was,
// and when that keeps happening the session fails with a sentence instead of going round.
func TestAnEarlyEndIsNotTheEnd(t *testing.T) {
	s, planner, remote := setup(t)
	if _, err := s.Start(context.Background(), "living", "user1", "Jelle", "http://reel.local", Request{FileID: "file1", EpisodeID: "ep1"}); err != nil {
		t.Fatal(err)
	}
	if planner.plans[0].Owner != "tv:living" {
		t.Errorf("the TV's session is not its own: owner %q", planner.plans[0].Owner)
	}
	last := remote()
	for try := 1; try <= earlyTries; try++ {
		last.set(airplay.Playback{State: airplay.StatePlaying, Position: 104 * time.Second})
		waitFor(t, "playing", func() bool { n, _ := s.Now("living"); return n.State == airplay.StatePlaying && n.Position >= 104 })
		at, _ := s.Now("living")
		last.set(airplay.Playback{State: airplay.StateEnded})
		waitFor(t, "the stream starting again", func() bool { return remote() != last })
		planner.mu.Lock()
		again := planner.plans[len(planner.plans)-1]
		planner.mu.Unlock()
		now, _ := s.Now("living")
		if !last.closed || again.Start != at.Position || again.EpisodeID != "ep1" || now.FileID != "file1" || (now.State != airplay.StateLoading && now.State != airplay.StatePlaying) || now.Subtitle != "e3" {
			t.Fatalf("try %d: planned %+v, now %+v", try, again, now)
		}
		last = remote()
	}
	last.set(airplay.Playback{State: airplay.StatePlaying, Position: 104 * time.Second})
	waitFor(t, "playing", func() bool { n, _ := s.Now("living"); return n.State == airplay.StatePlaying })
	last.set(airplay.Playback{State: airplay.StateEnded})
	waitFor(t, "giving up", func() bool { n, _ := s.Now("living"); return n.State == airplay.StateFailed })
	now, _ := s.Now("living")
	if now.FileID != "file1" || !strings.Contains(now.Error, "Living Room lost the stream at ") || remote() != last {
		t.Errorf("after giving up: %+v", now)
	}
	planner.mu.Lock()
	defer planner.mu.Unlock()
	for _, sv := range planner.saves {
		if sv.position >= 600 || sv.episode != "ep1" {
			t.Errorf("saved %+v: an early end must not mark the episode watched or move on", sv)
		}
	}
	if len(planner.plans) != 1+earlyTries {
		t.Errorf("planned %d times", len(planner.plans))
	}
}

func TestEarlyEnd(t *testing.T) {
	for _, c := range []struct {
		position, duration float64
		early              bool
	}{
		{104, 2700, true},   // "ended" 100 s into a 45 min episode
		{2560, 2700, true},  // more than 5% before the end
		{2640, 2700, false}, // in the credits: the end
		{2700, 2700, false},
		{300, 0, false},    // no known length: believe the TV
		{20, 90, true},     // short clips keep a minute
		{35, 90, false},    //
		{6800, 7200, true}, // a film: 6 minutes
	} {
		if got := earlyEnd(c.position, c.duration); got != c.early {
			t.Errorf("earlyEnd(%v, %v) = %v", c.position, c.duration, got)
		}
	}
	if clock(187) != "3:07" || clock(3727) != "1:02:07" {
		t.Errorf("clock: %s %s", clock(187), clock(3727))
	}
}

func TestProblemsAreSentences(t *testing.T) {
	s, planner, _ := setup(t)
	ctx := context.Background()
	if _, err := s.Start(ctx, "nope", "u", "n", "http://reel.local", Request{FileID: "file1"}); status(err) != http.StatusNotFound {
		t.Errorf("unknown TV: %v", err)
	}
	planner.refuse = &play.PlanError{Status: http.StatusGone, Message: "The file is no longer on disk."}
	if _, err := s.Start(ctx, "living", "u", "n", "http://reel.local", Request{FileID: "file1"}); status(err) != http.StatusGone {
		t.Errorf("missing file: %v", err)
	}
	planner.refuse = nil
	s.Dial = func(context.Context, string, airplay.Credentials) (Remote, error) { return nil, airplay.ErrNotPaired }
	_, err := s.Start(ctx, "living", "u", "n", "http://reel.local", Request{FileID: "file1"})
	if status(err) != http.StatusConflict || !strings.Contains(err.Error(), "pair it again") {
		t.Errorf("forgotten pairing: %v", err)
	}
	if _, err := s.Do(ctx, "living", Control{Action: "pause"}); status(err) != http.StatusConflict {
		t.Errorf("control with nothing playing: %v", err)
	}
}

func status(err error) int {
	var p *Problem
	if errors.As(err, &p) {
		return p.Status
	}
	return 0
}
