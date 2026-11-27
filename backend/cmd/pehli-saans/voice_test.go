package main

import (
	"errors"
	"testing"
	"time"

	"pehli-saans/backend/internal/config"
)

func names(c config.Voice) (stt, tts []string) {
	s := buildVoice(c, nil, func(string) (string, error) { return "/usr/bin/espeak-ng", nil }).Status()
	for _, p := range s.Providers {
		if p.Capability == "stt" {
			stt = append(stt, p.Name)
		} else {
			tts = append(tts, p.Name)
		}
	}
	return
}

func TestBuildVoiceUsesOnlyConfiguredEngines(t *testing.T) {
	base := config.Voice{STT: []string{"whisper", "openai", "sarvam"}, TTS: []string{"piper", "espeak", "sarvam"},
		Timeout: time.Second}
	stt, tts := names(base)
	if len(stt) != 0 || len(tts) != 1 || tts[0] != "espeak" {
		t.Fatalf("unconfigured engines joined: %v %v", stt, tts)
	}
	full := base
	full.WhisperURL, full.OpenAIURL, full.PiperURL, full.SarvamKey = "http://w", "http://o", "http://p", "k"
	stt, tts = names(full)
	if len(stt) != 3 || stt[0] != "whisper" || stt[2] != "sarvam" || len(tts) != 3 || tts[0] != "piper" {
		t.Fatalf("unexpected order: %v %v", stt, tts)
	}
	off := base
	off.EspeakPath = "off"
	if _, tts := names(off); len(tts) != 0 {
		t.Fatalf("espeak should be disabled: %v", tts)
	}
	missing := buildVoice(base, nil, func(string) (string, error) { return "", errors.New("not found") })
	if len(missing.Status().Providers) != 0 {
		t.Fatal("espeak joined although it is not installed")
	}
}
