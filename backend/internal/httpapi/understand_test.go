package httpapi_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

type interpreted struct {
	Intent   string `json:"intent"`
	Code     string `json:"code"`
	Bed      int    `json:"bed"`
	EmptyBed int    `json:"emptyBed"`
	Proposal *struct {
		Entries []struct {
			Bed      int `json:"bed"`
			Readings []struct {
				Field string `json:"field"`
				Value any    `json:"value"`
			} `json:"readings"`
		} `json:"entries"`
	} `json:"proposal"`
}

// TestModelReadsCommandsAndAsksOnlyForWhatIsMissing covers BFR-LNG-21.
func TestModelReadsCommandsAndAsksOnlyForWhatIsMissing(t *testing.T) {
	model := &fakeModel{readings: map[string]string{
		"She said: Heartrate 140, Bed 3": `{"intent":"record","bed":3,"readings":[{"field":"fhr","value":140,"value2":null,"text":""}]}`,
		"She said: Bed 3":                `{"intent":"record","bed":3,"readings":[]}`,
		"She said: pulse 88":             `{"intent":"record","bed":0,"readings":[{"field":"pulse","value":88,"value2":null,"text":""}]}`,
		"She said: FHR 132":              `{"intent":"record","bed":0,"readings":[{"field":"fhr","value":132,"value2":null,"text":""}]}`,
		"She said: bed two":              `{"intent":"record","bed":2,"readings":[]}`,
		"She said: bed 4 dhadkan":        `{"intent":"record","bed":4,"readings":[{"field":"fhr","value":150,"value2":null,"text":""}]}`,
		"She said: Bed 5, FHR 140":       `{"intent":"record","bed":5,"readings":[{"field":"fhr","value":140,"value2":null,"text":""}]}`,
	}}
	llm := httptest.NewServer(model)
	defer llm.Close()
	a, _, _ := newCareAPI(t, "")
	a.send(t, "PUT", "/settings", []byte(fmt.Sprintf(`{"llmUrl":%q}`, llm.URL)), nil).require(t, 200)
	say := func(session, text string) interpreted {
		t.Helper()
		return parsed[interpreted](t, a.post(t, "/voice/interpret", map[string]any{"sessionId": session, "transcript": text,
			"language": "auto", "fallbackLanguage": "en-IN"}))
	}
	// Bed named last.
	r := say("s1", "Heartrate 140, Bed 3")
	if r.Intent != "record" || r.Proposal == nil || r.Proposal.Entries[0].Bed != 3 || r.Proposal.Entries[0].Readings[0].Value != 140.0 {
		t.Fatalf("bed last: %+v", r)
	}
	// Only the bed: ask for the reading (no bed buttons), then complete it.
	if r := say("s2", "Bed 3"); r.Intent != "clarify" || r.Code != "READING_REQUIRED" || r.Bed != 3 {
		t.Fatalf("bed only: %+v", r)
	}
	if r := say("s2", "pulse 88"); r.Proposal == nil || r.Proposal.Entries[0].Bed != 3 || r.Proposal.Entries[0].Readings[0].Field != "pulse" {
		t.Fatalf("completed with the reading: %+v", r)
	}
	// Only the reading: ask for the bed, then complete it.
	if r := say("s3", "FHR 132"); r.Code != "BED_REQUIRED" {
		t.Fatalf("reading only: %+v", r)
	}
	if r := say("s3", "bed two"); r.Proposal == nil || r.Proposal.Entries[0].Bed != 2 || r.Proposal.Entries[0].Readings[0].Value != 132.0 {
		t.Fatalf("completed with the bed: %+v", r)
	}
	// A number the nurse never said is not accepted: she is asked again.
	if r := say("s4", "bed 4 dhadkan"); r.Proposal != nil || r.Code != "READING_REQUIRED" {
		t.Fatalf("an invented 150 must not be charted: %+v", r)
	}
	// An empty bed is named.
	if r := say("s5", "Bed 5, FHR 140"); r.Code != "BED_REQUIRED" || r.EmptyBed != 5 {
		t.Fatalf("empty bed: %+v", r)
	}
	// The model down: the grammar still charts.
	llm.Close()
	if r := say("s6", "Bed 2, FHR 136"); r.Proposal == nil || r.Proposal.Entries[0].Bed != 2 {
		t.Fatalf("fallback to the grammar: %+v", r)
	}
	if !strings.Contains(strings.Join(model.calls, "|"), "Waiting for completion: fhr 132") {
		t.Fatal("the model is told what an earlier command already gave")
	}
}

// TestRemarksGetAReplyAndCanBeSavedAsNotes covers BFR-LNG-22: "Meena is on
// emergency" is not met with "that is not on the chart".
func TestRemarksGetAReplyAndCanBeSavedAsNotes(t *testing.T) {
	model := &fakeModel{readings: map[string]string{
		"She said: Meena is on emergency": `{"intent":"note","bed":3,"readings":[],"urgent":true,"reply":"Meena in bed 3 is on emergency. Call the doctor now."}`,
		"She said: good morning":          `{"intent":"other","bed":0,"readings":[],"urgent":false,"reply":"Good morning. Say a bed and a reading to chart it."}`,
	}}
	llm := httptest.NewServer(model)
	defer llm.Close()
	a, _, _ := newCareAPI(t, "")
	a.send(t, "PUT", "/settings", []byte(fmt.Sprintf(`{"llmUrl":%q}`, llm.URL)), nil).require(t, 200)
	type reply struct {
		Intent, Kind, Reply, Name, EncounterID, Said string
		Urgent                                       bool
		Bed                                          int
	}
	say := func(text string) reply {
		t.Helper()
		return parsed[reply](t, a.post(t, "/voice/interpret", map[string]any{"sessionId": "n1", "transcript": text,
			"language": "auto", "fallbackLanguage": "en-IN"}))
	}
	r := say("Meena is on emergency")
	if r.Intent != "assistant" || r.Kind != "note" || r.Bed != 3 || r.Name != "Meena" || !r.Urgent ||
		!strings.Contains(r.Reply, "doctor") || r.EncounterID == "" {
		t.Fatalf("note: %+v", r)
	}
	// Saving it is the nurse's choice, in her own words.
	a.post(t, "/encounters/"+r.EncounterID+"/notes", map[string]any{"text": r.Said, "language": "en-IN",
		"kind": "progress", "source": "dictated"}).require(t, 201)
	report := a.send(t, "GET", "/encounters/"+r.EncounterID+"/report", nil, nil)
	if !strings.Contains(string(report.body), "Meena is on emergency") {
		t.Fatal("the note is on her chart")
	}
	if r := say("good morning"); r.Intent != "assistant" || r.Kind != "other" || r.Reply == "" {
		t.Fatalf("other: %+v", r)
	}
}

// TestQuestionsAreAnsweredAloudFromTheChart covers BFR-LNG-25: any
// question is answered from the chart, and an answer with a number the
// chart does not have is never spoken (the fixed summary answers instead).
func TestQuestionsAreAnsweredAloudFromTheChart(t *testing.T) {
	model := &fakeModel{readings: map[string]string{
		"She said: who needs attention":       `{"intent":"question","bed":0,"readings":[],"urgent":false,"reply":""}`,
		"The nurse asks: who needs attention": `{"answer":"Pooja in bed 4 has a cervical progress review open.","english":"Pooja in bed 4 has a cervical progress review open.","bed":4}`,
		"She said: status of bed 3":           `{"intent":"query","bed":3,"readings":[],"urgent":false,"reply":""}`,
		"The nurse asks: status of bed 3":     `{"answer":"Meena in bed 3: heart rate 999.","english":"x","bed":3}`,
	}}
	llm := httptest.NewServer(model)
	defer llm.Close()
	a, _, _ := newCareAPI(t, "")
	a.send(t, "PUT", "/settings", []byte(fmt.Sprintf(`{"llmUrl":%q}`, llm.URL)), nil).require(t, 200)
	type reply struct {
		Intent, Kind, Reply string
		Bed                 int
		Answer              map[string]string
	}
	say := func(text string) reply {
		t.Helper()
		return parsed[reply](t, a.post(t, "/voice/interpret", map[string]any{"sessionId": "q", "transcript": text,
			"language": "auto", "fallbackLanguage": "en-IN"}))
	}
	if r := say("who needs attention"); r.Intent != "assistant" || r.Kind != "answer" || r.Bed != 4 || !strings.Contains(r.Reply, "Pooja") {
		t.Fatalf("question: %+v", r)
	}
	// 999 is not on the chart: the template summary answers instead.
	if r := say("status of bed 3"); r.Intent != "query" || strings.Contains(r.Answer["en-IN"], "999") || !strings.Contains(r.Answer["en-IN"], "Meena") {
		t.Fatalf("unchecked answer must not be spoken: %+v", r)
	}
}
