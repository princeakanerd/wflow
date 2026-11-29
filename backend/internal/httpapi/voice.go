package httpapi

import (
	"encoding/json"
	"mime"
	"net/http"
	"strconv"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

func (a *api) transcribe(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	if err := actor.RequireWriter(); err != nil {
		return err
	}
	locale := r.URL.Query().Get("language")
	if locale == "" {
		locale = "hi-IN"
	}
	if !speech.ValidLanguage(locale) {
		return fault.Invalid("INVALID_OPTION", "Language is unsupported.")
	}
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if _, ok := speech.AudioExtension(kind); !ok {
		return fault.New(415, "UNSUPPORTED_AUDIO", "Upload a supported audio format.")
	}
	payload, err := requestBody(w, r, 2_000_000)
	if err != nil {
		return err
	}
	result, err := a.app.Transcribe(r.Context(), actor, payload, kind, locale, r.URL.Query().Get("retain") == "true")
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, result)
	return nil
}

func (a *api) speak(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	body, err := jsonBody(w, r)
	if err != nil {
		return err
	}
	in, err := input.Decode[service.SpeakInput](body)
	if err != nil {
		return err
	}
	audio, err := a.app.Speak(r.Context(), actor, in)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "audio/wav")
	_, err = w.Write(audio)
	return err
}

func (a *api) interpretVoice(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	body, err := jsonBody(w, r)
	if err != nil {
		return err
	}
	data, err := a.app.Interpret(r.Context(), actor, r.Header.Get("Idempotency-Key"), body)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func (a *api) audio(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	kind, data, err := a.app.Clip(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", kind)
	_, err = w.Write(data)
	return err
}

func (a *api) languages(w http.ResponseWriter, _ *http.Request, _ ward.Actor) error {
	jsonReply(w, http.StatusOK, a.app.Languages())
	return nil
}

func (a *api) voiceProviders(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	jsonReply(w, http.StatusOK, a.app.VoiceProviders(r.Context()))
	return nil
}

// voiceCommand accepts raw audio and query options:
// language, sessionId, retain, capturedAt (UTC ISO) and bedAssignments (JSON
// object of bed number to assignment ID captured when recording began).
func (a *api) voiceCommand(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	q := r.URL.Query()
	in := service.VoiceCommandInput{Language: q.Get("language"), SessionID: q.Get("sessionId"), Retain: q.Get("retain") == "true"}
	if in.Language == "" {
		in.Language = "hi-IN"
	}
	if !speech.ValidLanguage(in.Language) {
		return fault.Invalid("INVALID_OPTION", "Language is unsupported.")
	}
	if text := q.Get("capturedAt"); text != "" {
		var at ward.Instant
		if err := json.Unmarshal([]byte(strconv.Quote(text)), &at); err != nil {
			return fault.Invalid("INVALID_TIME", "capturedAt must be an ISO UTC time.")
		}
		in.CapturedAt = &at
	}
	if text := q.Get("bedAssignments"); text != "" {
		if err := json.Unmarshal([]byte(text), &in.BedAssignments); err != nil {
			return fault.Invalid("INVALID_FIELDS", "bedAssignments must map bed numbers to assignment IDs.")
		}
	}
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if _, ok := speech.AudioExtension(kind); !ok {
		return fault.New(415, "UNSUPPORTED_AUDIO", "Upload a supported audio format.")
	}
	payload, err := requestBody(w, r, 2_000_000)
	if err != nil {
		return err
	}
	data, err := a.app.VoiceCommand(r.Context(), actor, r.Header.Get("Idempotency-Key"), payload, kind, in)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

// dictateClip transcribes a push-to-talk clip with Wispr Flow (or the local
// recogniser) for the command box.
func (a *api) dictateClip(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	locale := r.URL.Query().Get("language")
	if !speech.ValidLanguage(locale) {
		return fault.Invalid("INVALID_OPTION", "Language is unsupported.")
	}
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "audio/wav" && kind != "audio/x-wav" {
		return fault.New(415, "UNSUPPORTED_AUDIO", "Send 16 kHz WAV audio.")
	}
	payload, err := requestBody(w, r, 4_000_000)
	if err != nil {
		return err
	}
	res, err := a.app.DictateClip(r.Context(), actor, payload, locale)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, res)
	return nil
}

func (a *api) updateSettings(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	body, err := jsonBody(w, r)
	if err != nil {
		return err
	}
	in, err := input.Decode[service.SettingsInput](body)
	if err != nil {
		return err
	}
	data, err := a.app.UpdateSettings(actor, in)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}
