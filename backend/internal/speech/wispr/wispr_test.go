package wispr

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTranscribeFollowsTheFlowAPI(t *testing.T) {
	var got map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"id":"x","text":" Bed 3, FHR 140. ","detected_language":"en","total_time":412}`))
	}))
	defer srv.Close()
	c := &Client{URL: srv.URL, Key: "k-1"}
	res, err := c.Transcribe(context.Background(), []byte("RIFF...."), "hi-IN")
	if err != nil || res.Text != "Bed 3, FHR 140." {
		t.Fatalf("%+v %v", res, err)
	}
	if auth != "Bearer k-1" || got["audio"] != "UklGRi4uLi4=" || got["language"].([]any)[0] != "hi" {
		t.Fatalf("request: %s %v", auth, got)
	}
	ctx := got["context"].(map[string]any)
	if len(ctx["dictionary_context"].([]any)) == 0 {
		t.Fatal("ward vocabulary is sent as dictionary context")
	}
}

func TestKeyProblemsAreExplained(t *testing.T) {
	if _, err := (&Client{}).Transcribe(context.Background(), nil, "en-IN"); err == nil {
		t.Fatal("no key")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) }))
	defer srv.Close()
	if _, err := (&Client{URL: srv.URL, Key: "bad"}).Transcribe(context.Background(), []byte("x"), "en-IN"); err == nil {
		t.Fatal("rejected key")
	}
}
