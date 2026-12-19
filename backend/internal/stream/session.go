// @file session.go
// @description Remux sessions: one ffmpeg per (file, audio track, start bucket) copying streams into fragmented-MP4 HLS under Dir/<id>, served while it is still being written. Rules: the picture is never re-encoded (-c:v copy) and audio is copied too unless the plan converts it to AAC (Plan.AudioConvert: DTS, TrueHD and other codecs the device can't play; stereo or 5.1); a live session for the same file, track and bucket is reused so reloads and a second device don't start another ffmpeg; at most MaxSessions run and the least recently used is stopped for a new one; a session nobody requested for IdleTimeout is killed and its directory deleted; ffmpeg reads at ReadRate times real time after a ReadBurst head start and is never stopped in between, so the playlist of an unfinished session gains a segment every couple of seconds (an Apple TV or iPhone takes a playlist that stands still for longer than about one and a half segments as the end of the stream, plays out what is listed and reports that the film ended); the playlist is served with EXT-X-START at 0 so a player that is given no position starts at the beginning and not at the newest segment; a session opened for an owner (a TV that Reel commands) is never shared with, and so never closed by, a browser. Every exec goes through Manager.Start so tests run without ffmpeg.
// Used by: the playback routes (Open, ServeHLS, Close) and the app's 30 s ticker (Sweep) and shutdown hook.
package stream

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// startBucket groups start positions so "resume at 37 s" and "resume at 39 s" share one
// ffmpeg. The session starts at the bucket's beginning (Session.StartAt) and the player
// seeks the remaining few seconds itself.
const startBucket = 10 * time.Second

const (
	// ReadRate is how many times faster than real time ffmpeg reads the file. A steady pace keeps the
	// playlist growing for as long as the session is unfinished (see the file description); it also keeps
	// a converted sound track from holding a core for minutes.
	ReadRate = 3
	// ReadBurst is the head start read at full speed, so playback starts at once and a short skip ahead
	// is already on disk.
	ReadBurst = 90 * time.Second
)

// Process is a running ffmpeg.
type Process interface {
	Wait() error
	Kill() error
}

// Session is a snapshot of one remux session.
type Session struct {
	ID          string
	FileID      string
	Path        string
	AudioStream int
	StartAt     time.Duration // media time of the playlist's 0; add it to player time, and shift subtitles by -StartAt
	Started     time.Time
	LastSeen    time.Time
	Done        bool  // ffmpeg exited (the playlist then ends with #EXT-X-ENDLIST when it succeeded)
	Err         error // why ffmpeg failed; nil when it finished or was stopped by the Manager
}

// Manager runs and serves remux sessions. Configure the exported fields before first use.
type Manager struct {
	Dir         string // DATA_DIR/stream; each session in Dir/<id>
	FFmpeg      string // default "ffmpeg"
	Start       func(ctx context.Context, name string, args ...string) (Process, error)
	FFprobe     string        // default "ffprobe"; finds the keyframe a session really starts at
	IdleTimeout time.Duration // default 3 min
	MaxSessions int           // default 4
	Now         func() time.Time

	mu       sync.Mutex
	sessions map[string]*entry
	wait     time.Duration // how long ServeHLS waits for a file ffmpeg hasn't written yet (20 s)
	poll     time.Duration // how often it looks (100 ms)
}

type entry struct {
	s       Session
	key     string
	dir     string
	proc    Process
	cancel  context.CancelFunc
	stopped bool          // the Manager killed it, so Wait's error is not a failure
	done    chan struct{} // closed when Wait returns
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func (m *Manager) idle() time.Duration {
	if m.IdleTimeout > 0 {
		return m.IdleTimeout
	}
	return 3 * time.Minute
}

func (m *Manager) maxSessions() int {
	if m.MaxSessions > 0 {
		return m.MaxSessions
	}
	return 4
}

// Open starts (or reuses) a remux session for plan, beginning at startAt rounded down to
// a 10 s bucket. The returned Session is a snapshot; Get reads the current state.
func (m *Manager) Open(fileID, path string, plan Plan, startAt time.Duration) (*Session, error) {
	return m.OpenFor("", fileID, path, plan, startAt)
}

// OpenFor is Open for an owner that must keep the session to itself (a TV that Reel commands: "tv:<id>").
// Browsers share sessions (owner "") and close theirs when they leave; a session of an owner is only
// reused by that owner, so a browser never gets its id and cannot end it under the TV.
func (m *Manager) OpenFor(owner, fileID, path string, plan Plan, startAt time.Duration) (*Session, error) {
	if plan.Method != Remux {
		return nil, fmt.Errorf("open stream session: plan is %q, not remux", plan.Method)
	}
	if m.Dir == "" {
		return nil, errors.New("open stream session: no stream directory")
	}
	if startAt < 0 {
		startAt = 0
	}
	startAt = startAt.Truncate(startBucket)
	key := fmt.Sprintf("%s|%d|%t|%d|%s", fileID, plan.AudioStream, plan.AudioConvert, startAt/time.Second, owner)
	now := m.now()

	start := m.Start
	if start == nil {
		start = execStart
	}
	bin := m.FFmpeg
	if bin == "" {
		bin = "ffmpeg"
	}

	// The picture is copied, so the stream's 0 is the keyframe at or before startAt, not
	// startAt: the player's clock and the subtitles must use that time.
	realStart := startAt
	if startAt > 0 {
		if k, ok := KeyframeBefore(m.FFprobe, path, plan.VideoStream, startAt); ok {
			realStart = k
		}
	}

	// The lock is held through starting ffmpeg (a fork, not the remux) so two players
	// opening the same file at once share one session.
	m.mu.Lock()
	if m.sessions == nil {
		m.sessions = map[string]*entry{}
	}
	for _, e := range m.sessions {
		if e.key == key && !e.stopped && e.s.Err == nil {
			e.s.LastSeen = now
			s := e.s
			m.mu.Unlock()
			return &s, nil
		}
	}
	// Make room by stopping the least recently used sessions; they are killed after unlocking.
	var evict []*entry
	defer func() {
		for _, e := range evict {
			m.stop(e)
		}
	}()
	for len(m.sessions) >= m.maxSessions() {
		var lru *entry
		for _, e := range m.sessions {
			if lru == nil || e.s.LastSeen.Before(lru.s.LastSeen) {
				lru = e
			}
		}
		delete(m.sessions, lru.s.ID)
		lru.stopped = true
		evict = append(evict, lru)
	}
	e, err := m.launch(start, bin, path, plan, startAt, realStart)
	if err != nil {
		m.mu.Unlock()
		return nil, err
	}
	e.key = key
	e.s.FileID = fileID
	e.s.Started, e.s.LastSeen = now, now
	m.sessions[e.s.ID] = e
	s := e.s
	m.mu.Unlock()
	return &s, nil
}

// launch makes the session directory and starts ffmpeg. Called with m.mu held.
func (m *Manager) launch(start func(context.Context, string, ...string) (Process, error), bin, path string, plan Plan, startAt, realStart time.Duration) (*entry, error) {
	id, err := newID()
	if err != nil {
		return nil, fmt.Errorf("open stream session: %w", err)
	}
	dir := filepath.Join(m.Dir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("open stream session: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	proc, err := start(ctx, bin, RemuxArgs(path, plan, startAt, dir)...)
	if err != nil {
		cancel()
		os.RemoveAll(dir)
		return nil, fmt.Errorf("start ffmpeg: %w", err)
	}
	e := &entry{
		s:   Session{ID: id, Path: path, AudioStream: plan.AudioStream, StartAt: realStart},
		dir: dir, proc: proc, cancel: cancel, done: make(chan struct{}),
	}
	go func() {
		err := proc.Wait()
		m.mu.Lock()
		e.s.Done = true
		if !e.stopped {
			e.s.Err = err
		}
		m.mu.Unlock()
		close(e.done)
	}()
	return e, nil
}

// Get returns the current state of a session.
func (m *Manager) Get(sessionID string) (Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.sessions[sessionID]; ok {
		return e.s, true
	}
	return Session{}, false
}

// hlsName is every file a session serves; anything else (including "../") is a 404.
var hlsName = regexp.MustCompile(`^(index\.m3u8|init\.mp4|seg_[0-9]{5,9}\.m4s)$`)

// ServeHLS serves a session's playlist, init segment or media segment. A file ffmpeg
// hasn't written yet is waited for (up to 20 s) because players ask for the playlist
// right after Open and for the next segment as soon as it is listed.
func (m *Manager) ServeHLS(w http.ResponseWriter, r *http.Request, sessionID, name string) {
	CORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !hlsName.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	m.mu.Lock()
	e, ok := m.sessions[sessionID]
	if ok {
		e.s.LastSeen = m.now()
	}
	m.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}

	wait, poll := m.wait, m.poll
	if wait <= 0 {
		wait = 20 * time.Second
	}
	if poll <= 0 {
		poll = 100 * time.Millisecond
	}
	deadline := time.Now().Add(wait)
	for !ready(e.dir, name) {
		select {
		case <-e.done:
			// ffmpeg is gone: whatever exists now is all there will be.
			if !ready(e.dir, name) {
				http.NotFound(w, r)
				return
			}
			continue
		case <-r.Context().Done():
			return
		case <-time.After(poll):
		}
		if time.Now().After(deadline) {
			http.NotFound(w, r)
			return
		}
	}

	path := filepath.Join(e.dir, name)
	if name == "index.m3u8" {
		data, err := os.ReadFile(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		// The playlist grows while ffmpeg runs; players must refetch it.
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(fromTheStart(data))
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if name == "init.mp4" {
		w.Header().Set("Content-Type", "video/mp4")
	} else {
		w.Header().Set("Content-Type", "video/iso.segment")
	}
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// fromTheStart adds EXT-X-START at 0 to a media playlist. Without it a player that is given no position
// (an Apple TV starting the next episode) joins an unfinished playlist near its newest segment, minutes in.
func fromTheStart(playlist []byte) []byte {
	const head, tag = "#EXTM3U\n", "#EXT-X-START:TIME-OFFSET=0\n"
	if !bytes.HasPrefix(playlist, []byte(head)) || bytes.Contains(playlist, []byte("#EXT-X-START")) {
		return playlist
	}
	out := make([]byte, 0, len(playlist)+len(tag))
	out = append(out, head...)
	out = append(out, tag...)
	return append(out, playlist[len(head):]...)
}

// ready reports whether a file can be served whole. Segments appear by rename
// (-hls_flags temp_file), so existing means complete. The playlist counts once it lists
// a segment, and init.mp4 only then too: ffmpeg finishes it before the first segment.
func ready(dir, name string) bool {
	switch name {
	case "index.m3u8", "init.mp4":
		data, err := os.ReadFile(filepath.Join(dir, "index.m3u8"))
		if err != nil || !(strings.Contains(string(data), "#EXTINF") || strings.Contains(string(data), "#EXT-X-ENDLIST")) {
			return false
		}
		if name == "index.m3u8" {
			return true
		}
	}
	st, err := os.Stat(filepath.Join(dir, name))
	return err == nil && st.Mode().IsRegular() && st.Size() > 0
}

// Close stops a session and deletes its files.
func (m *Manager) Close(sessionID string) {
	m.mu.Lock()
	e, ok := m.sessions[sessionID]
	if ok {
		delete(m.sessions, sessionID)
		e.stopped = true
	}
	m.mu.Unlock()
	if ok {
		m.stop(e)
	}
}

// Sweep stops sessions idle for IdleTimeout and deletes session directories left over
// from a crash or restart. The app calls it every 30 s.
func (m *Manager) Sweep() {
	now := m.now()
	idle := m.idle()
	m.mu.Lock()
	var stale []*entry
	for id, e := range m.sessions {
		if now.Sub(e.s.LastSeen) > idle {
			delete(m.sessions, id)
			e.stopped = true
			stale = append(stale, e)
		}
	}
	live := map[string]bool{}
	for id := range m.sessions {
		live[id] = true
	}
	m.mu.Unlock()
	for _, e := range stale {
		m.stop(e)
	}
	if m.Dir == "" {
		return
	}
	entries, err := os.ReadDir(m.Dir)
	if err != nil {
		return
	}
	for _, d := range entries {
		// Only names this Manager could have made, so a misconfigured Dir never loses other files.
		if !d.IsDir() || live[d.Name()] || !isID(d.Name()) {
			continue
		}
		if info, err := d.Info(); err == nil && now.Sub(info.ModTime()) > idle {
			os.RemoveAll(filepath.Join(m.Dir, d.Name()))
		}
	}
}

// Shutdown stops every session and deletes their files.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	all := make([]*entry, 0, len(m.sessions))
	for id, e := range m.sessions {
		delete(m.sessions, id)
		e.stopped = true
		all = append(all, e)
	}
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, e := range all {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.stop(e)
		}()
	}
	wg.Wait()
}

// stop kills ffmpeg, waits briefly for it to exit (so it can't write into a directory
// being deleted) and removes the session's files. Call it without m.mu held.
func (m *Manager) stop(e *entry) {
	e.cancel()
	e.proc.Kill()
	select {
	case <-e.done:
	case <-time.After(5 * time.Second):
	}
	os.RemoveAll(e.dir)
}

// RemuxArgs is ffmpeg's argument list (without the binary) for copying the plan's video
// and audio into fMP4 HLS in outDir. path should be absolute so ffmpeg never reads it as a
// protocol URL. -ss before -i seeks to the keyframe at or before startAt, which stream
// copy needs anyway. -readrate with its burst is the pace described in the file description.
func RemuxArgs(path string, plan Plan, startAt time.Duration, outDir string) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin",
		"-readrate", strconv.Itoa(ReadRate), "-readrate_initial_burst", strconv.Itoa(int(ReadBurst / time.Second))}
	if startAt > 0 {
		// -noaccurate_seek: the copied picture can only start at a keyframe, and by default
		// ffmpeg cuts re-encoded audio exactly at -ss, so the sound would start late by the
		// gap to that keyframe. Without it both start at the keyframe and stay in step.
		args = append(args, "-noaccurate_seek", "-ss", strconv.FormatFloat(startAt.Seconds(), 'f', 3, 64))
	}
	audio := "0:a:0?"
	if plan.AudioStream >= 0 {
		audio = fmt.Sprintf("0:%d", plan.AudioStream)
	}
	args = append(args, "-i", path, "-map", fmt.Sprintf("0:%d", plan.VideoStream), "-map", audio)
	if plan.AudioConvert && plan.AudioStream >= 0 {
		// Only the sound is re-encoded. -ac fixes the layout (the AAC encoder rejects some
		// DTS layouts such as 5.1(side)); aresample fills gaps. No first_pts=0: it would pull
		// the audio back to zero while the picture starts at its keyframe.
		args = append(args, "-c:v", "copy", "-c:a", "aac", "-b:a", aacBitrate(plan.AudioChannels))
		if ch := aacChannels(plan.AudioChannels); ch > 0 {
			args = append(args, "-ac", strconv.Itoa(ch))
		}
		args = append(args, "-af", "aresample=async=1")
	} else {
		args = append(args, "-c", "copy")
	}
	if alias(plan.VideoCodec) == "hevc" {
		// Apple players only accept HEVC in fMP4 tagged hvc1; ffmpeg defaults to hev1.
		args = append(args, "-tag:v", "hvc1")
	}
	return append(args,
		"-max_muxing_queue_size", "4096",
		"-avoid_negative_ts", "make_zero",
		"-f", "hls",
		"-hls_time", "6",
		"-hls_list_size", "0",
		"-hls_playlist_type", "event",
		"-hls_segment_type", "fmp4",
		"-hls_fmp4_init_filename", "init.mp4",
		"-hls_segment_filename", filepath.Join(outDir, "seg_%05d.m4s"),
		"-hls_flags", "independent_segments+temp_file",
		"-start_number", "0",
		filepath.Join(outDir, "index.m3u8"),
	)
}

// aacChannels is the channel count the AAC track gets: stereo or 5.1 (0 = keep the source's mono/stereo).
func aacChannels(src int) int {
	switch {
	case src >= 6:
		return 6
	case src >= 3:
		return 2
	}
	return 0
}

func aacBitrate(src int) string {
	switch {
	case src >= 6:
		return "384k"
	case src == 1:
		return "96k"
	}
	return "192k"
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func isID(s string) bool {
	if len(s) != 32 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// execProcess is the real ffmpeg. Its stderr (only errors, thanks to -loglevel error)
// is kept so a failed session can say why.
type execProcess struct {
	cmd    *exec.Cmd
	stderr *tailBuffer
}

func execStart(ctx context.Context, name string, args ...string) (Process, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	buf := &tailBuffer{max: 4096}
	cmd.Stderr = buf
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &execProcess{cmd: cmd, stderr: buf}, nil
}

func (p *execProcess) Wait() error {
	err := p.cmd.Wait()
	if err != nil {
		if msg := strings.TrimSpace(p.stderr.String()); msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
	}
	return err
}

func (p *execProcess) Kill() error {
	if err := p.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.max {
		b.buf = b.buf[len(b.buf)-b.max:]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}
