package httpapi

import (
	"net/http"

	"pehli-saans/backend/internal/earcon"
	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/ward"
)

func (a *api) startNarration(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	body, err := jsonBody(w, r)
	if err != nil {
		return err
	}
	in, err := input.Decode[service.NarrationInput](body)
	if err != nil {
		return err
	}
	if in.Language == "" {
		in.Language = "hi-IN"
	}
	v, err := a.app.StartNarration(r.Context(), actor, in.View, in.Bed, in.Language)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusCreated, v)
	return nil
}

func (a *api) moveNarration(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	v, err := a.app.MoveNarration(actor, r.PathValue("id"), r.PathValue("action"))
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, v)
	return nil
}

func (a *api) earcon(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	wav, ok := earcon.WAV(r.PathValue("name"))
	if !ok {
		return fault.New(404, "EARCON_NOT_FOUND", "Unknown earcon.")
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, err := w.Write(wav)
	return err
}
