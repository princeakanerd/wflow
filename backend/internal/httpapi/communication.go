package httpapi

import (
	"mime"
	"net/http"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

func (a *api) counselling(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	language := r.URL.Query().Get("language")
	if language == "" {
		language = "hi-IN"
	}
	data, err := a.app.Counselling(language)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func (a *api) counsel(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	body, err := jsonBody(w, r)
	if err != nil {
		return err
	}
	in, err := input.Decode[service.CounselInput](body)
	if err != nil {
		return err
	}
	data, err := a.app.Counsel(r.Context(), actor, r.Header.Get("Idempotency-Key"), r.PathValue("id"), body, in)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func (a *api) phrasebook(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	q := r.URL.Query()
	data, err := a.app.Phrasebook(or(q.Get("from"), "hi-IN"), or(q.Get("to"), "hi-IN"))
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func (a *api) answer(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	body, err := jsonBody(w, r)
	if err != nil {
		return err
	}
	in, err := input.Decode[service.AnswerInput](body)
	if err != nil {
		return err
	}
	if !input.Label(in.Text, 300) {
		return fault.Invalid("INVALID_TEXT", "Enter the reply, at most 300 characters.")
	}
	answer, _ := service.Answer(in.Text, in.Language)
	jsonReply(w, http.StatusOK, map[string]any{"answer": answer, "heard": in.Text, "language": in.Language})
	return nil
}

func (a *api) voiceAnswer(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	language := or(r.URL.Query().Get("language"), "hi-IN")
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if _, ok := speech.AudioExtension(kind); !ok {
		return fault.New(415, "UNSUPPORTED_AUDIO", "Upload a supported audio format.")
	}
	payload, err := requestBody(w, r, 2_000_000)
	if err != nil {
		return err
	}
	data, err := a.app.AnswerAudio(r.Context(), actor, payload, kind, language)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func (a *api) referral(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	data, err := a.app.Referral(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func or(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
