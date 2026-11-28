package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech/sarvam"
	"pehli-saans/backend/internal/storage/sqlite"
)

// TestOpenDemoServesAnyHostWithoutSignIn covers the public demo link: no
// token and any host name work, cross-origin callers are still refused, and
// one visitor using up the rate limit does not block another.
func TestOpenDemoServesAnyHostWithoutSignIn(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "ward.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	app := service.New(store, sarvam.New(""), nil)
	srv := httptest.NewServer(httpapi.NewHandler(app, httpapi.Config{OpenDemo: true, RateLimitPerMinute: 2,
		Log: func(err error) { t.Errorf("unexpected server error: %v", err) }}))
	t.Cleanup(srv.Close)

	do := func(method, path, body string, h map[string]string) *http.Response {
		req, _ := http.NewRequestWithContext(t.Context(), method, srv.URL+path, strings.NewReader(body))
		req.Host = "pehli-saans.onrender.com" // a public host name
		for k, v := range h {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res
	}
	if res := do("GET", "/api/v1/ward", "", nil); res.StatusCode != 200 {
		t.Fatalf("public host without token: %d", res.StatusCode)
	}
	if res := do("GET", "/api/v1/ward", "", map[string]string{"Origin": "https://evil.example"}); res.StatusCode != 403 {
		t.Fatalf("cross-origin must still be refused: %d", res.StatusCode)
	}
	post := func(visitor, key string) int {
		return do("POST", "/api/v1/demo/advance", `{"minutes":1}`, map[string]string{"Content-Type": "application/json",
			"Idempotency-Key": key, "X-Forwarded-For": visitor + ", 10.0.0.1"}).StatusCode
	}
	for i, key := range []string{"a1", "a2"} {
		if s := post("203.0.113.7", key); s != 200 {
			t.Fatalf("visitor A request %d: %d", i, s)
		}
	}
	if s := post("203.0.113.7", "a3"); s != 429 {
		t.Fatalf("visitor A over the limit: %d", s)
	}
	if s := post("198.51.100.9", "b1"); s != 200 {
		t.Fatalf("visitor B must not be blocked by visitor A: %d", s)
	}
}
