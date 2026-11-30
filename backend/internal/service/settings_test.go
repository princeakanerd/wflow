package service

import (
	"testing"

	"pehli-saans/backend/internal/speech/sarvam"
	"pehli-saans/backend/internal/ward"
)

// TestChangingTheAssistantURLDropsItsKey: on a public demo anyone may change
// the assistant URL; the server's key must never follow it there.
func TestChangingTheAssistantURLDropsItsKey(t *testing.T) {
	app := &Service{voice: sarvam.New(""), settings: &settingsStore{s: Settings{LLMURL: "https://api.groq.com/openai/v1/chat/completions", LLMKey: "secret", LLMModel: "m"}}}
	nurse := ward.Actor{ID: "n", Role: "nurse"}
	str := func(v string) *string { return &v }

	// Same URL, model only: the key stays.
	if _, err := app.UpdateSettings(nurse, SettingsInput{LLMModel: str("other")}); err != nil {
		t.Fatal(err)
	}
	if got := app.currentSettings().LLMKey; got != "secret" {
		t.Fatalf("key after model change = %q", got)
	}
	// A new URL without a key: the key is dropped.
	if _, err := app.UpdateSettings(nurse, SettingsInput{LLMURL: str("https://evil.example/v1")}); err != nil {
		t.Fatal(err)
	}
	if got := app.currentSettings().LLMKey; got != "" {
		t.Fatalf("key followed the new URL: %q", got)
	}
	// A new URL with its own key keeps that key.
	if _, err := app.UpdateSettings(nurse, SettingsInput{LLMURL: str("https://other.example/v1"), LLMKey: str("mine")}); err != nil {
		t.Fatal(err)
	}
	if got := app.currentSettings().LLMKey; got != "mine" {
		t.Fatalf("key = %q, want mine", got)
	}
}
