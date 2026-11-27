package main

import (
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
