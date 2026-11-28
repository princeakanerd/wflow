package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCLIRejectsInvalidConfiguration(t *testing.T) {
	t.Setenv("PEHLI_PORT", "65536")
	if err := run(); err == nil || !strings.Contains(err.Error(), "PEHLI_PORT") {
		t.Fatalf("invalid port: %v", err)
	}
	t.Setenv("PEHLI_PORT", "0")
	t.Setenv("PEHLI_HOST", "0.0.0.0")
	for _, key := range []string{"PEHLI_API_TOKEN", "PEHLI_REVIEWER_TOKEN", "PEHLI_OBSERVER_TOKEN"} {
		t.Setenv(key, "")
	}
	if err := run(); err == nil || !strings.Contains(err.Error(), "bearer token") {
		t.Fatalf("unauthenticated bind: %v", err)
	}
}

func TestHealthcheck(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			w.WriteHeader(404)
		}
	}))
	defer ok.Close()
	port := ok.URL[strings.LastIndex(ok.URL, ":")+1:]
	env := func(k string) string { return map[string]string{"PEHLI_PORT": port}[k] }
	if err := healthcheck(env); err != nil {
		t.Fatal(err)
	}
	ok.Close()
	if err := healthcheck(env); err == nil {
		t.Fatal("a stopped server must be unhealthy")
	}
}
