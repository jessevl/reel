// @file srp.go
// @description The client side of SRP-6a as HomeKit-style pairing uses it (3072-bit group, SHA-512, user name "Pair-Setup", the PIN as password), plus TLV8, the tag-length-value framing of every pairing message. Rules: numbers are hashed the way Apple's devices expect (the public values padded to the group size where the protocol pads, bare elsewhere); a TLV value longer than 255 bytes is split into consecutive items with the same tag and joined again on reading.
// Used by: pairing.go.
package airplay

import (
	"crypto/sha512"
	"crypto/subtle"
	"errors"
	"math/big"
)

// TLV8 tags of the pairing messages.
const (
	tlvMethod        = 0x00
	tlvIdentifier    = 0x01
	tlvSalt          = 0x02
	tlvPublicKey     = 0x03
	tlvProof         = 0x04
	tlvEncryptedData = 0x05
	tlvSeqNo         = 0x06
	tlvError         = 0x07
	tlvBackOff       = 0x08
	tlvSignature     = 0x0A
	tlvName          = 0x11
)

type tlvItem struct {
	tag   byte
	value []byte
}

func writeTLV(items ...tlvItem) []byte {
	var out []byte
	for _, it := range items {
		v := it.value
		if len(v) == 0 {
			out = append(out, it.tag, 0)
			continue
		}
		for len(v) > 0 {
			n := min(len(v), 255)
			out = append(out, it.tag, byte(n))
			out = append(out, v[:n]...)
			v = v[n:]
		}
	}
	return out
}

func readTLV(data []byte) (map[byte][]byte, error) {
	out := map[byte][]byte{}
	for len(data) > 0 {
		if len(data) < 2 || len(data) < 2+int(data[1]) {
			return nil, errors.New("airplay: pairing message is cut short")
		}
		tag, n := data[0], int(data[1])
		out[tag] = append(out[tag], data[2:2+n]...)
		data = data[2+n:]
	}
	return out, nil
}

var (
	srpN, _ = new(big.Int).SetString(srpPrimeHex, 16)
	srpG    = big.NewInt(srpGenerator)
)

func srpHash(parts ...[]byte) []byte {
	h := sha512.New()
	for _, p := range parts {
		h.Write(p)
	}
	return h.Sum(nil)
}

func srpPad(x *big.Int) []byte {
	return x.FillBytes(make([]byte, len(srpN.Bytes())))
}

// srpClient is one SRP exchange: A goes to the device, its salt and B come back, and proof() answers them.
type srpClient struct {
	a, A *big.Int
	key  []byte // K, the session key (64 bytes)
	m1   []byte
}

// newSRPClient starts an exchange with the secret a (random bytes).
func newSRPClient(secret []byte) *srpClient {
	a := new(big.Int).SetBytes(secret)
	return &srpClient{a: a, A: new(big.Int).Exp(srpG, a, srpN)}
}

func (c *srpClient) public() []byte { return srpPad(c.A) }

// proof computes the session key from the device's salt and public value B, and returns the client's proof M1.
func (c *srpClient) proof(user, password string, salt, serverPublic []byte) ([]byte, error) {
	B := new(big.Int).SetBytes(serverPublic)
	if new(big.Int).Mod(B, srpN).Sign() == 0 {
		return nil, errors.New("airplay: the device sent an invalid pairing value")
	}
	k := new(big.Int).SetBytes(srpHash(srpN.Bytes(), srpPad(srpG)))
	u := new(big.Int).SetBytes(srpHash(srpPad(c.A), srpPad(B)))
	x := new(big.Int).SetBytes(srpHash(salt, srpHash([]byte(user+":"+password))))
	// S = (B - k*g^x) ^ (a + u*x) mod N
	base := new(big.Int).Exp(srpG, x, srpN)
	base.Mul(base, k).Sub(B, base).Mod(base, srpN)
	exp := new(big.Int).Mul(u, x)
	exp.Add(exp, c.a)
	S := new(big.Int).Exp(base, exp, srpN)
	c.key = srpHash(S.Bytes())

	hN, hG := srpHash(srpN.Bytes()), srpHash(srpG.Bytes())
	mix := make([]byte, len(hN))
	for i := range mix {
		mix[i] = hN[i] ^ hG[i]
	}
	c.m1 = srpHash(mix, srpHash([]byte(user)), salt, c.A.Bytes(), B.Bytes(), c.key)
	return c.m1, nil
}

// verify checks the device's proof M2 = H(A | M1 | K): it shows the device knew the PIN too.
func (c *srpClient) verify(serverProof []byte) bool {
	want := srpHash(c.A.Bytes(), c.m1, c.key)
	return subtle.ConstantTimeCompare(want, serverProof) == 1
}
