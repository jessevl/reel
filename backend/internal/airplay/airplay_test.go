// @file airplay_test.go
// @description The AirPlay client against reference values (SRP and property lists made with the Python libraries pyatv uses) and against a stand-in TV that speaks the receiver's side: pairing with a right and a wrong code, verification, the play-queue commands, events into Playback, a forgotten pairing, closing.
// Used by: go test.
package airplay

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"math/big"
	"net"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSRPMatchesReference(t *testing.T) {
	c := newSRPClient(bytes.Repeat([]byte{0xa7}, 32))
	if got := hex.EncodeToString(c.A.Bytes()); got != refClientPublic {
		t.Fatalf("A differs:\n%s", got)
	}
	salt := unhex(t, "0102030405060708090a0b0c0d0e0f10")
	m1, err := c.proof("Pair-Setup", "7706", salt, unhex(t, refServerPublic))
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(c.key) != refKey {
		t.Errorf("session key differs")
	}
	if hex.EncodeToString(m1) != refM1 {
		t.Errorf("proof differs")
	}
	if !c.verify(unhex(t, refM2)) {
		t.Errorf("the reference server proof is refused")
	}
	if c.verify(m1) {
		t.Errorf("a wrong server proof is accepted")
	}
}

func TestPlist(t *testing.T) {
	want := map[string]any{
		"params": map[string]any{"data": []byte{0, 1, 0xff}},
		"list":   []any{int64(1), int64(300), int64(70000), int64(1 << 33), int64(-5), 1.5, true, false, "héllo", "plain"},
		"name":   strings.Repeat("x", 20),
	}
	got, err := UnmarshalPlist(unhex(t, refPlist))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reference decodes as %#v", got)
	}
	enc, err := MarshalPlist(map[string]any{
		"params": map[string]any{"data": []byte{0, 1, 0xff}},
		"list":   []any{1, 300, 70000, int64(1 << 33), -5, 1.5, true, false, "héllo", "plain"},
		"name":   strings.Repeat("x", 20),
	})
	if err != nil {
		t.Fatal(err)
	}
	back, err := UnmarshalPlist(enc)
	if err != nil || !reflect.DeepEqual(back, want) {
		t.Fatalf("round trip gives %#v (%v)", back, err)
	}
	big := make([]any, 300)
	for i := range big {
		big[i] = strconv.Itoa(i)
	}
	enc, _ = MarshalPlist(map[string]any{"many": big})
	back, err = UnmarshalPlist(enc)
	if err != nil || len(back.(map[string]any)["many"].([]any)) != 300 || back.(map[string]any)["many"].([]any)[299] != "299" {
		t.Fatalf("a long list does not survive: %v", err)
	}
	for _, bad := range [][]byte{nil, []byte("bplist00"), enc[:len(enc)-5], bytes.Repeat([]byte{0xff}, 64)} {
		if _, err := UnmarshalPlist(bad); err == nil {
			t.Errorf("malformed input of %d bytes was accepted", len(bad))
		}
	}
}

func TestTLVSplitsLongValues(t *testing.T) {
	long := bytes.Repeat([]byte{7}, 384)
	raw := writeTLV(tlvItem{tlvSeqNo, []byte{3}}, tlvItem{tlvPublicKey, long})
	if len(raw) != 3+384+2*2 {
		t.Fatalf("encoded length %d", len(raw))
	}
	got, err := readTLV(raw)
	if err != nil || !bytes.Equal(got[tlvPublicKey], long) || got[tlvSeqNo][0] != 3 {
		t.Fatalf("read back wrong: %v", err)
	}
	if _, err := readTLV(raw[:len(raw)-1]); err == nil {
		t.Error("a cut message was accepted")
	}
}

func TestCredentialsText(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	c := Credentials{DeviceKey: pub, Seed: priv.Seed(), DeviceID: []byte("AA:BB"), ClientID: []byte("id")}
	back, err := ParseCredentials(c.String() + "\n")
	if err != nil || !reflect.DeepEqual(back, c) {
		t.Fatalf("round trip: %v", err)
	}
	for _, bad := range []string{"", "aa:bb", "zz:zz:zz:zz", "aa:bb:cc:dd"} {
		if _, err := ParseCredentials(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// fakeTV is the receiver's side of everything the client does: pairing with a code, verification, the encrypted
// control connection with the play-queue commands, and the event channel.
type fakeTV struct {
	t        *testing.T
	ln, evLn net.Listener
	pin      string
	key      ed25519.PrivateKey
	id       []byte
	clients  map[string]ed25519.PublicKey
	commands chan map[string]any
	events   chan map[string]any // sent to the client on the event channel
}

func newFakeTV(t *testing.T) *fakeTV {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	evLn, _ := net.Listen("tcp", "127.0.0.1:0")
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	tv := &fakeTV{t: t, ln: ln, evLn: evLn, pin: "4821", key: key, id: []byte("0A:42:42:47:2B:71"), clients: map[string]ed25519.PublicKey{},
		commands: make(chan map[string]any, 16), events: make(chan map[string]any, 16)}
	t.Cleanup(func() { ln.Close(); evLn.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go tv.serve(conn)
		}
	}()
	return tv
}

func (tv *fakeTV) reply(w *bufio.Writer, proto string, cseq string, body []byte) {
	headers := []header{}
	if cseq != "" {
		headers = append(headers, header{"CSeq", cseq})
	}
	_ = writeMessage(w, proto+" 200 OK", headers, body)
	_ = w.Flush()
}

func (tv *fakeTV) serve(conn net.Conn) {
	defer conn.Close()
	r, w := bufio.NewReader(conn), bufio.NewWriter(conn)
	var (
		b, v          *big.Int
		salt          = []byte("0123456789abcdef")
		srpKey        []byte
		sessionPriv   *ecdh.PrivateKey
		shared        []byte
		clientSession []byte
	)
	k := new(big.Int).SetBytes(srpHash(srpN.Bytes(), srpPad(srpG)))
	for {
		req, err := readMessage(r)
		if err != nil {
			return
		}
		items, _ := readTLV(req.body)
		switch {
		case strings.HasPrefix(req.first, "POST /pair-pin-start"):
			tv.reply(w, "HTTP/1.1", "", nil)
		case strings.HasPrefix(req.first, "POST /pair-setup") && items[tlvSeqNo][0] == 1:
			x := new(big.Int).SetBytes(srpHash(salt, srpHash([]byte("Pair-Setup:"+tv.pin))))
			v = new(big.Int).Exp(srpG, x, srpN)
			b = new(big.Int).SetBytes(bytes.Repeat([]byte{0x5c}, 32))
			B := new(big.Int).Exp(srpG, b, srpN)
			B.Add(B, new(big.Int).Mul(k, v)).Mod(B, srpN)
			tv.reply(w, "HTTP/1.1", "", writeTLV(tlvItem{tlvSeqNo, []byte{2}}, tlvItem{tlvSalt, salt}, tlvItem{tlvPublicKey, srpPad(B)}))
		case strings.HasPrefix(req.first, "POST /pair-setup") && items[tlvSeqNo][0] == 3:
			A := new(big.Int).SetBytes(items[tlvPublicKey])
			B := new(big.Int).Exp(srpG, b, srpN)
			B.Add(B, new(big.Int).Mul(k, v)).Mod(B, srpN)
			u := new(big.Int).SetBytes(srpHash(srpPad(A), srpPad(B)))
			S := new(big.Int).Exp(v, u, srpN)
			S.Mul(S, A).Exp(S, b, srpN)
			srpKey = srpHash(S.Bytes())
			hN, hG := srpHash(srpN.Bytes()), srpHash(srpG.Bytes())
			mix := make([]byte, len(hN))
			for i := range mix {
				mix[i] = hN[i] ^ hG[i]
			}
			m1 := srpHash(mix, srpHash([]byte("Pair-Setup")), salt, A.Bytes(), B.Bytes(), srpKey)
			if !bytes.Equal(m1, items[tlvProof]) {
				tv.reply(w, "HTTP/1.1", "", writeTLV(tlvItem{tlvSeqNo, []byte{4}}, tlvItem{tlvError, []byte{2}}))
				continue
			}
			tv.reply(w, "HTTP/1.1", "", writeTLV(tlvItem{tlvSeqNo, []byte{4}}, tlvItem{tlvProof, srpHash(A.Bytes(), m1, srpKey)}))
		case strings.HasPrefix(req.first, "POST /pair-setup") && items[tlvSeqNo][0] == 5:
			aead := newAEAD(derive(srpKey, "Pair-Setup-Encrypt-Salt", "Pair-Setup-Encrypt-Info"))
			plain, err := aead.Open(nil, labelNonce("PS-Msg05"), items[tlvEncryptedData], nil)
			if err != nil {
				tv.t.Error("fake TV: M5 does not decrypt")
				return
			}
			got, _ := readTLV(plain)
			info := append(append(derive(srpKey, "Pair-Setup-Controller-Sign-Salt", "Pair-Setup-Controller-Sign-Info"), got[tlvIdentifier]...), got[tlvPublicKey]...)
			if !ed25519.Verify(got[tlvPublicKey], info, got[tlvSignature]) {
				tv.t.Error("fake TV: the client's pairing signature is wrong")
				return
			}
			tv.clients[string(got[tlvIdentifier])] = got[tlvPublicKey]
			pub := tv.key.Public().(ed25519.PublicKey)
			sealed := aead.Seal(nil, labelNonce("PS-Msg06"), writeTLV(tlvItem{tlvIdentifier, tv.id}, tlvItem{tlvPublicKey, pub}, tlvItem{tlvSignature, make([]byte, 64)}), nil)
			tv.reply(w, "HTTP/1.1", "", writeTLV(tlvItem{tlvSeqNo, []byte{6}}, tlvItem{tlvEncryptedData, sealed}))
		case strings.HasPrefix(req.first, "POST /pair-verify") && items[tlvSeqNo][0] == 1:
			sessionPriv, _ = ecdh.X25519().GenerateKey(rand.Reader)
			clientSession = items[tlvPublicKey]
			peer, _ := ecdh.X25519().NewPublicKey(clientSession)
			shared, _ = sessionPriv.ECDH(peer)
			ours := sessionPriv.PublicKey().Bytes()
			sig := ed25519.Sign(tv.key, append(append(append([]byte{}, ours...), tv.id...), clientSession...))
			aead := newAEAD(derive(shared, "Pair-Verify-Encrypt-Salt", "Pair-Verify-Encrypt-Info"))
			sealed := aead.Seal(nil, labelNonce("PV-Msg02"), writeTLV(tlvItem{tlvIdentifier, tv.id}, tlvItem{tlvSignature, sig}), nil)
			tv.reply(w, "HTTP/1.1", "", writeTLV(tlvItem{tlvSeqNo, []byte{2}}, tlvItem{tlvPublicKey, ours}, tlvItem{tlvEncryptedData, sealed}))
		case strings.HasPrefix(req.first, "POST /pair-verify") && items[tlvSeqNo][0] == 3:
			aead := newAEAD(derive(shared, "Pair-Verify-Encrypt-Salt", "Pair-Verify-Encrypt-Info"))
			plain, err := aead.Open(nil, labelNonce("PV-Msg03"), items[tlvEncryptedData], nil)
			got, _ := readTLV(plain)
			key, known := tv.clients[string(got[tlvIdentifier])]
			signed := append(append(append([]byte{}, clientSession...), got[tlvIdentifier]...), sessionPriv.PublicKey().Bytes()...)
			if err != nil || !known || !ed25519.Verify(key, signed, got[tlvSignature]) {
				tv.reply(w, "HTTP/1.1", "", writeTLV(tlvItem{tlvSeqNo, []byte{4}}, tlvItem{tlvError, []byte{2}}))
				continue
			}
			tv.reply(w, "HTTP/1.1", "", writeTLV(tlvItem{tlvSeqNo, []byte{4}}))
			tv.control(newSecureConn(conn, derive(shared, "Control-Salt", "Control-Read-Encryption-Key"), derive(shared, "Control-Salt", "Control-Write-Encryption-Key")), shared)
			return
		}
	}
}

// control is the encrypted connection after verification.
func (tv *fakeTV) control(conn *secureConn, shared []byte) {
	r, w := bufio.NewReader(conn), bufio.NewWriter(conn)
	for {
		req, err := readMessage(r)
		if err != nil {
			return
		}
		proto := req.first[strings.LastIndex(req.first, " ")+1:]
		body, _ := plistDict(req.body)
		var out []byte
		switch {
		case strings.HasPrefix(req.first, "SETUP") && body["streams"] == nil:
			out, _ = MarshalPlist(map[string]any{"eventPort": tv.evLn.Addr().(*net.TCPAddr).Port})
			go tv.eventChannel(shared)
		case strings.HasPrefix(req.first, "SETUP"):
			out, _ = MarshalPlist(map[string]any{"streams": []any{map[string]any{"streamID": 7, "type": 130}}})
		case strings.HasPrefix(req.first, "POST /command"):
			if req.headers["x-apple-streamid"] != "7" || req.headers["x-apple-session-id"] == "" {
				tv.t.Errorf("fake TV: command headers %v", req.headers)
			}
			params, _ := body["params"].(map[string]any)
			data, _ := params["data"].([]byte)
			cmd, _ := plistDict(data)
			tv.commands <- cmd
		}
		tv.reply(w, proto, req.headers["cseq"], out)
	}
}

func (tv *fakeTV) eventChannel(shared []byte) {
	raw, err := tv.evLn.Accept()
	if err != nil {
		return
	}
	defer raw.Close()
	conn := newSecureConn(raw, derive(shared, "Events-Salt", "Events-Write-Encryption-Key"), derive(shared, "Events-Salt", "Events-Read-Encryption-Key"))
	r := bufio.NewReader(conn)
	for ev := range tv.events {
		inner, _ := MarshalPlist(ev)
		body, _ := MarshalPlist(map[string]any{"params": map[string]any{"data": inner}})
		_ = writeMessage(conn, "POST /command RTSP/1.0", []header{{"CSeq", "1"}, {"Content-Type", "application/x-apple-binary-plist"}}, body)
		if resp, err := readMessage(r); err != nil || resp.status() != 200 {
			tv.t.Errorf("fake TV: the client did not acknowledge an event: %v", err)
			return
		}
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestPairThenPlay(t *testing.T) {
	tv := newFakeTV(t)
	addr := tv.ln.Addr().String()
	ctx := context.Background()

	p, err := StartPairing(ctx, addr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Finish("0000", "Reel"); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("a wrong code gives %v", err)
	}
	p, err = StartPairing(ctx, addr)
	if err != nil {
		t.Fatal(err)
	}
	creds, err := p.Finish(tv.pin, "Reel")
	if err != nil {
		t.Fatal(err)
	}
	if string(creds.DeviceID) != string(tv.id) {
		t.Fatalf("device id %q", creds.DeviceID)
	}

	var seenMu sync.Mutex
	var seen []string
	s, err := Dial(ctx, addr, creds, DialOptions{OnEvent: func(ev Event) {
		seenMu.Lock()
		seen = append(seen, ev.Type+"/"+ev.Name)
		seenMu.Unlock()
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Play("http://reel.test/stream/master.m3u8", 90*time.Second); err != nil {
		t.Fatal(err)
	}
	insert := <-tv.commands
	item, _ := insert["item"].(map[string]any)
	startAt, _ := item["Start-Position"].(map[string]any)
	if insert["type"] != "insertPlayQueueItem" || item["Content-Location"] != "http://reel.test/stream/master.m3u8" || startAt["value"] != int64(90000) || startAt["timescale"] != int64(1000) {
		t.Fatalf("insert command: %#v", insert)
	}
	var last map[string]any
	for i := 0; i < 3; i++ {
		last = <-tv.commands
	}
	if last["type"] != "setRate" || last["rate"] != 1.0 {
		t.Fatalf("last command: %#v", last)
	}
	if got := s.Playback(); got.State != StateLoading || got.Position != 90*time.Second {
		t.Fatalf("before the TV answers: %+v", got)
	}

	id := item["uuid"]
	tv.events <- map[string]any{"type": "playbackState", "name": "playing", "item": map[string]any{"uuid": id}, "params": map[string]any{
		"playbackState": "playing", "rate": 1.0, "item": map[string]any{"uuid": id},
		"position": map[string]any{"value": int64(91500), "timescale": int64(1000)}, "duration": map[string]any{"value": int64(420000), "timescale": int64(1000)},
	}}
	waitFor(t, "playing", func() bool { return s.Playback().State == StatePlaying })
	if got := s.Playback(); got.Duration != 420*time.Second || got.Now() < 91500*time.Millisecond || got.Now() > 95*time.Second {
		t.Fatalf("playing: %+v", got)
	}
	// An event about another item (one queued by someone else) changes nothing.
	tv.events <- map[string]any{"type": "playbackState", "name": "stopped", "params": map[string]any{"playbackState": "stopped", "item": map[string]any{"uuid": "OTHER"}}}
	tv.events <- map[string]any{"type": "playbackState", "name": "paused"}
	waitFor(t, "paused", func() bool { return s.Playback().State == StatePaused })
	if err := s.SetRate(1); err != nil {
		t.Fatal(err)
	}
	if cmd := <-tv.commands; cmd["type"] != "setRate" {
		t.Fatalf("resume command: %#v", cmd)
	}
	tv.events <- map[string]any{"type": "notification", "name": "itemPlayedToEnd", "uuid": map[string]any{"uuid": id}}
	tv.events <- map[string]any{"type": "playbackState", "name": "stopped", "reason": "ended"}
	waitFor(t, "ended", func() bool { return s.Playback().State == StateEnded })
	waitFor(t, "all events", func() bool {
		seenMu.Lock()
		defer seenMu.Unlock()
		return len(seen) == 5
	})

	// A TV that forgot the pairing says so in words.
	delete(tv.clients, string(creds.ClientID))
	if _, err := Dial(ctx, addr, creds, DialOptions{}); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("a removed pairing gives %v", err)
	}
	s.Close()
	select {
	case <-s.Done():
	case <-time.After(time.Second):
		t.Fatal("Close did not end the session")
	}
	if err := s.SetRate(0); err == nil {
		t.Fatal("a command on a closed session succeeded")
	}
}
