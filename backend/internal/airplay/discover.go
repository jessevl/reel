// @file discover.go
// @description Finding AirPlay receivers on the home network by asking for the `_airplay._tcp.local` service over mDNS. Rules: the question goes to the multicast group and, because Reel usually runs in a container whose network multicast does not leave, also straight to every address of the networks named by the caller (the network of the person's own device); answers come back to the asking socket either way. Only receivers that play video are returned (feature bit 0), so speakers are left out. Nothing here needs a pairing.
// Used by: the tv service ("Find TVs" in Settings, and looking a paired TV up again when its address changed).
package airplay

import (
	"context"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// Found is a receiver that answered.
type Found struct {
	Name     string `json:"name"`      // "Living Room"
	Model    string `json:"model"`     // "AppleTV11,1"
	Address  string `json:"address"`   // "192.168.1.46:7000"
	DeviceID string `json:"device_id"` // "0A:42:42:47:2B:71"
	// NeedsCode: the TV asks for a code on its screen before a sender may use it (all Apple TVs do, once).
	NeedsCode bool `json:"needs_code"`
}

const airplayService = "_airplay._tcp.local."

// Find asks the network for AirPlay video receivers and waits `wait` for answers. sweep lists networks (at most
// /22 each) whose addresses are also asked one by one.
func Find(ctx context.Context, wait time.Duration, sweep []netip.Prefix) []Found {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return nil
	}
	defer conn.Close()
	name, _ := dnsmessage.NewName(airplayService)
	// The top bit of the class asks for a unicast answer, which is what reaches a socket that is not on port 5353.
	q := dnsmessage.Message{Questions: []dnsmessage.Question{{Name: name, Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET | 1<<15}}}
	query, err := q.Pack()
	if err != nil {
		return nil
	}
	_, _ = conn.WriteToUDP(query, &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353})
	go func() {
		for _, p := range sweep {
			if !p.Addr().Is4() || p.Bits() < 22 {
				continue
			}
			for a := p.Masked().Addr(); p.Contains(a); a = a.Next() {
				if ctx.Err() != nil {
					return
				}
				_, _ = conn.WriteToUDP(query, &net.UDPAddr{IP: a.AsSlice(), Port: 5353})
				time.Sleep(time.Millisecond)
			}
		}
	}()

	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetReadDeadline(deadline)
	found := map[string]Found{}
	buf := make([]byte, 9000)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}
		if f, ok := parseAnswer(buf[:n], from.IP); ok {
			found[f.DeviceID+f.Address] = f
		}
	}
	out := make([]Found, 0, len(found))
	for _, f := range found {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// parseAnswer reads one mDNS response: the service instance, its port (SRV), its properties (TXT) and address (A).
func parseAnswer(packet []byte, from net.IP) (Found, bool) {
	var msg dnsmessage.Message
	if err := msg.Unpack(packet); err != nil || !msg.Header.Response {
		return Found{}, false
	}
	var f Found
	var port uint16
	var target string
	addrs := map[string]net.IP{}
	props := map[string]string{}
	for _, rr := range append(append(msg.Answers, msg.Additionals...), msg.Authorities...) {
		switch body := rr.Body.(type) {
		case *dnsmessage.PTRResource:
			if strings.EqualFold(rr.Header.Name.String(), airplayService) {
				f.Name = unescape(strings.TrimSuffix(body.PTR.String(), "."+airplayService))
			}
		case *dnsmessage.SRVResource:
			if strings.HasSuffix(strings.ToLower(rr.Header.Name.String()), airplayService) {
				port, target = body.Port, strings.ToLower(body.Target.String())
			}
		case *dnsmessage.TXTResource:
			if strings.HasSuffix(strings.ToLower(rr.Header.Name.String()), airplayService) {
				for _, kv := range body.TXT {
					if k, v, ok := strings.Cut(kv, "="); ok {
						props[strings.ToLower(k)] = v
					}
				}
			}
		case *dnsmessage.AResource:
			addrs[strings.ToLower(rr.Header.Name.String())] = net.IP(body.A[:])
		}
	}
	if f.Name == "" || port == 0 {
		return Found{}, false
	}
	features := props["features"]
	if features == "" {
		features = props["ft"]
	}
	low, _, _ := strings.Cut(features, ",")
	bits, _ := strconv.ParseUint(strings.TrimPrefix(low, "0x"), 16, 64)
	if bits&1 == 0 {
		return Found{}, false // plays sound only
	}
	ip := addrs[target]
	if ip == nil {
		ip = from
	}
	flags, _ := strconv.ParseUint(strings.TrimPrefix(firstOf(props, "flags", "sf"), "0x"), 16, 64)
	f.Model, f.DeviceID = props["model"], props["deviceid"]
	f.Address = net.JoinHostPort(ip.String(), strconv.Itoa(int(port)))
	f.NeedsCode = flags&0x208 != 0 // PIN required, or one-time pairing required
	return f, true
}

func firstOf(m map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := m[k]; v != "" {
			return v
		}
	}
	return ""
}

// unescape undoes DNS's decimal escapes in an instance name ("Living\032Room").
func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && isDigit(s[i+1]) && isDigit(s[i+2]) && isDigit(s[i+3]) {
			n, _ := strconv.Atoi(s[i+1 : i+4])
			b.WriteByte(byte(n))
			i += 3
			continue
		}
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
