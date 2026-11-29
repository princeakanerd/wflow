package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeModel answers like an OpenAI-compatible chat endpoint with a fixed
// reading per reply text, and counts calls.
type fakeModel struct {
	mu       sync.Mutex
	calls    []string
	readings map[string]string // reply substring -> JSON content
}

func (m *fakeModel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Messages []struct{ Content string } `json:"messages"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	user := req.Messages[len(req.Messages)-1].Content
	m.mu.Lock()
	m.calls = append(m.calls, user)
	m.mu.Unlock()
	content := `{"answer":"unclear","asked":false,"reply":""}`
	for k, v := range m.readings {
		if strings.Contains(user, k) {
			content = v
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": content}}}})
}

// TestAssistantReadsSentencesButNeverClearsADangerSign covers BFR-FUP-10.
func TestAssistantReadsSentencesButNeverClearsADangerSign(t *testing.T) {
	model := &fakeModel{readings: map[string]string{
		"चक्कर":  `{"answer":"yes","asked":false,"reply":""}`,
		"chawal": `{"answer":"unclear","asked":true,"reply":"हाँ, आप सादा खाना खा सकती हैं। तेज़ खून आए तो 108 पर कॉल करें।"}`,
		"theek":  `{"answer":"no","asked":false,"reply":""}`,
		"haan":   `{"answer":"no","asked":false,"reply":""}`,
	}}
	llm := httptest.NewServer(model)
	defer llm.Close()
	a, app, _ := newCareAPI(t, "")
	a.send(t, "PUT", "/settings", []byte(fmt.Sprintf(`{"llmUrl":%q,"llmModel":"test"}`, llm.URL)), nil).require(t, 200)
	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "llm", "transcript": "Bed 1 baby hua, 10:52, ladki, roya"}))).Encounters[0]
	a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210", "consent": true, "language": "hi-IN"}).require(t, 201)
	a.post(t, "/demo/advance", map[string]int{"minutes": 24 * 60}).require(t, 200)
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	f := parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0]
	reply := func(text string) {
		t.Helper()
		a.post(t, "/followups/"+f.ID+"/replies", map[string]string{"text": text}).require(t, 200)
	}
	// A question: answered in her language, then the same question again.
	reply("kya main chawal kha sakti hoon?")
	f = parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0]
	var kinds []string
	for _, m := range f.Messages {
		kinds = append(kinds, m.Kind)
	}
	if !strings.Contains(strings.Join(kinds, ","), "assistant") || !strings.Contains(f.Messages[len(f.Messages)-1].Text, "खून") {
		t.Fatalf("assistant reply then the question again: %v", kinds)
	}
	// A sentence describing danger is a "yes", read by the assistant.
	reply("खून थोड़ा है पर चक्कर बहुत आ रहे हैं")
	list := parsed[followUpList](t, a.get(t, "/followups"))
	ans := list.FollowUps[0].CheckIns[0].Answers
	if len(ans) != 1 || ans[0].Answer != "yes" || len(list.Tasks) != 1 {
		t.Fatalf("danger escalated: %+v tasks %d", ans, len(list.Tasks))
	}
	// A plain "haan" is decided by the rules; the model is not asked, and
	// could not have cleared it.
	calls := len(model.calls)
	reply("haan")
	ans = parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0].CheckIns[0].Answers
	if len(model.calls) != calls || ans[1].Answer != "yes" {
		t.Fatalf("rules decide a bare yes: calls %d→%d, %+v", calls, len(model.calls), ans[1])
	}
	// An unclear typed sentence the model reads as "no" is accepted.
	reply("sab theek chal raha hai, koi dikkat nahi")
	ans = parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0].CheckIns[0].Answers
	if ans[2].Answer != "no" {
		t.Fatalf("typed no: %+v", ans[2])
	}
	audit := string(a.get(t, "/audit?type=followup_answer").body)
	if !strings.Contains(audit, `"source":"assistant"`) || !strings.Contains(audit, `"source":"rules"`) {
		t.Fatalf("audit records who decided: %s", audit)
	}
	// Buttons never reach the model.
	calls = len(model.calls)
	f = parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0]
	a.post(t, "/followups/"+f.ID+"/replies", map[string]string{"buttonId": f.CheckIns[0].ID + ":baby:no"}).require(t, 200)
	if len(model.calls) != calls {
		t.Fatal("a button is never sent to the model")
	}
}

// TestAQuestionIsNotANo: a mother who asks "can I bathe?" in reply to the
// bleeding question has not said she is not bleeding.
func TestAQuestionIsNotANo(t *testing.T) {
	model := &fakeModel{readings: map[string]string{
		"nahane": `{"answer":"no","asked":true,"reply":"हाँ, आप नहा सकती हैं।"}`,
	}}
	llm := httptest.NewServer(model)
	defer llm.Close()
	a, app, _ := newCareAPI(t, "")
	a.send(t, "PUT", "/settings", []byte(fmt.Sprintf(`{"llmUrl":%q}`, llm.URL)), nil).require(t, 200)
	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "q", "transcript": "Bed 1 baby hua, 10:52, ladki, roya"}))).Encounters[0]
	a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210", "consent": true, "language": "hi-IN"}).require(t, 201)
	a.post(t, "/demo/advance", map[string]int{"minutes": 24 * 60}).require(t, 200)
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	f := parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0]
	a.post(t, "/followups/"+f.ID+"/replies", map[string]string{"text": "kya main nahane ja sakti hoon?"}).require(t, 200)
	f = parsed[followUpList](t, a.get(t, "/followups")).FollowUps[0]
	if len(f.CheckIns[0].Answers) != 0 || !strings.Contains(f.Messages[len(f.Messages)-1].Text, "खून") {
		t.Fatalf("answered, then the bleeding question again: %+v", f.CheckIns[0].Answers)
	}
}
