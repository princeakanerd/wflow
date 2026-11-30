package ward

import (
	"pehli-saans/backend/internal/i18n"
	"slices"
	"strings"
	"testing"
	"time"
)

var settings = FollowUpSettings{Channel: "simulator", Facility: "District Hospital Sitapur", EmergencyNumber: "108"}

// deliveredMother returns a demo ward where Meena (bed 3) has given birth.
func deliveredMother(t *testing.T) (*State, *Encounter, time.Time) {
	t.Helper()
	s := DemoState()
	wall := time.Now()
	e := s.Encounters[2]
	e.Language = "hi-IN"
	event, err := preparingStage(e, nurse, StageInput{Stage: "birth", Birth: &Birth{Cry: "cried", Sex: "female"}}, s.Now(wall))
	if err != nil {
		t.Fatal(err)
	}
	s.applyStage(e, nurse, event, s.Now(wall))
	return s, e, wall
}

func enroll(t *testing.T, s *State, e *Encounter, wall time.Time) *FollowUp {
	t.Helper()
	f, err := s.EnrollFollowUp(nurse, e.ID, FollowUpInput{Phone: "98765 43210", Consent: true,
		ASHA: &ASHA{Name: "Kamla", Phone: "+91 91234 56789", Village: "Mahmudabad"}}, settings, s.Now(wall))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// sendAll plays the dispatcher: claim, "send", record, until nothing is left.
func sendAll(t *testing.T, s *State, wall time.Time) []Outbound {
	t.Helper()
	var sent []Outbound
	for range 20 {
		batch := s.ClaimOutbound(wall.UnixMilli(), 10)
		if len(batch) == 0 {
			return sent
		}
		for _, o := range batch {
			if !s.RecordSend(o.FollowUpID, o.Message.ID, "sim-"+o.Message.ID, "", wall.UnixMilli(), s.Now(wall)) {
				t.Fatal("send not recorded")
			}
		}
		sent = append(sent, batch...)
	}
	t.Fatal("dispatcher did not drain")
	return nil
}

func tap(t *testing.T, s *State, f *FollowUp, answer string, wall time.Time) {
	t.Helper()
	var c *CheckIn
	for _, x := range f.CheckIns {
		if x.Status == "in_progress" {
			c = x
		}
	}
	if c == nil {
		t.Fatal("no check-in waiting")
	}
	button := c.ID + ":" + FollowUpQuestions[c.Current] + ":" + answer
	if _, err := s.ReceiveFollowUpReply(nurse, f.ID, ReplyInput{ButtonID: button}, "", s.Now(wall)); err != nil {
		t.Fatal(err)
	}
}

func TestEnrollmentRules(t *testing.T) {
	s := DemoState()
	wall := time.Now()
	labouring := s.Encounters[0]
	_, err := s.EnrollFollowUp(nurse, labouring.ID, FollowUpInput{Phone: "9876543210", Consent: true}, settings, s.Now(wall))
	requireFault(t, err, "FOLLOWUP_NOT_ELIGIBLE")

	s, e, wall := deliveredMother(t)
	now := s.Now(wall)
	_, err = s.EnrollFollowUp(nurse, e.ID, FollowUpInput{Phone: "9876543210"}, settings, now)
	requireFault(t, err, "CONSENT_REQUIRED")
	for _, bad := range []string{"12345", "5876543210", "+1 650 555 1234", "98765x43210"} {
		_, err = s.EnrollFollowUp(nurse, e.ID, FollowUpInput{Phone: bad, Consent: true}, settings, now)
		requireFault(t, err, "INVALID_PHONE")
	}
	_, err = s.EnrollFollowUp(Actor{ID: "obs", Role: "observer"}, e.ID, FollowUpInput{Phone: "9876543210", Consent: true}, settings, now)
	requireFault(t, err, "READ_ONLY")

	f := enroll(t, s, e, wall)
	if f.Phone != "+919876543210" || f.Language != "hi-IN" || f.ASHA.Phone != "+919123456789" || len(f.CheckIns) != 4 {
		t.Fatalf("enrolment: %+v", f)
	}
	for i, hours := range []int{24, 48, 168, 1008} {
		if got := f.CheckIns[i].DueAt.Sub(now.Time); got != time.Duration(hours)*time.Hour {
			t.Errorf("check-in %d due after %v", i, got)
		}
	}
	_, err = s.EnrollFollowUp(nurse, e.ID, FollowUpInput{Phone: "9876543210", Consent: true}, settings, now)
	requireFault(t, err, "FOLLOWUP_EXISTS")
	for _, row := range s.Audit {
		if row["type"] == "followup_enrolled" {
			for _, v := range row {
				if s, ok := v.(string); ok && strings.Contains(s, "43210") {
					t.Fatal("audit rows must not hold the phone number")
				}
			}
		}
	}
}

func TestSafeCheckInConversation(t *testing.T) {
	s, e, wall := deliveredMother(t)
	f := enroll(t, s, e, wall)
	if s.FollowUpWork(s.Now(wall)) {
		t.Fatal("nothing is due at discharge")
	}
	advance(t, s, 24*60-1, wall)
	if s.FollowUpWork(s.Now(wall)) {
		t.Fatal("check-in started a minute early")
	}
	advance(t, s, 1, wall)
	if !s.FollowUpWork(s.Now(wall)) {
		t.Fatal("check-in did not start at 24 h")
	}
	sent := sendAll(t, s, wall)
	if len(sent) != 1 {
		t.Fatalf("opening: %d messages", len(sent))
	}
	opening := sent[0].Message
	if !opening.Template || opening.Kind != "opening" || opening.Question != "bleeding" || len(opening.Buttons) != 2 ||
		!strings.HasPrefix(opening.Text, "नमस्ते Meena। District Hospital Sitapur") || opening.Buttons[0].Title != "हाँ" {
		t.Fatalf("opening message: %+v", opening)
	}
	for range FollowUpQuestions {
		tap(t, s, f, "no", wall)
	}
	sent = sendAll(t, s, wall)
	kinds := []string{}
	for _, o := range sent {
		kinds = append(kinds, o.Message.Kind)
		if o.Message.Template {
			t.Fatal("after her first reply the session is open: no templates")
		}
	}
	if !slices.Equal(kinds, []string{"question", "question", "question", "safe"}) {
		t.Fatalf("conversation: %v", kinds)
	}
	c := f.CheckIns[0]
	if c.Status != "completed" || c.Outcome != "safe" || len(c.Answers) != 4 || len(s.CommunityTasks) != 0 {
		t.Fatalf("check-in: %+v, tasks %d", c, len(s.CommunityTasks))
	}
}

func TestDangerSignAlertsTheASHAOnce(t *testing.T) {
	s, e, wall := deliveredMother(t)
	f := enroll(t, s, e, wall)
	advance(t, s, 24*60, wall)
	s.FollowUpWork(s.Now(wall))
	sendAll(t, s, wall)
	tap(t, s, f, "yes", wall) // heavy bleeding
	if len(s.CommunityTasks) != 1 {
		t.Fatal("a danger sign must raise a task at once, not after the last question")
	}
	task := s.CommunityTasks[0]
	if task.Priority != "urgent" || task.Kind != "danger_sign" || !slices.Equal(task.DangerSigns, []string{"bleeding"}) ||
		task.ASHA == nil || task.ASHA.Name != "Kamla" {
		t.Fatalf("task: %+v", task)
	}
	tap(t, s, f, "no", wall)
	tap(t, s, f, "no", wall)
	tap(t, s, f, "yes", wall) // baby signs
	if len(s.CommunityTasks) != 1 || !slices.Equal(task.DangerSigns, []string{"bleeding", "baby"}) || task.Version != 2 {
		t.Fatalf("second sign must update the same task: %+v", task)
	}
	var danger []string
	for _, m := range f.Messages {
		if m.Kind == "danger" {
			danger = append(danger, m.Text)
		}
	}
	if len(danger) != 1 || !strings.Contains(danger[0], "108") || !strings.Contains(danger[0], "अस्पताल") {
		t.Fatalf("danger advice: %q", danger)
	}
	if c := f.CheckIns[0]; c.Outcome != "danger" || c.Status != "completed" {
		t.Fatalf("outcome %s", c.Outcome)
	}
	if slices.ContainsFunc(f.Messages, func(m *FollowUpMessage) bool { return m.Kind == "safe" }) {
		t.Fatal("never reassure after a danger sign")
	}
}

func TestUnclearRepliesAreAskedAgainThenRecorded(t *testing.T) {
	s, e, wall := deliveredMother(t)
	f := enroll(t, s, e, wall)
	advance(t, s, 24*60, wall)
	s.FollowUpWork(s.Now(wall))
	reply := func(text string) {
		if _, err := s.ReceiveFollowUpReply(nurse, f.ID, ReplyInput{Text: text}, "unclear", s.Now(wall)); err != nil {
			t.Fatal(err)
		}
	}
	reply("pata nahi")
	c := f.CheckIns[0]
	if c.Current != 0 || c.Unclear != 1 || f.Messages[len(f.Messages)-2].Kind != "unclear" {
		t.Fatal("first unclear reply must be asked again")
	}
	reply("hmm")
	if c.Current != 1 || c.Answers[0].Answer != "unclear" {
		t.Fatalf("second unclear reply is recorded and moves on: %+v", c.Answers)
	}
	for range 3 {
		tap(t, s, f, "no", wall)
	}
	if c.Outcome != "unclear" || len(s.CommunityTasks) != 1 || s.CommunityTasks[0].Kind != "unclear" ||
		s.CommunityTasks[0].Priority != "routine" {
		t.Fatalf("unclear answers need a routine visit: %s %+v", c.Outcome, s.CommunityTasks)
	}
}

func TestSilenceRemindsThenHandsOverToTheASHA(t *testing.T) {
	s, e, wall := deliveredMother(t)
	f := enroll(t, s, e, wall)
	advance(t, s, 24*60, wall)
	s.FollowUpWork(s.Now(wall))
	advance(t, s, 6*60, wall)
	if !s.FollowUpWork(s.Now(wall)) {
		t.Fatal("no reminder after six quiet hours")
	}
	last := f.Messages[len(f.Messages)-1]
	if last.Kind != "reminder" || !last.Template {
		t.Fatalf("a reminder before any reply must be a template: %+v", last)
	}
	if s.FollowUpWork(s.Now(wall)) {
		t.Fatal("only one reminder")
	}
	advance(t, s, 6*60, wall)
	s.FollowUpWork(s.Now(wall))
	c := f.CheckIns[0]
	if c.Status != "no_response" || c.Outcome != "unreachable" || len(s.CommunityTasks) != 1 ||
		s.CommunityTasks[0].Kind != "unreachable" {
		t.Fatalf("silent mother: %+v tasks %+v", c, s.CommunityTasks)
	}
	// The next check-in still happens.
	advance(t, s, 12*60, wall)
	s.FollowUpWork(s.Now(wall))
	if f.CheckIns[1].Status != "in_progress" {
		t.Fatal("48 h check-in did not start")
	}
}

func TestOutboxOrderRetryAndPermanentFailure(t *testing.T) {
	s, e, wall := deliveredMother(t)
	f := enroll(t, s, e, wall)
	advance(t, s, 24*60, wall)
	s.FollowUpWork(s.Now(wall))
	sendAll(t, s, wall)
	tap(t, s, f, "yes", wall) // queues danger advice, then the next question
	ms := wall.UnixMilli()
	// The ASHA's conversation is separate (TestASHAIsMessagedAndCanAcknowledge);
	// this test follows the mother's.
	claim := func(at int64) []Outbound {
		var out []Outbound
		for _, o := range s.ClaimOutbound(at, 10) {
			if o.Recipient == "" {
				out = append(out, o)
			}
		}
		return out
	}
	first := claim(ms)
	if len(first) != 1 || first[0].Message.Kind != "danger" {
		t.Fatalf("one message in flight per mother, oldest first: %+v", first)
	}
	if again := claim(ms); len(again) != 0 {
		t.Fatal("a leased message blocks the queue")
	}
	if again := claim(ms + sendLease.Milliseconds()); len(again) != 1 || again[0].Message.Attempts != 2 {
		t.Fatal("an expired lease is reclaimed")
	}
	id := first[0].Message.ID
	s.RecordSend(f.ID, id, "", "timeout", ms, s.Now(wall))
	if got := claim(ms); len(got) != 0 {
		t.Fatal("a failed message waits for its back-off")
	}
	retry := claim(ms + 10*60_000)
	if len(retry) != 1 || retry[0].Message.Attempts != 3 {
		t.Fatalf("retry: %+v", retry)
	}
	s.RecordSend(f.ID, id, "", "invalid recipient", ms, s.Now(wall))
	c := f.CheckIns[0]
	if c.Status != "no_response" || len(s.CommunityTasks) != 2 || s.CommunityTasks[1].Kind != "unreachable" {
		t.Fatalf("permanent failure: %+v tasks %d", c, len(s.CommunityTasks))
	}
	for _, m := range f.Messages {
		if m.Direction == "out" && m.Recipient == "" && m.CheckInID == c.ID && m.Status == "queued" {
			t.Fatal("messages after a permanent failure are cancelled")
		}
	}
}

// TestASHAIsMessagedAndCanAcknowledge covers BFR-FUP-08: a danger sign
// sends the ASHA an urgent message in her language naming the sign and the
// mother's number; her "I am going" reply acknowledges the task; a failure
// to reach her leaves the mother's check-in untouched.
func TestASHAIsMessagedAndCanAcknowledge(t *testing.T) {
	s, e, wall := deliveredMother(t)
	f, err := s.EnrollFollowUp(nurse, e.ID, FollowUpInput{Phone: "98765 43210", Consent: true,
		ASHA: &ASHA{Name: "Kamla", Phone: "91234 56789", Language: "ta-IN"}}, settings, s.Now(wall))
	if err != nil {
		t.Fatal(err)
	}
	advance(t, s, 24*60, wall)
	s.FollowUpWork(s.Now(wall))
	sendAll(t, s, wall)
	tap(t, s, f, "yes", wall) // heavy bleeding
	task := s.CommunityTasks[0]
	if task.Notification != "queued" {
		t.Fatalf("task notification: %q", task.Notification)
	}
	sent := sendAll(t, s, wall)
	var alert *Outbound
	for i := range sent {
		if sent[i].Recipient == "asha" {
			alert = &sent[i]
		}
	}
	if alert == nil || alert.To != "+919123456789" || alert.Locale != "ta-IN" || alert.Message.Kind != "asha_urgent" ||
		!alert.Message.Template || len(alert.Message.Params) != 5 {
		t.Fatalf("ASHA alert: %+v", alert)
	}
	for _, want := range []string{"Kamla", "Meena", "அதிக இரத்தப்போக்கு", "+919876543210", "District Hospital Sitapur"} {
		if !strings.Contains(alert.Message.Text, want) {
			t.Errorf("ASHA alert lacks %q: %s", want, alert.Message.Text)
		}
	}
	if task.Notification != "sent" {
		t.Fatalf("after send: %q", task.Notification)
	}
	if s.RecordDeliveryStatus("sim-"+alert.Message.ID, "read"); task.Notification != "read" {
		t.Fatalf("delivery receipt: %q", task.Notification)
	}
	// A second danger sign in the same check-in updates the task but does
	// not message her again.
	tap(t, s, f, "yes", wall)
	if again := sendAll(t, s, wall); slices.ContainsFunc(again, func(o Outbound) bool { return o.Recipient == "asha" }) {
		t.Fatal("one alert per task")
	}

	// Only her phone can acknowledge, and only once.
	button := alert.Message.Buttons[0].ID
	id, ok := ParseTaskButton(button)
	if !ok || id != task.ID {
		t.Fatalf("button %q", button)
	}
	if _, err := s.ASHAResponds("+919876543210", id, s.Now(wall)); err == nil {
		t.Fatal("the mother's phone must not acknowledge the ASHA's task")
	}
	if done, err := s.ASHAResponds("+919123456789", id, s.Now(wall)); err != nil || !done || task.Status != "acknowledged" {
		t.Fatalf("acknowledge: %v %v %s", done, err, task.Status)
	}
	if done, _ := s.ASHAResponds("+919123456789", id, s.Now(wall)); done {
		t.Fatal("a repeated tap is a no-op")
	}
	thanks := sendAll(t, s, wall)
	if len(thanks) != 1 || thanks[0].Message.Kind != "asha_thanks" || thanks[0].Message.Template {
		t.Fatalf("thanks: %+v", thanks)
	}

	// The mother's next check-in is unaffected when the ASHA cannot be
	// reached: the routine alert fails, the task stays open.
	advance(t, s, 24*60, wall)
	s.FollowUpWork(s.Now(wall))
	sendAll(t, s, wall)
	advance(t, s, 12*60, wall) // silence: unreachable, routine task
	s.FollowUpWork(s.Now(wall))
	ms := wall.UnixMilli()
	for range maxSendAttempts {
		for _, o := range s.ClaimOutbound(ms, 10) {
			if o.Recipient == "asha" {
				s.RecordSend(o.FollowUpID, o.Message.ID, "", "recipient not on WhatsApp", ms, s.Now(wall))
			}
		}
		ms += 10 * 60_000
	}
	routine := s.CommunityTasks[len(s.CommunityTasks)-1]
	if routine.Kind != "unreachable" || routine.Notification != "failed" || routine.Status != "open" {
		t.Fatalf("failed ASHA message: %+v", routine)
	}
	if f.Status != "active" || f.CheckIns[2].Status != "scheduled" {
		t.Fatal("a failed ASHA message must not end the follow-up")
	}
}

func TestASHAWithoutPhoneIsNotMessaged(t *testing.T) {
	s, e, wall := deliveredMother(t)
	f, err := s.EnrollFollowUp(nurse, e.ID, FollowUpInput{Phone: "98765 43210", Consent: true,
		ASHA: &ASHA{Name: "Kamla"}}, settings, s.Now(wall))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnrollFollowUp(nurse, e.ID, FollowUpInput{Phone: "98765 43210", Consent: true,
		ASHA: &ASHA{Name: "Kamla", Phone: "98765 43210"}}, settings, s.Now(wall)); err == nil {
		t.Fatal("the ASHA's number must differ from the mother's")
	}
	advance(t, s, 24*60, wall)
	s.FollowUpWork(s.Now(wall))
	sendAll(t, s, wall)
	tap(t, s, f, "yes", wall)
	if s.CommunityTasks[0].Notification != "" || slices.ContainsFunc(f.Messages, func(m *FollowUpMessage) bool { return m.Recipient == "asha" }) {
		t.Fatal("no phone, no message: the task is in the app only")
	}
}

func TestRepliesAreIdempotentAndStaleTapsIgnored(t *testing.T) {
	s, e, wall := deliveredMother(t)
	f := enroll(t, s, e, wall)
	advance(t, s, 24*60, wall)
	s.FollowUpWork(s.Now(wall))
	c := f.CheckIns[0]
	button := c.ID + ":bleeding:no"
	for range 2 {
		if _, err := s.ReceiveFollowUpReply(nurse, f.ID, ReplyInput{ButtonID: button, ProviderID: "wamid.1"}, "", s.Now(wall)); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.Answers) != 1 {
		t.Fatal("a redelivered webhook must not answer twice")
	}
	if _, err := s.ReceiveFollowUpReply(nurse, f.ID, ReplyInput{ButtonID: button, ProviderID: "wamid.2"}, "", s.Now(wall)); err != nil {
		t.Fatal(err)
	}
	if len(c.Answers) != 1 || c.Current != 1 {
		t.Fatal("a second tap on an answered question is ignored")
	}
	_, err := s.ReceiveFollowUpReply(nurse, f.ID, ReplyInput{}, "", s.Now(wall))
	requireFault(t, err, "REPLY_REQUIRED")
}

func TestStopAndTaskLifecycle(t *testing.T) {
	s, e, wall := deliveredMother(t)
	f := enroll(t, s, e, wall)
	advance(t, s, 24*60, wall)
	s.FollowUpWork(s.Now(wall))
	tap(t, s, f, "yes", wall)
	task := s.CommunityTasks[0]
	now := s.Now(wall)
	_, err := s.RecordTaskEvent(nurse, task.ID, TaskEventInput{Type: "acknowledge", ExpectedVersion: 99}, now)
	requireFault(t, err, "STALE_TASK")
	if _, err = s.RecordTaskEvent(nurse, task.ID, TaskEventInput{Type: "acknowledge", ExpectedVersion: 1}, now); err != nil {
		t.Fatal(err)
	}
	_, err = s.RecordTaskEvent(nurse, task.ID, TaskEventInput{Type: "close", ExpectedVersion: 2}, now)
	requireFault(t, err, "NOTE_REQUIRED")
	if _, err = s.RecordTaskEvent(nurse, task.ID, TaskEventInput{Type: "close", ExpectedVersion: 2, Note: "Visited; brought to CHC"}, now); err != nil {
		t.Fatal(err)
	}
	_, err = s.RecordTaskEvent(nurse, task.ID, TaskEventInput{Type: "visited", ExpectedVersion: 3}, now)
	requireFault(t, err, "TASK_CLOSED")

	_, err = s.StopFollowUp(nurse, f.ID, StopInput{}, now)
	requireFault(t, err, "REASON_REQUIRED")
	if _, err = s.StopFollowUp(nurse, f.ID, StopInput{Reason: "Readmitted"}, now); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.CheckIns {
		if c.Status == "scheduled" || c.Status == "in_progress" {
			t.Fatal("stopping cancels every open check-in")
		}
	}
	if len(s.ClaimOutbound(wall.UnixMilli(), 10)) != 0 {
		t.Fatal("stopping cancels unsent messages")
	}
	_, err = s.StopFollowUp(nurse, f.ID, StopInput{Reason: "again"}, now)
	requireFault(t, err, "FOLLOWUP_INACTIVE")
}

func TestDeliveryReceiptsOnlyMoveForward(t *testing.T) {
	s, e, wall := deliveredMother(t)
	f := enroll(t, s, e, wall)
	advance(t, s, 24*60, wall)
	s.FollowUpWork(s.Now(wall))
	sendAll(t, s, wall)
	pid := f.Messages[0].ProviderID
	if !s.RecordDeliveryStatus(pid, "read") || s.RecordDeliveryStatus(pid, "delivered") || f.Messages[0].Status != "read" {
		t.Fatalf("receipt order: %s", f.Messages[0].Status)
	}
	got, err := s.ActiveFollowUpByPhone("+919876543210")
	if err != nil || got.ID != f.ID {
		t.Fatal("inbound routing by phone")
	}
	_, err = s.ActiveFollowUpByPhone("+919999999999")
	requireFault(t, err, "FOLLOWUP_NOT_FOUND")
}

// TestConversationIsShownInTheNursesLanguage covers BFR-FUP-12: a Hindi
// conversation reads in English for an English-speaking nurse.
func TestConversationIsShownInTheNursesLanguage(t *testing.T) {
	s, e, wall := deliveredMother(t)
	f := enroll(t, s, e, wall)
	advance(t, s, 24*60, wall)
	s.FollowUpWork(s.Now(wall))
	sendAll(t, s, wall)
	tap(t, s, f, "no", wall)
	en := f.Translations("en-IN")
	opening, reply := f.Messages[0], f.Messages[1]
	if reply.Direction != "in" || !strings.Contains(en[opening.ID], "Meena") || strings.ContainsAny(en[opening.ID], "नमस्ते") ||
		en[reply.ID] != i18n.Get("en-IN").FollowUpText("no") {
		t.Fatalf("translations: %+v (messages %+v)", en, f.Messages)
	}
	if opening.Language != "hi-IN" || !strings.HasPrefix(opening.Text, "नमस्ते") {
		t.Fatal("the mother's own messages are unchanged")
	}
	if len(f.Translations("hi-IN")) != 0 {
		t.Fatal("her own language needs no translation")
	}
}
