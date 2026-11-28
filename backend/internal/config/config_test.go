package config

import (
	"strings"
	"testing"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestDefaults(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Host != "127.0.0.1" || c.Port != "8787" || !c.Loopback() || c.RateLimitPerMinute != 240 {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if strings.Join(c.Voice.STT, ",") != "indic,whisper,openai,sarvam" || strings.Join(c.Voice.TTS, ",") != "piper,indic,espeak,sarvam" {
		t.Fatalf("unexpected provider order: %v %v", c.Voice.STT, c.Voice.TTS)
	}
}

func TestCredentials(t *testing.T) {
	values := map[string]string{
		"PEHLI_API_TOKEN":      strings.Repeat("n", 24),
		"PEHLI_REVIEWER_TOKEN": strings.Repeat("r", 24),
		"PEHLI_OBSERVER_TOKEN": strings.Repeat("o", 24),
	}
	c, err := Load(env(values))
	if err != nil || len(c.Credentials) != 3 || c.Credentials[0].Actor.Role != "nurse" ||
		c.Credentials[1].Actor.Role != "reviewer" || c.Credentials[2].Actor.Role != "observer" {
		t.Fatalf("unexpected credential configuration: %v", err)
	}
	for _, bad := range []string{"short", strings.Repeat("o", 24), strings.Repeat("x", 25) + "\n"} {
		values["PEHLI_API_TOKEN"] = bad
		if _, err := Load(env(values)); err == nil {
			t.Fatalf("accepted invalid token %q", bad)
		}
	}
}

func TestRejectsInvalidValues(t *testing.T) {
	cases := map[string]map[string]string{
		"PEHLI_PORT":                  {"PEHLI_PORT": "65536"},
		"bearer token":                {"PEHLI_HOST": "0.0.0.0"},
		"PEHLI_LOG_LEVEL":             {"PEHLI_LOG_LEVEL": "loud"},
		"PEHLI_RATE_LIMIT":            {"PEHLI_RATE_LIMIT": "-1"},
		"PEHLI_STT_PROVIDERS":         {"PEHLI_STT_PROVIDERS": "whisper,whisper"},
		"PEHLI_TTS_PROVIDERS":         {"PEHLI_TTS_PROVIDERS": "gpt"},
		"PEHLI_WHISPER_URL":           {"PEHLI_WHISPER_URL": "ftp://x"},
		"PEHLI_VOICE_TIMEOUT_SECONDS": {"PEHLI_VOICE_TIMEOUT_SECONDS": "0"},
	}
	for want, values := range cases {
		if _, err := Load(env(values)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", want, err)
		}
	}
}

func TestPaidKeyRequiresAuthentication(t *testing.T) {
	c, err := Load(env(map[string]string{"SARVAM_API_KEY": "k"}))
	if err != nil || c.Voice.SarvamKey != "" {
		t.Fatalf("an unauthenticated demo must not use the paid key: %v", err)
	}
	c, err = Load(env(map[string]string{"SARVAM_API_KEY": "k", "PEHLI_API_TOKEN": strings.Repeat("n", 24)}))
	if err != nil || c.Voice.SarvamKey != "k" {
		t.Fatalf("authenticated configuration should keep the key: %v", err)
	}
}
