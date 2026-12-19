// @file events.go
// @description What the TV reports while it plays. The TV sends requests on the event channel (POST /command with a property list, often with the real message nested under params.data); each is answered with 200 and turned into an Event, and the ones about playback update the session's Playback: state, position, duration and rate. Rules: positions arrive rarely, so Playback carries the time it was measured and Now() advances it by the rate; an event about another item than the one this session started is ignored; the names tvOS uses are matched loosely (lower case) because they differ between versions.
// Used by: session.go (readEvents runs for the life of a session), the tv service (Playback for the remote control and for saving progress).
package airplay

import (
	"bufio"
	"io"
	"strconv"
	"strings"
	"time"
)

// Playback states.
const (
	StateLoading = "loading"
	StatePlaying = "playing"
	StatePaused  = "paused"
	StateStopped = "stopped" // the TV left the item (stopped with the remote, or another app took over)
	StateEnded   = "ended"   // played to the end
	StateFailed  = "failed"  // the TV could not play the address
)

// Playback is what the TV last said about the item this session plays.
type Playback struct {
	State    string
	Position time.Duration // at the moment At
	Duration time.Duration // 0 while unknown
	Rate     float64
	At       time.Time
	Error    string // the TV's words when State is failed
}

// Now is the position advanced to the present (the TV reports positions only now and then).
func (p Playback) Now() time.Duration {
	if p.State != StatePlaying || p.Rate == 0 || p.At.IsZero() {
		return p.Position
	}
	pos := p.Position + time.Duration(float64(time.Since(p.At))*p.Rate)
	if p.Duration > 0 && pos > p.Duration {
		pos = p.Duration
	}
	return pos
}

// Event is one message from the TV, decoded.
type Event struct {
	Type string         // "playbackState", "notification", "updateInfo", ...
	Name string         // for notifications: "readyToPlay", "timeJumped", ...
	Data map[string]any // the whole message
}

// Playback returns the current state of what this session plays.
func (s *Session) Playback() Playback {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.state
}

func (s *Session) readEvents(conn io.ReadWriter) {
	r := bufio.NewReader(conn)
	for {
		req, err := readMessage(r)
		if err != nil {
			// The TV closes the event channel when it ends the session.
			s.shutdown(err)
			return
		}
		reply := []header{{"Content-Length", "0"}, {"Audio-Latency", "0"}}
		if v := req.headers["server"]; v != "" {
			reply = append(reply, header{"Server", v})
		}
		if v := req.headers["cseq"]; v != "" {
			reply = append(reply, header{"CSeq", v})
		}
		proto := "RTSP/1.0"
		if i := strings.LastIndex(req.first, " "); i >= 0 {
			proto = req.first[i+1:]
		}
		if err := writeMessage(conn, proto+" 200 OK", reply, nil); err != nil {
			s.shutdown(err)
			return
		}
		data, ok := plistDict(req.body)
		if !ok {
			continue
		}
		if params, ok := data["params"].(map[string]any); ok {
			if nested, ok := params["data"].([]byte); ok {
				if inner, ok := plistDict(nested); ok {
					data = inner
				}
			}
		}
		ev := Event{Data: data}
		ev.Type, _ = data["type"].(string)
		ev.Name, _ = data["name"].(string)
		s.apply(ev)
		if s.onEvent != nil {
			s.onEvent(ev)
		}
	}
}

// seconds reads a CMTime dictionary ({value, timescale}) or a plain number.
func seconds(v any) (time.Duration, bool) {
	switch x := v.(type) {
	case float64:
		return time.Duration(x * float64(time.Second)), true
	case int64:
		return time.Duration(x) * time.Second, true
	case map[string]any:
		scale := number(x["timescale"])
		if scale <= 0 {
			return 0, false
		}
		return time.Duration(number(x["value"]) / scale * float64(time.Second)), true
	}
	return 0, false
}

func number(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	}
	return 0
}

// apply folds one event into the session's Playback.
func (s *Session) apply(ev Event) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	fields := ev.Data
	if params, ok := ev.Data["params"].(map[string]any); ok {
		fields = params
	} else if info, ok := ev.Data["info"].(map[string]any); ok {
		// The answer to a playbackInfo request (Session.Refresh).
		fields = info
	}
	if item, ok := fields["item"].(map[string]any); ok {
		if id, _ := item["uuid"].(string); id != "" && s.itemID != "" && !strings.EqualFold(id, s.itemID) {
			return
		}
	}
	now := time.Now()
	st := s.state
	// Keep the clock honest before changing rate or state.
	st.Position, st.At = st.Now(), now
	if pos, ok := seconds(fields["position"]); ok {
		st.Position = pos
	}
	if dur, ok := seconds(fields["duration"]); ok && dur > 0 {
		st.Duration = dur
	}
	if rate, ok := fields["rate"].(float64); ok {
		st.Rate = rate
	}
	state, _ := fields["playbackState"].(string)
	if state == "" && ev.Type == "playbackState" {
		// The short form: {type: playbackState, name: paused}.
		state = ev.Name
	}
	if state != "" {
		switch strings.ToLower(state) {
		case "playing":
			st.State = StatePlaying
			if st.Rate == 0 {
				st.Rate = 1
			}
		case "paused":
			st.State, st.Rate = StatePaused, 0
		case "loading", "buffering", "waiting":
			if st.State != StatePlaying && st.State != StatePaused {
				st.State = StateLoading
			}
		case "stopped", "idle":
			st.Rate = 0
			if reason, _ := fields["reason"].(string); strings.EqualFold(reason, "ended") || (st.Duration > 0 && st.Position >= st.Duration-2*time.Second) {
				st.State = StateEnded
			} else if st.State != StateEnded && st.State != StateFailed {
				st.State = StateStopped
			}
		case "error", "failed":
			st.State, st.Rate = StateFailed, 0
		}
	}
	switch strings.ToLower(ev.Name) {
	case "didplaytoend", "itemplayedtoend", "ended":
		st.State, st.Rate = StateEnded, 0
	case "failedtoplaytoend", "playbackfailed", "itemfailedtoplaytoend":
		st.State, st.Rate = StateFailed, 0
	}
	if e, ok := fields["error"].(map[string]any); ok && st.State != StateEnded {
		st.State, st.Rate = StateFailed, 0
		if msg, _ := e["localizedDescription"].(string); msg != "" {
			st.Error = msg
		} else if code, ok := e["code"]; ok {
			st.Error = "error " + strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(formatAny(code), "["), "]"))
		}
	}
	s.state = st
}

func formatAny(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatInt(int64(x), 10)
	}
	return "unknown"
}
