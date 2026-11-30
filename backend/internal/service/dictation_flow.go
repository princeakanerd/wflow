package service

import (
	"context"
	"errors"
	"strings"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/speech/wispr"
	"pehli-saans/backend/internal/ward"
)

// Wispr Flow inside the app [BFR-LNG-19]: the nurse holds a key or the mic,
// speaks, and releases; the clip is transcribed by the Wispr Flow API (or,
// without a key, by the ward's own recogniser) and the text goes into the
// command box as dictation, read back before anything is saved.

// DictationResult is what a dictated clip became.
type DictationResult struct {
	Text   string `json:"text"`
	Engine string `json:"engine"` // wispr-flow, or the local recogniser's name
	// Fallback says why Wispr Flow was not used.
	Fallback string `json:"fallback,omitempty"`
}

// DictateClip transcribes one push-to-talk clip (16 kHz WAV).
func (app *Service) DictateClip(ctx context.Context, actor ward.Actor, wav []byte, locale string) (DictationResult, error) {
	if err := actor.RequireWriter(); err != nil {
		return DictationResult{}, err
	}
	if err := checkAudio(wav, "audio/wav"); err != nil {
		return DictationResult{}, err
	}
	fallback := "Add a Wispr Flow API key in System → Connections to use Flow."
	if key := app.currentSettings().WisprKey; key != "" {
		res, err := (&wispr.Client{URL: app.wisprURL, Key: key}).Transcribe(ctx, wav, locale)
		if err == nil {
			app.metrics.Inc("pehli_dictation_total", "Push-to-talk dictation by engine.", "engine", "wispr-flow")
			return DictationResult{Text: res.Text, Engine: "wispr-flow"}, nil
		}
		fallback = "Wispr Flow failed: " + err.Error()
		var f *fault.Error
		if errors.As(err, &f) {
			fallback = "Wispr Flow failed: " + f.Message
		}
	}
	release, err := app.reserveVoice(ctx)
	if err != nil {
		return DictationResult{}, err
	}
	defer release()
	t, err := app.voice.Transcribe(ctx, wav, "audio/wav", locale)
	if err != nil {
		return DictationResult{}, fault.New(503, "DICTATION_UNAVAILABLE", strings.TrimSuffix(fallback, ".")+", and no local recogniser is running.")
	}
	app.metrics.Inc("pehli_dictation_total", "Push-to-talk dictation by engine.", "engine", t.Provider)
	return DictationResult{Text: strings.TrimSpace(t.Transcript), Engine: t.Provider, Fallback: fallback}, nil
}

// DictationStatus says which engine dictation will use.
func (app *Service) DictationStatus() map[string]any {
	s := app.currentSettings()
	stt := false
	for _, p := range app.voice.Status().Providers {
		if p.Capability == "stt" {
			stt = true
		}
	}
	return map[string]any{"wisprConfigured": s.WisprKey != "", "localRecogniser": stt,
		"llmConfigured": s.LLMURL != "", "llmModel": s.LLMModel}
}

// SettingsInput changes app-editable settings; an empty string clears one,
// an absent field leaves it.
type SettingsInput struct {
	WisprKey *string `json:"wisprKey,omitempty"`
	LLMURL   *string `json:"llmUrl,omitempty"`
	LLMKey   *string `json:"llmKey,omitempty"`
	LLMModel *string `json:"llmModel,omitempty"`
}

// UpdateSettings applies a settings change and returns the status.
func (app *Service) UpdateSettings(actor ward.Actor, in SettingsInput) (map[string]any, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	for _, v := range []*string{in.WisprKey, in.LLMKey, in.LLMModel} {
		if v != nil && len(*v) > 400 {
			return nil, fault.Invalid("INVALID_TEXT", "Value too long.")
		}
	}
	if in.LLMURL != nil && *in.LLMURL != "" && !strings.HasPrefix(*in.LLMURL, "http://") && !strings.HasPrefix(*in.LLMURL, "https://") {
		return nil, fault.Invalid("INVALID_URL", "Enter an http(s) URL for the assistant.")
	}
	if app.settings == nil {
		app.settings = &settingsStore{}
	}
	err := app.settings.update(func(s *Settings) {
		set := func(dst *string, v *string) {
			if v != nil {
				*dst = strings.TrimSpace(*v)
			}
		}
		set(&s.WisprKey, in.WisprKey)
		// A key belongs to its endpoint: pointing the assistant elsewhere
		// without a new key drops the old one, so a public demo's key is never
		// sent to a URL a visitor typed.
		if in.LLMURL != nil && strings.TrimSpace(*in.LLMURL) != s.LLMURL && in.LLMKey == nil {
			s.LLMKey = ""
		}
		set(&s.LLMURL, in.LLMURL)
		set(&s.LLMKey, in.LLMKey)
		set(&s.LLMModel, in.LLMModel)
	})
	if err != nil {
		return nil, err
	}
	return app.DictationStatus(), nil
}
