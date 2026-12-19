// @file pairing.go
// @description Pairing with an AirPlay receiver the HomeKit way. Setup (once per TV): the TV shows a four-digit code, SRP proves both sides know it, and long-term Ed25519 keys are exchanged; the result is Credentials. Verify (every connection): fresh Curve25519 keys are exchanged and signed with the long-term keys, giving the shared secret every session key is derived from. Rules: the TV's own errors are turned into sentences a person can act on (wrong code, wait, too many tries); Credentials print in pyatv's colon-separated hex form so the two tools can read each other's.
// Used by: session.go (verify), the tv service (StartPairing and Finish from the Settings screen), cmd/airplaytest.
package airplay

import (
	"bufio"
	"context"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

// Credentials is what one pairing leaves behind: enough to open verified sessions with that TV.
type Credentials struct {
	DeviceKey []byte // the TV's long-term Ed25519 public key
	Seed      []byte // our long-term Ed25519 private seed (32 bytes); secret
	DeviceID  []byte // the TV's pairing identifier
	ClientID  []byte // our pairing identifier (a UUID string)
}

// String is "devicekey:seed:deviceid:clientid" in hex (pyatv's format). It contains the secret seed.
func (c Credentials) String() string {
	return strings.Join([]string{hex.EncodeToString(c.DeviceKey), hex.EncodeToString(c.Seed), hex.EncodeToString(c.DeviceID), hex.EncodeToString(c.ClientID)}, ":")
}

// ParseCredentials reads the form String writes.
func ParseCredentials(s string) (Credentials, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 4 {
		return Credentials{}, errors.New("airplay: credentials must have four parts")
	}
	var raw [4][]byte
	for i, p := range parts {
		b, err := hex.DecodeString(p)
		if err != nil {
			return Credentials{}, errors.New("airplay: credentials are not hex")
		}
		raw[i] = b
	}
	c := Credentials{DeviceKey: raw[0], Seed: raw[1], DeviceID: raw[2], ClientID: raw[3]}
	if len(c.DeviceKey) != ed25519.PublicKeySize || len(c.Seed) != ed25519.SeedSize {
		return Credentials{}, errors.New("airplay: credentials have keys of the wrong size")
	}
	return c, nil
}

// ErrWrongCode means the TV refused the code that was typed.
var ErrWrongCode = errors.New("the code does not match the one on the TV")

var pairingHeaders = []header{
	{"User-Agent", "AirPlay/320.20"},
	{"Connection", "keep-alive"},
	{"X-Apple-HKP", "3"},
	{"Content-Type", "application/octet-stream"},
}

// post sends one plain HTTP request during pairing and returns the response body.
func post(rw *bufio.ReadWriter, path string, body []byte) ([]byte, error) {
	if err := writeMessage(rw, "POST "+path+" HTTP/1.1", pairingHeaders, body); err != nil {
		return nil, err
	}
	if err := rw.Flush(); err != nil {
		return nil, err
	}
	resp, err := readMessage(rw.Reader)
	if err != nil {
		return nil, err
	}
	if code := resp.status(); code < 200 || code > 299 {
		return nil, fmt.Errorf("airplay: the TV answered %s with status %d", path, code)
	}
	return resp.body, nil
}

// pairingError turns the error item of a pairing message into a sentence.
func pairingError(items map[byte][]byte) error {
	e, ok := items[tlvError]
	if !ok || len(e) == 0 {
		return nil
	}
	switch e[0] {
	case 0x02:
		return ErrWrongCode
	case 0x03:
		wait := 0
		for i, b := range items[tlvBackOff] {
			wait |= int(b) << (8 * i)
		}
		return fmt.Errorf("the TV asks to wait %d seconds before pairing again", wait)
	case 0x04:
		return errors.New("the TV has no room for another paired device; remove one in its AirPlay settings")
	case 0x05:
		return errors.New("too many wrong codes; restart the TV's AirPlay or try again later")
	case 0x06, 0x07:
		return errors.New("the TV is busy pairing with another device; try again in a moment")
	}
	return fmt.Errorf("the TV refused to pair (error %d)", e[0])
}

func exchange(rw *bufio.ReadWriter, path string, items ...tlvItem) (map[byte][]byte, error) {
	body, err := post(rw, path, writeTLV(items...))
	if err != nil {
		return nil, err
	}
	got, err := readTLV(body)
	if err != nil {
		return nil, err
	}
	return got, pairingError(got)
}

// Pairing is a setup in progress: the TV is showing its code and waits for Finish.
type Pairing struct {
	conn    net.Conn
	rw      *bufio.ReadWriter
	srp     *srpClient
	salt, b []byte
}

// StartPairing connects to the TV (host:port of its AirPlay service) and makes it show a code.
func StartPairing(ctx context.Context, addr string) (*Pairing, error) {
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("could not reach the TV at %s: %w", addr, err)
	}
	p := &Pairing{conn: conn, rw: bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	p.srp = newSRPClient(secret)
	if _, err := post(p.rw, "/pair-pin-start", nil); err != nil {
		conn.Close()
		return nil, err
	}
	got, err := exchange(p.rw, "/pair-setup", tlvItem{tlvMethod, []byte{0}}, tlvItem{tlvSeqNo, []byte{1}})
	if err != nil {
		conn.Close()
		return nil, err
	}
	p.salt, p.b = got[tlvSalt], got[tlvPublicKey]
	if len(p.salt) == 0 || len(p.b) == 0 {
		conn.Close()
		return nil, errors.New("airplay: the TV did not start pairing")
	}
	// The code stays on the TV while a person reads and types it.
	_ = conn.SetDeadline(time.Now().Add(5 * time.Minute))
	return p, nil
}

// Close abandons the pairing (the TV takes its code away).
func (p *Pairing) Close() { p.conn.Close() }

// Finish completes the pairing with the code on the TV. name is how this sender is listed on the TV.
// After ErrWrongCode the pairing is over: start a new one for a new code.
func (p *Pairing) Finish(pin, name string) (Credentials, error) {
	defer p.conn.Close()
	_ = p.conn.SetDeadline(time.Now().Add(15 * time.Second))
	m1, err := p.srp.proof("Pair-Setup", pin, p.salt, p.b)
	if err != nil {
		return Credentials{}, err
	}
	got, err := exchange(p.rw, "/pair-setup", tlvItem{tlvSeqNo, []byte{3}}, tlvItem{tlvPublicKey, p.srp.public()}, tlvItem{tlvProof, m1})
	if err != nil {
		return Credentials{}, err
	}
	if proof := got[tlvProof]; len(proof) > 0 && !p.srp.verify(proof) {
		return Credentials{}, errors.New("airplay: the TV's pairing proof is wrong")
	}

	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	clientID := []byte(newUUID(false))
	signKey := derive(p.srp.key, "Pair-Setup-Controller-Sign-Salt", "Pair-Setup-Controller-Sign-Info")
	info := append(append(append([]byte{}, signKey...), clientID...), pub...)
	items := []tlvItem{{tlvIdentifier, clientID}, {tlvPublicKey, pub}, {tlvSignature, ed25519.Sign(priv, info)}}
	if name != "" {
		items = append(items, tlvItem{tlvName, opackName(name)})
	}
	aead := newAEAD(derive(p.srp.key, "Pair-Setup-Encrypt-Salt", "Pair-Setup-Encrypt-Info"))
	sealed := aead.Seal(nil, labelNonce("PS-Msg05"), writeTLV(items...), nil)
	got, err = exchange(p.rw, "/pair-setup", tlvItem{tlvSeqNo, []byte{5}}, tlvItem{tlvEncryptedData, sealed})
	if err != nil {
		return Credentials{}, err
	}
	plain, err := aead.Open(nil, labelNonce("PS-Msg06"), got[tlvEncryptedData], nil)
	if err != nil {
		return Credentials{}, errors.New("airplay: the TV's pairing answer could not be read")
	}
	dev, err := readTLV(plain)
	if err != nil {
		return Credentials{}, err
	}
	c := Credentials{DeviceKey: dev[tlvPublicKey], Seed: priv.Seed(), DeviceID: dev[tlvIdentifier], ClientID: clientID}
	if len(c.DeviceKey) != ed25519.PublicKeySize || len(c.DeviceID) == 0 {
		return Credentials{}, errors.New("airplay: the TV's pairing answer is incomplete")
	}
	return c, nil
}

// opackName is {"name": name} in OPACK, the encoding the TV wants for the sender's display name.
func opackName(name string) []byte {
	if len(name) > 32 {
		name = name[:32]
	}
	out := []byte{0xE1, 0x44, 'n', 'a', 'm', 'e', 0x40 + byte(len(name))}
	return append(out, name...)
}

// verify proves on a fresh connection that both sides hold the pairing, and returns the shared secret.
func verify(rw *bufio.ReadWriter, c Credentials) ([]byte, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	ourPub := priv.PublicKey().Bytes()
	got, err := exchange(rw, "/pair-verify", tlvItem{tlvSeqNo, []byte{1}}, tlvItem{tlvPublicKey, ourPub})
	if err != nil {
		return nil, err
	}
	theirPub := got[tlvPublicKey]
	peer, err := ecdh.X25519().NewPublicKey(theirPub)
	if err != nil {
		return nil, errors.New("airplay: the TV sent an invalid session key")
	}
	shared, err := priv.ECDH(peer)
	if err != nil {
		return nil, err
	}
	aead := newAEAD(derive(shared, "Pair-Verify-Encrypt-Salt", "Pair-Verify-Encrypt-Info"))
	plain, err := aead.Open(nil, labelNonce("PV-Msg02"), got[tlvEncryptedData], nil)
	if err != nil {
		return nil, errors.New("airplay: the TV's verification could not be read")
	}
	dev, err := readTLV(plain)
	if err != nil {
		return nil, err
	}
	signed := append(append(append([]byte{}, theirPub...), dev[tlvIdentifier]...), ourPub...)
	if string(dev[tlvIdentifier]) != string(c.DeviceID) || !ed25519.Verify(ed25519.PublicKey(c.DeviceKey), signed, dev[tlvSignature]) {
		return nil, ErrNotPaired
	}
	key := ed25519.NewKeyFromSeed(c.Seed)
	ours := append(append(append([]byte{}, ourPub...), c.ClientID...), theirPub...)
	sealed := aead.Seal(nil, labelNonce("PV-Msg03"), writeTLV(tlvItem{tlvIdentifier, c.ClientID}, tlvItem{tlvSignature, ed25519.Sign(key, ours)}), nil)
	if _, err := exchange(rw, "/pair-verify", tlvItem{tlvSeqNo, []byte{3}}, tlvItem{tlvEncryptedData, sealed}); err != nil {
		if errors.Is(err, ErrWrongCode) {
			return nil, ErrNotPaired
		}
		return nil, err
	}
	return shared, nil
}

// ErrNotPaired means the TV no longer accepts the stored pairing (removed on the TV, or the TV was reset).
var ErrNotPaired = errors.New("the TV no longer knows this pairing; pair it again")

// newUUID is a random UUID, upper case when the protocol wants it so.
func newUUID(upper bool) string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0F | 0x40
	b[8] = b[8]&0x3F | 0x80
	s := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	if upper {
		return strings.ToUpper(s)
	}
	return s
}
