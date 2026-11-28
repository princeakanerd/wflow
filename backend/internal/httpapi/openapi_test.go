package httpapi_test

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/openapi"
)

// TestOpenAPICommittedMatchesRouter is the drift check: docs/openapi.json
// must be exactly what the route table generates. Run `make openapi`.
func TestOpenAPICommittedMatchesRouter(t *testing.T) {
	want, err := openapi.Marshal(httpapi.Spec())
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../docs/openapi.json")
	if err != nil {
		t.Fatalf("read committed spec: %v (run make openapi)", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("docs/openapi.json is stale: run `make openapi` and commit the result")
	}
}

func TestOpenAPIServedAndEveryRouteRegistered(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	res, err := http.Get(a.base + "/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	served, _ := io.ReadAll(res.Body)
	res.Body.Close()
	want, _ := openapi.Marshal(httpapi.Spec())
	if res.StatusCode != 200 || !bytes.Equal(served, want) {
		t.Fatalf("served spec differs (status %d)", res.StatusCode)
	}
	doc := httpapi.Spec()
	paths := doc["paths"].(map[string]any)
	ids := map[string]bool{}
	param := regexp.MustCompile(`\{[^}]+\}`)
	for path, item := range paths {
		for method, raw := range item.(map[string]any) {
			op := raw.(map[string]any)
			id := op["operationId"].(string)
			if ids[id] {
				t.Errorf("duplicate operationId %s", id)
			}
			ids[id] = true
			if _, ok := op["responses"].(map[string]any)["default"]; !ok {
				t.Errorf("%s has no error response", id)
			}
			// Call the route; the fallback handler's NOT_FOUND means the
			// documented route is not registered.
			concrete := param.ReplaceAllString(path, "unknown-id")
			if !strings.HasPrefix(concrete, "/api/v1") {
				continue // public routes are exercised in their own tests
			}
			r := a.send(t, strings.ToUpper(method), strings.TrimPrefix(concrete, "/api/v1"), []byte(`{}`), map[string]string{"Idempotency-Key": "probe-" + id})
			if r.status == 404 && r.errorCode(t) == "NOT_FOUND" {
				t.Errorf("%s %s is documented but not routed", method, path)
			}
		}
	}
	if len(ids) < 40 {
		t.Fatalf("only %d operations documented", len(ids))
	}
}
