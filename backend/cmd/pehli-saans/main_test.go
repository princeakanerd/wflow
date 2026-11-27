package main

import (
	"strings"
	"testing"
)

func TestDemoCredentials(t *testing.T) {
	values := map[string]string{
		"PEHLI_API_TOKEN":      strings.Repeat("n", 24),
		"PEHLI_REVIEWER_TOKEN": strings.Repeat("r", 24),
		"PEHLI_OBSERVER_TOKEN": strings.Repeat("o", 24),
	}
	get := func(key string) string { return values[key] }
	access, err := credentials(get)
	if err != nil || len(access) != 3 || access[0].Actor.Role != "nurse" ||
		access[1].Actor.Role != "reviewer" || access[2].Actor.Role != "observer" {
		t.Fatalf("unexpected credential configuration: %v", err)
	}
	for _, bad := range []string{"short", strings.Repeat("o", 24), strings.Repeat("x", 25) + "\n"} {
		values["PEHLI_API_TOKEN"] = bad
		if _, err := credentials(get); err == nil {
			t.Fatal("accepted invalid token")
		}
	}
}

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
