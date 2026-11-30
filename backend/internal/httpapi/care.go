package httpapi

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/fhir"
	"pehli-saans/backend/internal/messaging"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

func (a *api) fhirExport(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	profile := r.URL.Query().Get("profile")
	if profile != "" && profile != "abdm" {
		return fault.Invalid("INVALID_OPTION", "profile must be abdm, or omitted for plain FHIR R4.")
	}
	bundle, err := a.app.FHIR(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	name := "labour-record-"
	if profile == "abdm" {
		bundle, name = a.app.ProfileForABDM(bundle), "discharge-summary-"
	}
	w.Header().Set("Content-Type", fhir.MediaType+"; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+r.PathValue("id")+`.fhir.json"`)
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

// twilioWhatsAppForm reads and verifies a Twilio WhatsApp webhook.
func (a *api) twilioWhatsAppForm(w http.ResponseWriter, r *http.Request) (url.Values, bool) {
	token, base := a.app.TwilioWhatsAppConfigured()
	if token == "" {
		a.respondError(w, fault.New(404, "WEBHOOK_DISABLED", "Twilio WhatsApp is not configured."))
		return nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		a.respondError(w, fault.New(400, "INVALID_WEBHOOK", "Unreadable form body."))
		return nil, false
	}
	full := strings.TrimRight(base, "/") + r.URL.RequestURI()
	if !messaging.VerifyTwilioSignature(token, full, r.PostForm, r.Header.Get("X-Twilio-Signature")) {
		a.respondError(w, fault.New(401, "INVALID_SIGNATURE", "Webhook signature does not match."))
		return nil, false
	}
	return r.PostForm, true
}

// twilioWhatsApp receives a mother's WhatsApp message through Twilio
// [BFR-FUP-14]. The reply goes back in this response as TwiML, because
// Twilio's trial and unregistered numbers refuse free text through the API
// (error 21654). Twilio waits 15 s, so the assistant gets 12 s; if it is
// slower the response is empty and its reply leaves through the outbox
// (or with her next message). A retry is a no-op: each message is applied
// once by its ID. ?sync=1 (tests) always waits.
func (a *api) twilioWhatsApp(w http.ResponseWriter, r *http.Request) {
	form, ok := a.twilioWhatsAppForm(w, r)
	if !ok {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Minute)
		defer cancel()
		if _, err := a.app.TwilioWhatsAppWebhook(ctx, form); err != nil {
			slog.Warn("twilio whatsapp webhook", "error", err.Error())
		}
	}()
	wait := 12 * time.Second
	if r.URL.Query().Get("sync") == "1" {
		wait = time.Minute
	}
	var texts []string
	select {
	case <-done:
		var err error
		if texts, err = a.app.TwilioWhatsAppReplies(r.Context(), form); err != nil {
			slog.Warn("twilio whatsapp reply", "error", err.Error())
		}
	case <-time.After(wait):
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><Response>`)
	for _, t := range texts {
		b.WriteString("<Message>")
		_ = xml.EscapeText(&b, []byte(t))
		b.WriteString("</Message>")
	}
	b.WriteString("</Response>")
	twiml(w, []byte(b.String()))
}

// twilioWhatsAppStatus records a delivery receipt from Twilio.
func (a *api) twilioWhatsAppStatus(w http.ResponseWriter, r *http.Request) {
	form, ok := a.twilioWhatsAppForm(w, r)
	if !ok {
		return
	}
	counts, err := a.app.TwilioWhatsAppStatus(r.Context(), form)
	if err != nil {
		a.respondError(w, err)
		return
	}
	jsonReply(w, http.StatusOK, counts)
}

// callForm reads and verifies a Twilio webhook. The signed URL is the
// public base plus the path and query exactly as requested.
func (a *api) callForm(w http.ResponseWriter, r *http.Request) (url.Values, bool) {
	token, base := a.app.VoiceWebhookConfigured()
	if token == "" {
		a.respondError(w, fault.New(404, "WEBHOOK_DISABLED", "Voice calls are not configured."))
		return nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		a.respondError(w, fault.New(400, "INVALID_WEBHOOK", "Unreadable form body."))
		return nil, false
	}
	full := strings.TrimRight(base, "/") + r.URL.RequestURI()
	if !messaging.VerifyTwilioSignature(token, full, r.PostForm, r.Header.Get("X-Twilio-Signature")) {
		a.respondError(w, fault.New(401, "INVALID_SIGNATURE", "Webhook signature does not match."))
		return nil, false
	}
	return r.PostForm, true
}

func twiml(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// callAnswer returns the call script once the mother picks up.
func (a *api) callAnswer(w http.ResponseWriter, r *http.Request) {
	form, ok := a.callForm(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	body, err := a.app.CallAnswered(r.Context(), q.Get("f"), q.Get("m"), form.Get("CallSid"))
	if err != nil {
		a.respondError(w, err)
		return
	}
	twiml(w, body)
}

// callGather applies a key press or spoken answer and says what is next.
func (a *api) callGather(w http.ResponseWriter, r *http.Request) {
	form, ok := a.callForm(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	attempt, _ := strconv.Atoi(q.Get("n"))
	seq, _ := strconv.Atoi(q.Get("s"))
	body, err := a.app.CallGathered(r.Context(), q.Get("f"), q.Get("c"), q.Get("q"), attempt, seq,
		form.Get("CallSid"), form.Get("Digits"), form.Get("SpeechResult"))
	if err != nil {
		a.respondError(w, err)
		return
	}
	twiml(w, body)
}

// callStatus records a call's final status.
func (a *api) callStatus(w http.ResponseWriter, r *http.Request) {
	form, ok := a.callForm(w, r)
	if !ok {
		return
	}
	if err := a.app.CallStatus(r.Context(), form.Get("CallSid"), form.Get("CallStatus")); err != nil {
		a.respondError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// callAudio serves a prompt spoken by the server's own engine. Its ID is
// unguessable and expires in minutes.
func (a *api) callAudio(w http.ResponseWriter, r *http.Request) {
	audio, err := a.app.CallAudio(r.Context(), r.PathValue("id"))
	if err != nil {
		a.respondError(w, err)
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(audio)
}

// abdmCallback verifies and applies one gateway callback. It answers 202
// at once; the sweeper makes the calls that follow.
func (a *api) abdmCallback(apply func(ctx context.Context, requestID string, body []byte) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := a.app.VerifyABDMCallback(r.Context(), r.Header.Get("Authorization")); err != nil {
			a.respondError(w, err)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			a.respondError(w, fault.New(413, "BODY_TOO_LARGE", "Callback body too large."))
			return
		}
		if err := apply(r.Context(), r.Header.Get("REQUEST-ID"), body); err != nil {
			a.respondError(w, err)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}
}

func (a *api) linkCareContext(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	data, err := a.app.LinkCareContext(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusAccepted, data)
	return nil
}

// callLanguageAnswer applies the language question at the start of a call.
func (a *api) callLanguageAnswer(w http.ResponseWriter, r *http.Request) {
	form, ok := a.callForm(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	body, err := a.app.CallLanguage(r.Context(), q.Get("f"), q.Get("m"), q.Get("step"), form.Get("CallSid"), form.Get("Digits"))
	if err != nil {
		a.respondError(w, err)
		return
	}
	twiml(w, body)
}

func (a *api) setFollowUpLanguage(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	body, err := jsonBody(w, r)
	if err != nil {
		return err
	}
	data, err := a.app.SetFollowUpLanguage(r.Context(), actor, r.PathValue("id"), body)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}
