package abdm

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
)

// Fidelius is ABDM's encryption for health information in transit
// [BFR-ABD-05]: ECDH on Curve25519 in the short Weierstrass form that
// BouncyCastle implements (ABDM's reference is Java), HKDF-SHA256 and
// AES-256-GCM. The two parties' 32-byte nonces are XORed: the first 20
// bytes are the HKDF salt, the last 12 the GCM nonce. Standard X25519
// libraries cannot be used: they clamp the private scalar and work on the
// Montgomery u-coordinate, so they derive a different shared secret.
//
// Reference: NHA's "Encryption and Decryption Implementation Guidelines for
// FHIR data in ABDM" and the Fidelius CLI, whose published example is the
// test vector in fidelius_test.go.

var (
	fp, _ = new(big.Int).SetString("7fffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffed", 16)
	fa, _ = new(big.Int).SetString("2aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa984914a144", 16)
	fb, _ = new(big.Int).SetString("7b425ed097b425ed097b425ed097b425ed097b425ed097b4260b5e9c7710c864", 16)
	fn, _ = new(big.Int).SetString("1000000000000000000000000000000014def9dea2f79cd65812631a5cf5d3ed", 16)
	gx, _ = new(big.Int).SetString("2aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaad245a", 16)
	gy, _ = new(big.Int).SetString("20ae19a1b8a086b4e01edd2c7748d14c923d4d7e6d7c61b229e9c5a27eced3d9", 16)
)

// point is an affine point; inf marks the point at infinity.
type point struct {
	x, y *big.Int
	inf  bool
}

func mod(v *big.Int) *big.Int { return v.Mod(v, fp) }

func onCurve(p point) bool {
	if p.inf {
		return false
	}
	lhs := mod(new(big.Int).Mul(p.y, p.y))
	rhs := new(big.Int).Mul(p.x, p.x)
	rhs.Mul(rhs, p.x)
	rhs.Add(rhs, new(big.Int).Mul(fa, p.x))
	rhs.Add(rhs, fb)
	return lhs.Cmp(mod(rhs)) == 0
}

func add(p, q point) point {
	switch {
	case p.inf:
		return q
	case q.inf:
		return p
	}
	var l *big.Int
	if p.x.Cmp(q.x) == 0 {
		if new(big.Int).Add(p.y, q.y).Mod(new(big.Int).Add(p.y, q.y), fp).Sign() == 0 {
			return point{inf: true}
		}
		// Tangent: (3x² + a) / 2y.
		num := new(big.Int).Mul(p.x, p.x)
		num.Mul(num, big.NewInt(3)).Add(num, fa)
		den := new(big.Int).Lsh(p.y, 1)
		l = num.Mul(num, den.ModInverse(mod(den), fp))
	} else {
		num := new(big.Int).Sub(q.y, p.y)
		den := mod(new(big.Int).Sub(q.x, p.x))
		l = num.Mul(num, den.ModInverse(den, fp))
	}
	mod(l)
	x := new(big.Int).Mul(l, l)
	x.Sub(x, p.x).Sub(x, q.x)
	mod(x)
	y := new(big.Int).Sub(p.x, x)
	y.Mul(y, l).Sub(y, p.y)
	return point{x: x, y: mod(y)}
}

// mul is a Montgomery ladder: the same sequence of operations for every
// scalar of the same length.
func mul(k *big.Int, p point) point {
	r0, r1 := point{inf: true}, p
	for i := k.BitLen() - 1; i >= 0; i-- {
		if k.Bit(i) == 0 {
			r1, r0 = add(r0, r1), add(r0, r0)
		} else {
			r0, r1 = add(r0, r1), add(r1, r1)
		}
	}
	return r0
}

func fixed32(v *big.Int) []byte {
	out := make([]byte, 32)
	return v.FillBytes(out)
}

func rawPublic(p point) []byte {
	return append(append([]byte{4}, fixed32(p.x)...), fixed32(p.y)...)
}

// x509Prefix is the DER SubjectPublicKeyInfo header BouncyCastle writes
// for this curve with explicit parameters, up to the uncompressed point.
var x509Prefix = func() []byte {
	der, _ := base64.StdEncoding.DecodeString("MIIBMTCB6gYHKoZIzj0CATCB3gIBATArBgcqhkjOPQEBAiB/////////////////////////////////////////7TBEBCAqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqYSRShRAQge0Je0Je0Je0Je0Je0Je0Je0Je0Je0Je0JgtenHcQyGQEQQQqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq0kWiCuGaG4oIa04B7dLHdI0UySPU1+bXxhsinpxaJ+ztPZAiAQAAAAAAAAAAAAAAAAAAAAFN753qL3nNZYEmMaXPXT7QIBCANCAAQIXg+a1Kk8uFecUeP+h1pmKaKbuQjvijvARAktLnTalE0jaPdUyKiCMtQOFYfhfeHPp/bwHMF1NmxnH7COX+vW")
	return der[:len(der)-65]
}()

// KeyMaterial is one party's ephemeral key pair and nonce, base64-encoded
// as ABDM exchanges them.
type KeyMaterial struct {
	PrivateKey    string `json:"privateKey"`
	PublicKey     string `json:"publicKey"`     // uncompressed point, 04 || x || y
	X509PublicKey string `json:"x509PublicKey"` // what keyMaterial.dhPublicKey.keyValue carries
	Nonce         string `json:"nonce"`
}

// GenerateKeyMaterial makes a fresh key pair and nonce for one exchange.
func GenerateKeyMaterial() (KeyMaterial, error) {
	for {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return KeyMaterial{}, err
		}
		k := new(big.Int).SetBytes(b)
		if k.Sign() == 0 || k.Cmp(fn) >= 0 {
			continue
		}
		nonce := make([]byte, 32)
		if _, err := rand.Read(nonce); err != nil {
			return KeyMaterial{}, err
		}
		return materialFor(k, nonce), nil
	}
}

func materialFor(k *big.Int, nonce []byte) KeyMaterial {
	pub := rawPublic(mul(k, point{x: gx, y: gy}))
	return KeyMaterial{PrivateKey: base64.StdEncoding.EncodeToString(fixed32(k)),
		PublicKey:     base64.StdEncoding.EncodeToString(pub),
		X509PublicKey: base64.StdEncoding.EncodeToString(append(append([]byte{}, x509Prefix...), pub...)),
		Nonce:         base64.StdEncoding.EncodeToString(nonce)}
}

// PublicFromPrivate derives the key material's public half, for checks.
func PublicFromPrivate(privateKey string) (KeyMaterial, error) {
	k, err := scalar(privateKey)
	if err != nil {
		return KeyMaterial{}, err
	}
	return materialFor(k, nil), nil
}

func scalar(b64 string) (*big.Int, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(raw) == 0 || len(raw) > 32 {
		return nil, errors.New("fidelius: bad private key")
	}
	k := new(big.Int).SetBytes(raw)
	if k.Sign() == 0 || k.Cmp(fn) >= 0 {
		return nil, errors.New("fidelius: private key out of range")
	}
	return k, nil
}

// parsePublic reads a peer key: an uncompressed point, or the X.509
// SubjectPublicKeyInfo that carries one. The point must lie on the curve.
func parsePublic(b64 string) (point, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return point{}, errors.New("fidelius: public key is not base64")
	}
	if len(raw) != 65 {
		var spki struct {
			Algorithm asn1.RawValue
			Key       asn1.BitString
		}
		if rest, err := asn1.Unmarshal(raw, &spki); err != nil || len(rest) > 0 {
			return point{}, errors.New("fidelius: public key is neither a point nor X.509")
		}
		raw = spki.Key.Bytes
	}
	if len(raw) != 65 || raw[0] != 4 {
		return point{}, errors.New("fidelius: public key must be an uncompressed point")
	}
	p := point{x: new(big.Int).SetBytes(raw[1:33]), y: new(big.Int).SetBytes(raw[33:])}
	if p.x.Cmp(fp) >= 0 || p.y.Cmp(fp) >= 0 || !onCurve(p) {
		return point{}, errors.New("fidelius: public key is not on the curve")
	}
	return p, nil
}

// sessionKey derives the AES key and GCM nonce for one exchange.
func sessionKey(ownPrivate, peerPublic, ownNonce, peerNonce string) ([]byte, []byte, error) {
	k, err := scalar(ownPrivate)
	if err != nil {
		return nil, nil, err
	}
	peer, err := parsePublic(peerPublic)
	if err != nil {
		return nil, nil, err
	}
	shared := mul(k, peer)
	if shared.inf {
		return nil, nil, errors.New("fidelius: degenerate shared secret")
	}
	a, err1 := base64.StdEncoding.DecodeString(ownNonce)
	b, err2 := base64.StdEncoding.DecodeString(peerNonce)
	if err1 != nil || err2 != nil || len(a) != 32 || len(b) != 32 {
		return nil, nil, errors.New("fidelius: nonces must be 32 bytes")
	}
	x := make([]byte, 32)
	for i := range x {
		x[i] = a[i] ^ b[i]
	}
	key, err := hkdf.Key(sha256.New, fixed32(shared.x), x[:20], "", 32)
	if err != nil {
		return nil, nil, err
	}
	return key, x[20:], nil
}

// Encrypt encrypts for the requester (the HIU): sender is this side.
func Encrypt(plaintext []byte, senderNonce, requesterNonce, senderPrivate, requesterPublic string) (string, error) {
	key, iv, err := sessionKey(senderPrivate, requesterPublic, senderNonce, requesterNonce)
	if err != nil {
		return "", err
	}
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nil, iv, plaintext, nil)), nil
}

// Decrypt decrypts data from a sender (the HIP): requester is this side.
func Decrypt(ciphertext, requesterNonce, senderNonce, requesterPrivate, senderPublic string) ([]byte, error) {
	key, iv, err := sessionKey(requesterPrivate, senderPublic, requesterNonce, senderNonce)
	if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return nil, fmt.Errorf("fidelius: ciphertext is not base64")
	}
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	out, err := gcm.Open(nil, iv, raw, nil)
	if err != nil {
		return nil, errors.New("fidelius: authentication failed")
	}
	return out, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
