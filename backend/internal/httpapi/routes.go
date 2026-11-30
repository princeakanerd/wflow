package httpapi

import (
	"context"
	"net/http"

	"pehli-saans/backend/internal/fhir"
	"pehli-saans/backend/internal/openapi"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// ContractVersion is the version of the documented API contract. It moves
// with the release whenever a route, parameter or schema changes.
const ContractVersion = "2.7.0"

// route binds one documented operation to its handler. Exactly one of
// handle (authenticated, under /api/v1) and raw (served as-is) is set.
type route struct {
	doc    openapi.Op
	handle endpoint
	raw    http.HandlerFunc
}

type obj = map[string]any

func q(name, description string) openapi.Param {
	return openapi.Param{Name: name, Description: description}
}

var (
	bedQuery      = openapi.Param{Name: "bed", Description: "Bed number 1–6.", Schema: obj{"type": "integer", "minimum": 1, "maximum": ward.BedCount}}
	languageQuery = openapi.Param{Name: "language", Description: "A locale from GET /languages (hi-IN by default), or auto to detect it.",
		Schema: obj{"type": "string", "pattern": "^(auto|[a-z]{2}-IN)$"}}
	audioBody = "audio/wav"
)

func (a *api) routes() []route {
	app := a.app
	r := []route{
		{doc: openapi.Op{Method: "GET", Path: "/health", ID: "health", Summary: "Liveness and build version.", Tag: "platform", Public: true,
			Response: obj{"status": "", "api": "", "version": "", "synthetic": false}}, raw: a.health},
		{doc: openapi.Op{Method: "GET", Path: "/ready", ID: "ready", Summary: "Readiness: database schema and voice engines.", Tag: "platform", Public: true,
			Description: "503 when the database is unavailable.", Response: obj{"version": "", "readiness": service.Readiness{}}}, raw: a.ready},
		{doc: openapi.Op{Method: "GET", Path: "/openapi.json", ID: "openapi", Summary: "This OpenAPI description.", Tag: "platform", Public: true}, raw: a.openapi},
		{doc: openapi.Op{Method: "GET", Path: "/api/v1/voice/stream", ID: "voiceStream", Tag: "voice", Status: http.StatusSwitchingProtocols,
			Summary: "Continuous recognition over a WebSocket with server-side voice-activity detection.",
			Description: "Upgrade with subprotocol `pehli-saans.v1`; browsers may send the token as the extra subprotocol `bearer.<token>`. " +
				"Send `{\"type\":\"start\",\"language\":\"hi-IN\",\"sampleRate\":16000,\"sessionId\":\"…\",\"interpret\":true}`, then binary " +
				"16-bit little-endian mono PCM frames (≤64 KB each), then `{\"type\":\"stop\"}`. Server events: `ready`, `speech_start`, " +
				"`speech_end`, `partial` (never actionable), `final`, `interpretation` (idempotency key `<sessionId>-u<n>`), `error`, `stopped`. " +
				"Limits: 10 min per session, 30 s idle, two streams per clinician.",
			NoBody: true}, raw: a.voiceStream},
		{doc: openapi.Op{Method: "GET", Path: "/metrics", ID: "metrics", Summary: "Prometheus text metrics.", Tag: "platform", ResponseMedia: "text/plain"}, raw: a.metrics},

		v1("GET", "/languages", "listLanguages", "Every language: interpretation, grammar, catalogue review, recognisers and voices.", "platform",
			a.languages, []service.LanguageSupport{}),
		v1("GET", "/capabilities", "capabilities", "What this server supports and who the caller is.", "platform", a.capabilities, nil),
		v1("GET", "/ward", "getWard", "Ward board: beds, latest readings, alerts and due items.", "ward", query(app.Ward), ward.WardView{}),
		v1("GET", "/config", "getConfig", "Ward profile, clock mode and alert settings.", "ward", query(app.Config), nil),
		withQuery(v1("GET", "/due", "getDue", "Who is due, with a spoken answer in Hindi and English.", "ward", a.due,
			obj{"asOf": ward.Instant{}, "tasks": []ward.DueTask{}, "answer": ward.Answer{}}),
			openapi.Param{Name: "fields", Description: "fhr (default) or all.", Schema: obj{"type": "string", "enum": []string{"fhr", "all"}}}),
		withQuery(v1("GET", "/encounters", "listEncounters", "Encounters with bed and stage.", "encounters", a.encounters, nil),
			openapi.Param{Name: "status", Description: "active, closed or all.", Schema: obj{"type": "string", "enum": []string{"active", "closed", "all"}}}),
		v1("GET", "/encounters/{id}", "getEncounter", "One encounter's report.", "encounters", a.encounterReport(false), ward.EncounterReport{}),
		v1("GET", "/encounters/{id}/report", "getEncounterReport", "One encounter's report (alias).", "encounters", a.encounterReport(false), ward.EncounterReport{}),
		replyAs(v1("GET", "/encounters/{id}/observations.csv", "exportObservationsCSV", "Observations as CSV.", "encounters", a.encounterReport(true), nil), "text/csv"),
		withQuery(v1("GET", "/handover", "getHandover", "Structured handover for the ward or one bed.", "handover", a.handover, nil), bedQuery),
		withQuery(v1("GET", "/handover/speech", "getHandoverSpeech", "Handover as short spoken chunks.", "handover", a.handoverSpeech,
			obj{"asOf": ward.Instant{}, "wardRevision": 0, "language": "", "chunks": []string{}}), bedQuery, languageQuery),
		v1("GET", "/shifts/current", "getCurrentShift", "The caller's open shift; 404 when none.", "shifts", a.currentShift, obj{"shift": ward.Shift{}}),
		replyAs(v1("GET", "/export/backup", "exportBackup", "Full ward backup as a JSON download.", "backup", a.exportBackup, ward.Backup{}), ""),
		withQuery(v1("GET", "/audit", "queryAudit", "Audit rows, newest first.", "audit", a.audit, obj{"count": 0, "events": []map[string]any{}}),
			q("encounterId", "Only rows for this encounter."), q("actorId", "Only rows by this clinician."),
			q("deviceId", "Only rows from this device."), q("type", "Only rows of this event type."),
			openapi.Param{Name: "from", Description: "Earliest time, ISO UTC.", Schema: obj{"type": "string", "format": "date-time"}},
			openapi.Param{Name: "to", Description: "Latest time, ISO UTC.", Schema: obj{"type": "string", "format": "date-time"}},
			openapi.Param{Name: "limit", Description: "1–1000, default 200.", Schema: obj{"type": "integer", "minimum": 1, "maximum": 1000}}),
		v1("GET", "/metrics/pilot", "getPilotMetrics", "De-identified pilot metrics with definitions.", "audit", query(app.Pilot), ward.PilotMetrics{}),
		v1("GET", "/demo/backups", "listBackups", "Automatic backups taken before reset and restore.", "backup", query(app.Backups), nil),
		v1("GET", "/notifications", "getNotifications", "Unmuted alert notifications and reminders.", "alerts", query(app.Notifications), nil),
		replyAs(v1("GET", "/audio/{id}", "getAudioClip", "A retained source-audio clip.", "voice", a.audio, nil), "audio/*"),
		v1("GET", "/voice/providers", "getVoiceProviders", "Configured speech engines and their circuit-breaker state.", "voice", a.voiceProviders, nil),

		withQuery(rawBody(v1("POST", "/voice/flow", "flowDictation", "Push-to-talk dictation: a 16 kHz WAV clip transcribed by the Wispr Flow API, or the ward's recogniser without a key.", "voice", a.dictateClip, service.DictationResult{}), "audio/wav"),
			openapi.Param{Name: "language", Required: true, Description: "The nurse's language, e.g. hi-IN."}),
		v1("GET", "/settings", "settings", "Which dictation and assistant engines are set up (never the keys).", "platform", query(func(context.Context) (map[string]any, error) { return a.app.DictationStatus(), nil }), obj{}),
		withBody(v1("PUT", "/settings", "updateSettings", "Set the Wispr Flow API key or the follow-up assistant; an empty value clears it. Keys are stored on the server only.", "platform", a.updateSettings, obj{}), service.SettingsInput{}),
		withQuery(rawBody(v1("POST", "/voice/transcribe", "transcribe", "Transcribe a WAV clip with the failover chain.", "voice", a.transcribe, speech.Transcription{}), audioBody),
			languageQuery, openapi.Param{Name: "retain", Description: "true to keep the clip for 24 h.", Schema: obj{"type": "boolean"}}),
		replyAs(withBody(v1("POST", "/voice/speak", "speak", "Speak a proposal read-back, alert or due answer as WAV.", "voice", a.speak, nil), service.SpeakInput{}), "audio/wav"),
		withBody(v1("POST", "/voice/interpret", "interpret", "Interpret a transcript into an answer, a clarifying question or a proposal.", "voice", a.interpretVoice, nil), service.VoiceInput{}),
		withQuery(rawBody(v1("POST", "/voice/command", "voiceCommand", "Audio in, interpretation out: transcribe then interpret in one idempotent call.", "voice", a.voiceCommand, nil), audioBody),
			languageQuery, q("sessionId", "Client session for this utterance."),
			openapi.Param{Name: "retain", Description: "true to keep the clip for 24 h.", Schema: obj{"type": "boolean"}},
			openapi.Param{Name: "capturedAt", Description: "When recording began, ISO UTC.", Schema: obj{"type": "string", "format": "date-time"}},
			q("bedAssignments", "JSON object of bed number to assignment ID captured when recording began.")),
		withQuery(v1("GET", "/encounters/{id}/notes", "listNotes", "Notes for an encounter, with a display translation when asked.", "notes",
			a.notes, nil), openapi.Param{Name: "language", Description: "Show each note in this language (machine-translated if needed).",
			Schema: obj{"type": "string"}}),
		withBody(v1("POST", "/encounters/{id}/notes", "addNote", "Save a typed or dictated note, optionally translated.", "notes",
			a.addNote, obj{"note": ward.Note{}}), ward.NoteInput{}),
		withQuery(rawBody(v1("POST", "/voice/dictate", "dictate", "Dictate free text: audio in, a formatted note draft out (nothing is saved).", "notes",
			a.dictate, nil), audioBody), languageQuery, q("previous", "Draft so far, for \"scratch that\".")),
		withBody(v1("POST", "/narration", "startNarration", "Start narrating a view (ward, bed, due, alerts, handover) as spoken chunks.", "accessibility",
			a.startNarration, service.NarrationView{}), service.NarrationInput{}),
		v1("POST", "/narration/{id}/{action}", "moveNarration", "Move through a narration: next, previous, repeat, first or last.", "accessibility",
			a.moveNarration, service.NarrationView{}),
		replyAs(v1("GET", "/earcons/{name}", "getEarcon", "A short status tone: confirmed, cancelled, alert, error or listening.", "accessibility",
			a.earcon, nil), "audio/wav"),
		withQuery(v1("GET", "/counselling", "listCounselling", "Counselling scripts for mothers and families in a language.", "communication",
			a.counselling, []service.Topic{}), languageQuery),
		withBody(v1("POST", "/encounters/{id}/counselling", "giveCounselling", "Record counselling given and return its text in the mother's language.", "communication",
			a.counsel, nil), service.CounselInput{}),
		withQuery(v1("GET", "/phrasebook", "phrasebook", "Bedside phrases in the nurse's and the mother's languages.", "communication",
			a.phrasebook, nil), q("from", "Nurse's language."), q("to", "Mother's language.")),
		withBody(v1("POST", "/answers", "classifyAnswer", "Classify a mother's reply as yes, no or unclear, in her language.", "communication",
			a.answer, nil), service.AnswerInput{}),
		withQuery(rawBody(v1("POST", "/voice/answer", "voiceAnswer", "Transcribe and classify a mother's spoken yes or no.", "communication",
			a.voiceAnswer, nil), audioBody), languageQuery),
		v1("GET", "/encounters/{id}/referral", "getReferral", "Referral summary for the receiving hospital, with a family explanation.", "communication",
			a.referral, ward.Referral{}),
		lenient(withBody(v1("POST", "/import/preview", "previewImport", "Validate a backup file without importing it (8 MB limit).", "backup", a.importPreview,
			obj{"validation": ward.Validation{}, "generatedAt": ward.Instant{}, "serverVersion": "", "changesApplied": false}), ward.Backup{})),
		withBody(v1("POST", "/sync", "sync", "Replay up to 50 queued offline events.", "sync", a.sync, obj{"results": []map[string]any{}}), service.SyncInput{}),

		// Care continuity (v2.1): Labour Sentinel, FHIR/ABDM, postpartum follow-up.
		v1("GET", "/insights", "getInsights", "Labour Sentinel: countdowns to WHO review thresholds and prepared referral packets.", "sentinel",
			query(app.Insights), obj{"asOf": ward.Instant{}, "insights": []ward.Insight{}}),
		v1("POST", "/encounters/{id}/abdm/link", "linkCareContext", "Link this encounter as a care context on the mother's ABHA through the ABDM gateway (queued; 202).", "interop",
			a.linkCareContext, obj{"link": ward.CareContextLink{}}),
		v1("GET", "/abdm", "abdmStatus", "ABDM exchange: care-context links, consents and transfers.", "interop", query(a.app.ABDMStatus), obj{}),
		replyAs(v1("GET", "/encounters/{id}/fhir", "exportFHIR", "The encounter as an HL7 FHIR R4 document Bundle: mother, newborn, observations and review flags. `?profile=abdm` returns it profiled as an ABDM DischargeSummaryRecord (NRCeS ndhm.in 6.5.0) for referral or transfer.", "interop",
			a.fhirExport, fhir.Bundle{}), fhir.MediaType),
		v1("GET", "/followups", "listFollowUps", "Postpartum follow-ups with their conversations, and ASHA tasks.", "followup",
			query(app.FollowUps), obj{"asOf": ward.Instant{}, "channel": "", "followUps": []ward.FollowUp{}, "tasks": []ward.CommunityTask{}, "questions": []string{}}),
		withQuery(v1("GET", "/followups/{id}/translation", "translateFollowUp", "A follow-up conversation in another language, for staff: the catalogue's own wording for messages to the mother, and the recorded meaning of her answers.", "followup",
			a.followUpTranslation, obj{"followUpId": "", "language": "", "messages": map[string]string{}}), openapi.Param{Name: "language", Description: "The staff member's language.",
			Schema: obj{"type": "string"}}),
		created(withBody(v1("POST", "/encounters/{id}/followup", "enrollFollowUp", "Enrol a mother in postpartum follow-up after birth (consent required).", "followup",
			a.enrollFollowUp, obj{"followUp": ward.FollowUp{}}), ward.FollowUpInput{})),
		withBody(v1("PUT", "/followups/{id}/language", "setFollowUpLanguage", "Change the language of a follow-up, as the mother does by pressing 9 on a call; the question waiting to be asked is re-worded.", "followup",
			a.setFollowUpLanguage, obj{"followUp": ward.FollowUp{}}), service.FollowUpLanguageInput{}),
		withBody(v1("POST", "/followups/{id}/replies", "replyFollowUp", "Apply the mother's reply: a tapped button or typed text in her language.", "followup",
			a.followUpReply, obj{"followUp": ward.FollowUp{}}), ward.ReplyInput{}),
		rawBody(v1("POST", "/followups/{id}/replies/audio", "voiceReplyFollowUp", "Transcribe and apply the mother's spoken reply.", "followup",
			a.followUpVoiceReply, obj{"followUp": ward.FollowUp{}, "heard": ""}), audioBody),
		{doc: openapi.Op{Method: "GET", Path: "/webhooks/whatsapp", ID: "verifyWhatsAppWebhook", Tag: "followup", Public: true, ResponseMedia: "text/plain",
			Summary: "Answer Meta's webhook subscription challenge (hub.mode, hub.verify_token, hub.challenge)."}, raw: a.whatsAppVerify},
		{doc: openapi.Op{Method: "POST", Path: "/webhooks/whatsapp", ID: "whatsAppWebhook", Tag: "followup", Public: true,
			Summary:     "WhatsApp Cloud API webhook: the mother's replies, the ASHA's acknowledgements and delivery receipts.",
			Description: "Requires a valid `X-Hub-Signature-256` HMAC of the body with the app secret.", LenientBody: true,
			Body: obj{"object": "", "entry": []map[string]any{}}, Response: obj{"replies": 0, "unmatched": 0, "receipts": 0, "asha": 0}}, raw: a.whatsAppWebhook},
		{doc: openapi.Op{Method: "POST", Path: "/api/v3/hip/token/on-generate-token", ID: "abdmOnGenerateToken", Tag: "interop", Public: true, NoBody: false,
			Summary: "ABDM gateway callback: the link token for a care-context link.", Description: "Requires the gateway's signed bearer token.", LenientBody: true, Body: obj{}},
			raw: a.abdmCallback(func(ctx context.Context, _ string, b []byte) error { return a.app.ABDMLinkToken(ctx, b) })},
		{doc: openapi.Op{Method: "POST", Path: "/api/v3/link/on_carecontext", ID: "abdmOnCareContext", Tag: "interop", Public: true,
			Summary: "ABDM gateway callback: the result of linking a care context.", Description: "Requires the gateway's signed bearer token.", LenientBody: true, Body: obj{}},
			raw: a.abdmCallback(func(ctx context.Context, _ string, b []byte) error { return a.app.ABDMLinked(ctx, b) })},
		{doc: openapi.Op{Method: "POST", Path: "/api/v3/consent/request/hip/notify", ID: "abdmConsentNotify", Tag: "interop", Public: true,
			Summary: "ABDM gateway callback: a consent granted, revoked or expired for this HIP.", Description: "Requires the gateway's signed bearer token.", LenientBody: true, Body: obj{}},
			raw: a.abdmCallback(a.app.ABDMConsentNotify)},
		{doc: openapi.Op{Method: "POST", Path: "/api/v3/hip/health-information/request", ID: "abdmHIRequest", Tag: "interop", Public: true,
			Summary: "ABDM gateway callback: a health-information request for a granted consent; the encrypted record is pushed to the requester.", Description: "Requires the gateway's signed bearer token.", LenientBody: true, Body: obj{}},
			raw: a.abdmCallback(a.app.ABDMHIRequest)},
		{doc: openapi.Op{Method: "POST", Path: "/webhooks/twilio/whatsapp", ID: "twilioWhatsAppWebhook", Tag: "followup", Public: true, ResponseMedia: "text/xml",
			Summary: "Twilio WhatsApp webhook (signed with X-Twilio-Signature): a mother's message, applied after the reply."}, raw: a.twilioWhatsApp},
		{doc: openapi.Op{Method: "POST", Path: "/webhooks/twilio/whatsapp/status", ID: "twilioWhatsAppStatus", Tag: "followup", Public: true,
			Summary: "Twilio WhatsApp delivery receipts (signed with X-Twilio-Signature)."}, raw: a.twilioWhatsAppStatus},
		{doc: openapi.Op{Method: "POST", Path: "/webhooks/voice/answer", ID: "voiceCallAnswer", Tag: "followup", Public: true, ResponseMedia: "text/xml",
			Summary:     "Twilio: the call script once the mother answers a follow-up call (query f, m).",
			Description: "Form body from Twilio; requires a valid `X-Twilio-Signature`. Returns TwiML.", LenientBody: true}, raw: a.callAnswer},
		{doc: openapi.Op{Method: "POST", Path: "/webhooks/voice/gather", ID: "voiceCallGather", Tag: "followup", Public: true, ResponseMedia: "text/xml",
			Summary:     "Twilio: apply a key press (1 yes, 2 no) or spoken answer and return the next question (query f, c, q, n, s).",
			Description: "Form body from Twilio (Digits, SpeechResult, CallSid); requires a valid `X-Twilio-Signature`. Returns TwiML.", LenientBody: true}, raw: a.callGather},
		{doc: openapi.Op{Method: "POST", Path: "/webhooks/voice/language", ID: "voiceCallLanguage", Tag: "followup", Public: true, ResponseMedia: "text/xml",
			Summary:     "Twilio: the language question at the start of a call: 1 continues, 9 lists every language (query f, m, step).",
			Description: "Form body from Twilio; requires a valid `X-Twilio-Signature`. Returns TwiML.", LenientBody: true}, raw: a.callLanguageAnswer},
		{doc: openapi.Op{Method: "POST", Path: "/webhooks/voice/status", ID: "voiceCallStatus", Tag: "followup", Public: true,
			Summary:     "Twilio: a follow-up call's final status (completed, busy, no-answer, failed, canceled).",
			Description: "Form body from Twilio; requires a valid `X-Twilio-Signature`.", LenientBody: true}, raw: a.callStatus},
		{doc: openapi.Op{Method: "GET", Path: "/webhooks/voice/audio/{id}", ID: "voiceCallAudio", Tag: "followup", Public: true, ResponseMedia: "audio/wav",
			Summary: "A call prompt spoken by the server's own engine, for languages Twilio has no voice for. The ID is unguessable and expires in 15 minutes."}, raw: a.callAudio},
	}
	type mutation struct {
		path, id, summary, tag, operation string
		in, out                           any
	}
	recorded := obj{"proposal": ward.Proposal{}, "observations": []ward.Observation{}, "encounters": []ward.Encounter{}, "changedAlerts": []ward.Alert{}}
	preview := obj{"proposal": ward.Proposal{}, "language": "", "warnings": []map[string]any{}, "readback": map[string][]ward.ReadbackLine{}}
	clock := obj{"asOf": ward.Instant{}, "changedAlerts": []ward.Alert{}}
	replaced := obj{"backupId": "", "asOf": ward.Instant{}, "cancelledProposals": 0, "cancelledRestoredProposals": 0}
	for _, m := range []mutation{
		{"/encounters", "admitEncounter", "Admit a woman to a bed.", "encounters", "admit", ward.AdmitInput{}, obj{"encounter": ward.Encounter{}, "assignment": ward.Assignment{}}},
		{"/encounters/{id}/move", "moveEncounter", "Move an encounter to another bed.", "encounters", "move", service.MoveInput{}, obj{"encounter": ward.Encounter{}, "assignment": ward.Assignment{}}},
		{"/encounters/{id}/defer", "deferReminder", "Defer a due reminder with a reason.", "encounters", "defer", ward.DeferInput{}, obj{"deferral": ward.Deferral{}}},
		{"/proposals", "createProposal", "Create a proposal and its read-back.", "proposals", "proposal", ward.ProposalInput{}, preview},
		{"/proposals/{id}/arm", "armProposal", "Arm a proposal after its read-back was spoken (15 s reply window).", "proposals", "arm", ward.ProposalRef{}, obj{"proposal": ward.Proposal{}}},
		{"/proposals/{id}/cancel", "cancelProposal", "Cancel a pending proposal.", "proposals", "cancel", ward.ProposalRef{}, obj{"proposal": ward.Proposal{}}},
		{"/proposals/{id}/revise", "reviseProposal", "Replace a pending proposal's values; returns a new version.", "proposals", "revise", ward.RevisionInput{}, preview},
		{"/proposals/{id}/confirm", "confirmProposal", "Confirm an armed proposal and commit every entry atomically.", "proposals", "confirm", ward.Confirmation{}, recorded},
		{"/alerts/{id}/events", "recordAlertEvent", "Acknowledge, escalate, resolve, mute or unmute an alert.", "alerts", "alert-event", ward.AlertInput{}, obj{"alert": ward.Alert{}}},
		{"/demo/advance", "advanceClock", "Advance the simulated clock.", "demo", "advance", service.AdvanceInput{}, clock},
		{"/demo/clock", "setClock", "Pause, run or use the real clock.", "demo", "clock", service.ClockInput{}, obj{"asOf": ward.Instant{}, "mode": "", "changedAlerts": []ward.Alert{}}},
		{"/demo/reset", "resetWard", "Back up, then reset the demo ward.", "demo", "reset", service.ReplaceInput{}, replaced},
		{"/demo/restore", "restoreWard", "Back up, then restore a stored backup.", "demo", "restore", service.ReplaceInput{}, replaced},
		{"/shifts", "startShift", "Start a shift on a device.", "shifts", "shift-start", service.ShiftStartInput{}, obj{"shift": ward.Shift{}}},
		{"/shifts/{id}/pause", "pauseShift", "Pause a shift.", "shifts", "shift-pause", service.Empty{}, obj{"shift": ward.Shift{}}},
		{"/shifts/{id}/resume", "resumeShift", "Resume a shift.", "shifts", "shift-resume", service.Empty{}, obj{"shift": ward.Shift{}}},
		{"/shifts/{id}/end", "endShift", "End a shift; refused while a proposal is pending.", "shifts", "shift-end", service.Empty{}, obj{"shift": ward.Shift{}}},
		{"/encounters/{id}/language", "setLanguage", "Set the mother's preferred language.", "communication", "set-language", service.LanguageInput{}, obj{"encounter": ward.Encounter{}}},
		{"/handover/acknowledgements", "acknowledgeHandover", "Acknowledge a handover at a ward revision.", "handover", "handover-ack", ward.HandoverAckInput{}, obj{"acknowledgement": ward.HandoverAck{}}},
		{"/encounters/{id}/abha", "linkABHA", "Link or remove the mother's ABHA (self-declared until ABDM verification).", "interop", "link-abha", ward.ABHAInput{}, obj{"encounter": ward.Encounter{}}},
		{"/followups/{id}/stop", "stopFollowUp", "Stop follow-up and cancel unsent messages.", "followup", "followup-stop", ward.StopInput{}, obj{"followUp": ward.FollowUp{}}},
		{"/community-tasks/{id}/events", "recordTaskEvent", "Acknowledge an ASHA task, record a visit or referral, or close it.", "followup", "task-event", ward.TaskEventInput{}, obj{"task": ward.CommunityTask{}}},
	} {
		rt := withBody(v1("POST", m.path, m.id, m.summary, m.tag, a.mutate(m.operation), m.out), m.in)
		rt.doc.Status = mutationStatus(m.operation)
		r = append(r, rt)
	}
	return r
}

func mutationStatus(operation string) int {
	switch operation {
	case "admit", "proposal", "shift-start", "handover-ack":
		return http.StatusCreated
	}
	return http.StatusOK
}

func v1(method, path, id, summary, tag string, handle endpoint, response any) route {
	return route{doc: openapi.Op{Method: method, Path: "/api/v1" + path, ID: id, Summary: summary, Tag: tag, Response: response}, handle: handle}
}

func created(r route) route {
	r.doc.Status = http.StatusCreated
	return r
}

func withQuery(r route, params ...openapi.Param) route {
	r.doc.Query = append(r.doc.Query, params...)
	return r
}

func withBody(r route, body any) route {
	r.doc.Body = body
	return r
}

func lenient(r route) route {
	r.doc.LenientBody = true
	return r
}

func rawBody(r route, mediaType string) route {
	r.doc.BodyMedia = mediaType
	return r
}

// replyAs sets a non-JSON response type; "" keeps JSON (for downloads that are
// JSON files).
func replyAs(r route, mediaType string) route {
	r.doc.ResponseMedia = mediaType
	return r
}

// Spec returns the OpenAPI description of every route this handler serves.
func Spec() map[string]any {
	return (&api{app: &service.Service{}}).document()
}

func (a *api) document() map[string]any {
	ops := []openapi.Op{}
	for _, rt := range a.routes() {
		ops = append(ops, rt.doc)
	}
	return openapi.Document(openapi.Info{
		Title:   "Pehli Saans labour-room API",
		Version: ContractVersion,
		Description: "Hands-free voice charting for the WHO Labour Care Guide. Every write is a proposal that is read back " +
			"and confirmed by voice before it is committed. Synthetic demo data only.",
	}, ops)
}
