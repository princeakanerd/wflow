package abdm

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The ABDM gateway (HIE-CM v3) [BFR-ABD-02..05]. This facility acts as a
// Health Information Provider: it links each labour encounter as a care
// context on the mother's ABHA, and, when the mother's consent manager
// asks with a granted consent, encrypts the record (Fidelius) and pushes it
// to the requester. Every gateway call returns 202 and answers on a
// callback to this server's bridge URL.

// DefaultGateway is the sandbox HIE-CM base.
const DefaultGateway = "https://dev.abdm.gov.in/api/hiecm"

// Gateway calls ABDM as a HIP.
type Gateway struct {
	Base         string // DefaultGateway in the sandbox
	ClientID     string
	ClientSecret string
	CMID         string // consent manager ID: "sbx" in the sandbox
	HIPID        string // this facility's HIP ID (its Health Facility Registry ID)
	// JWKSURL serves the keys that sign the gateway's callbacks.
	JWKSURL string
	Client  *http.Client
	Now     func() time.Time

	mu      sync.Mutex
	token   string
	expires time.Time
	keys    map[string]*rsa.PublicKey
	keysAt  time.Time
}

func (g *Gateway) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

func (g *Gateway) client() *http.Client {
	if g.Client != nil {
		return g.Client
	}
	return &http.Client{Timeout: 20 * time.Second}
}

// NewRequestID is a random UUID for REQUEST-ID headers.
func NewRequestID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (g *Gateway) headers(req *http.Request, requestID string) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("REQUEST-ID", requestID)
	req.Header.Set("TIMESTAMP", g.now().UTC().Format("2006-01-02T15:04:05.000Z"))
	req.Header.Set("X-CM-ID", g.CMID)
}

// session returns a cached gateway access token, renewed a minute early.
func (g *Gateway) session(ctx context.Context) (string, error) {
	g.mu.Lock()
	if g.token != "" && g.now().Before(g.expires) {
		t := g.token
		g.mu.Unlock()
		return t, nil
	}
	g.mu.Unlock()
	body, _ := json.Marshal(map[string]string{"clientId": g.ClientID, "clientSecret": g.ClientSecret, "grantType": "client_credentials"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(g.Base, "/")+"/gateway/v3/sessions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	g.headers(req, NewRequestID())
	res, err := g.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("abdm session: %w", err)
	}
	defer res.Body.Close()
	var out struct {
		AccessToken string `json:"accessToken"`
		ExpiresIn   int    `json:"expiresIn"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&out); err != nil || res.StatusCode/100 != 2 || out.AccessToken == "" {
		return "", fmt.Errorf("abdm session: HTTP %d", res.StatusCode)
	}
	g.mu.Lock()
	g.token, g.expires = out.AccessToken, g.now().Add(time.Duration(max(out.ExpiresIn-60, 30))*time.Second)
	g.mu.Unlock()
	return out.AccessToken, nil
}

// Post sends one gateway call. ABDM answers 202 and replies on a callback.
func (g *Gateway) Post(ctx context.Context, path, requestID string, body any, extra map[string]string) error {
	token, err := g.session(ctx)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(g.Base, "/")+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	g.headers(req, requestID)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-HIP-ID", g.HIPID)
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	res, err := g.client().Do(req)
	if err != nil {
		return fmt.Errorf("abdm %s: %w", path, err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("abdm %s: HTTP %d", path, res.StatusCode)
	}
	return nil
}

// PushData posts encrypted health information to the requester's push URL,
// which belongs to the HIU, not ABDM. The URL must be https.
func (g *Gateway) PushData(ctx context.Context, url string, body any) error {
	if !strings.HasPrefix(url, "https://") {
		return errors.New("abdm push: the data push URL must be https")
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := g.client().Do(req)
	if err != nil {
		return fmt.Errorf("abdm push: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("abdm push: HTTP %d", res.StatusCode)
	}
	return nil
}

// VerifyCallback checks the gateway's bearer token on a callback: an RS256
// JWT signed by a key from the gateway's key set, not expired. Anyone can
// reach the bridge URL; only the gateway can sign.
func (g *Gateway) VerifyCallback(ctx context.Context, authorization string) error {
	tok, ok := strings.CutPrefix(authorization, "Bearer ")
	if !ok {
		return errors.New("abdm callback: no bearer token")
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return errors.New("abdm callback: malformed token")
	}
	var head struct{ Alg, Kid string }
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := decodeSegment(parts[0], &head); err != nil || head.Alg != "RS256" {
		return errors.New("abdm callback: unsupported token")
	}
	if err := decodeSegment(parts[1], &claims); err != nil || claims.Exp == 0 || g.now().Unix() >= claims.Exp {
		return errors.New("abdm callback: expired token")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return errors.New("abdm callback: malformed signature")
	}
	key, err := g.key(ctx, head.Kid)
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig) != nil {
		return errors.New("abdm callback: bad signature")
	}
	return nil
}

func decodeSegment(s string, v any) error {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// key finds a signing key, refreshing the key set at most every five
// minutes (and at once for an unknown key ID, for rotation).
func (g *Gateway) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	g.mu.Lock()
	k, ok := g.keys[kid]
	fresh := g.now().Sub(g.keysAt) < 5*time.Minute
	g.mu.Unlock()
	if ok && fresh {
		return k, nil
	}
	if !ok && fresh && g.keys != nil && g.now().Sub(g.keysAt) < 10*time.Second {
		return nil, errors.New("abdm callback: unknown signing key")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.JWKSURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := g.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("abdm certs: %w", err)
	}
	defer res.Body.Close()
	var set struct {
		Keys []struct{ Kid, Kty, N, E string } `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 256<<10)).Decode(&set); err != nil {
		return nil, errors.New("abdm certs: unreadable key set")
	}
	keys := map[string]*rsa.PublicKey{}
	for _, jk := range set.Keys {
		n, err1 := base64.RawURLEncoding.DecodeString(jk.N)
		e, err2 := base64.RawURLEncoding.DecodeString(jk.E)
		if jk.Kty != "RSA" || err1 != nil || err2 != nil || len(e) > 4 {
			continue
		}
		keys[jk.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	g.mu.Lock()
	g.keys, g.keysAt = keys, g.now()
	g.mu.Unlock()
	if k, ok := keys[kid]; ok {
		return k, nil
	}
	return nil, errors.New("abdm callback: unknown signing key")
}
