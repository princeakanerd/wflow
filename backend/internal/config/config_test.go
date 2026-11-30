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
	if strings.Join(c.Voice.STT, ",") != "indic,mms,whisper,openai,sarvam" || strings.Join(c.Voice.TTS, ",") != "sarvam,indic,macos,piper,mms,espeak" {
		t.Fatalf("unexpected provider order: %v %v", c.Voice.STT, c.Voice.TTS)
	}
}

func TestFollowUpChannel(t *testing.T) {
	c, err := Load(env(nil))
	if err != nil || c.FollowUp.Channel != "simulator" || c.FollowUp.EmergencyNumber != "108" || c.WebDir != "" {
		t.Fatalf("follow-up defaults: %+v %v", c.FollowUp, err)
	}
	whatsapp := map[string]string{"PEHLI_FOLLOWUP_CHANNEL": "whatsapp", "PEHLI_WHATSAPP_PHONE_ID": "1065",
		"PEHLI_WHATSAPP_TOKEN": "tok", "PEHLI_WHATSAPP_APP_SECRET": "secret", "PEHLI_WHATSAPP_VERIFY_TOKEN": "verify"}
	if c, err = Load(env(whatsapp)); err != nil || c.FollowUp.WhatsApp.API != "https://graph.facebook.com/v27.0" {
		t.Fatalf("whatsapp: %+v %v", c.FollowUp, err)
	}
	delete(whatsapp, "PEHLI_WHATSAPP_APP_SECRET")
	if _, err = Load(env(whatsapp)); err == nil {
		t.Fatal("whatsapp without an app secret cannot verify webhooks")
	}
	for key, bad := range map[string]string{"PEHLI_FOLLOWUP_CHANNEL": "sms", "PEHLI_EMERGENCY_NUMBER": "1-0-8"} {
		if _, err = Load(env(map[string]string{key: bad})); err == nil {
			t.Fatalf("accepted %s=%s", key, bad)
		}
	}
}

func TestOpenDemoAndHostingPort(t *testing.T) {
	if _, err := Load(env(map[string]string{"PEHLI_HOST": "0.0.0.0"})); err == nil {
		t.Fatal("a public interface without tokens must be refused unless the open demo is chosen")
	}
	c, err := Load(env(map[string]string{"PEHLI_HOST": "0.0.0.0", "PEHLI_DEMO_OPEN": "true", "PORT": "10000"}))
	if err != nil || !c.OpenDemo || c.Port != "10000" {
		t.Fatalf("open demo on a hosting platform: %+v %v", c, err)
	}
	if c, _ = Load(env(map[string]string{"PEHLI_PORT": "9000", "PORT": "10000"})); c.Port != "9000" {
		t.Fatal("PEHLI_PORT wins over PORT")
	}
	if _, err = Load(env(map[string]string{"PEHLI_DEMO_OPEN": "yes please"})); err == nil {
		t.Fatal("PEHLI_DEMO_OPEN must be a boolean")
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

// TestOneGroqKeySetsUpTheAssistantAndWhisper: docker compose with only
// GROQ_API_KEY in .env gets the hosted assistant and recogniser; explicit
// PEHLI_ values still win.
func TestOneGroqKeySetsUpTheAssistantAndWhisper(t *testing.T) {
	c, err := Load(env(map[string]string{"GROQ_API_KEY": "gsk_test"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.LLMURL != "https://api.groq.com/openai/v1/chat/completions" || c.LLMKey != "gsk_test" || c.LLMModel != "openai/gpt-oss-120b" ||
		c.LLMReasoning != "low" || c.Voice.OpenAIURL != "https://api.groq.com/openai/v1" || c.Voice.OpenAIKey != "gsk_test" {
		t.Fatalf("groq defaults not applied: %+v", c)
	}
	c, err = Load(env(map[string]string{"GROQ_API_KEY": "gsk_test", "PEHLI_LLM_URL": "http://127.0.0.1:8081/v1/chat/completions", "PEHLI_LLM_MODEL": "gemma"}))
	if err != nil || c.LLMURL != "http://127.0.0.1:8081/v1/chat/completions" || c.LLMModel != "gemma" {
		t.Fatalf("explicit values lost: %+v %v", c, err)
	}
	if c, _ := Load(env(nil)); c.LLMURL != "" || c.Voice.OpenAIURL != "" {
		t.Fatalf("no key, yet a hosted model: %+v", c)
	}
}
