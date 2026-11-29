package abdm

import (
	"encoding/asn1"
	"encoding/base64"
	"math/big"
	"testing"
)

// The Fidelius CLI's published example (github.com/mgrmtech/fidelius-cli,
// README): two key materials and an encryption between them.
var (
	requester = KeyMaterial{
		PrivateKey:    "DMxHPri8d7IT23KgLk281zZenMfVHSdeamq0RhwlIBk=",
		PublicKey:     "BAheD5rUqTy4V5xR4/6HWmYpopu5CO+KO8BECS0udNqUTSNo91TIqIIy1A4Vh+F94c+n9vAcwXU2bGcfsI5f69Y=",
		X509PublicKey: "MIIBMTCB6gYHKoZIzj0CATCB3gIBATArBgcqhkjOPQEBAiB/////////////////////////////////////////7TBEBCAqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqYSRShRAQge0Je0Je0Je0Je0Je0Je0Je0Je0Je0Je0JgtenHcQyGQEQQQqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq0kWiCuGaG4oIa04B7dLHdI0UySPU1+bXxhsinpxaJ+ztPZAiAQAAAAAAAAAAAAAAAAAAAAFN753qL3nNZYEmMaXPXT7QIBCANCAAQIXg+a1Kk8uFecUeP+h1pmKaKbuQjvijvARAktLnTalE0jaPdUyKiCMtQOFYfhfeHPp/bwHMF1NmxnH7COX+vW",
		Nonce:         "6uj1RdDUbcpI3lVMZvijkMC8Te20O4Bcyz0SyivX8Eg=",
	}
	sender = KeyMaterial{
		PrivateKey:    "AYhVZpbVeX4KS5Qm/W0+9Ye2q3rnVVGmqRICmseWni4=",
		PublicKey:     "BABVt+mpRLMXiQpIfEq6bj8hlXsdtXIxLsspmMgLNI1SR5mHgDVbjHO2A+U4QlMddGzqyEidzm1AkhtSxSO2Ahg=",
		X509PublicKey: "MIIBMTCB6gYHKoZIzj0CATCB3gIBATArBgcqhkjOPQEBAiB/////////////////////////////////////////7TBEBCAqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqYSRShRAQge0Je0Je0Je0Je0Je0Je0Je0Je0Je0Je0JgtenHcQyGQEQQQqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq0kWiCuGaG4oIa04B7dLHdI0UySPU1+bXxhsinpxaJ+ztPZAiAQAAAAAAAAAAAAAAAAAAAAFN753qL3nNZYEmMaXPXT7QIBCANCAAQAVbfpqUSzF4kKSHxKum4/IZV7HbVyMS7LKZjICzSNUkeZh4A1W4xztgPlOEJTHXRs6shInc5tQJIbUsUjtgIY",
		Nonce:         "lmXgblZwotx+DfBgKJF0lZXtAXgBEYr5khh79Zytr2Y=",
	}
	plaintext = "Wormtail should never have been Potter cottage's secret keeper."
	encrypted = "pzMvVZNNVtJzqPkkxcCbBUWgDEBy/mBXIeT2dJWI16ZAQnnXUb9lI+S4k8XK6mgZSKKSRIHkcNvJpllnBg548wUgavBa0vCRRwdL6kY6Yw=="
)

func TestCurveConstantsMatchTheX509Parameters(t *testing.T) {
	if !onCurve(point{x: gx, y: gy}) {
		t.Fatal("the generator is not on the curve")
	}
	if !mul(fn, point{x: gx, y: gy}).inf {
		t.Fatal("the generator's order is not n")
	}
	// The explicit parameters BouncyCastle encodes: p, a, b, G, n.
	der, _ := base64.StdEncoding.DecodeString(requester.X509PublicKey)
	var spki struct {
		Algorithm struct {
			OID    asn1.ObjectIdentifier
			Params struct {
				Version int
				Field   struct {
					OID   asn1.ObjectIdentifier
					Prime *big.Int
				}
				Curve struct{ A, B []byte }
				Base  []byte
				Order *big.Int
				Co    int
			}
		}
		Key asn1.BitString
	}
	if _, err := asn1.Unmarshal(der, &spki); err != nil {
		t.Fatal(err)
	}
	p := spki.Algorithm.Params
	if p.Field.Prime.Cmp(fp) != 0 || new(big.Int).SetBytes(p.Curve.A).Cmp(fa) != 0 || new(big.Int).SetBytes(p.Curve.B).Cmp(fb) != 0 ||
		p.Order.Cmp(fn) != 0 || p.Co != 8 || string(p.Base) != string(rawPublic(point{x: gx, y: gy})) {
		t.Fatalf("parameters differ from BouncyCastle's: %+v", p)
	}
}

func TestPublicKeysMatchFidelius(t *testing.T) {
	for _, km := range []KeyMaterial{requester, sender} {
		got, err := PublicFromPrivate(km.PrivateKey)
		if err != nil {
			t.Fatal(err)
		}
		if got.PublicKey != km.PublicKey || got.X509PublicKey != km.X509PublicKey {
			t.Fatalf("public key\n got %s\nwant %s", got.PublicKey, km.PublicKey)
		}
	}
}

func TestEncryptionMatchesFidelius(t *testing.T) {
	got, err := Encrypt([]byte(plaintext), sender.Nonce, requester.Nonce, sender.PrivateKey, requester.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	if got != encrypted {
		t.Fatalf("ciphertext\n got %s\nwant %s", got, encrypted)
	}
	// The requester decrypts with either form of the sender's key.
	for _, pub := range []string{sender.PublicKey, sender.X509PublicKey} {
		out, err := Decrypt(encrypted, requester.Nonce, sender.Nonce, requester.PrivateKey, pub)
		if err != nil || string(out) != plaintext {
			t.Fatalf("decrypt: %q %v", out, err)
		}
	}
}

func TestFreshKeyMaterialRoundTrips(t *testing.T) {
	hiu, err := GenerateKeyMaterial()
	if err != nil {
		t.Fatal(err)
	}
	hip, _ := GenerateKeyMaterial()
	ct, err := Encrypt([]byte(`{"resourceType":"Bundle"}`), hip.Nonce, hiu.Nonce, hip.PrivateKey, hiu.X509PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Decrypt(ct, hiu.Nonce, hip.Nonce, hiu.PrivateKey, hip.X509PublicKey)
	if err != nil || string(out) != `{"resourceType":"Bundle"}` {
		t.Fatalf("%q %v", out, err)
	}
	// Tampering is detected.
	raw, _ := base64.StdEncoding.DecodeString(ct)
	raw[0] ^= 1
	if _, err := Decrypt(base64.StdEncoding.EncodeToString(raw), hiu.Nonce, hip.Nonce, hiu.PrivateKey, hip.PublicKey); err == nil {
		t.Fatal("a changed ciphertext must fail authentication")
	}
}

func TestBadPublicKeysAreRefused(t *testing.T) {
	off := append([]byte{4}, make([]byte, 64)...)
	off[64] = 1
	for _, k := range []string{"", "!!", base64.StdEncoding.EncodeToString(off), base64.StdEncoding.EncodeToString([]byte("not der"))} {
		if _, err := Encrypt([]byte("x"), sender.Nonce, requester.Nonce, sender.PrivateKey, k); err == nil {
			t.Errorf("accepted %q", k)
		}
	}
}
