package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPanicRecovery(t *testing.T) {
	a := &api{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /boom", func(http.ResponseWriter, *http.Request) { panic("boom") })
	rec := httptest.NewRecorder()
	a.observe(mux, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/boom", nil))
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "INTERNAL_ERROR") || rec.Header().Get(requestIDHeader) == "" {
		t.Fatalf("panic not recovered: %d %s", rec.Code, rec.Body)
	}
}

func TestLimiterRefillsAndPrunes(t *testing.T) {
	now := time.Unix(0, 0)
	l := newLimiter(60, func() time.Time { return now })
	for i := 0; i < 60; i++ {
		if ok, _ := l.allow("a"); !ok {
			t.Fatalf("burst denied at %d", i)
		}
	}
	ok, wait := l.allow("a")
	if ok || wait <= 0 || wait > time.Second {
		t.Fatalf("expected ~1s wait, got %v %v", ok, wait)
	}
	now = now.Add(time.Second)
	if ok, _ := l.allow("a"); !ok {
		t.Fatal("token not refilled")
	}
	if ok, _ := l.allow("b"); !ok {
		t.Fatal("keys must be independent")
	}
	now = now.Add(time.Hour)
	l.prune(now)
	if len(l.buckets) != 0 {
		t.Fatalf("idle buckets not pruned: %d", len(l.buckets))
	}
	if newLimiter(0, nil) != nil {
		t.Fatal("zero rate must disable limiting")
	}
}
