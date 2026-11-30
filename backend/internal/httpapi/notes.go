package httpapi

import (
	"mime"
	"net/http"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

func (a *api) notes(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	data, err := a.app.Notes(r.Context(), r.PathValue("id"), r.URL.Query().Get("language"))
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func (a *api) addNote(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	body, err := jsonBody(w, r)
	if err != nil {
		return err
	}
	data, err := a.app.AddNote(r.Context(), actor, r.Header.Get("Idempotency-Key"), r.PathValue("id"), body)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusCreated, data)
	return nil
}

func (a *api) dictate(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	q := r.URL.Query()
	in := service.DictateInput{Language: q.Get("language"), Previous: q.Get("previous")}
	if in.Language == "" {
		in.Language = "hi-IN"
	}
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if _, ok := speech.AudioExtension(kind); !ok {
		return fault.New(415, "UNSUPPORTED_AUDIO", "Upload a supported audio format.")
	}
	payload, err := requestBody(w, r, 2_000_000)
	if err != nil {
		return err
	}
	data, err := a.app.Dictate(r.Context(), actor, payload, kind, in)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func (a *api) followUpTranslation(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	data, err := a.app.FollowUpTranslation(r.Context(), r.PathValue("id"), r.URL.Query().Get("language"))
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}
