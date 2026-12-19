// @file tv.go
// @description Playing on a TV that Reel commands itself: an Apple TV (or another AirPlay 2 receiver) paired once with a code, then told by the server to fetch a stream and play it. This is what lets any browser or phone send a film to the TV, not only Safari, and it keeps working when the phone that started it is locked: the server holds the session, asks the TV where it is, saves progress, keeps the stream alive and starts the next episode. Rules: paired TVs live in one sealed setting (tv.devices: the pairing keys are secrets and never leave the server); a TV plays one thing at a time, and starting something replaces it; the stream is always the HLS master playlist (never the bare file) so subtitles travel inside it, with the chosen subtitle marked through ?sub=; there is no seek command on tvOS 26/27, so seeking, and changing the audio or subtitle, start the stream again at the wanted place; the remux session is the TV's own (play.PlanRequest.Owner), so a browser that leaves cannot close it; a TV that says the item played to its end long before the end of the file (earlyEnd) has lost the stream, not finished it: nothing is marked watched and no next episode starts, the stream is started again at that place, and after earlyTries of those in earlyWindow the session fails with a sentence; the TV fetches from the address in Address(), which must be one the TV can reach and whose certificate it trusts, so a home name with a private certificate is given as http.
// Used by: routes.go (the /v1/tv routes), the server (Shutdown), tv_test.go.
package tv

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"reel/internal/airplay"
	"reel/internal/logbook"
	"reel/internal/play"
	"reel/internal/settings"
	"reel/internal/stream"
)

// Device is a paired TV. Credentials never leave the server.
type Device struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Model       string `json:"model"`
	Address     string `json:"address"`   // host:port of its AirPlay service
	DeviceID    string `json:"device_id"` // the TV's own identifier, to find it again when its address changes
	Credentials string `json:"credentials"`
}

// Remote is a session with a TV (airplay.Session; a fake in tests).
type Remote interface {
	Play(url string, start time.Duration) error
	SetRate(rate float64) error
	Refresh() error
	Playback() airplay.Playback
	Done() <-chan struct{}
	Close()
}

// caps is what an Apple TV plays. Only HLS is listed so every file goes through the master playlist, which is
// where the subtitles are; the picture and Dolby sound are copied as they are.
var caps = stream.ClientCaps{
	Containers: []string{"hls"},
	Video:      []string{"h264", "hevc"},
	Audio:      []string{"aac", "ac3", "eac3", "mp3", "alac", "flac"},
	HDR:        true,
	NativeHLS:  true,
}

// Planner is the part of the playback service the TV needs.
type Planner interface {
	Plan(ctx context.Context, userID, userName, fileID string, req play.PlanRequest) (play.PlanResponse, *play.PlanError)
	SaveProgress(userID, titleID, episodeID string, position, duration float64, device string) error
	Touch(sessionID string)
}

// Service pairs TVs and plays on them.
type Service struct {
	Settings *settings.Service
	Play     Planner
	// Dial opens a session (airplay.Dial by default).
	Dial func(ctx context.Context, addr string, creds airplay.Credentials) (Remote, error)
	// Find looks for receivers (airplay.Find by default).
	Find func(ctx context.Context, wait time.Duration, sweep []netip.Prefix) []airplay.Found
	// Tick is how often a playing TV is looked at (one second by default).
	Tick time.Duration

	mu       sync.Mutex
	pairings map[string]*pairing
	playing  map[string]*playing // by device id
}

type pairing struct {
	p       *airplay.Pairing
	found   airplay.Found
	expires time.Time
}

// New returns the service.
func New(svc *settings.Service, planner Planner) *Service {
	return &Service{Settings: svc, Play: planner}
}

func (s *Service) dial(ctx context.Context, addr string, creds airplay.Credentials) (Remote, error) {
	if s.Dial != nil {
		return s.Dial(ctx, addr, creds)
	}
	return airplay.Dial(ctx, addr, creds, airplay.DialOptions{Name: "Reel"})
}

func (s *Service) find(ctx context.Context, wait time.Duration, sweep []netip.Prefix) []airplay.Found {
	if s.Find != nil {
		return s.Find(ctx, wait, sweep)
	}
	return airplay.Find(ctx, wait, sweep)
}

// Problem is a failure with the HTTP status that fits it and a sentence for the person.
type Problem struct {
	Status  int
	Message string
}

func (p *Problem) Error() string { return p.Message }

func problem(status int, format string, args ...any) *Problem {
	return &Problem{Status: status, Message: fmt.Sprintf(format, args...)}
}

// ---- Paired TVs --------------------------------------------------------------------------------------------------

// Devices lists the paired TVs (with their credentials: callers must not send those out).
func (s *Service) Devices() []Device {
	var out []Device
	if raw := s.Settings.String("tv.devices"); raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

func (s *Service) device(id string) (Device, bool) {
	for _, d := range s.Devices() {
		if d.ID == id {
			return d, true
		}
	}
	return Device{}, false
}

func (s *Service) saveDevices(list []Device) error {
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	value := string(raw)
	if len(list) == 0 {
		value = ""
	}
	return s.Settings.Update(map[string]any{"tv.devices": value}, "system")
}

// Sweep is the network to ask address by address for a request from clientIP: its /24 when it is a home address.
func Sweep(clientIP string) []netip.Prefix {
	addr, err := netip.ParseAddr(clientIP)
	if err != nil || !addr.Is4() || !addr.IsPrivate() {
		return nil
	}
	p, _ := addr.Prefix(24)
	return []netip.Prefix{p}
}

// Discover lists the TVs on the network, marking the ones already paired.
func (s *Service) Discover(ctx context.Context, sweep []netip.Prefix) []Discovered {
	paired := map[string]bool{}
	for _, d := range s.Devices() {
		paired[d.DeviceID] = true
	}
	out := []Discovered{}
	for _, f := range s.find(ctx, 2500*time.Millisecond, sweep) {
		out = append(out, Discovered{Found: f, Paired: paired[f.DeviceID]})
	}
	return out
}

// Discovered is a TV on the network.
type Discovered struct {
	airplay.Found
	Paired bool `json:"paired"`
}

// StartPairing makes the TV at address show its code and returns the id to finish with. name and model are
// what Discover said about it (a TV added by address alone is named by its address).
func (s *Service) StartPairing(ctx context.Context, found airplay.Found) (string, error) {
	addr := found.Address
	if addr == "" {
		return "", problem(http.StatusBadRequest, "Give the TV's address.")
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(addr, "7000")
	}
	found.Address = addr
	if found.Name == "" {
		found.Name = strings.TrimSuffix(addr, ":7000")
	}
	p, err := airplay.StartPairing(ctx, addr)
	if err != nil {
		return "", problem(http.StatusBadGateway, "The TV at %s did not start pairing: %s. Check that it is on and on the same network.", strings.TrimSuffix(addr, ":7000"), err)
	}
	id := randomID()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pairings == nil {
		s.pairings = map[string]*pairing{}
	}
	for k, old := range s.pairings {
		if time.Now().After(old.expires) || old.found.Address == addr {
			old.p.Close()
			delete(s.pairings, k)
		}
	}
	s.pairings[id] = &pairing{p: p, found: found, expires: time.Now().Add(5 * time.Minute)}
	return id, nil
}

// FinishPairing completes a pairing with the code on the TV and stores the TV.
func (s *Service) FinishPairing(id, code string) (Device, error) {
	s.mu.Lock()
	pr := s.pairings[id]
	delete(s.pairings, id)
	s.mu.Unlock()
	if pr == nil || time.Now().After(pr.expires) {
		return Device{}, problem(http.StatusGone, "This pairing is over. Start again to get a new code on the TV.")
	}
	creds, err := pr.p.Finish(strings.TrimSpace(code), "Reel")
	if errors.Is(err, airplay.ErrWrongCode) {
		return Device{}, problem(http.StatusUnprocessableEntity, "That is not the code on the TV. Start again to get a new one.")
	}
	if err != nil {
		return Device{}, problem(http.StatusBadGateway, "Pairing failed: %s.", err)
	}
	dev := Device{ID: randomID(), Name: pr.found.Name, Model: pr.found.Model, Address: pr.found.Address, DeviceID: pr.found.DeviceID, Credentials: creds.String()}
	if dev.DeviceID == "" {
		dev.DeviceID = string(creds.DeviceID)
	}
	list := s.Devices()
	kept := list[:0]
	for _, d := range list {
		// Pairing a TV again replaces its old entry.
		if d.DeviceID != dev.DeviceID {
			kept = append(kept, d)
		}
	}
	if err := s.saveDevices(append(kept, dev)); err != nil {
		return Device{}, err
	}
	logbook.Info(logbook.Playback, fmt.Sprintf("%s is paired and can play from Reel.", dev.Name), "model", dev.Model)
	return dev, nil
}

// Forget removes a paired TV (and stops what it plays).
func (s *Service) Forget(id string) error {
	s.Stop(id)
	list := s.Devices()
	kept := list[:0]
	for _, d := range list {
		if d.ID != id {
			kept = append(kept, d)
		}
	}
	return s.saveDevices(kept)
}

func randomID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// ---- Playing -----------------------------------------------------------------------------------------------------

// Request is what to play on a TV.
type Request struct {
	FileID    string  `json:"file_id"`
	EpisodeID string  `json:"episode_id"`
	Start     float64 `json:"start"`        // media time in seconds
	Audio     *int    `json:"audio_stream"` // nil: the person's preferred language
	Subtitle  *string `json:"subtitle"`     // nil: the person's default; "": none
}

// Now is what a TV is playing, as the remote control in the player shows it.
type Now struct {
	DeviceID  string            `json:"device_id"`
	Device    string            `json:"device"`
	State     string            `json:"state"`    // loading, playing, paused, stopped, ended, failed
	Position  float64           `json:"position"` // media time in seconds
	Duration  float64           `json:"duration"`
	Error     string            `json:"error"`
	FileID    string            `json:"file_id"`
	EpisodeID string            `json:"episode_id"`
	Item      play.Item         `json:"item"`
	Next      *play.Item        `json:"next"`
	Subtitle  string            `json:"subtitle"`
	Subtitles []play.Track      `json:"subtitles"`
	Audio     []play.AudioTrack `json:"audio"`
	Summary   string            `json:"summary"`
	By        string            `json:"by"`      // who started it
	ByID      string            `json:"by_id"`   //
	Version   int               `json:"version"` // goes up when something else starts on the TV
}

type playing struct {
	mu       sync.Mutex
	dev      Device
	userID   string
	userName string
	base     string
	req      Request
	plan     play.PlanResponse
	subtitle string
	sess     Remote
	cancel   context.CancelFunc
	// What the page is told; updated by the watcher.
	state    string
	position float64
	message  string
	version  int
	loading  time.Time // since when the TV has been loading
	autoplay bool
	// Ends long before the end of the file (earlyEnd): how many, and when the last one was.
	early     int
	lastEarly time.Time
}

func (p *playing) now() Now {
	p.mu.Lock()
	defer p.mu.Unlock()
	return Now{
		DeviceID: p.dev.ID, Device: p.dev.Name, State: p.state, Position: p.position, Duration: p.plan.Duration, Error: p.message,
		FileID: p.req.FileID, EpisodeID: p.plan.Item.EpisodeID, Item: p.plan.Item, Next: p.plan.Next,
		Subtitle: p.subtitle, Subtitles: p.plan.Subtitles, Audio: p.plan.Audio, Summary: p.plan.Summary,
		By: p.userName, ByID: p.userID, Version: p.version,
	}
}

// Address is the address the TV fetches the stream from, given the address the person's browser uses.
// override is the setting tv.reel_address. A home name or bare IP over https cannot have a certificate a TV
// trusts, so it is given as http (the server or its proxy must answer plain http there).
func Address(override, scheme, host string) string {
	if override = strings.TrimRight(strings.TrimSpace(override), "/"); override != "" {
		return override
	}
	name := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		name = h
	}
	name = strings.ToLower(name)
	private := strings.HasSuffix(name, ".local") || strings.HasSuffix(name, ".lan") || strings.HasSuffix(name, ".home") || strings.HasSuffix(name, ".internal") || !strings.Contains(name, ".")
	if _, err := netip.ParseAddr(strings.Trim(name, "[]")); err == nil {
		private = true
	}
	if scheme == "https" && private {
		scheme = "http"
	}
	return scheme + "://" + host
}

// Start plays req on the TV for a person. base is Address().
func (s *Service) Start(ctx context.Context, deviceID, userID, userName, base string, req Request) (Now, error) {
	dev, ok := s.device(deviceID)
	if !ok {
		return Now{}, problem(http.StatusNotFound, "That TV is not paired with Reel any more.")
	}
	s.mu.Lock()
	if s.playing == nil {
		s.playing = map[string]*playing{}
	}
	old := s.playing[deviceID]
	s.mu.Unlock()
	version := 1
	if old != nil {
		old.mu.Lock()
		version = old.version + 1
		old.mu.Unlock()
		s.end(old, true)
	}
	p := &playing{dev: dev, userID: userID, userName: userName, base: base, req: req, version: version, autoplay: autoplayOn(s.Settings.Get("player.autoplay_next", settings.UserScope(userID)))}
	if err := s.launch(ctx, p); err != nil {
		return Now{}, err
	}
	s.mu.Lock()
	s.playing[deviceID] = p
	s.mu.Unlock()
	return p.now(), nil
}

func autoplayOn(v any, ok bool) bool {
	if !ok {
		return true
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x != "false" && x != "0" && x != "off"
	case float64:
		return x != 0
	}
	return true
}

// launch plans p.req, opens a session with the TV and sends the stream. It replaces p's session and watcher.
func (s *Service) launch(ctx context.Context, p *playing) error {
	p.mu.Lock()
	req, dev := p.req, p.dev
	p.mu.Unlock()
	plan, perr := s.Play.Plan(ctx, p.userID, p.userName+" (on "+dev.Name+")", req.FileID, play.PlanRequest{Caps: caps, Audio: req.Audio, Start: req.Start, EpisodeID: req.EpisodeID, Owner: "tv:" + dev.ID})
	if perr != nil {
		if perr.Err != nil {
			return perr.Err
		}
		return problem(perr.Status, "%s", perr.Message)
	}
	if plan.Method != string(stream.Remux) || plan.MasterURL == "" {
		return problem(http.StatusUnprocessableEntity, "%s", strings.Replace(plan.Reason, "This browser", "The TV", 1))
	}
	subtitle := ""
	if req.Subtitle != nil {
		subtitle = *req.Subtitle
	} else {
		for _, t := range plan.Subtitles {
			if t.Default {
				subtitle = t.ID
			}
		}
	}
	url := p.base + plan.MasterURL
	if subtitle != "" {
		url += "?sub=" + subtitle
	}
	creds, err := airplay.ParseCredentials(dev.Credentials)
	if err != nil {
		return problem(http.StatusConflict, "%s has no usable pairing. Remove it in Settings and pair it again.", dev.Name)
	}
	sess, err := s.dial(ctx, dev.Address, creds)
	if err != nil && !errors.Is(err, airplay.ErrNotPaired) {
		// The TV may have a new address since it was paired: look for it by its identifier.
		if host, _, splitErr := net.SplitHostPort(dev.Address); splitErr == nil {
			for _, f := range s.find(ctx, 2*time.Second, Sweep(host)) {
				if f.DeviceID != "" && f.DeviceID == dev.DeviceID && f.Address != dev.Address {
					dev.Address = f.Address
					if sess, err = s.dial(ctx, dev.Address, creds); err == nil {
						s.remember(dev)
					}
					break
				}
			}
		}
	}
	if errors.Is(err, airplay.ErrNotPaired) {
		return problem(http.StatusConflict, "%s no longer accepts Reel. Remove it in Settings and pair it again.", dev.Name)
	}
	if err != nil {
		return problem(http.StatusBadGateway, "%s did not answer. Check that it is on and on the same network as Reel.", dev.Name)
	}
	offset := time.Duration((req.Start - plan.StartAt) * float64(time.Second))
	if offset < 0 {
		offset = 0
	}
	if err := sess.Play(url, offset); err != nil {
		sess.Close()
		return problem(http.StatusBadGateway, "%s refused to play: %s.", dev.Name, err)
	}
	watchCtx, cancel := context.WithCancel(context.Background())
	p.mu.Lock()
	p.dev, p.plan, p.subtitle, p.sess, p.cancel = dev, plan, subtitle, sess, cancel
	p.state, p.position, p.message, p.loading = airplay.StateLoading, req.Start, "", time.Now()
	p.mu.Unlock()
	go s.watch(watchCtx, p, sess)
	return nil
}

// remember stores a TV's new address.
func (s *Service) remember(dev Device) {
	list := s.Devices()
	for i := range list {
		if list[i].ID == dev.ID {
			list[i].Address = dev.Address
		}
	}
	_ = s.saveDevices(list)
}

// loadingLimit is how long a TV may stay loading before Reel says the TV cannot get the stream.
const loadingLimit = 25 * time.Second

const (
	// earlyTries is how often a stream that ended long before the end of the file is started again at that
	// place, counted over earlyWindow, before the session fails.
	earlyTries  = 2
	earlyWindow = 10 * time.Minute
)

// earlyEnd reports an end that cannot be the file's own: the TV says the item played to its end while the
// position is still far from the end that the file has. An Apple TV says so when the stream stops under it
// (it takes an unfinished playlist that no longer grows as finished), and believing it would mark the
// episode watched and start the next one minutes in.
func earlyEnd(position, duration float64) bool {
	return duration > 0 && position < duration-max(60, duration/20)
}

// clock writes seconds as 3:07 or 1:02:07.
func clock(seconds float64) string {
	n := int(max(0, seconds))
	if n >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
	}
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}

// named is how Logs names what plays: the title and, for an episode, its number.
func named(it play.Item) string {
	if ep, _, _ := strings.Cut(it.Subtitle, " · "); ep != "" && it.Kind == "series" {
		return it.Title + " " + ep
	}
	return it.Title
}

// watch follows one session until it ends: it mirrors the TV's state for the page, saves progress, keeps the
// stream alive and moves on to the next episode.
func (s *Service) watch(ctx context.Context, p *playing, sess Remote) {
	tick := s.Tick
	if tick <= 0 {
		tick = time.Second
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	for n := 1; ; n++ {
		select {
		case <-ctx.Done():
			return
		case <-sess.Done():
			if ctx.Err() != nil {
				return // closed by Reel (a seek, a stop, or something else started)
			}
			// The TV hung up: someone stopped it there, or another sender took over.
			s.settle(p, airplay.StateStopped, "")
			return
		case <-t.C:
		}
		if n%3 == 0 {
			_ = sess.Refresh()
		}
		pb := sess.Playback()
		p.mu.Lock()
		plan := p.plan
		pos := plan.StartAt + pb.Now().Seconds()
		if plan.Duration > 0 && pos > plan.Duration {
			pos = plan.Duration
		}
		switch pb.State {
		case airplay.StatePlaying, airplay.StatePaused:
			p.state, p.position, p.loading = pb.State, pos, time.Time{}
		case airplay.StateLoading:
			if p.state != airplay.StatePlaying && p.state != airplay.StatePaused {
				p.state = airplay.StateLoading
			}
		}
		stuck := !p.loading.IsZero() && time.Since(p.loading) > loadingLimit
		position := p.position
		p.mu.Unlock()

		switch {
		case pb.State == airplay.StateEnded && earlyEnd(position, plan.Duration):
			if ctx.Err() != nil {
				return // a seek, a stop or something else took over meanwhile
			}
			p.mu.Lock()
			if time.Since(p.lastEarly) > earlyWindow {
				p.early = 0
			}
			p.early++
			p.lastEarly = time.Now()
			tries := p.early
			p.req.Start, p.req.EpisodeID = position, plan.Item.EpisodeID
			if p.req.Subtitle == nil {
				// Keep what shows now, not the person's default.
				sub := p.subtitle
				p.req.Subtitle = &sub
			}
			p.mu.Unlock()
			sess.Close()
			where := fmt.Sprintf("%s of %s", clock(position), clock(plan.Duration))
			if tries <= earlyTries {
				logbook.Warn(logbook.Playback, fmt.Sprintf("%s reported the end of %s at %s. Reel started it again there.", p.dev.Name, named(plan.Item), where), "try", tries)
				if err := s.launch(context.Background(), p); err == nil {
					return
				}
			}
			logbook.Warn(logbook.Playback, fmt.Sprintf("%s keeps losing the stream of %s (last at %s). Reel stopped trying.", p.dev.Name, named(plan.Item), where))
			s.settle(p, airplay.StateFailed, fmt.Sprintf("%s lost the stream at %s. Play it again to go on from there; Logs under Playback has the details.", p.dev.Name, clock(position)))
			return
		case pb.State == airplay.StateEnded:
			logbook.Info(logbook.Playback, fmt.Sprintf("%s played %s to the end.", p.dev.Name, named(plan.Item)))
			_ = s.Play.SaveProgress(p.userID, plan.Item.TitleID, plan.Item.EpisodeID, plan.Duration, plan.Duration, p.dev.Name)
			if plan.Next != nil && p.autoplay {
				p.mu.Lock()
				p.req = Request{FileID: plan.Next.FileID, EpisodeID: plan.Next.EpisodeID}
				p.mu.Unlock()
				sess.Close()
				if err := s.launch(context.Background(), p); err != nil {
					s.settleWith(p, airplay.StateEnded, plan.Duration, "")
				}
				return
			}
			s.settleWith(p, airplay.StateEnded, plan.Duration, "")
			sess.Close()
			return
		case pb.State == airplay.StateFailed:
			msg := "The TV could not play this stream."
			if pb.Error != "" {
				msg = "The TV could not play this stream (" + pb.Error + ")."
			}
			s.settle(p, airplay.StateFailed, msg)
			sess.Close()
			return
		case pb.State == airplay.StateStopped:
			s.settle(p, airplay.StateStopped, "")
			sess.Close()
			return
		case stuck:
			logbook.Warn(logbook.Playback, fmt.Sprintf("%s did not start playing. It fetches the stream from %s itself.", p.dev.Name, p.base), "address", p.base)
			s.settle(p, airplay.StateFailed, fmt.Sprintf("%s did not start playing. It must be able to open %s itself; set another address under Settings › TVs if it cannot.", p.dev.Name, p.base))
			sess.Close()
			return
		}
		if n%10 == 0 && (pb.State == airplay.StatePlaying || pb.State == airplay.StatePaused) {
			_ = s.Play.SaveProgress(p.userID, plan.Item.TitleID, plan.Item.EpisodeID, position, plan.Duration, p.dev.Name)
		}
		if n%30 == 0 {
			s.Play.Touch(plan.SessionID)
		}
	}
}

// settle records how a session ended and saves where it was.
func (s *Service) settle(p *playing, state, message string) {
	p.mu.Lock()
	pos := p.position
	p.mu.Unlock()
	s.settleWith(p, state, pos, message)
}

func (s *Service) settleWith(p *playing, state string, position float64, message string) {
	p.mu.Lock()
	already := p.state == airplay.StateStopped || p.state == airplay.StateEnded || p.state == airplay.StateFailed
	plan := p.plan
	if !already {
		p.state, p.position, p.message = state, position, message
	}
	p.mu.Unlock()
	if !already && state != airplay.StateEnded {
		_ = s.Play.SaveProgress(p.userID, plan.Item.TitleID, plan.Item.EpisodeID, position, plan.Duration, p.dev.Name)
	}
}

// end stops p's session. save: record the position as the person's progress.
func (s *Service) end(p *playing, save bool) {
	p.mu.Lock()
	sess, cancel := p.sess, p.cancel
	p.sess, p.cancel = nil, nil
	p.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if sess != nil {
		sess.Close()
	}
	if save {
		s.settle(p, airplay.StateStopped, "")
	}
}

// Now reports what the TV plays (false when Reel has started nothing on it since it started).
func (s *Service) Now(deviceID string) (Now, bool) {
	s.mu.Lock()
	p := s.playing[deviceID]
	s.mu.Unlock()
	if p == nil {
		return Now{}, false
	}
	return p.now(), true
}

// Stop ends playback on the TV and saves the position.
func (s *Service) Stop(deviceID string) {
	s.mu.Lock()
	p := s.playing[deviceID]
	s.mu.Unlock()
	if p != nil {
		s.end(p, true)
	}
}

// StopFor ends everything this person started on a TV (their access ended); the position is kept as progress.
func (s *Service) StopFor(userID string) {
	s.mu.Lock()
	var mine []*playing
	for _, p := range s.playing {
		if p.userID == userID {
			mine = append(mine, p)
		}
	}
	s.mu.Unlock()
	for _, p := range mine {
		s.end(p, true)
	}
}

// Control is a remote-control action.
type Control struct {
	Action   string  `json:"action"`       // pause, resume, seek, stop, subtitle, audio
	Position float64 `json:"position"`     // seek: media time in seconds
	Subtitle string  `json:"subtitle"`     // subtitle: the track id, or "" for none
	Audio    int     `json:"audio_stream"` // audio: the stream index
}

// Do applies a remote-control action to what the TV plays.
func (s *Service) Do(ctx context.Context, deviceID string, c Control) (Now, error) {
	s.mu.Lock()
	p := s.playing[deviceID]
	s.mu.Unlock()
	if p == nil {
		return Now{}, problem(http.StatusConflict, "Nothing from Reel is playing on that TV.")
	}
	p.mu.Lock()
	sess, state, pos := p.sess, p.state, p.position
	p.mu.Unlock()
	live := sess != nil && (state == airplay.StatePlaying || state == airplay.StatePaused || state == airplay.StateLoading)
	switch c.Action {
	case "stop":
		s.end(p, true)
		return p.now(), nil
	case "pause", "resume":
		if !live {
			return Now{}, problem(http.StatusConflict, "The TV is not playing any more.")
		}
		rate := 1.0
		if c.Action == "pause" {
			rate = 0
		}
		if err := sess.SetRate(rate); err != nil {
			return Now{}, problem(http.StatusBadGateway, "The TV did not answer: %s.", err)
		}
		p.mu.Lock()
		if c.Action == "pause" {
			p.state = airplay.StatePaused
		} else {
			p.state = airplay.StatePlaying
		}
		p.mu.Unlock()
		return p.now(), nil
	case "seek", "subtitle", "audio":
		// No command moves a playing item on tvOS 26/27, and the subtitle and audio are part of the stream:
		// each of these starts the stream again at the wanted place.
		p.mu.Lock()
		p.req.Start = pos
		switch c.Action {
		case "seek":
			p.req.Start = max(0, c.Position)
		case "subtitle":
			sub := c.Subtitle
			p.req.Subtitle = &sub
		case "audio":
			audio := c.Audio
			p.req.Audio = &audio
		}
		if p.req.Subtitle == nil {
			// Keep what shows now, not the person's default.
			sub := p.subtitle
			p.req.Subtitle = &sub
		}
		p.req.EpisodeID = p.plan.Item.EpisodeID
		p.mu.Unlock()
		s.end(p, false)
		if err := s.launch(ctx, p); err != nil {
			s.settle(p, airplay.StateFailed, err.Error())
			return Now{}, err
		}
		return p.now(), nil
	}
	return Now{}, problem(http.StatusBadRequest, "Unknown action %q.", c.Action)
}

// Shutdown stops every TV session (the TVs return to what they showed) and saves positions.
func (s *Service) Shutdown() {
	s.mu.Lock()
	list := make([]*playing, 0, len(s.playing))
	for _, p := range s.playing {
		list = append(list, p)
	}
	for _, pr := range s.pairings {
		pr.p.Close()
	}
	s.mu.Unlock()
	for _, p := range list {
		s.end(p, true)
	}
}
