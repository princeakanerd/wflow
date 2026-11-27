package httpapi

import (
	"net/http"

	"pehli-saans/backend/internal/ward"
)

func (a *api) mutate(operation string) endpoint {
	return func(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
		if err := actor.RequireWriter(); err != nil {
			return err
		}
		body, err := jsonBody(w, r)
		if err != nil {
			return err
		}
		result, err := a.app.Execute(r.Context(), actor, r.Header.Get("Idempotency-Key"), operation, r.PathValue("id"), body)
		if err != nil {
			return err
		}
		status := http.StatusOK
		if operation == "admit" || operation == "proposal" || operation == "shift-start" || operation == "handover-ack" {
			status = http.StatusCreated
		}
		jsonReply(w, status, result)
		return nil
	}
}

func (a *api) sync(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	if err := actor.RequireWriter(); err != nil {
		return err
	}
	body, err := jsonBody(w, r)
	if err != nil {
		return err
	}
	results, err := a.app.Sync(r.Context(), actor, body)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, map[string]any{"results": results})
	return nil
}
