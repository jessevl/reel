// @file sign.go
// @description Signed, expiring tokens for stream URLs. Chromecast receivers and AirPlay fetch media themselves and cannot send the user's auth header, so the URL itself must carry proof: an HMAC-SHA256 over the expiry and a subject ("file:<id>", "session:<id>") so a token for one file never opens another. Tokens are compact (38 url-safe characters) because they end up in query strings that cast devices log and echo.
// Used by: the stream routes (sign when handing out a URL, verify on every media request).
package stream

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"time"
)

// Token errors. Routes answer both with 403 (or 404) without saying which.
var (
	ErrTokenInvalid = errors.New("stream token is invalid")
	ErrTokenExpired = errors.New("stream token has expired")
)

// tokenMACSize is the truncated HMAC length; 128 bits is far beyond guessing range
// for a token that lives ~12 hours.
const tokenMACSize = 16

// TagSize is the length of the person tag inside a token.
const TagSize = 4

// Tag identifies the person a token was made for without naming them; the zero tag means nobody in particular.
type Tag [TagSize]byte

// TagFor is the tag of a person (the first bytes of a hash of their id). Reel can then refuse every token of one
// person whose access ended while the others keep playing. A collision (one in four billion) only refuses.
func TagFor(userID string) Tag {
	var t Tag
	if userID == "" {
		return t
	}
	sum := sha256.Sum256([]byte("reel-stream-person\x00" + userID))
	copy(t[:], sum[:TagSize])
	return t
}

// Signer signs and verifies stream tokens with an HMAC-SHA256 key.
type Signer struct {
	Key []byte
}

// Sign returns a token for nobody in particular.
func (s Signer) Sign(subject string, ttl time.Duration, now time.Time) string {
	return s.SignFor(subject, Tag{}, ttl, now)
}

// SignFor returns base64url(expiry unix seconds, 8 bytes BE || tag || HMAC(expiry || tag || subject)[:16]).
func (s Signer) SignFor(subject string, tag Tag, ttl time.Duration, now time.Time) string {
	var buf [8 + TagSize + tokenMACSize]byte
	binary.BigEndian.PutUint64(buf[:8], uint64(now.Add(ttl).Unix()))
	copy(buf[8:8+TagSize], tag[:])
	copy(buf[8+TagSize:], s.mac(buf[:8+TagSize], subject))
	return base64.RawURLEncoding.EncodeToString(buf[:])
}

// Verify checks that token was signed for subject with this key and has not expired.
func (s Signer) Verify(token, subject string, now time.Time) error {
	_, err := s.VerifyTag(token, subject, now)
	return err
}

// VerifyTag is Verify that also returns the person tag the token carries.
func (s Signer) VerifyTag(token, subject string, now time.Time) (Tag, error) {
	var tag Tag
	// An empty key would make every token forgeable; refuse rather than accept.
	if len(s.Key) == 0 {
		return tag, ErrTokenInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 8+TagSize+tokenMACSize {
		return tag, ErrTokenInvalid
	}
	if !hmac.Equal(raw[8+TagSize:], s.mac(raw[:8+TagSize], subject)) {
		return tag, ErrTokenInvalid
	}
	if now.Unix() >= int64(binary.BigEndian.Uint64(raw[:8])) {
		return tag, ErrTokenExpired
	}
	copy(tag[:], raw[8:8+TagSize])
	return tag, nil
}

func (s Signer) mac(head []byte, subject string) []byte {
	h := hmac.New(sha256.New, s.Key)
	// The domain string keeps these MACs from being reusable for any other HMAC use of the same key. Changing it
	// would invalidate every signed URL.
	h.Write([]byte("lido-stream-v1\x00"))
	h.Write(head)
	h.Write([]byte(subject))
	return h.Sum(nil)[:tokenMACSize]
}
