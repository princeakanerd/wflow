package main

import (
	"os/exec"
	"runtime"

	"pehli-saans/backend/internal/config"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/speech/chain"
	"pehli-saans/backend/internal/speech/espeak"
	"pehli-saans/backend/internal/speech/macos"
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
		case name == "indic" && cfg.IndicASRURL != "":
			stt = append(stt, whisper.NewOpenAI(cfg.IndicASRURL, "indic-conformer-600m-multilingual", "", cfg.Timeout).
				WithIdentity("indic", indicLocales))
		case name == "mms" && cfg.MMSASRURL != "":
			stt = append(stt, whisper.NewOpenAI(cfg.MMSASRURL, "mms-1b-all", "", cfg.Timeout).
				WithIdentity("mms (non-commercial)", []string{"pa-IN", "or-IN", "as-IN"}))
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
		case "indic":
			if cfg.IndicTTSURL != "" {
				voices := map[string]string{}
				for _, l := range indicLocales {
					voices[l] = l // the Indic Parler-TTS server names its voices by locale
				}
				tts = append(tts, piper.New(cfg.IndicTTSURL, voices, cfg.Timeout).WithName("indic"))
			}
		case "espeak":
			path := cfg.EspeakPath
			if path == "" {
				path, _ = lookPath("espeak-ng")
			}
			if path != "" && path != "off" {
				tts = append(tts, espeak.New(path, cfg.Timeout))
			}
		case "mms":
			if cfg.MMSTTSURL != "" {
				voices := map[string]string{"pa-IN": "mms-tts-pan", "as-IN": "mms-tts-asm", "or-IN": "mms-tts-ory"}
				tts = append(tts, piper.New(cfg.MMSTTSURL, voices, cfg.Timeout).WithName("mms (non-commercial)"))
			}
		case "macos":
			path := cfg.MacosSay
			if path == "" && runtime.GOOS == "darwin" {
				path, _ = lookPath("say")
			}
			if path != "" && path != "off" {
				if e := macos.New(path, cfg.Timeout, macos.Installed(path)); len(e.Locales()) > 0 {
					tts = append(tts, e)
				}
			}
		case "sarvam":
			if cfg.SarvamKey != "" {
				tts = append(tts, sarvam.New(cfg.SarvamKey).TTS())
			}
		}
	}
	return chain.New(stt, tts, metrics, nil)
}

// indicLocales are served by the AI4Bharat engines when configured.
var indicLocales = []string{"hi-IN", "bn-IN", "mr-IN", "ta-IN", "te-IN", "gu-IN", "kn-IN", "ml-IN", "pa-IN", "or-IN", "as-IN", "ur-IN", "ne-IN", "sd-IN"}

var defaultLookPath = exec.LookPath
