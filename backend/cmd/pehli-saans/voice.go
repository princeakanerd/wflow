package main

import (
	"os/exec"

	"pehli-saans/backend/internal/config"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/speech/chain"
	"pehli-saans/backend/internal/speech/espeak"
	"pehli-saans/backend/internal/speech/piper"
	"pehli-saans/backend/internal/speech/sarvam"
	"pehli-saans/backend/internal/speech/whisper"
	"pehli-saans/backend/internal/telemetry"
)

// buildVoice assembles the configured engines in preference order. An engine
// joins the chain only when it is actually configured.
func buildVoice(cfg config.Voice, metrics *telemetry.Registry, lookPath func(string) (string, error)) *chain.Chain {
	var stt []speech.Transcriber
	for _, name := range cfg.STT {
		switch {
		case name == "whisper" && cfg.WhisperURL != "":
			stt = append(stt, whisper.NewCPP(cfg.WhisperURL, cfg.WhisperModel, cfg.Timeout).WithPrompt(cfg.WhisperPrompt))
		case name == "openai" && cfg.OpenAIURL != "":
			stt = append(stt, whisper.NewOpenAI(cfg.OpenAIURL, cfg.OpenAIModel, cfg.OpenAIKey, cfg.Timeout).WithPrompt(cfg.WhisperPrompt))
		case name == "sarvam" && cfg.SarvamKey != "":
			stt = append(stt, sarvam.New(cfg.SarvamKey).STT())
		}
	}
	var tts []speech.Synthesizer
	for _, name := range cfg.TTS {
		switch name {
		case "piper":
			if cfg.PiperURL != "" {
				tts = append(tts, piper.New(cfg.PiperURL, cfg.PiperVoices, cfg.Timeout))
			}
		case "espeak":
			path := cfg.EspeakPath
			if path == "" {
				path, _ = lookPath("espeak-ng")
			}
			if path != "" && path != "off" {
				tts = append(tts, espeak.New(path, cfg.Timeout))
			}
		case "sarvam":
			if cfg.SarvamKey != "" {
				tts = append(tts, sarvam.New(cfg.SarvamKey).TTS())
			}
		}
	}
	return chain.New(stt, tts, metrics, nil)
}

var defaultLookPath = exec.LookPath
