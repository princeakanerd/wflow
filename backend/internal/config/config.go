// Package config loads and validates the server configuration from the
// environment. It is the only package that reads environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"pehli-saans/backend/internal/ward"
)

// Credential maps a bearer token to a synthetic actor.
type Credential struct {
	Token string
	Actor ward.Actor
}

// Voice selects and configures the speech providers. Lists are ordered by
// preference; the first healthy provider serves a request.
type Voice struct {
	STT []string // provider names, e.g. whisper, openai, sarvam
	TTS []string // provider names, e.g. piper, espeak, sarvam

	SarvamKey string

	WhisperURL   string // whisper.cpp server base URL
	WhisperModel string // model label reported in diagnostics
	// WhisperPrompt is "none" or "vocabulary" (numbers-free keyword list).
	WhisperPrompt string

	OpenAIURL   string // OpenAI-compatible base URL, e.g. https://api.groq.com/openai/v1
	OpenAIKey   string
	OpenAIModel string

	PiperURL    string            // Piper HTTP server base URL
	PiperVoices map[string]string // locale -> Piper voice ID

	EspeakPath string // espeak-ng binary; empty auto-detects on PATH, "off" disables it
	// MacosSay is the macOS `say` binary for its Indian voices; empty
	// auto-detects it, "off" disables it.
	MacosSay string
	// MMSTTSURL is the opt-in Meta MMS voice server (tools/mms-tts) for
	// Punjabi, Assamese and Odia. CC-BY-NC: demonstrations only.
	MMSTTSURL string
	// MMSASRURL is the opt-in Meta MMS-1B recogniser (tools/mms-asr) for
	// Punjabi, Odia and Assamese. CC-BY-NC: demonstrations only.
	MMSASRURL string

	// IndicASRURL is an OpenAI-compatible IndicConformer server
	// (tools/indic-asr); IndicTTSURL a Piper-protocol Indic Parler-TTS
	// server (tools/indic-tts); TranslateURL an IndicTrans2 server
	// (tools/indic-mt). Each is optional.
	IndicASRURL, IndicTTSURL, TranslateURL string

	Timeout time.Duration
}

type Config struct {
	Host, Port         string
	DB                 string
	Origin             string
	LogLevel           slog.Level
	Credentials        []Credential
	RateLimitPerMinute int
	SweepInterval      time.Duration
	// ReceiptRetention keeps idempotency receipts this long; 0 keeps them.
	ReceiptRetention time.Duration
	Voice            Voice
	// WebDir is the built web app served at / (frontend/dist); empty
	// serves the API only.
	WebDir   string
	FollowUp FollowUp
	// OpenDemo serves the synthetic demonstration publicly without sign-in:
	// any host name, any network interface, every visitor acting as the demo
	// nurse. For a public demo link only; never with real data.
	OpenDemo bool
	HFRID    string
	// SettingsFile holds keys set from the app (System page); defaults sit
	// beside the database. WisprKey and the LLM settings seed it from the
	// environment.
	SettingsFile             string
	WisprKey, WisprURL       string
	LLMURL, LLMKey, LLMModel string
	LLMReasoning             string // reasoning_effort for hosted reasoning models (PEHLI_LLM_REASONING_EFFORT)
	ABDM                     ABDM
}

// ABDM configures the ABDM gateway as a Health Information Provider; it is
// on when ClientID is set.
type ABDM struct {
	Gateway, ClientID, ClientSecret, CMID, JWKSURL string
}

// FollowUp configures postpartum follow-up messaging [BFR-FUP].
type FollowUp struct {
	Channel         string // simulator (default), whatsapp (Meta Cloud API) or twilio-whatsapp
	Facility        string // name in greetings; defaults to the ward name
	EmergencyNumber string // in danger advice; 108 by default
	WhatsApp        WhatsApp
	// Calls is off, simulator (the default with the simulator channel) or
	// twilio [BFR-FUP-09].
	Calls  string
	Twilio Twilio
	// WhatsAppFrom is the Twilio WhatsApp sender for the twilio-whatsapp
	// channel; Twilio's sandbox number when empty [BFR-FUP-14].
	WhatsAppFrom string
}

// Twilio holds Twilio Programmable Voice settings for follow-up calls.
type Twilio struct {
	API, AccountSID, AuthToken, From string
	// PublicURL is the https base Twilio reaches this server on.
	PublicURL string
}

// WhatsApp holds WhatsApp Business Cloud API settings.
type WhatsApp struct {
	API, PhoneNumberID, Token, Template, AppSecret, VerifyToken string
	// ASHAUrgentTemplate and ASHARoutineTemplate are the approved templates
	// that tell an ASHA about a new task (docs/FOLLOW_UP.md).
	ASHAUrgentTemplate, ASHARoutineTemplate string
}

// Loopback reports whether the server binds only to the local machine.
func (c Config) Loopback() bool {
	return strings.EqualFold(c.Host, "localhost") || c.Host == "127.0.0.1" || c.Host == "::1"
}

// groqDefaults: one free Groq key (GROQ_API_KEY) sets up the assistant and
// server-side Whisper, unless the PEHLI_ variables name something else.
func groqDefaults(getenv func(string) string) func(string) string {
	key := strings.TrimSpace(getenv("GROQ_API_KEY"))
	if key == "" {
		return getenv
	}
	defaults := map[string]string{
		"PEHLI_LLM_URL": "https://api.groq.com/openai/v1/chat/completions", "PEHLI_LLM_MODEL": "openai/gpt-oss-120b",
		"PEHLI_LLM_REASONING_EFFORT": "low", "PEHLI_LLM_KEY": key,
		"PEHLI_OPENAI_STT_URL": "https://api.groq.com/openai/v1", "PEHLI_OPENAI_STT_KEY": key,
	}
	return func(name string) string {
		if v := getenv(name); strings.TrimSpace(v) != "" {
			return v
		}
		return defaults[name]
	}
}

func Load(getenv func(string) string) (Config, error) {
	getenv = groqDefaults(getenv)
	or := func(key, fallback string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return fallback
	}
	c := Config{
		Host: or("PEHLI_HOST", "127.0.0.1"),
		// PORT is what hosting platforms (Render, Railway, Cloud Run) set.
		Port:   or("PEHLI_PORT", or("PORT", "8787")),
		DB:     or("PEHLI_DB", "data/ward.sqlite"),
		Origin: getenv("PEHLI_ORIGIN"),
	}
	if n, err := strconv.Atoi(c.Port); err != nil || n < 0 || n > 65535 {
		return Config{}, errors.New("PEHLI_PORT must be an integer from 0 to 65535")
	}
	if err := c.LogLevel.UnmarshalText([]byte(or("PEHLI_LOG_LEVEL", "info"))); err != nil {
		return Config{}, errors.New("PEHLI_LOG_LEVEL must be debug, info, warn or error")
	}
	var err error
	if c.RateLimitPerMinute, err = intIn(or("PEHLI_RATE_LIMIT", "240"), 0, 100_000); err != nil {
		return Config{}, fmt.Errorf("PEHLI_RATE_LIMIT %w", err)
	}
	sweep, err := intIn(or("PEHLI_SWEEP_SECONDS", "5"), 1, 3600)
	if err != nil {
		return Config{}, fmt.Errorf("PEHLI_SWEEP_SECONDS %w", err)
	}
	c.SweepInterval = time.Duration(sweep) * time.Second
	days, err := intIn(or("PEHLI_RECEIPT_RETENTION_DAYS", "30"), 0, 3650)
	if err != nil {
		return Config{}, fmt.Errorf("PEHLI_RECEIPT_RETENTION_DAYS %w", err)
	}
	c.ReceiptRetention = time.Duration(days) * 24 * time.Hour
	if c.Credentials, err = credentials(getenv); err != nil {
		return Config{}, err
	}
	switch v := strings.ToLower(strings.TrimSpace(getenv("PEHLI_DEMO_OPEN"))); v {
	case "", "false", "0":
	case "true", "1":
		c.OpenDemo = true
	default:
		return Config{}, errors.New("PEHLI_DEMO_OPEN must be true or false")
	}
	if len(c.Credentials) == 0 && !c.OpenDemo && (!c.Loopback() || c.Origin != "") {
		return Config{}, errors.New("configure a bearer token for browser-origin requests or non-loopback binding (or PEHLI_DEMO_OPEN=true for a public synthetic demo)")
	}
	if c.Voice, err = voice(getenv, or, len(c.Credentials) > 0); err != nil {
		return Config{}, err
	}
	c.WebDir = strings.TrimSpace(getenv("PEHLI_WEB_DIR"))
	// The facility's ABDM Health Facility Registry ID, for ABDM exports.
	c.HFRID = strings.TrimSpace(getenv("PEHLI_HFR_ID"))
	c.SettingsFile = or("PEHLI_SETTINGS_FILE", filepath.Join(filepath.Dir(c.DB), "settings.json"))
	c.WisprKey, c.WisprURL = strings.TrimSpace(getenv("PEHLI_WISPR_API_KEY")), strings.TrimSpace(getenv("PEHLI_WISPR_URL"))
	c.LLMURL, c.LLMKey, c.LLMModel = strings.TrimSpace(getenv("PEHLI_LLM_URL")), getenv("PEHLI_LLM_KEY"), strings.TrimSpace(getenv("PEHLI_LLM_MODEL"))
	switch c.LLMReasoning = strings.ToLower(strings.TrimSpace(getenv("PEHLI_LLM_REASONING_EFFORT"))); c.LLMReasoning {
	case "", "low", "medium", "high":
	default:
		return Config{}, errors.New("PEHLI_LLM_REASONING_EFFORT must be low, medium or high")
	}
	c.ABDM = ABDM{Gateway: strings.TrimRight(or("PEHLI_ABDM_GATEWAY", "https://dev.abdm.gov.in/api/hiecm"), "/"),
		ClientID: strings.TrimSpace(getenv("PEHLI_ABDM_CLIENT_ID")), ClientSecret: getenv("PEHLI_ABDM_CLIENT_SECRET"),
		CMID: or("PEHLI_ABDM_CM_ID", "sbx"), JWKSURL: strings.TrimSpace(getenv("PEHLI_ABDM_JWKS_URL"))}
	if c.ABDM.JWKSURL == "" {
		c.ABDM.JWKSURL = c.ABDM.Gateway + "/gateway/v3/certs"
	}
	if c.ABDM.ClientID != "" {
		if c.ABDM.ClientSecret == "" || c.HFRID == "" {
			return Config{}, errors.New("ABDM needs PEHLI_ABDM_CLIENT_SECRET and PEHLI_HFR_ID (the HIP ID) with PEHLI_ABDM_CLIENT_ID")
		}
		if !strings.HasPrefix(c.ABDM.Gateway, "https://") || !strings.HasPrefix(c.ABDM.JWKSURL, "https://") {
			return Config{}, errors.New("PEHLI_ABDM_GATEWAY and PEHLI_ABDM_JWKS_URL must be https URLs")
		}
	}
	if c.FollowUp, err = followUp(getenv, or); err != nil {
		return Config{}, err
	}
	return c, nil
}

func followUp(getenv func(string) string, or func(string, string) string) (FollowUp, error) {
	f := FollowUp{Channel: or("PEHLI_FOLLOWUP_CHANNEL", "simulator"), Facility: strings.TrimSpace(getenv("PEHLI_FACILITY_NAME")),
		EmergencyNumber: or("PEHLI_EMERGENCY_NUMBER", "108"),
		WhatsApp: WhatsApp{API: or("PEHLI_WHATSAPP_API", "https://graph.facebook.com/v27.0"),
			PhoneNumberID: getenv("PEHLI_WHATSAPP_PHONE_ID"), Token: getenv("PEHLI_WHATSAPP_TOKEN"),
			Template: getenv("PEHLI_WHATSAPP_TEMPLATE"), AppSecret: getenv("PEHLI_WHATSAPP_APP_SECRET"),
			VerifyToken:        getenv("PEHLI_WHATSAPP_VERIFY_TOKEN"),
			ASHAUrgentTemplate: getenv("PEHLI_WHATSAPP_ASHA_URGENT_TEMPLATE"), ASHARoutineTemplate: getenv("PEHLI_WHATSAPP_ASHA_ROUTINE_TEMPLATE")}}
	callDefault := "off"
	if f.Channel == "simulator" {
		callDefault = "simulator"
	}
	f.Calls = or("PEHLI_CALL_CHANNEL", callDefault)
	f.Twilio = Twilio{API: or("PEHLI_TWILIO_API", "https://api.twilio.com"), AccountSID: getenv("PEHLI_TWILIO_ACCOUNT_SID"),
		AuthToken: getenv("PEHLI_TWILIO_AUTH_TOKEN"), From: getenv("PEHLI_TWILIO_FROM"),
		PublicURL: strings.TrimRight(strings.TrimSpace(getenv("PEHLI_PUBLIC_URL")), "/")}
	f.WhatsAppFrom = strings.TrimPrefix(strings.TrimSpace(getenv("PEHLI_TWILIO_WHATSAPP_FROM")), "whatsapp:")
	switch f.Calls {
	case "off", "simulator":
	case "twilio":
		t := f.Twilio
		if t.AccountSID == "" || t.AuthToken == "" || t.From == "" || t.PublicURL == "" {
			return FollowUp{}, errors.New("the twilio call channel needs PEHLI_TWILIO_ACCOUNT_SID, _AUTH_TOKEN, _FROM and PEHLI_PUBLIC_URL")
		}
		if !strings.HasPrefix(t.PublicURL, "https://") || !strings.HasPrefix(t.API, "https://") {
			return FollowUp{}, errors.New("PEHLI_PUBLIC_URL and PEHLI_TWILIO_API must be https URLs")
		}
		if len(t.From) < 8 || t.From[0] != '+' || strings.Trim(t.From[1:], "0123456789") != "" {
			return FollowUp{}, errors.New("PEHLI_TWILIO_FROM must be an E.164 number such as +918012345678")
		}
	default:
		return FollowUp{}, errors.New("PEHLI_CALL_CHANNEL must be off, simulator or twilio")
	}
	for _, r := range f.EmergencyNumber {
		if r < '0' || r > '9' {
			return FollowUp{}, errors.New("PEHLI_EMERGENCY_NUMBER must be digits, e.g. 108")
		}
	}
	switch f.Channel {
	case "simulator":
	case "whatsapp":
		w := f.WhatsApp
		if w.PhoneNumberID == "" || w.Token == "" || w.AppSecret == "" || w.VerifyToken == "" {
			return FollowUp{}, errors.New("the whatsapp follow-up channel needs PEHLI_WHATSAPP_PHONE_ID, _TOKEN, _APP_SECRET and _VERIFY_TOKEN")
		}
		if !strings.HasPrefix(w.API, "https://") {
			return FollowUp{}, errors.New("PEHLI_WHATSAPP_API must be an https URL")
		}
	case "twilio-whatsapp":
		t := f.Twilio
		if t.AccountSID == "" || t.AuthToken == "" || t.PublicURL == "" {
			return FollowUp{}, errors.New("the twilio-whatsapp follow-up channel needs PEHLI_TWILIO_ACCOUNT_SID, _AUTH_TOKEN and PEHLI_PUBLIC_URL")
		}
		if !strings.HasPrefix(t.PublicURL, "https://") || !strings.HasPrefix(t.API, "https://") {
			return FollowUp{}, errors.New("PEHLI_PUBLIC_URL and PEHLI_TWILIO_API must be https URLs")
		}
		if f.WhatsAppFrom != "" && (!strings.HasPrefix(f.WhatsAppFrom, "+") || len(f.WhatsAppFrom) < 8) {
			return FollowUp{}, errors.New("PEHLI_TWILIO_WHATSAPP_FROM must be an E.164 number such as +14155238886")
		}
	default:
		return FollowUp{}, errors.New("PEHLI_FOLLOWUP_CHANNEL must be simulator, whatsapp or twilio-whatsapp")
	}
	return f, nil
}

func intIn(text string, lo, hi int) (int, error) {
	n, err := strconv.Atoi(text)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("must be an integer from %d to %d", lo, hi)
	}
	return n, nil
}

func credentials(getenv func(string) string) ([]Credential, error) {
	list := []Credential{}
	seen := map[string]bool{}
	specs := []struct{ key, id, initials, role string }{
		{"PEHLI_API_TOKEN", "demo-nurse", "DN", "nurse"},
		{"PEHLI_REVIEWER_TOKEN", "demo-reviewer", "DR", "reviewer"},
		{"PEHLI_OBSERVER_TOKEN", "demo-observer", "DO", "observer"},
	}
	for _, spec := range specs {
		token := getenv(spec.key)
		if token == "" {
			continue
		}
		if len(token) < 24 || seen[token] || strings.ContainsAny(token, " \t\r\n") {
			return nil, errors.New("configure distinct bearer tokens of at least 24 characters with no whitespace")
		}
		list = append(list, Credential{Token: token,
			Actor: ward.Actor{ID: spec.id, Initials: spec.initials, Role: spec.role}})
		seen[token] = true
	}
	return list, nil
}

var knownSTT = map[string]bool{"indic": true, "mms": true, "whisper": true, "openai": true, "sarvam": true}
var knownTTS = map[string]bool{"piper": true, "indic": true, "espeak": true, "sarvam": true, "macos": true, "mms": true}

func providerList(text string, known map[string]bool, variable string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, name := range strings.Split(text, ",") {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		if !known[name] || seen[name] {
			return nil, fmt.Errorf("%s contains an unknown or repeated provider %q", variable, name)
		}
		seen[name] = true
		out = append(out, name)
	}
	return out, nil
}

func voice(getenv func(string) string, or func(string, string) string, authenticated bool) (Voice, error) {
	v := Voice{
		WhisperURL:    strings.TrimRight(getenv("PEHLI_WHISPER_URL"), "/"),
		WhisperModel:  or("PEHLI_WHISPER_MODEL", "ggml-large-v3-turbo-q5_0"),
		WhisperPrompt: or("PEHLI_WHISPER_PROMPT", "none"),
		OpenAIURL:     strings.TrimRight(getenv("PEHLI_OPENAI_STT_URL"), "/"),
		OpenAIKey:     getenv("PEHLI_OPENAI_STT_KEY"),
		OpenAIModel:   or("PEHLI_OPENAI_STT_MODEL", "whisper-large-v3-turbo"),
		PiperURL:      strings.TrimRight(getenv("PEHLI_PIPER_URL"), "/"),
		EspeakPath:    getenv("PEHLI_ESPEAK_PATH"),
		MacosSay:      getenv("PEHLI_MACOS_SAY"),
		MMSTTSURL:     strings.TrimRight(getenv("PEHLI_MMS_TTS_URL"), "/"),
		IndicASRURL:   strings.TrimRight(getenv("PEHLI_INDIC_ASR_URL"), "/"),
		MMSASRURL:     strings.TrimRight(getenv("PEHLI_MMS_ASR_URL"), "/"),
		IndicTTSURL:   strings.TrimRight(getenv("PEHLI_INDIC_TTS_URL"), "/"),
		TranslateURL:  strings.TrimRight(getenv("PEHLI_TRANSLATE_URL"), "/"),
	}
	// A cloud key is only honoured behind authentication so an open loopback
	// demo cannot spend a paid quota on behalf of anyone who reaches it.
	if authenticated {
		v.SarvamKey = getenv("SARVAM_API_KEY")
	}
	seconds, err := intIn(or("PEHLI_VOICE_TIMEOUT_SECONDS", "20"), 1, 120)
	if err != nil {
		return Voice{}, fmt.Errorf("PEHLI_VOICE_TIMEOUT_SECONDS %w", err)
	}
	v.Timeout = time.Duration(seconds) * time.Second
	if v.WhisperPrompt != "none" && v.WhisperPrompt != "vocabulary" {
		return Voice{}, errors.New("PEHLI_WHISPER_PROMPT must be none or vocabulary")
	}
	if v.PiperVoices, err = voiceMap(getenv("PEHLI_PIPER_VOICES")); err != nil {
		return Voice{}, err
	}
	if v.STT, err = providerList(or("PEHLI_STT_PROVIDERS", "indic,mms,whisper,openai,sarvam"), knownSTT, "PEHLI_STT_PROVIDERS"); err != nil {
		return Voice{}, err
	}
	if v.TTS, err = providerList(or("PEHLI_TTS_PROVIDERS", "sarvam,indic,macos,piper,mms,espeak"), knownTTS, "PEHLI_TTS_PROVIDERS"); err != nil {
		return Voice{}, err
	}
	for _, url := range []struct{ name, value string }{
		{"PEHLI_WHISPER_URL", v.WhisperURL}, {"PEHLI_OPENAI_STT_URL", v.OpenAIURL}, {"PEHLI_PIPER_URL", v.PiperURL},
		{"PEHLI_INDIC_ASR_URL", v.IndicASRURL}, {"PEHLI_INDIC_TTS_URL", v.IndicTTSURL}, {"PEHLI_TRANSLATE_URL", v.TranslateURL},
	} {
		if url.value != "" && !strings.HasPrefix(url.value, "http://") && !strings.HasPrefix(url.value, "https://") {
			return Voice{}, fmt.Errorf("%s must be an http(s) URL", url.name)
		}
	}
	return v, nil
}

// voiceMap parses "hi-IN=hi_IN-pratham-medium,en-IN=en_US-lessac-medium".
func voiceMap(text string) (map[string]string, error) {
	out := map[string]string{}
	for _, pair := range strings.Split(text, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		locale, voice, ok := strings.Cut(pair, "=")
		locale, voice = strings.TrimSpace(locale), strings.TrimSpace(voice)
		if !ok || locale == "" || voice == "" || strings.ContainsAny(voice, "/\\ ") {
			return nil, fmt.Errorf("PEHLI_PIPER_VOICES must look like hi-IN=hi_IN-pratham-medium")
		}
		out[locale] = voice
	}
	return out, nil
}
