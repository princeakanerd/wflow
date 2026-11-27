package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech/sarvam"
	"pehli-saans/backend/internal/storage/sqlite"
	"pehli-saans/backend/internal/telemetry"
	"pehli-saans/backend/internal/ward"
)

type platform struct {
	server  *httptest.Server
	app     *service.Service
	metrics *telemetry.Registry
	setWall func(time.Time)
}

func newPlatform(t *testing.T, rate int) platform {
	t.Helper()
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "ward.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	wall := time.Date(2026, 11, 27, 6, 0, 0, 0, time.UTC)
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return wall }
	metrics := telemetry.New()
	app := service.New(store, sarvam.New(""), clock).WithMetrics(metrics)
	server := httptest.NewServer(httpapi.NewHandler(app, httpapi.Config{
		Version: "test", Metrics: metrics, RateLimitPerMinute: rate, Clock: clock,
		Access: []httpapi.Credential{{Token: "nurse-test", Actor: ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}}},
	}))
	t.Cleanup(func() { server.Close(); store.Close() })
	return platform{server, app, metrics, func(t time.Time) { mu.Lock(); wall = t; mu.Unlock() }}
}

func (p platform) do(t *testing.T, method, path string, body any, headers map[string]string) *http.Response {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, _ := http.NewRequestWithContext(t.Context(), method, p.server.URL+path, reader)
	req.Header.Set("Authorization", "Bearer nurse-test")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", ward.NewID())
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func TestRequestIDsAndErrorBodies(t *testing.T) {
	p := newPlatform(t, 0)
	res := p.do(t, "GET", "/health", nil, nil)
	if id := res.Header.Get("X-Request-ID"); len(id) < 8 {
		t.Fatalf("missing generated request ID: %q", id)
	}
	res = p.do(t, "GET", "/api/v1/nope", nil, map[string]string{"X-Request-ID": "client-supplied-123"})
	var body struct {
		RequestID string                `json:"requestId"`
		Error     struct{ Code string } `json:"error"`
	}
	_ = json.NewDecoder(res.Body).Decode(&body)
	if res.Header.Get("X-Request-ID") != "client-supplied-123" || body.RequestID != "client-supplied-123" || body.Error.Code != "NOT_FOUND" {
		t.Fatalf("request ID not propagated: %v %+v", res.Header, body)
	}
	res = p.do(t, "GET", "/health", nil, map[string]string{"X-Request-ID": "bad id with spaces"})
	if res.Header.Get("X-Request-ID") == "bad id with spaces" {
		t.Fatal("accepted an unsafe request ID")
	}
}

func TestReadyAndMetrics(t *testing.T) {
	p := newPlatform(t, 0)
	res := p.do(t, "GET", "/ready", nil, nil)
	var ready struct {
		Version   string            `json:"version"`
		Readiness service.Readiness `json:"readiness"`
	}
	_ = json.NewDecoder(res.Body).Decode(&ready)
	if res.StatusCode != 200 || !ready.Readiness.Ready || ready.Readiness.SchemaVersion != 3 || ready.Version != "test" {
		t.Fatalf("ready: %d %+v", res.StatusCode, ready)
	}
	p.do(t, "GET", "/api/v1/ward", nil, nil)
	p.do(t, "POST", "/api/v1/voice/interpret", map[string]any{"sessionId": "m1", "transcript": "Bed teen, dhadkan ek sau chalis"}, nil)
	res = p.do(t, "GET", "/metrics", nil, nil)
	var text bytes.Buffer
	_, _ = text.ReadFrom(res.Body)
	for _, want := range []string{
		`pehli_http_requests_total{route="GET /api/v1/ward",status="200"} 1`,
		`pehli_interpretations_total{intent="record"} 1`,
		`pehli_commands_total{operation="voice:record",outcome="ok"} 1`,
		`pehli_http_request_duration_seconds_count{route="GET /api/v1/ward"} 1`,
	} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("metrics missing %q", want)
		}
	}
	if strings.Contains(text.String(), "chalis") || strings.Contains(text.String(), "Sunita") {
		t.Fatal("clinical content leaked into metrics")
	}
	unauth := p.do(t, "GET", "/metrics", nil, map[string]string{"Authorization": "Bearer wrong-token"})
	if unauth.StatusCode != 401 {
		t.Fatalf("metrics must require auth: %d", unauth.StatusCode)
	}
}

func TestRateLimitOnMutations(t *testing.T) {
	p := newPlatform(t, 2)
	body := map[string]any{"minutes": 1}
	for i := 0; i < 2; i++ {
		if res := p.do(t, "POST", "/api/v1/demo/advance", body, nil); res.StatusCode != 200 {
			t.Fatalf("request %d: %d", i, res.StatusCode)
		}
	}
	res := p.do(t, "POST", "/api/v1/demo/advance", body, nil)
	if res.StatusCode != 429 || res.Header.Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got %d %v", res.StatusCode, res.Header)
	}
	if res := p.do(t, "GET", "/api/v1/ward", nil, nil); res.StatusCode != 200 {
		t.Fatalf("reads must not be rate limited: %d", res.StatusCode)
	}
}

func TestSweeperExpiresPendingProposals(t *testing.T) {
	p := newPlatform(t, 0)
	res := p.do(t, "POST", "/api/v1/voice/interpret", map[string]any{"sessionId": "s1", "transcript": "Bed ek, dhadkan 140"}, nil)
	var created struct{ Proposal ward.Proposal }
	_ = json.NewDecoder(res.Body).Decode(&created)
	if created.Proposal.ID == "" {
		t.Fatalf("no proposal: %d", res.StatusCode)
	}
	if n, err := p.app.ExpireProposals(t.Context()); err != nil || n != 0 {
		t.Fatalf("expired a live proposal: %d %v", n, err)
	}
	p.setWall(time.Date(2026, 11, 27, 6, 5, 0, 0, time.UTC))
	if n, err := p.app.ExpireProposals(t.Context()); err != nil || n != 1 {
		t.Fatalf("sweep: %d %v", n, err)
	}
	if p.metrics.Value("pehli_proposals_expired_total") != 1 {
		t.Fatal("expiry not counted")
	}
	confirm := p.do(t, "POST", "/api/v1/proposals/"+created.Proposal.ID+"/arm", map[string]any{"sessionId": "s1", "version": 1}, nil)
	if confirm.StatusCode != 409 {
		t.Fatalf("expired proposal must not arm: %d", confirm.StatusCode)
	}
}
