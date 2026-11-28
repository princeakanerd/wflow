package httpapi

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/fhir"
	"pehli-saans/backend/internal/messaging"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

func (a *api) fhirExport(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	bundle, err := a.app.FHIR(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", fhir.MediaType+"; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="labour-record-`+r.PathValue("id")+`.fhir.json"`)
	w.WriteHeader(http.StatusOK)
	return json.NewEncoder(w).Encode(bundle)
}

func (a *api) enrollFollowUp(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	body, err := jsonBody(w, r)
	if err != nil {
		return err
	}
	data, err := a.app.EnrollFollowUp(r.Context(), actor, r.Header.Get("Idempotency-Key"), r.PathValue("id"), body)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusCreated, data)
	return nil
}

func (a *api) followUpReply(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	body, err := jsonBody(w, r)
	if err != nil {
		return err
	}
	data, err := a.app.FollowUpReply(r.Context(), actor, r.Header.Get("Idempotency-Key"), r.PathValue("id"), body)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func (a *api) followUpVoiceReply(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if _, ok := speech.AudioExtension(kind); !ok {
		return fault.New(415, "UNSUPPORTED_AUDIO", "Upload a supported audio format.")
	}
	audio, err := requestBody(w, r, 2_000_000)
	if err != nil {
		return err
	}
	data, err := a.app.FollowUpVoiceReply(r.Context(), actor, r.PathValue("id"), audio, kind)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

// whatsAppVerify answers Meta's webhook subscription challenge.
func (a *api) whatsAppVerify(w http.ResponseWriter, r *http.Request) {
	_, token := a.app.WhatsAppWebhookConfigured()
	q := r.URL.Query()
	if token == "" || q.Get("hub.mode") != "subscribe" || q.Get("hub.verify_token") != token {
		a.respondError(w, fault.New(403, "WEBHOOK_VERIFY_FAILED", "Webhook verification failed."))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, q.Get("hub.challenge"))
}

// whatsAppWebhook receives replies and delivery receipts. It is public, so
// the body must carry Meta's HMAC signature.
func (a *api) whatsAppWebhook(w http.ResponseWriter, r *http.Request) {
	secret, _ := a.app.WhatsAppWebhookConfigured()
	if secret == "" {
		a.respondError(w, fault.New(404, "WEBHOOK_DISABLED", "WhatsApp is not configured."))
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		a.respondError(w, fault.New(413, "BODY_TOO_LARGE", "Webhook body too large."))
		return
	}
	if !messaging.VerifySignature(secret, body, r.Header.Get("X-Hub-Signature-256")) {
		a.respondError(w, fault.New(401, "INVALID_SIGNATURE", "Webhook signature does not match."))
		return
	}
	counts, err := a.app.WhatsAppWebhook(r.Context(), body)
	if err != nil {
		a.respondError(w, err)
		return
	}
	jsonReply(w, http.StatusOK, counts)
}
