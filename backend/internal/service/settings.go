package service

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Settings the ward can change from the app (System page) rather than the
// server's environment [BFR-OPS-02]: service keys for dictation and the
// follow-up assistant. They live in a JSON file beside the database,
// readable only by the server's user, never in the ward state or its
// backups, and no API ever returns a key, only whether one is set.
type Settings struct {
	WisprKey string `json:"wisprKey,omitempty"`
	// LLMURL is an OpenAI-compatible chat endpoint (a local llama.cpp
	// server, or a hosted one) for the follow-up assistant; LLMKey its key.
	LLMURL   string `json:"llmUrl,omitempty"`
	LLMKey   string `json:"llmKey,omitempty"`
	LLMModel string `json:"llmModel,omitempty"`
}

type settingsStore struct {
	mu   sync.Mutex
	path string
	s    Settings
}

func loadSettings(path string) (*settingsStore, error) {
	st := &settingsStore{path: path}
	if path == "" {
		return st, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &st.s); err != nil {
		return nil, errors.New("settings file is not valid JSON: " + path)
	}
	return st, nil
}

func (st *settingsStore) get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.s
}

func (st *settingsStore) update(apply func(*Settings)) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	next := st.s
	apply(&next)
	if st.path != "" {
		raw, err := json.MarshalIndent(next, "", "  ")
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(st.path), 0o700); err != nil {
			return err
		}
		tmp := st.path + ".tmp"
		if err := os.WriteFile(tmp, raw, 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, st.path); err != nil {
			return err
		}
	}
	st.s = next
	return nil
}

// WithSettings loads app-editable settings from path ("" keeps them in
// memory only). Values from the environment (defaults) apply when a
// setting is empty.
func (app *Service) WithSettings(path string, defaults Settings) (*Service, error) {
	st, err := loadSettings(path)
	if err != nil {
		return nil, err
	}
	st.s = merge(st.s, defaults)
	app.settings = st
	return app, nil
}

func merge(s, d Settings) Settings {
	pick := func(a, b string) string {
		if strings.TrimSpace(a) != "" {
			return a
		}
		return b
	}
	return Settings{WisprKey: pick(s.WisprKey, d.WisprKey), LLMURL: pick(s.LLMURL, d.LLMURL),
		LLMKey: pick(s.LLMKey, d.LLMKey), LLMModel: pick(s.LLMModel, d.LLMModel)}
}

func (app *Service) currentSettings() Settings {
	if app.settings == nil {
		return Settings{}
	}
	return app.settings.get()
}

// WithLLMReasoning sets the reasoning effort sent to a hosted reasoning model.
func (app *Service) WithLLMReasoning(effort string) *Service {
	app.llmReasoning = effort
	return app
}

// WithWisprURL overrides the Wispr Flow API endpoint (tests, proxies).
func (app *Service) WithWisprURL(url string) *Service {
	app.wisprURL = url
	return app
}
