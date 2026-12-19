// @file session.go
// @description One AirPlay 2 session that makes a TV play an address itself ("URL playback"): the TV fetches the stream, Reel only commands. The exchange, as tvOS 26 and 27 want it: verify the pairing, then on the encrypted connection SETUP the session (the TV names an event port), connect the event channel, GET /info, RECORD, SETUP a remote-control stream (type 130), and send play-queue commands through POST /command (insertPlayQueueItem, setProperty, setRate). The older POST /play is accepted by these TVs but never plays. A /feedback every two seconds keeps the session alive. Rules: one request at a time on the control connection; the TV's events (events.go) are the only source of what is playing; closing the connection ends playback on the TV. A timing port is named because SETUP wants one, but nothing needs to answer on it for URL playback (the TV keeps its own clock), which matters because a TV cannot reach a UDP port inside a container.
// Used by: the tv service (one Session per TV that plays), cmd/airplaytest.
package airplay

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"
)

const (
	userAgent        = "AirPlay/550.10"
	commandUserAgent = "AirPlay/870.14.1"
	// remoteControlClient is the client type iOS names when it sets up the stream that carries play-queue commands.
	remoteControlClient = "A6B27562-B43A-4F2D-B75F-82391E250194"
	feedbackEvery       = 2 * time.Second
	requestTimeout      = 8 * time.Second
)

// Session is a verified connection to a TV that can be told what to play.
type Session struct {
	conn   net.Conn
	rw     *bufio.ReadWriter
	events net.Conn
	timing net.PacketConn

	mu       sync.Mutex // one request at a time
	cseq     int
	uri      string
	dacpID   string
	remote   string
	deviceID string
	session  string // sessionUUID, also X-Apple-Session-ID
	streamID int64
	itemID   string

	stateMu sync.Mutex
	state   Playback
	onEvent func(Event)

	done      chan struct{}
	closeOnce sync.Once
	closeErr  error
}

// DialOptions adjusts a session.
type DialOptions struct {
	// Name is how the sender shows on the TV ("Reel").
	Name string
	// OnEvent is called for every event the TV sends, in order, from one goroutine.
	OnEvent func(Event)
}

// Dial opens a session with the TV at addr (host:port of its AirPlay service) using a stored pairing.
func Dial(ctx context.Context, addr string, creds Credentials, opts DialOptions) (*Session, error) {
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("could not reach the TV at %s: %w", addr, err)
	}
	s := &Session{conn: conn, done: make(chan struct{}), onEvent: opts.OnEvent}
	if err := s.open(ctx, creds, opts); err != nil {
		s.shutdown(err)
		return nil, err
	}
	return s, nil
}

func (s *Session) open(ctx context.Context, creds Credentials, opts DialOptions) error {
	_ = s.conn.SetDeadline(time.Now().Add(15 * time.Second))
	plain := bufio.NewReadWriter(bufio.NewReader(s.conn), bufio.NewWriter(s.conn))
	shared, err := verify(plain, creds)
	if err != nil {
		return err
	}
	secure := newSecureConn(s.conn, derive(shared, "Control-Salt", "Control-Write-Encryption-Key"), derive(shared, "Control-Salt", "Control-Read-Encryption-Key"))
	s.rw = bufio.NewReadWriter(bufio.NewReader(secure), bufio.NewWriter(secure))

	var rnd [18]byte
	_, _ = rand.Read(rnd[:])
	mac := rnd[:6]
	mac[0] = mac[0]&0xFC | 0x02 // locally administered, not a real device's address
	s.deviceID = fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", mac[0], mac[1], mac[2], mac[3], mac[4], mac[5])
	s.dacpID = fmt.Sprintf("%X", binary.BigEndian.Uint64(rnd[6:14]))
	s.remote = strconv.FormatUint(uint64(binary.BigEndian.Uint32(rnd[14:18])), 10)
	s.session = newUUID(true)
	host, _, _ := net.SplitHostPort(s.conn.LocalAddr().String())
	s.uri = "rtsp://" + host + "/" + strconv.FormatUint(uint64(binary.BigEndian.Uint32(rnd[2:6])), 10)

	// SETUP wants a timing port. Nothing has to answer there for URL playback.
	if pc, err := net.ListenPacket("udp", ":0"); err == nil {
		s.timing = pc
		go answerTiming(pc)
	}
	timingPort := 0
	if s.timing != nil {
		timingPort = s.timing.LocalAddr().(*net.UDPAddr).Port
	}
	name := opts.Name
	if name == "" {
		name = "Reel"
	}
	resp, err := s.request("SETUP", s.uri, "RTSP/1.0", nil, map[string]any{
		"deviceID":                 s.deviceID,
		"sessionUUID":              s.session,
		"sessionCorrelationUUID":   newUUID(true),
		"timingPort":               timingPort,
		"timingProtocol":           "NTP",
		"isMultiSelectAirPlay":     true,
		"groupContainsGroupLeader": false,
		"macAddress":               s.deviceID,
		"model":                    "iPhone14,3",
		"name":                     name,
		"osBuildVersion":           "20F66",
		"osName":                   "iPhone OS",
		"osVersion":                "16.5",
		"senderSupportsRelay":      false,
		"sourceVersion":            "690.7.1",
		"statsCollectionEnabled":   false,
	})
	if err != nil {
		return err
	}
	setup, _ := plistDict(resp.body)
	port, _ := setup["eventPort"].(int64)
	if port <= 0 {
		return errors.New("airplay: the TV did not open an event channel")
	}
	remoteHost, _, _ := net.SplitHostPort(s.conn.RemoteAddr().String())
	// The TV opens the event port a moment after naming it.
	for try := 0; ; try++ {
		s.events, err = (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(remoteHost, strconv.FormatInt(port, 10)))
		if err == nil {
			break
		}
		if try == 4 {
			return fmt.Errorf("airplay: the TV's event channel did not open: %w", err)
		}
		time.Sleep(300 * time.Millisecond)
	}
	// On the event channel the TV writes with the "Write" key and reads with the "Read" key, so ours are swapped.
	go s.readEvents(newSecureConn(s.events, derive(shared, "Events-Salt", "Events-Read-Encryption-Key"), derive(shared, "Events-Salt", "Events-Write-Encryption-Key")))

	if _, err := s.request("POST", "/feedback", "RTSP/1.0", nil, nil); err != nil {
		return err
	}
	go s.feedback()
	if _, err := s.request("GET", "/info", "RTSP/1.0", nil, nil); err != nil {
		return err
	}
	if _, err := s.request("RECORD", s.uri, "RTSP/1.0", nil, nil); err != nil {
		return err
	}
	resp, err = s.request("SETUP", s.uri, "RTSP/1.0", nil, map[string]any{
		"streams": []any{map[string]any{
			"clientUUID":     newUUID(true),
			"clientTypeUUID": remoteControlClient,
			"channelID":      s.deviceID + "-RCS-1",
			"controlType":    1,
			"type":           130,
		}},
	})
	if err != nil {
		return err
	}
	streams, _ := plistDict(resp.body)
	list, _ := streams["streams"].([]any)
	if len(list) == 0 {
		return errors.New("airplay: the TV did not set up a control stream")
	}
	first, _ := list[0].(map[string]any)
	id, ok := first["streamID"].(int64)
	if !ok {
		return errors.New("airplay: the TV did not name the control stream")
	}
	s.streamID = id
	_ = s.conn.SetDeadline(time.Time{})
	return nil
}

// request sends one message on the control connection and returns the TV's answer. A status outside 2xx is an error.
func (s *Session) request(method, uri, proto string, extra []header, body map[string]any) (message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.done:
		return message{}, s.err()
	default:
	}
	headers := []header{
		{"User-Agent", userAgent},
		{"CSeq", strconv.Itoa(s.cseq)},
		{"DACP-ID", s.dacpID},
		{"Active-Remote", s.remote},
		{"Client-Instance", s.dacpID},
	}
	s.cseq++
	for _, h := range extra {
		replaced := false
		for i := range headers {
			if headers[i].name == h.name {
				headers[i].value, replaced = h.value, true
			}
		}
		if !replaced {
			headers = append(headers, h)
		}
	}
	var raw []byte
	if body != nil {
		var err error
		if raw, err = MarshalPlist(body); err != nil {
			return message{}, err
		}
		headers = append(headers, header{"Content-Type", "application/x-apple-binary-plist"})
	}
	_ = s.conn.SetDeadline(time.Now().Add(requestTimeout))
	defer s.conn.SetDeadline(time.Time{})
	if err := writeMessage(s.rw, method+" "+uri+" "+proto, headers, raw); err != nil {
		s.shutdown(err)
		return message{}, s.err()
	}
	if err := s.rw.Flush(); err != nil {
		s.shutdown(err)
		return message{}, s.err()
	}
	resp, err := readMessage(s.rw.Reader)
	if err != nil {
		s.shutdown(err)
		return message{}, s.err()
	}
	if code := resp.status(); code < 200 || code > 299 {
		return resp, &StatusError{Request: method + " " + uri, Code: code}
	}
	return resp, nil
}

// StatusError is a request the TV answered with a failure status.
type StatusError struct {
	Request string
	Code    int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("the TV refused %s (status %d)", e.Request, e.Code)
}

// command sends one play-queue command.
func (s *Session) command(cmd map[string]any) (map[string]any, error) {
	data, err := MarshalPlist(cmd)
	if err != nil {
		return nil, err
	}
	resp, err := s.request("POST", "/command", "HTTP/1.1", []header{
		{"User-Agent", commandUserAgent},
		{"X-Apple-ProtocolVersion", "1"},
		{"X-Apple-Session-ID", s.session},
		{"X-Apple-StreamID", strconv.FormatInt(s.streamID, 10)},
	}, map[string]any{"params": map[string]any{"data": data}})
	if err != nil {
		return nil, err
	}
	out, _ := plistDict(resp.body)
	if inner, ok := out["params"].(map[string]any); ok {
		if data, ok := inner["data"].([]byte); ok {
			if d, ok := plistDict(data); ok {
				return d, nil
			}
		}
	}
	return out, nil
}

// Command sends a raw play-queue command (for finding out what a TV understands).
func (s *Session) Command(cmd map[string]any) (map[string]any, error) { return s.command(cmd) }

// Play makes the TV fetch and play url, starting at start. A new Play replaces what the session was playing.
func (s *Session) Play(url string, start time.Duration) error {
	s.stateMu.Lock()
	s.itemID = newUUID(true)
	item := s.itemID
	s.state = Playback{State: StateLoading, Position: start, At: time.Now()}
	s.stateMu.Unlock()
	entry := map[string]any{
		"uuid":             item,
		"mediaType":        "file",
		"Content-Location": url,
	}
	if start > 0 {
		// The TV ignores Start-Position-Seconds here; it honours a CMTime under Start-Position.
		entry["Start-Position"] = cmTime(start)
		entry["Start-Position-Seconds"] = start.Seconds()
	}
	for _, cmd := range []map[string]any{
		{"type": "insertPlayQueueItem", "item": entry},
		{"type": "setProperty", "property": "isInterestedInDateRange", "value": true, "item": map[string]any{"uuid": item}},
		{"type": "setProperty", "property": "actionAtItemEnd", "value": 1},
		{"type": "setRate", "rate": 1.0},
	} {
		if _, err := s.command(cmd); err != nil {
			return err
		}
	}
	return nil
}

// SetRate pauses (0) or resumes (1) playback.
func (s *Session) SetRate(rate float64) error {
	_, err := s.command(map[string]any{"type": "setRate", "rate": rate})
	return err
}

// Refresh asks the TV where it is. The answer arrives as an event and updates Playback, usually within a few
// milliseconds; the TV's own position reports are too rare to save progress from.
func (s *Session) Refresh() error {
	_, err := s.command(map[string]any{"type": "playbackInfo"})
	return err
}

func cmTime(d time.Duration) map[string]any {
	return map[string]any{"value": d.Milliseconds(), "timescale": 1000, "flags": 1, "epoch": 0}
}

func (s *Session) feedback() {
	t := time.NewTicker(feedbackEvery)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
			// A refused feedback is not fatal; a broken connection ends the session inside request.
			_, _ = s.request("POST", "/feedback", "RTSP/1.0", nil, nil)
		}
	}
}

// Done is closed when the session has ended (closed here, or the TV hung up).
func (s *Session) Done() <-chan struct{} { return s.done }

func (s *Session) err() error {
	if s.closeErr != nil {
		return fmt.Errorf("the connection to the TV ended: %w", s.closeErr)
	}
	return errors.New("the connection to the TV is closed")
}

// Close ends the session; the TV stops playing and returns to what it showed before.
func (s *Session) Close() { s.shutdown(nil) }

func (s *Session) shutdown(cause error) {
	s.closeOnce.Do(func() {
		s.closeErr = cause
		close(s.done)
		s.conn.Close()
		if s.events != nil {
			s.events.Close()
		}
		if s.timing != nil {
			s.timing.Close()
		}
	})
}

// answerTiming answers NTP-style timing requests (32-byte packets) with this machine's clock.
func answerTiming(pc net.PacketConn) {
	buf := make([]byte, 128)
	for {
		n, from, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		if n < 32 {
			continue
		}
		now := time.Now()
		secs := uint32(now.Unix() + 2208988800)
		frac := uint32(uint64(now.Nanosecond()) << 32 / 1_000_000_000)
		out := make([]byte, 32)
		out[0], out[1], out[3] = buf[0], 0xD3, 7
		copy(out[8:16], buf[24:32]) // the sender's transmit time comes back as the reference
		binary.BigEndian.PutUint32(out[16:], secs)
		binary.BigEndian.PutUint32(out[20:], frac)
		binary.BigEndian.PutUint32(out[24:], secs)
		binary.BigEndian.PutUint32(out[28:], frac)
		_, _ = pc.WriteTo(out, from)
	}
}
