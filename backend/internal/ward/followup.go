package ward

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/input"
)

// Postpartum follow-up after discharge [BFR-FUP]. Haemorrhage, sepsis and
// pre-eclampsia can strike days after birth, at home. The mother is asked
// four yes/no danger-sign questions in her own language at fixed check-ins;
// a "yes" tells her to come in at once and raises an urgent task for her
// ASHA, and silence raises a home-visit task. Nothing here writes to the
// clinical chart: replies are the mother's report, not observations.
//
// Messages use a transactional outbox: the ward transaction only queues
// them, and a background dispatcher sends them afterwards with leases and
// retries, so a crash can neither lose a message nor enqueue it twice.
// Clinical timing uses the ward clock (so demonstrations can advance it);
// transport timing (leases, retry back-off) uses wall time.

// Check-ins after discharge. 24 h and 48 h cover WHO's 48-72 hour postnatal
// contact for a mother discharged after the recommended 24 hours in the
// facility; day 7 and week 6 match WHO's 7-14 day and week-six contacts
// (WHO recommendations on maternal and newborn care for a positive
// postnatal experience, 2022, recommendation 44).
var checkInSchedule = []struct {
	label string
	after time.Duration
}{{"24h", 24 * time.Hour}, {"48h", 48 * time.Hour}, {"day7", 7 * 24 * time.Hour}, {"week6", 42 * 24 * time.Hour}}

// FollowUpQuestions are asked in this order; every "yes" is a danger sign.
var FollowUpQuestions = []string{"bleeding", "mother", "feeding", "baby"}

const (
	followUpReminderAfter    = 6 * time.Hour
	followUpUnreachableAfter = 12 * time.Hour
	maxUnclearReplies        = 2
	maxSendAttempts          = 3
	sendLease                = 2 * time.Minute
)

type ASHA struct {
	Name    string `json:"name"`
	Phone   string `json:"phone,omitempty"`
	Village string `json:"village,omitempty"`
	// Language the ASHA is messaged in; the mother's when empty.
	Language string `json:"language,omitempty"`
}

type ReplyButton struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type FollowUpMessage struct {
	ID        string `json:"id"`
	CheckInID string `json:"checkInId,omitempty"`
	Direction string `json:"direction"` // out or in
	// Recipient is "asha" for a message to the mother's ASHA; empty means
	// the mother.
	Recipient string `json:"recipient,omitempty"`
	// TaskID links an ASHA message to the community task it announces.
	TaskID string `json:"taskId,omitempty"`
	// Kind: opening, question, reminder, unclear, danger, safe (to the
	// mother); asha_urgent, asha_routine, asha_thanks (to the ASHA); reply (in).
	Kind     string        `json:"kind"`
	Question string        `json:"question,omitempty"`
	Text     string        `json:"text"`
	Language string        `json:"language"`
	Buttons  []ReplyButton `json:"buttons,omitempty"`
	// Template marks a business-initiated message, which WhatsApp only
	// delivers as a pre-approved template; Params are its body parameters
	// in order (empty: the mother's name and the facility).
	Template bool     `json:"template,omitempty"`
	Params   []string `json:"params,omitempty"`
	// Status: queued, sending, sent, delivered, read, failed, cancelled (out); received (in).
	Status string `json:"status"`
	// Source says what read an incoming reply: rules or assistant.
	Source string `json:"source,omitempty"`
	// English is the assistant's English rendering of a free message from
	// or to the mother, for staff who do not read her language.
	English       string   `json:"english,omitempty"`
	Attempts      int      `json:"attempts,omitempty"`
	ProviderID    string   `json:"providerId,omitempty"`
	Error         string   `json:"error,omitempty"`
	At            Instant  `json:"at"`
	SentAt        *Instant `json:"sentAt,omitempty"`
	LeaseUntilMS  int64    `json:"leaseUntilMs,omitempty"`
	NextAttemptMS int64    `json:"nextAttemptMs,omitempty"`
}

type CheckInAnswer struct {
	Question  string  `json:"question"`
	Answer    string  `json:"answer"` // yes, no or unclear
	At        Instant `json:"at"`
	MessageID string  `json:"messageId"`
}

type CheckIn struct {
	ID             string          `json:"id"`
	Label          string          `json:"label"`
	DueAt          Instant         `json:"dueAt"`
	Status         string          `json:"status"` // scheduled, in_progress, completed, no_response, cancelled
	StartedAt      *Instant        `json:"startedAt,omitempty"`
	CompletedAt    *Instant        `json:"completedAt,omitempty"`
	LastActivityAt *Instant        `json:"lastActivityAt,omitempty"`
	Current        int             `json:"current"`
	Answers        []CheckInAnswer `json:"answers"`
	Reminded       bool            `json:"reminded"`
	Unclear        int             `json:"unclear"`
	Replied        bool            `json:"replied"`
	DangerSigns    []string        `json:"dangerSigns"`
	Outcome        string          `json:"outcome,omitempty"` // safe, danger, unclear, unreachable
}

type FollowUp struct {
	ID              string  `json:"id"`
	EncounterID     string  `json:"encounterId"`
	MotherName      string  `json:"motherName"`
	Phone           string  `json:"phone"`
	Language        string  `json:"language"`
	Channel         string  `json:"channel"`
	Facility        string  `json:"facility"`
	EmergencyNumber string  `json:"emergencyNumber"`
	ASHA            *ASHA   `json:"asha,omitempty"`
	ConsentAt       Instant `json:"consentAt"`
	EnrolledBy      string  `json:"enrolledBy"`
	DischargedAt    Instant `json:"dischargedAt"`
	Status          string  `json:"status"` // active, completed, stopped
	// LanguageConfirmed is set once the mother confirmed or chose the
	// language on a call; until then each call starts by offering it.
	LanguageConfirmed bool               `json:"languageConfirmed,omitempty"`
	StopReason        string             `json:"stopReason,omitempty"`
	CheckIns          []*CheckIn         `json:"checkIns"`
	Messages          []*FollowUpMessage `json:"messages"`
}

type TaskEvent struct {
	Type    string  `json:"type"`
	Note    string  `json:"note,omitempty"`
	ActorID string  `json:"actorId"`
	At      Instant `json:"at"`
}

// CommunityTask is work for the mother's ASHA (accredited social health
// activist): an urgent visit after a danger sign, or a routine one when the
// mother could not be reached or her answers were unclear.
type CommunityTask struct {
	ID          string   `json:"id"`
	FollowUpID  string   `json:"followUpId"`
	CheckInID   string   `json:"checkInId"`
	EncounterID string   `json:"encounterId"`
	MotherName  string   `json:"motherName"`
	Phone       string   `json:"phone"`
	ASHA        *ASHA    `json:"asha,omitempty"`
	Kind        string   `json:"kind"`     // danger_sign, unreachable, unclear
	Priority    string   `json:"priority"` // urgent, routine
	DangerSigns []string `json:"dangerSigns"`
	Status      string   `json:"status"` // open, acknowledged, visited, referred, closed
	// Notification is the state of the message telling the ASHA (queued,
	// sending, sent, delivered, read, failed, cancelled); empty when she
	// has no phone on record and the task is only in the app.
	Notification string      `json:"notification,omitempty"`
	CreatedAt    Instant     `json:"createdAt"`
	Version      int         `json:"version"`
	Events       []TaskEvent `json:"events"`
}

type FollowUpInput struct {
	Phone    string `json:"phone"`
	Language string `json:"language,omitempty"`
	// Consent must be true: the mother agreed to be contacted.
	Consent bool  `json:"consent"`
	ASHA    *ASHA `json:"asha,omitempty"`
	// Contact is "message" (default: WhatsApp or the simulator) or "call",
	// for a mother without WhatsApp or who prefers to listen [BFR-FUP-09].
	Contact string `json:"contact,omitempty"`
}

// FollowUpSettings come from server configuration.
type FollowUpSettings struct {
	Channel, Facility, EmergencyNumber string
	// Calls reports whether a voice-call channel is configured.
	Calls bool
}

type ReplyInput struct {
	Text     string `json:"text,omitempty"`
	ButtonID string `json:"buttonId,omitempty"`
	// ProviderID makes a redelivered webhook message a no-op.
	ProviderID string `json:"providerId,omitempty"`
	// Set by the service, never by API callers: what decided the answer
	// (rules or assistant), and the assistant's reply to a question she
	// asked, sent before the next question [BFR-FUP-10].
	AnswerSource  string `json:"-"`
	AssistantText string `json:"-"`
	// Chat is the assistant's reading of a message sent outside a check-in
	// [BFR-FUP-13]; set by the service, never by callers.
	Chat *ChatDecision `json:"-"`
}

// ChatDecision is what the service decided about a message outside a
// check-in: the reply to send (in her language), whether it is a danger
// sign and which, a language she asked for, and English for staff.
type ChatDecision struct {
	Reply, ReplyEnglish, English, Language string
	Urgent                                 bool
	Signs                                  []string
}

type StopInput struct {
	Reason string `json:"reason"`
}

type TaskEventInput struct {
	Type            string `json:"type"` // acknowledge, visited, referred, close
	ExpectedVersion int    `json:"expectedVersion"`
	Note            string `json:"note,omitempty"`
}

// Outbound is a claimed message with what a channel needs to send it.
type Outbound struct {
	FollowUpID string
	Recipient  string // "asha", or empty for the mother
	// Channel is "voice" for a call to a mother enrolled for calls; empty
	// for the messaging channel.
	Channel    string
	To         string
	Locale     string
	MotherName string
	Facility   string
	Message    FollowUpMessage
}

func (s *State) followUp(id string) (*FollowUp, error) {
	for _, f := range s.FollowUps {
		if f.ID == id {
			return f, nil
		}
	}
	return nil, fault.New(404, "FOLLOWUP_NOT_FOUND", "Follow-up not found.")
}

// FollowUpByID returns a follow-up for callers outside the package.
func (s *State) FollowUpByID(id string) (*FollowUp, error) { return s.followUp(id) }

func birthRecorded(e *Encounter) bool {
	return slices.ContainsFunc(e.StageHistory, func(ev StageEvent) bool { return ev.Stage == "birth" })
}

// EnrollFollowUp schedules the check-ins when a mother leaves after birth.
func (s *State) EnrollFollowUp(actor Actor, encounterID string, in FollowUpInput, cfg FollowUpSettings, now Instant) (*FollowUp, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	e, err := s.encounter(encounterID)
	if err != nil {
		return nil, err
	}
	if !birthRecorded(e) || (e.Stage != "birth" && e.Stage != "closed") {
		return nil, fault.Conflict("FOLLOWUP_NOT_ELIGIBLE", "Follow-up starts after a recorded birth.")
	}
	if !in.Consent {
		return nil, fault.Invalid("CONSENT_REQUIRED", "Record the mother's consent to be contacted.")
	}
	phone, ok := input.IndianMobile(in.Phone)
	if !ok {
		return nil, fault.Invalid("INVALID_PHONE", "Enter a 10-digit Indian mobile number.")
	}
	language := in.Language
	if language == "" {
		language = e.Language
	}
	if language == "" {
		language = "hi-IN"
	}
	if !i18n.Has(language) {
		return nil, fault.Invalid("INVALID_OPTION", "language must be one from GET /languages.")
	}
	var asha *ASHA
	if in.ASHA != nil {
		a := *in.ASHA
		if !input.Label(a.Name, 80) || a.Village != "" && !input.Label(a.Village, 80) {
			return nil, fault.Invalid("INVALID_TEXT", "Enter the ASHA's name, and her village if known.")
		}
		if a.Phone != "" {
			if a.Phone, ok = input.IndianMobile(a.Phone); !ok {
				return nil, fault.Invalid("INVALID_PHONE", "Enter the ASHA's 10-digit mobile number.")
			}
			if a.Phone == phone {
				return nil, fault.Invalid("INVALID_PHONE", "The ASHA's number must differ from the mother's.")
			}
		}
		if a.Language != "" && !i18n.Has(a.Language) {
			return nil, fault.Invalid("INVALID_OPTION", "The ASHA's language must be one from GET /languages.")
		}
		asha = &a
	}
	for _, f := range s.FollowUps {
		if f.EncounterID == e.ID && f.Status == "active" {
			return nil, fault.Conflict("FOLLOWUP_EXISTS", "This mother is already enrolled.")
		}
	}
	channel := cfg.Channel
	switch in.Contact {
	case "", "message":
	case "call":
		if !cfg.Calls {
			return nil, fault.Conflict("CALLS_UNAVAILABLE", "Voice calls are not configured on this server.")
		}
		channel = "voice"
	default:
		return nil, fault.Invalid("INVALID_OPTION", "contact must be message or call.")
	}
	f := &FollowUp{ID: NewID(), EncounterID: e.ID, MotherName: e.Name, Phone: phone, Language: language,
		Channel: channel, Facility: cfg.Facility, EmergencyNumber: cfg.EmergencyNumber, ASHA: asha,
		ConsentAt: now, EnrolledBy: actor.ID, DischargedAt: now, Status: "active",
		CheckIns: []*CheckIn{}, Messages: []*FollowUpMessage{}}
	for _, step := range checkInSchedule {
		f.CheckIns = append(f.CheckIns, &CheckIn{ID: NewID(), Label: step.label, DueAt: At(now.Add(step.after)),
			Status: "scheduled", Answers: []CheckInAnswer{}, DangerSigns: []string{}})
	}
	s.FollowUps = append(s.FollowUps, f)
	s.audit(actor, "followup_enrolled", e.ID, now, map[string]any{"followUpId": f.ID, "channel": f.Channel,
		"language": language, "checkIns": len(f.CheckIns), "ashaAssigned": asha != nil})
	return f, nil
}

func (f *FollowUp) catalog() *i18n.Catalog { return i18n.Get(f.Language) }

func (f *FollowUp) queue(c *CheckIn, kind, question, text string, template bool, now Instant) *FollowUpMessage {
	checkIn := ""
	if c != nil {
		checkIn = c.ID
	}
	m := &FollowUpMessage{ID: NewID(), CheckInID: checkIn, Direction: "out", Kind: kind, Question: question,
		Text: text, Language: f.Language, Template: template, Status: "queued", At: now}
	if question != "" {
		cat := f.catalog()
		m.Buttons = []ReplyButton{
			{ID: c.ID + ":" + question + ":yes", Title: cat.FollowUpText("yes")},
			{ID: c.ID + ":" + question + ":no", Title: cat.FollowUpText("no")},
		}
	}
	f.Messages = append(f.Messages, m)
	return m
}

// ask sends the current question. Before the mother has replied in this
// check-in, WhatsApp's session is closed, so the greeting and question go
// together as one approved template.
func (f *FollowUp) ask(c *CheckIn, kind string, now Instant) {
	cat := f.catalog()
	q := FollowUpQuestions[c.Current]
	text := cat.FollowUpText(q)
	if !c.Replied {
		text = cat.FollowUpText("intro", f.MotherName, f.Facility) + "\n\n" + text
		f.queue(c, kind, q, text, true, now)
		return
	}
	f.queue(c, kind, q, text, false, now)
}

func (s *State) raiseTask(f *FollowUp, c *CheckIn, kind, priority string, now Instant) *CommunityTask {
	for _, t := range s.CommunityTasks {
		if t.CheckInID == c.ID && t.Kind == kind && t.Status != "closed" {
			t.DangerSigns = slices.Clone(c.DangerSigns)
			t.Version++
			return t
		}
	}
	t := &CommunityTask{ID: NewID(), FollowUpID: f.ID, CheckInID: c.ID, EncounterID: f.EncounterID,
		MotherName: f.MotherName, Phone: f.Phone, ASHA: f.ASHA, Kind: kind, Priority: priority,
		DangerSigns: slices.Clone(c.DangerSigns), Status: "open", CreatedAt: now, Version: 1, Events: []TaskEvent{}}
	s.CommunityTasks = append(s.CommunityTasks, t)
	notified := f.notifyASHA(t, now)
	s.audit(systemActor, "community_task_raised", f.EncounterID, now, map[string]any{"taskId": t.ID, "kind": kind,
		"priority": priority, "followUpId": f.ID, "ashaMessaged": notified})
	return t
}

func (f *FollowUp) ashaLanguage() string {
	if f.ASHA != nil && f.ASHA.Language != "" {
		return f.ASHA.Language
	}
	return f.Language
}

// notifyASHA queues the message that tells the ASHA about a new task
// [BFR-FUP-08]: urgent for a danger sign, a home visit otherwise. It names
// the danger signs and gives the mother's number, so the ASHA can act from
// the message alone. It is a business-initiated template, with one button
// to say she is going. An ASHA without a phone on record sees the task only
// in the app.
func (f *FollowUp) notifyASHA(t *CommunityTask, now Instant) bool {
	if f.ASHA == nil || f.ASHA.Phone == "" {
		return false
	}
	cat := i18n.Get(f.ashaLanguage())
	var text string
	var params []string
	kind := "asha_routine"
	if t.Priority == "urgent" {
		kind = "asha_urgent"
		signs := make([]string, 0, len(t.DangerSigns))
		for _, q := range t.DangerSigns {
			signs = append(signs, cat.FollowUpText("sign"+strings.ToUpper(q[:1])+q[1:]))
		}
		params = []string{f.ASHA.Name, f.MotherName, strings.Join(signs, cat.ListSep()), f.Phone, f.Facility}
		text = cat.FollowUpText("ashaUrgent", params[0], params[1], params[2], params[3], params[4])
	} else {
		params = []string{f.ASHA.Name, f.MotherName, f.Phone, f.Facility}
		text = cat.FollowUpText("ashaRoutine", params[0], params[1], params[2], params[3])
	}
	m := &FollowUpMessage{ID: NewID(), CheckInID: t.CheckInID, Recipient: "asha", TaskID: t.ID, Direction: "out",
		Kind: kind, Text: text, Language: f.ashaLanguage(), Template: true, Params: params,
		Buttons: []ReplyButton{{ID: "task:" + t.ID + ":going", Title: cat.FollowUpText("ashaAck")}},
		Status:  "queued", At: now}
	f.Messages = append(f.Messages, m)
	t.Notification = m.Status
	return true
}

// syncNotification mirrors an ASHA message's delivery state on its task.
func (s *State) syncNotification(m *FollowUpMessage) {
	if m.TaskID == "" || m.Kind == "asha_thanks" {
		return
	}
	for _, t := range s.CommunityTasks {
		if t.ID == m.TaskID {
			t.Notification = m.Status
		}
	}
}

// ParseTaskButton reads an ASHA's reply button: task:<id>:going.
func ParseTaskButton(id string) (taskID string, ok bool) {
	rest, ok := strings.CutPrefix(id, "task:")
	if !ok {
		return "", false
	}
	taskID, action, ok := strings.Cut(rest, ":")
	return taskID, ok && action == "going" && taskID != ""
}

// ASHAResponds applies an ASHA's "I am going" reply from her phone: the
// task is acknowledged in her name, and she is thanked. Only the ASHA on
// the task can acknowledge it, and a repeat is a no-op.
func (s *State) ASHAResponds(phone, taskID string, now Instant) (bool, error) {
	var t *CommunityTask
	for _, x := range s.CommunityTasks {
		if x.ID == taskID {
			t = x
		}
	}
	if t == nil || t.ASHA == nil || t.ASHA.Phone != phone {
		return false, fault.New(404, "TASK_NOT_FOUND", "No task for this ASHA.")
	}
	if t.Status != "open" {
		return false, nil
	}
	f, err := s.followUp(t.FollowUpID)
	if err != nil {
		return false, err
	}
	t.Status = "acknowledged"
	t.Version++
	t.Events = append(t.Events, TaskEvent{Type: "acknowledge", Note: "ASHA replied on her phone", ActorID: ashaActor.ID, At: now})
	s.audit(ashaActor, "community_task_acknowledge", t.EncounterID, now, map[string]any{"taskId": t.ID, "via": "asha_phone"})
	if f.Status == "active" || f.Status == "completed" {
		cat := i18n.Get(f.ashaLanguage())
		f.Messages = append(f.Messages, &FollowUpMessage{ID: NewID(), CheckInID: t.CheckInID, Recipient: "asha",
			TaskID: t.ID, Direction: "out", Kind: "asha_thanks", Text: cat.FollowUpText("ashaAcked"),
			Language: f.ashaLanguage(), Status: "queued", At: now})
	}
	return true, nil
}

// ashaActor records what an ASHA does from her own phone.
var ashaActor = Actor{ID: "asha", Initials: "AS", Role: "system", DeviceID: "asha-phone"}

func (s *State) finishCheckIn(f *FollowUp, c *CheckIn, status, outcome string, now Instant) {
	c.Status, c.Outcome, c.CompletedAt = status, outcome, &now
	s.audit(systemActor, "followup_checkin_"+status, f.EncounterID, now, map[string]any{
		"followUpId": f.ID, "checkInId": c.ID, "label": c.Label, "outcome": outcome})
	if !slices.ContainsFunc(f.CheckIns, func(x *CheckIn) bool { return x.Status == "scheduled" || x.Status == "in_progress" }) {
		f.Status = "completed"
	}
}

// FollowUpWork advances every active follow-up to now: it starts due
// check-ins, re-asks once after six quiet hours, and hands a mother who
// stays silent for twelve hours to her ASHA. It reports whether anything
// changed.
func (s *State) FollowUpWork(now Instant) bool {
	changed := false
	for _, f := range s.FollowUps {
		if f.Status != "active" {
			continue
		}
		for _, c := range f.CheckIns {
			switch {
			case c.Status == "scheduled" && !now.Before(c.DueAt.Time):
				c.Status, c.StartedAt, c.LastActivityAt = "in_progress", &now, &now
				f.ask(c, "opening", now)
				s.audit(systemActor, "followup_checkin_started", f.EncounterID, now,
					map[string]any{"followUpId": f.ID, "checkInId": c.ID, "label": c.Label})
				changed = true
			case c.Status == "in_progress":
				quiet := now.Sub(c.LastActivityAt.Time)
				switch {
				case quiet >= followUpUnreachableAfter:
					outcome := "unreachable"
					if len(c.DangerSigns) > 0 {
						outcome = "danger"
					}
					s.finishCheckIn(f, c, "no_response", outcome, now)
					s.raiseTask(f, c, "unreachable", "routine", now)
					changed = true
				case quiet >= followUpReminderAfter && !c.Reminded:
					c.Reminded = true
					f.ask(c, "reminder", now)
					changed = true
				}
			}
		}
	}
	return changed
}

// parseButton splits a reply button ID: checkIn:question:yes|no.
func parseButton(id string) (checkIn, question, answer string, ok bool) {
	parts := strings.Split(id, ":")
	if len(parts) != 3 || (parts[2] != "yes" && parts[2] != "no") || !slices.Contains(FollowUpQuestions, parts[1]) {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

// ReceiveFollowUpReply applies the mother's reply. A button carries its
// answer; typed or spoken text arrives already classified (textAnswer: yes,
// no or unclear) because classification lives with the speech grammar.
func (s *State) ReceiveFollowUpReply(actor Actor, followUpID string, in ReplyInput, textAnswer string, now Instant) (*FollowUp, error) {
	f, err := s.followUp(followUpID)
	if err != nil {
		return nil, err
	}
	if in.Text == "" && in.ButtonID == "" {
		return nil, fault.Invalid("REPLY_REQUIRED", "Send the reply text or the tapped button.")
	}
	if in.Text != "" && !input.Label(in.Text, 1000) {
		return nil, fault.Invalid("INVALID_TEXT", "The reply is too long or malformed.")
	}
	if in.ProviderID != "" {
		for _, m := range f.Messages {
			if m.Direction == "in" && m.ProviderID == in.ProviderID {
				return f, nil // redelivered webhook
			}
		}
	}
	var c *CheckIn
	for _, x := range f.CheckIns {
		if x.Status == "in_progress" {
			c = x
		}
	}
	text := strings.TrimSpace(in.Text)
	reply := &FollowUpMessage{ID: NewID(), Direction: "in", Kind: "reply", Text: text, Language: f.Language,
		Status: "received", ProviderID: in.ProviderID, At: now}
	f.Messages = append(f.Messages, reply)
	if f.Status != "active" || c == nil {
		// No check-in is waiting: kept for staff to read, and answered by
		// the WhatsApp assistant [BFR-FUP-13].
		if f.Status == "active" && in.ButtonID == "" {
			s.chat(f, reply, in.Chat, now)
		}
		return f, nil
	}
	reply.CheckInID = c.ID
	c.Replied, c.LastActivityAt = true, &now
	question, answer := FollowUpQuestions[c.Current], textAnswer
	if in.ButtonID != "" {
		cid, q, a, ok := parseButton(in.ButtonID)
		if !ok || cid != c.ID || q != question {
			// A tap on an earlier, already answered question.
			return f, nil
		}
		answer = a
		if reply.Text == "" {
			reply.Text = f.catalog().FollowUpText(a)
		}
	}
	reply.Question = question
	reply.Source = in.AnswerSource
	if in.AssistantText != "" {
		f.queue(c, "assistant", "", in.AssistantText, false, now)
	}
	if answer != "yes" && answer != "no" {
		c.Unclear++
		if c.Unclear < maxUnclearReplies {
			f.queue(c, "unclear", "", f.catalog().FollowUpText("unclear"), false, now)
			f.ask(c, "question", now)
			return f, nil
		}
		answer = "unclear"
	}
	c.Unclear = 0
	c.Answers = append(c.Answers, CheckInAnswer{Question: question, Answer: answer, At: now, MessageID: reply.ID})
	s.audit(actor, "followup_answer", f.EncounterID, now, map[string]any{"followUpId": f.ID, "checkInId": c.ID,
		"question": question, "answer": answer, "source": firstNonEmpty(in.AnswerSource, "rules")})
	if answer == "yes" {
		first := len(c.DangerSigns) == 0
		c.DangerSigns = append(c.DangerSigns, question)
		if first {
			f.queue(c, "danger", "", f.catalog().FollowUpText("danger", f.EmergencyNumber), false, now)
		}
		s.raiseTask(f, c, "danger_sign", "urgent", now)
	}
	c.Current++
	if c.Current < len(FollowUpQuestions) {
		f.ask(c, "question", now)
		return f, nil
	}
	unclear := slices.ContainsFunc(c.Answers, func(a CheckInAnswer) bool { return a.Answer == "unclear" })
	switch {
	case len(c.DangerSigns) > 0:
		s.finishCheckIn(f, c, "completed", "danger", now)
	case unclear:
		s.finishCheckIn(f, c, "completed", "unclear", now)
		s.raiseTask(f, c, "unclear", "routine", now)
	default:
		f.queue(c, "safe", "", f.catalog().FollowUpText("safe"), false, now)
		s.finishCheckIn(f, c, "completed", "safe", now)
	}
	return f, nil
}

// StopFollowUp ends contact, for instance when the mother withdraws consent
// or is readmitted. Unsent messages are cancelled.
func (s *State) StopFollowUp(actor Actor, id string, in StopInput, now Instant) (*FollowUp, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	f, err := s.followUp(id)
	if err != nil {
		return nil, err
	}
	if f.Status != "active" {
		return nil, fault.Conflict("FOLLOWUP_INACTIVE", "This follow-up has already ended.")
	}
	if !input.Label(in.Reason, 300) {
		return nil, fault.Invalid("REASON_REQUIRED", "Enter why follow-up is stopping.")
	}
	f.Status, f.StopReason = "stopped", strings.TrimSpace(in.Reason)
	for _, c := range f.CheckIns {
		if c.Status == "scheduled" || c.Status == "in_progress" {
			c.Status = "cancelled"
		}
	}
	for _, m := range f.Messages {
		if m.Direction == "out" && (m.Status == "queued" || m.Status == "sending") {
			m.Status = "cancelled"
			s.syncNotification(m)
		}
	}
	s.audit(actor, "followup_stopped", f.EncounterID, now, map[string]any{"followUpId": f.ID, "reason": f.StopReason})
	return f, nil
}

var taskTransitions = map[string]string{"acknowledge": "acknowledged", "visited": "visited", "referred": "referred", "close": "closed"}

// RecordTaskEvent moves a community task through its lifecycle.
func (s *State) RecordTaskEvent(actor Actor, id string, in TaskEventInput, now Instant) (*CommunityTask, error) {
	if err := actor.RequireWriter(); err != nil {
		return nil, err
	}
	var t *CommunityTask
	for _, x := range s.CommunityTasks {
		if x.ID == id {
			t = x
		}
	}
	if t == nil {
		return nil, fault.New(404, "TASK_NOT_FOUND", "Community task not found.")
	}
	status, ok := taskTransitions[in.Type]
	if !ok {
		return nil, fault.Invalid("INVALID_OPTION", "Type must be acknowledge, visited, referred or close.")
	}
	if t.Version != in.ExpectedVersion {
		return nil, fault.Conflict("STALE_TASK", "The task changed. Refresh and review it again.")
	}
	if t.Status == "closed" {
		return nil, fault.Conflict("TASK_CLOSED", "This task is closed.")
	}
	if in.Note != "" && !input.Label(in.Note, 500) || in.Type == "close" && in.Note == "" {
		return nil, fault.Invalid("NOTE_REQUIRED", "Closing a task needs a note on what was done.")
	}
	t.Status = status
	t.Version++
	t.Events = append(t.Events, TaskEvent{Type: in.Type, Note: strings.TrimSpace(in.Note), ActorID: actor.ID, At: now})
	s.audit(actor, "community_task_"+in.Type, t.EncounterID, now, map[string]any{"taskId": t.ID})
	return t, nil
}

// ClaimOutbound leases the next unsent message of each follow-up for
// sending. Messages of one follow-up go strictly in order, so the mother
// never sees a question before its greeting.
//
// The mother and her ASHA are separate conversations: each keeps its own
// order, and a message stuck for one never holds up the other.
func (s *State) ClaimOutbound(wallMS int64, limit int) []Outbound {
	out := []Outbound{}
	for _, f := range s.FollowUps {
		for _, recipient := range []string{"", "asha"} {
			if len(out) >= limit {
				return out
			}
			for _, m := range f.Messages {
				if m.Direction != "out" || m.Recipient != recipient || m.Status != "queued" && m.Status != "sending" {
					continue
				}
				claimable := m.Status == "queued" && m.NextAttemptMS <= wallMS || m.Status == "sending" && m.LeaseUntilMS <= wallMS
				if claimable {
					m.Status, m.LeaseUntilMS = "sending", wallMS+sendLease.Milliseconds()
					m.Attempts++
					s.syncNotification(m)
					o := Outbound{FollowUpID: f.ID, Recipient: recipient, To: f.Phone, Locale: f.Language,
						MotherName: f.MotherName, Facility: f.Facility, Message: *m}
					if recipient == "asha" {
						// The ASHA is always messaged, whatever the mother chose.
						o.To, o.Locale = f.ASHA.Phone, f.ashaLanguage()
					} else if f.Channel == "voice" {
						o.Channel = "voice"
					}
					out = append(out, o)
				}
				break // the earliest unsent message blocks the rest
			}
		}
	}
	return out
}

// RecordSend stores a channel's result. A message that keeps failing ends
// its check-in and asks the ASHA to visit, because the mother cannot be
// reached this way.
func (s *State) RecordSend(followUpID, messageID, providerID, sendErr string, wallMS int64, now Instant) bool {
	f, err := s.followUp(followUpID)
	if err != nil {
		return false
	}
	for _, m := range f.Messages {
		if m.ID != messageID || m.Status != "sending" {
			continue
		}
		m.LeaseUntilMS = 0
		defer s.syncNotification(m)
		if sendErr == "" {
			m.Status, m.ProviderID, m.SentAt, m.Error = "sent", providerID, &now, ""
			return true
		}
		m.Error = sendErr
		if m.Attempts < maxSendAttempts {
			m.Status = "queued"
			m.NextAttemptMS = wallMS + int64(m.Attempts*m.Attempts)*30_000 // 30 s, 2 min
			return true
		}
		m.Status = "failed"
		if m.Recipient == "asha" {
			// The task stays open in the app; staff see that the
			// message did not reach her and call instead.
			s.audit(systemActor, "asha_message_failed", f.EncounterID, now,
				map[string]any{"followUpId": f.ID, "messageId": m.ID, "taskId": m.TaskID, "attempts": m.Attempts})
			return true
		}
		for _, c := range f.CheckIns {
			if c.ID == m.CheckInID && c.Status == "in_progress" {
				s.finishCheckIn(f, c, "no_response", "unreachable", now)
				s.raiseTask(f, c, "unreachable", "routine", now)
			}
		}
		// Later messages of the same check-in can no longer make sense.
		for _, later := range f.Messages {
			if later.Direction == "out" && later.Recipient == "" && later.CheckInID == m.CheckInID && later.Status == "queued" {
				later.Status = "cancelled"
			}
		}
		s.audit(systemActor, "followup_message_failed", f.EncounterID, now,
			map[string]any{"followUpId": f.ID, "messageId": m.ID, "attempts": m.Attempts})
		return true
	}
	return false
}

// RecordDeliveryStatus applies a channel's delivery receipt (delivered,
// read or failed) to the message with that provider ID.
func (s *State) RecordDeliveryStatus(providerID, status string) bool {
	rank := map[string]int{"sent": 1, "delivered": 2, "read": 3}
	for _, f := range s.FollowUps {
		for _, m := range f.Messages {
			if m.Direction != "out" || m.ProviderID != providerID || providerID == "" {
				continue
			}
			if status == "failed" || rank[status] > rank[m.Status] {
				m.Status = status
				s.syncNotification(m)
				return true
			}
			return false
		}
	}
	return false
}

// ActiveFollowUpByPhone finds the follow-up a channel's inbound message
// belongs to: the active one for that number with a check-in under way,
// else the most recent active one.
func (s *State) ActiveFollowUpByPhone(phone string) (*FollowUp, error) {
	var found *FollowUp
	for _, f := range s.FollowUps {
		if f.Phone != phone || f.Status != "active" {
			continue
		}
		if slices.ContainsFunc(f.CheckIns, func(c *CheckIn) bool { return c.Status == "in_progress" }) {
			return f, nil
		}
		found = f
	}
	if found == nil {
		return nil, fault.New(404, "FOLLOWUP_NOT_FOUND", fmt.Sprintf("No active follow-up for %s.", maskPhone(phone)))
	}
	return found, nil
}

func maskPhone(p string) string {
	if len(p) < 4 {
		return "••••"
	}
	return "••••••" + p[len(p)-4:]
}

// CallTurn is what a call says next: the messages to speak, in order, and
// the question to wait for, if any.
type CallTurn struct {
	Language string
	Say      []FollowUpMessage
	// CheckInID and Question name the question being asked; empty when the
	// call should end.
	CheckInID, Question string
	// Menu is "language" when the call must first confirm or choose the
	// language; nothing else is said until it is.
	Menu string
	// Seq counts the replies received so far. An answer carries the Seq it
	// was asked under, so a redelivered webhook is recognised while a new
	// answer to a question asked again is not mistaken for one.
	Seq int
}

// currentQuestion is the question an in-progress check-in waits for.
func (f *FollowUp) currentQuestion() (*CheckIn, string) {
	for _, c := range f.CheckIns {
		if c.Status == "in_progress" && c.Current < len(FollowUpQuestions) {
			return c, FollowUpQuestions[c.Current]
		}
	}
	return nil, ""
}

// AnswerCall is the first turn of a call placed for message messageID: that
// message, then anything else queued for her, all taken as spoken on this
// call. A call answered after the check-in ended just ends.
func (s *State) AnswerCall(followUpID, messageID, callID string, now Instant) (CallTurn, error) {
	f, err := s.followUp(followUpID)
	if err != nil {
		return CallTurn{}, err
	}
	turn := CallTurn{Language: f.Language}
	if f.Status != "active" {
		return turn, nil
	}
	if !f.LanguageConfirmed {
		turn.Menu = "language"
		return turn, nil
	}
	for _, m := range f.Messages {
		if m.ID == messageID && m.Direction == "out" && m.Recipient == "" {
			turn.Say = append(turn.Say, *m)
		}
	}
	if len(turn.Say) == 0 {
		return turn, fault.New(404, "MESSAGE_NOT_FOUND", "No such call message.")
	}
	turn.Say = append(turn.Say, s.takeForCall(f, callID, now)...)
	turn.Seq = replies(f)
	if c, q := f.currentQuestion(); c != nil {
		turn.CheckInID, turn.Question = c.ID, q
	}
	return turn, nil
}

// ContinueCall is the turn after an answer was applied: whatever the reply
// queued (advice, the next question, a closing word) is spoken on this
// call rather than by a new one. When nothing new was queued (a
// redelivered webhook), the current question is asked again.
func (s *State) ContinueCall(followUpID, callID string, now Instant) (CallTurn, error) {
	f, err := s.followUp(followUpID)
	if err != nil {
		return CallTurn{}, err
	}
	turn := CallTurn{Language: f.Language, Say: s.takeForCall(f, callID, now), Seq: replies(f)}
	c, q := f.currentQuestion()
	if c != nil {
		turn.CheckInID, turn.Question = c.ID, q
		if len(turn.Say) == 0 {
			turn.Say = []FollowUpMessage{{Kind: "question", Question: q, Text: f.catalog().FollowUpText(q), Language: f.Language}}
		}
	}
	return turn, nil
}

// takeForCall marks the mother's queued messages as spoken on this call.
func replies(f *FollowUp) int {
	n := 0
	for _, m := range f.Messages {
		if m.Direction == "in" {
			n++
		}
	}
	return n
}

func (s *State) takeForCall(f *FollowUp, callID string, now Instant) []FollowUpMessage {
	var out []FollowUpMessage
	for _, m := range f.Messages {
		if m.Direction == "out" && m.Recipient == "" && m.Status == "queued" {
			m.Status, m.ProviderID, m.SentAt, m.Attempts = "sent", callID, &now, m.Attempts+1
			out = append(out, *m)
		}
	}
	return out
}

// CallLanguages is the order languages are offered on a call: by number of
// speakers (Census 2011), so the most common need the fewest keys.
var CallLanguages = []string{"hi-IN", "en-IN", "bn-IN", "mr-IN", "te-IN", "ta-IN", "gu-IN", "ur-IN", "kn-IN",
	"or-IN", "ml-IN", "pa-IN", "as-IN", "ne-IN", "sd-IN"}

// ChooseCallLanguage records the language the mother confirmed or picked on
// a call [BFR-FUP-11]. The question waiting to be spoken (messageID) and
// anything queued are re-worded in it; messages already spoken stay as
// they were. Later calls and messages use it too.
func (s *State) ChooseCallLanguage(followUpID, messageID, locale string, now Instant) error {
	f, err := s.followUp(followUpID)
	if err != nil {
		return err
	}
	if !i18n.Has(locale) {
		return fault.Invalid("INVALID_OPTION", "Unknown language.")
	}
	old := f.Language
	f.Language, f.LanguageConfirmed = locale, true
	if old != locale {
		for _, m := range f.Messages {
			if m.Direction != "out" || m.Recipient != "" || (m.ID != messageID && m.Status != "queued") {
				continue
			}
			f.reword(m)
		}
	}
	s.audit(systemActor, "followup_language_chosen", f.EncounterID, now,
		map[string]any{"followUpId": f.ID, "from": old, "to": locale})
	return nil
}

// reword writes a queued question again in the follow-up's language.
func (f *FollowUp) reword(m *FollowUpMessage) {
	cat := f.catalog()
	m.Language = f.Language
	switch m.Kind {
	case "opening", "reminder", "question":
		text := cat.FollowUpText(m.Question)
		if m.Template {
			text = cat.FollowUpText("intro", f.MotherName, f.Facility) + "\n\n" + text
		}
		m.Text = text
		for i := range m.Buttons {
			if strings.HasSuffix(m.Buttons[i].ID, ":yes") {
				m.Buttons[i].Title = cat.FollowUpText("yes")
			} else {
				m.Buttons[i].Title = cat.FollowUpText("no")
			}
		}
	case "unclear", "safe":
		m.Text = cat.FollowUpText(m.Kind)
	case "danger":
		m.Text = cat.FollowUpText("danger", f.EmergencyNumber)
	}
}

// Translations gives each message to or from the mother in another
// language, for staff who do not read hers [BFR-FUP-12]. Questions and
// replies to her are the catalogue's own wording in that language (never a
// machine translation); her answers are given by their meaning, yes or no,
// as the check-in recorded it. Free text with no recorded meaning is left
// out. Message IDs map to text.
func (f *FollowUp) Translations(locale string) map[string]string {
	out := map[string]string{}
	if locale == f.Language || !i18n.Has(locale) {
		return out
	}
	other := *f
	other.Language = locale
	meaning := map[string]string{}
	for _, c := range f.CheckIns {
		for _, a := range c.Answers {
			if a.Answer == "yes" || a.Answer == "no" {
				meaning[a.MessageID] = a.Answer
			}
		}
	}
	cat := i18n.Get(locale)
	for _, m := range f.Messages {
		if m.Recipient != "" {
			continue
		}
		if m.English != "" && locale == "en-IN" {
			out[m.ID] = m.English
			continue
		}
		if m.Direction == "in" {
			if a, ok := meaning[m.ID]; ok {
				out[m.ID] = cat.FollowUpText(a)
			}
			continue
		}
		c := *m
		c.Buttons = append([]ReplyButton(nil), m.Buttons...)
		other.reword(&c)
		if c.Text != m.Text {
			out[m.ID] = c.Text
		}
	}
	return out
}

// chat answers a message sent outside a check-in [BFR-FUP-13]. A danger
// sign is handled as in a check-in: she is told to come in now and her
// ASHA gets an urgent task naming it. A language she asks for applies from
// this reply on. Without the assistant she is thanked once and told the
// team will read it, with the emergency number.
func (s *State) chat(f *FollowUp, reply *FollowUpMessage, d *ChatDecision, now Instant) {
	if d == nil || d.Reply == "" {
		for i := len(f.Messages) - 2; i >= 0; i-- {
			if m := f.Messages[i]; m.Direction == "out" && m.Recipient == "" {
				if m.Kind == "received" {
					return // already told; staff will read the rest
				}
				break
			}
		}
		if d == nil || !d.Urgent {
			f.queue(nil, "received", "", f.catalog().FollowUpText("chatReceived", f.EmergencyNumber), false, now)
			return
		}
	}
	reply.English = d.English
	if d.Language != "" && d.Language != f.Language && i18n.Has(d.Language) {
		old := f.Language
		f.Language, f.LanguageConfirmed = d.Language, true
		reply.Language = old
		s.audit(systemActor, "followup_language_chosen", f.EncounterID, now,
			map[string]any{"followUpId": f.ID, "from": old, "to": d.Language, "by": "chat"})
	}
	text := d.Reply
	if text == "" {
		text = f.catalog().FollowUpText("danger", f.EmergencyNumber)
	}
	m := f.queue(nil, "assistant", "", text, false, now)
	m.English = d.ReplyEnglish
	s.audit(systemActor, "followup_chat", f.EncounterID, now,
		map[string]any{"followUpId": f.ID, "urgent": d.Urgent, "signs": d.Signs})
	if !d.Urgent || len(f.CheckIns) == 0 {
		return
	}
	// The ASHA task hangs on the latest check-in that has started.
	c := f.CheckIns[0]
	for _, x := range f.CheckIns {
		if !x.DueAt.After(now.Time) {
			c = x
		}
	}
	reply.CheckInID = c.ID
	for _, t := range s.CommunityTasks {
		if t.CheckInID == c.ID && t.Kind == "danger_sign" && t.Status != "closed" {
			for _, sign := range d.Signs {
				if !slices.Contains(t.DangerSigns, sign) {
					t.DangerSigns = append(t.DangerSigns, sign)
				}
			}
			t.Version++
			return
		}
	}
	t := &CommunityTask{ID: NewID(), FollowUpID: f.ID, CheckInID: c.ID, EncounterID: f.EncounterID,
		MotherName: f.MotherName, Phone: f.Phone, ASHA: f.ASHA, Kind: "danger_sign", Priority: "urgent",
		DangerSigns: slices.Clone(d.Signs), Status: "open", CreatedAt: now, Version: 1, Events: []TaskEvent{}}
	s.CommunityTasks = append(s.CommunityTasks, t)
	notified := f.notifyASHA(t, now)
	s.audit(systemActor, "community_task_raised", f.EncounterID, now, map[string]any{"taskId": t.ID, "kind": t.Kind,
		"priority": t.Priority, "followUpId": f.ID, "ashaMessaged": notified, "by": "chat"})
}

// TakeReplies hands over every message still waiting to go to the mother
// with this phone, marked sent with a "twiml." provider ID, so they can be
// returned in the webhook's own reply [BFR-FUP-14]. Twilio's trial and
// unregistered WhatsApp numbers refuse free text sent through the API
// (error 21654) but deliver a reply given in answer to her message. A
// message the outbox is sending right now is left to it.
func (s *State) TakeReplies(phone string, now Instant) []FollowUpMessage {
	f, err := s.ActiveFollowUpByPhone(phone)
	if err != nil {
		return nil
	}
	var out []FollowUpMessage
	for _, m := range f.Messages {
		if m.Direction != "out" || m.Recipient != "" || m.Status != "queued" {
			continue
		}
		m.Status, m.ProviderID, m.SentAt, m.Error, m.NextAttemptMS = "sent", "twiml."+m.ID, &now, "", 0
		m.Attempts++
		out = append(out, *m)
	}
	return out
}
