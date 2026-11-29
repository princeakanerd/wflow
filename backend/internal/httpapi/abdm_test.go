package httpapi_test

import (
	"crypto"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pehli-saans/backend/internal/abdm"
	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech/sarvam"
	"pehli-saans/backend/internal/storage/sqlite"
	"pehli-saans/backend/internal/ward"
)

type gatewayCall struct {
	path    string
	headers http.Header
	body    map[string]any
}

type fakeGateway struct {
	mu    sync.Mutex
	calls []gatewayCall
	key   *rsa.PrivateKey
}

func (g *fakeGateway) take(path string) []gatewayCall {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []gatewayCall
	for _, c := range g.calls {
		if c.path == path {
			out = append(out, c)
		}
	}
	return out
}

// sign makes the gateway's bearer token for a callback.
func (g *fakeGateway) sign(t *testing.T, exp time.Time) string {
	t.Helper()
	enc := func(v any) string { raw, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(raw) }
	signing := enc(map[string]string{"alg": "RS256", "kid": "gw-1", "typ": "JWT"}) + "." + enc(map[string]any{"exp": exp.Unix(), "iss": "abdm"})
	digest := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, g.key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + signing + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// TestABDMExchangeAsHIP covers BFR-ABD-03..05 against the documented v3
// contract: link an encounter as a care context, accept a consent, and on
// a health-information request push the Fidelius-encrypted ABDM record to
// the requester, which decrypts it; requests outside a granted consent are
// refused, and unsigned callbacks are rejected.
func TestABDMExchangeAsHIP(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	fake := &fakeGateway{key: key}
	gw := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/v3/sessions":
			_, _ = io.WriteString(w, `{"accessToken":"gw-token","expiresIn":1200}`)
			return
		case "/gateway/v3/certs":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{"kid": "gw-1", "kty": "RSA",
				"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.Header.Get("Authorization") != "Bearer gw-token" || r.Header.Get("X-CM-ID") != "sbx" || r.Header.Get("X-HIP-ID") != "IN0910000123" || r.Header.Get("REQUEST-ID") == "" {
			t.Errorf("gateway call %s lacks headers: %v", r.URL.Path, r.Header)
		}
		fake.mu.Lock()
		fake.calls = append(fake.calls, gatewayCall{r.URL.Path, r.Header.Clone(), body})
		fake.mu.Unlock()
		w.WriteHeader(202)
	}))
	defer gw.Close()
	var pushes []map[string]any
	hiu := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		pushes = append(pushes, body)
		w.WriteHeader(202)
	}))
	defer hiu.Close()

	store, err := sqlite.Open(filepath.Join(t.TempDir(), "ward.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	app := service.New(store, sarvam.New(""), nil).WithFacilityRegistryID("IN0910000123").WithABDM(&abdm.Gateway{
		Base: gw.URL, ClientID: "c", ClientSecret: "s", CMID: "sbx", HIPID: "IN0910000123",
		JWKSURL: gw.URL + "/gateway/v3/certs", Client: gw.Client()})
	server := httptest.NewServer(httpapi.NewHandler(app, httpapi.Config{
		Access: []httpapi.Credential{{Token: "nurse-test", Actor: ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}}},
		Log:    func(err error) { t.Errorf("unexpected server error: %v", err) }}))
	defer server.Close()
	a := testAPI{server.URL, store}
	run := func() {
		t.Helper()
		if err := app.RunABDM(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	callback := func(path, requestID string, body any, auth string) int {
		t.Helper()
		raw, _ := json.Marshal(body)
		res, text := a.raw(t, "POST", path, string(raw), map[string]string{"Authorization": auth, "REQUEST-ID": requestID, "Content-Type": "application/json"})
		if res.StatusCode != 202 && res.StatusCode != 401 {
			t.Fatalf("%s: %d %s", path, res.StatusCode, text)
		}
		return res.StatusCode
	}
	signed := fake.sign(t, time.Now().Add(5*time.Minute))

	// 1. Link Meena's encounter as a care context.
	e := parsed[ward.WardView](t, a.get(t, "/ward")).Beds[2].Encounter
	if code := a.post(t, "/encounters/"+e.ID+"/abdm/link", map[string]any{}).errorCode(t); code != "ABHA_REQUIRED" {
		t.Fatalf("no ABHA: %s", code)
	}
	a.post(t, "/encounters/"+e.ID+"/abha", map[string]string{"number": "91 2345 6789 0123", "address": "meena.devi@sbx"}).require(t, 200)
	a.post(t, "/encounters/"+e.ID+"/abdm/link", map[string]any{}).require(t, 202)
	run()
	tok := fake.take("/v3/token/generate-token")
	if len(tok) != 1 || tok[0].body["abhaNumber"] != "91-2345-6789-0123" || tok[0].body["gender"] != "F" || tok[0].body["yearOfBirth"] == nil {
		t.Fatalf("generate-token: %+v", tok)
	}
	tokenReq := tok[0].headers.Get("REQUEST-ID")
	if callback("/api/v3/hip/token/on-generate-token", "cb-1", map[string]any{"linkToken": "LT-1", "response": map[string]string{"requestId": tokenReq}}, "Bearer forged.x.y") != 401 {
		t.Fatal("a forged token must be refused")
	}
	if callback("/api/v3/hip/token/on-generate-token", "cb-1", map[string]any{}, fake.sign(t, time.Now().Add(-time.Minute))) != 401 {
		t.Fatal("an expired token must be refused")
	}
	callback("/api/v3/hip/token/on-generate-token", "cb-1", map[string]any{"linkToken": "LT-1", "response": map[string]string{"requestId": tokenReq}}, signed)
	run()
	link := fake.take("/hip/v3/link/carecontext")
	if len(link) != 1 || link[0].headers.Get("X-LINK-TOKEN") != "LT-1" {
		t.Fatalf("link call: %+v", link)
	}
	ref := ward.CareContextReference(e.ID)
	if !strings.Contains(fmt.Sprint(link[0].body["patient"]), ref) {
		t.Fatalf("care context reference: %v", link[0].body)
	}
	callback("/api/v3/link/on_carecontext", "cb-2", map[string]any{"response": map[string]string{"requestId": link[0].headers.Get("REQUEST-ID")}}, signed)
	status := string(a.get(t, "/abdm").body)
	if !strings.Contains(status, `"status":"linked"`) || strings.Contains(status, "LT-1") {
		t.Fatalf("status (never the link token): %s", status)
	}

	// 2. A consent for that care context.
	now := time.Now().UTC()
	consent := func(id, state string) map[string]any {
		return map[string]any{"notification": map[string]any{"consentId": id, "status": state, "consentDetail": map[string]any{
			"hip": map[string]string{"id": "IN0910000123"}, "hiTypes": []string{"DischargeSummary"},
			"careContexts": []map[string]string{{"patientReference": e.ID, "careContextReference": ref}},
			"permission": map[string]any{"dateRange": map[string]string{"from": now.Add(-48 * time.Hour).Format(time.RFC3339), "to": now.Add(time.Hour).Format(time.RFC3339)},
				"dataEraseAt": now.Add(30 * 24 * time.Hour).Format(time.RFC3339)}}}}
	}
	callback("/api/v3/consent/request/hip/notify", "consent-req-1", consent("consent-1", "GRANTED"), signed)
	run()
	if acks := fake.take("/consent/v3/request/hip/on-notify"); len(acks) != 1 || fmt.Sprint(acks[0].body["response"]) != "map[requestId:consent-req-1]" {
		t.Fatalf("on-notify must echo the callback's request ID: %+v", acks)
	}

	// 3. The HIU asks for the data with its key material.
	hiuKey, _ := abdm.GenerateKeyMaterial()
	request := func(txn, consentID, push string) map[string]any {
		return map[string]any{"transactionId": txn, "hiRequest": map[string]any{"consent": map[string]string{"id": consentID},
			"dateRange":   map[string]string{"from": now.Add(-24 * time.Hour).Format(time.RFC3339), "to": now.Format(time.RFC3339)},
			"dataPushUrl": push,
			"keyMaterial": map[string]any{"cryptoAlg": "ECDH", "curve": "Curve25519", "nonce": hiuKey.Nonce,
				"dhPublicKey": map[string]string{"expiry": now.Add(time.Hour).Format(time.RFC3339), "parameters": "Curve25519/32byte random key", "keyValue": hiuKey.X509PublicKey}}}}
	}
	callback("/api/v3/hip/health-information/request", "hi-req-1", request("txn-1", "consent-1", hiu.URL+"/push"), signed)
	run()
	ack := fake.take("/data-flow/v3/health-information/hip/on-request")
	if len(ack) != 1 || !strings.Contains(fmt.Sprint(ack[0].body), "ACKNOWLEDGED") || !strings.Contains(fmt.Sprint(ack[0].body), "hi-req-1") {
		t.Fatalf("on-request: %+v", ack)
	}
	if len(pushes) != 1 {
		t.Fatalf("one push to the HIU, got %d", len(pushes))
	}
	push := pushes[0]
	entry := push["entries"].([]any)[0].(map[string]any)
	km := push["keyMaterial"].(map[string]any)
	plain, err := abdm.Decrypt(entry["content"].(string), hiuKey.Nonce, km["nonce"].(string), hiuKey.PrivateKey,
		km["dhPublicKey"].(map[string]any)["keyValue"].(string))
	if err != nil {
		t.Fatalf("the HIU cannot decrypt: %v", err)
	}
	sum := md5.Sum([]byte(entry["content"].(string)))
	if entry["checksum"] != hex.EncodeToString(sum[:]) || entry["careContextReference"] != ref || entry["media"] != "application/fhir+json" {
		t.Fatalf("entry: %v", entry)
	}
	for _, want := range []string{"DischargeSummaryRecord", "Meena", "91-2345-6789-0123", "IN0910000123"} {
		if !strings.Contains(string(plain), want) {
			t.Errorf("decrypted record lacks %q", want)
		}
	}
	notify := fake.take("/data-flow/v3/health-information/notify")
	if len(notify) != 1 || !strings.Contains(fmt.Sprint(notify[0].body), "TRANSFERRED") || !strings.Contains(fmt.Sprint(notify[0].body), "DELIVERED") {
		t.Fatalf("notify: %+v", notify)
	}
	// A redelivered request does not push twice.
	callback("/api/v3/hip/health-information/request", "hi-req-1", request("txn-1", "consent-1", hiu.URL+"/push"), signed)
	run()
	if len(pushes) != 1 {
		t.Fatal("a redelivered request must not push again")
	}

	// 4. Nothing is pushed for an unknown or revoked consent.
	callback("/api/v3/hip/health-information/request", "hi-req-2", request("txn-2", "no-such-consent", hiu.URL+"/push"), signed)
	callback("/api/v3/consent/request/hip/notify", "consent-req-2", map[string]any{"notification": map[string]any{"consentId": "consent-1", "status": "REVOKED"}}, signed)
	callback("/api/v3/hip/health-information/request", "hi-req-3", request("txn-3", "consent-1", hiu.URL+"/push"), signed)
	run()
	errored := 0
	for _, c := range fake.take("/data-flow/v3/health-information/hip/on-request") {
		if strings.Contains(fmt.Sprint(c.body), "ERRORED") {
			errored++
		}
	}
	if errored != 2 || len(pushes) != 1 {
		t.Fatalf("refused requests are answered ERRORED and never pushed: errored %d pushes %d", errored, len(pushes))
	}
	// A consent addressed to another facility is refused outright.
	other := consent("consent-9", "GRANTED")
	other["notification"].(map[string]any)["consentDetail"].(map[string]any)["hip"] = map[string]string{"id": "IN0000000000"}
	raw, _ := json.Marshal(other)
	if res, _ := a.raw(t, "POST", "/api/v3/consent/request/hip/notify", string(raw), map[string]string{"Authorization": signed}); res.StatusCode != 422 {
		t.Fatalf("another facility's consent: %d", res.StatusCode)
	}
}
