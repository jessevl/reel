// @file wire.go
// @description The two layers under every AirPlay exchange. Messages: HTTP-shaped requests and responses (the same connection carries "RTSP/1.0" and "HTTP/1.1" ones), written and read whole with their Content-Length body. Encryption: after pairing is verified, both directions are cut into frames of at most 1024 bytes, each sealed with ChaCha20-Poly1305 under a per-direction key and a counting nonce, with the frame's two length bytes as additional data (the HomeKit accessory protocol's session format).
// Used by: pairing.go (plain messages, then keys), session.go (the control and event connections).
package airplay

import (
	"bufio"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"

	"golang.org/x/crypto/chacha20poly1305"
)

const (
	frameMax     = 1024
	maxBodyBytes = 8 << 20
)

// derive is HKDF-SHA512 with string salt and info, 32 bytes out: how every key here is made.
func derive(secret []byte, salt, info string) []byte {
	key, err := hkdf.Key(sha512.New, secret, []byte(salt), info, 32)
	if err != nil {
		panic(err) // only for impossible lengths
	}
	return key
}

func newAEAD(key []byte) cipher.AEAD {
	a, err := chacha20poly1305.New(key)
	if err != nil {
		panic(err) // key length is fixed at 32
	}
	return a
}

// labelNonce is the 12-byte nonce of a pairing message: four zero bytes, then an 8-character label ("PS-Msg05").
func labelNonce(label string) []byte {
	n := make([]byte, 12)
	copy(n[4:], label)
	return n
}

// secureConn encrypts what is written and decrypts what is read on an established connection.
type secureConn struct {
	net.Conn
	out, in  cipher.AEAD
	outCount uint64
	inCount  uint64
	pending  []byte // decrypted bytes not yet handed out
}

func newSecureConn(conn net.Conn, outKey, inKey []byte) *secureConn {
	return &secureConn{Conn: conn, out: newAEAD(outKey), in: newAEAD(inKey)}
}

func counterNonce(n uint64) []byte {
	nonce := make([]byte, 12)
	binary.LittleEndian.PutUint64(nonce[4:], n)
	return nonce
}

func (c *secureConn) Write(p []byte) (int, error) {
	var out []byte
	for rest := p; len(rest) > 0; {
		n := min(len(rest), frameMax)
		length := []byte{byte(n), byte(n >> 8)}
		out = append(out, length...)
		out = c.out.Seal(out, counterNonce(c.outCount), rest[:n], length)
		c.outCount++
		rest = rest[n:]
	}
	if _, err := c.Conn.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *secureConn) Read(p []byte) (int, error) {
	if len(c.pending) == 0 {
		length := make([]byte, 2)
		if _, err := io.ReadFull(c.Conn, length); err != nil {
			return 0, err
		}
		n := int(length[0]) | int(length[1])<<8
		if n > frameMax {
			return 0, errors.New("airplay: the device sent an oversized frame")
		}
		sealed := make([]byte, n+c.in.Overhead())
		if _, err := io.ReadFull(c.Conn, sealed); err != nil {
			return 0, err
		}
		plain, err := c.in.Open(sealed[:0], counterNonce(c.inCount), sealed, length)
		if err != nil {
			return 0, errors.New("airplay: a frame from the device could not be decrypted")
		}
		c.inCount++
		c.pending = plain
	}
	n := copy(p, c.pending)
	c.pending = c.pending[n:]
	return n, nil
}

// header is one message header; order is kept because some receivers are picky about it.
type header struct{ name, value string }

// message is a request or a response as read off the wire.
type message struct {
	first   string            // "RTSP/1.0 200 OK" or "POST /command RTSP/1.0"
	headers map[string]string // names in lower case
	body    []byte
}

// status is a response's status code (0 for a request line).
func (m message) status() int {
	parts := strings.SplitN(m.first, " ", 3)
	if len(parts) < 2 || !strings.Contains(parts[0], "/") {
		return 0
	}
	code, _ := strconv.Atoi(parts[1])
	return code
}

func writeMessage(w io.Writer, first string, headers []header, body []byte) error {
	var b strings.Builder
	b.WriteString(first)
	b.WriteString("\r\n")
	for _, h := range headers {
		b.WriteString(h.name + ": " + h.value + "\r\n")
	}
	if len(body) > 0 {
		b.WriteString("Content-Length: " + strconv.Itoa(len(body)) + "\r\n")
	}
	b.WriteString("\r\n")
	_, err := w.Write(append([]byte(b.String()), body...))
	return err
}

func readMessage(r *bufio.Reader) (message, error) {
	var m message
	line, err := readLine(r)
	if err != nil {
		return m, err
	}
	m.first = line
	m.headers = map[string]string{}
	for {
		line, err := readLine(r)
		if err != nil {
			return m, err
		}
		if line == "" {
			break
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			return m, fmt.Errorf("airplay: malformed header %q", line)
		}
		m.headers[strings.ToLower(strings.TrimSpace(name))] = strings.TrimSpace(value)
	}
	if cl := m.headers["content-length"]; cl != "" {
		n, err := strconv.Atoi(cl)
		if err != nil || n < 0 || n > maxBodyBytes {
			return m, fmt.Errorf("airplay: bad Content-Length %q", cl)
		}
		m.body = make([]byte, n)
		if _, err := io.ReadFull(r, m.body); err != nil {
			return m, err
		}
	}
	return m, nil
}

func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	if len(line) > 8192 {
		return "", errors.New("airplay: header line too long")
	}
	return strings.TrimRight(line, "\r\n"), nil
}
