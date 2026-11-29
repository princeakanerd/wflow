package httpapi_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"pehli-saans/backend/internal/fhir"
	"pehli-saans/backend/internal/httpapi"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/speech/sarvam"
	"pehli-saans/backend/internal/storage/sqlite"
	"pehli-saans/backend/internal/ward"
)

// recorder is a follow-up channel that remembers what it sent.
type recorder struct {
	mu   sync.Mutex
	sent []ward.Outbound
}

func (r *recorder) Name() string { return "whatsapp" }

func (r *recorder) Send(_ context.Context, m ward.Outbound) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, m)
	return "wamid." + m.Message.ID, nil
}

const webhookSecret = "app-secret-for-tests"

func newCareAPI(t *testing.T, webDir string) (testAPI, *service.Service, *recorder) {
	t.Helper()
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "ward.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	channel := &recorder{}
	app := service.New(store, sarvam.New(""), nil).WithFollowUps(service.FollowUpConfig{
		Channel: channel, EmergencyNumber: "108", WebhookSecret: webhookSecret, VerifyToken: "verify-me"})
	server := httptest.NewServer(httpapi.NewHandler(app, httpapi.Config{WebDir: webDir,
		Access: []httpapi.Credential{
			{Token: "nurse-test", Actor: ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}},
			{Token: "observer-test", Actor: ward.Actor{ID: "observer", Initials: "OB", Role: "observer"}},
		},
		Log: func(err error) { t.Errorf("unexpected server error: %v", err) },
	}))
	t.Cleanup(func() {
		server.Close()
		store.Close()
	})
	return testAPI{server.URL, store}, app, channel
}

func (a testAPI) raw(t *testing.T, method, path string, body string, headers map[string]string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, a.base+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func sign(body string) string {
	mac := hmac.New(sha256.New, []byte(webhookSecret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

type followUpList struct {
	Channel   string               `json:"channel"`
	FollowUps []ward.FollowUp      `json:"followUps"`
	Tasks     []ward.CommunityTask `json:"tasks"`
}

// TestPostpartumFollowUpEndToEnd covers BFR-FUP: a birth charted by voice,
// enrolment with consent, the 24 h check-in sent by the worker, a danger
// sign tapped in the simulator, an ASHA task, and a WhatsApp webhook reply.
func TestPostpartumFollowUpEndToEnd(t *testing.T) {
	a, app, channel := newCareAPI(t, "")
	a.post(t, "/demo/advance", map[string]int{"minutes": 12}).require(t, 200)
	born := a.confirm(t, asProposal(t, a.post(t, "/voice/interpret",
		map[string]any{"sessionId": "fu", "transcript": "Bed 1 baby hua, 10:52, ladki, roya"}))).Encounters[0]

	enroll := map[string]any{"phone": "98765 43210", "consent": true, "language": "hi-IN",
		"asha": map[string]string{"name": "Kamla", "village": "Mahmudabad"}}
	observer := a.send(t, "POST", "/encounters/"+born.ID+"/followup", mustJSON(t, enroll),
		map[string]string{"Authorization": "Bearer observer-test", "Idempotency-Key": "obs"})
	observer.require(t, 403)
	a.post(t, "/encounters/"+born.ID+"/followup", map[string]any{"phone": "98765 43210"}).require(t, 422)
	a.post(t, "/encounters/"+born.ID+"/followup", enroll, "enrol-1").require(t, 201)
	a.post(t, "/encounters/"+born.ID+"/followup", enroll, "enrol-1").require(t, 201) // idempotent replay
	if code := a.post(t, "/encounters/"+born.ID+"/followup", enroll).errorCode(t); code != "FOLLOWUP_EXISTS" {
		t.Fatalf("duplicate enrolment: %s", code)
	}

	a.post(t, "/demo/advance", map[string]int{"minutes": 24 * 60}).require(t, 200)
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(channel.sent) != 1 || !channel.sent[0].Message.Template || channel.sent[0].To != "+919876543210" {
		t.Fatalf("worker should send the opening template: %+v", channel.sent)
	}
	list := parsed[followUpList](t, a.get(t, "/followups"))
	f := list.FollowUps[0]
	if list.Channel != "whatsapp" || f.Messages[0].Status != "sent" || f.Messages[0].ProviderID == "" {
		t.Fatalf("follow-up after send: %+v", f.Messages)
	}
	checkIn := f.CheckIns[0]

	// The mother taps "yes" to heavy bleeding (simulator path).
	a.post(t, "/followups/"+f.ID+"/replies", map[string]string{"buttonId": checkIn.ID + ":bleeding:yes"}).require(t, 200)
	list = parsed[followUpList](t, a.get(t, "/followups"))
	if len(list.Tasks) != 1 || list.Tasks[0].Priority != "urgent" || list.Tasks[0].ASHA.Name != "Kamla" {
		t.Fatalf("ASHA task: %+v", list.Tasks)
	}
	task := list.Tasks[0]
	a.post(t, "/community-tasks/"+task.ID+"/events", map[string]any{"type": "acknowledge", "expectedVersion": task.Version}).require(t, 200)

	// Her next answer arrives through the signed WhatsApp webhook as text.
	if err := app.RunFollowUps(t.Context()); err != nil {
		t.Fatal(err)
	}
	body := `{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{"messages":[` +
		`{"from":"919876543210","id":"wamid.in1","type":"text","text":{"body":"नहीं"}}],` +
		`"statuses":[{"id":"wamid.` + f.Messages[0].ID + `","status":"read"}]}}]}]}`
	res, text := a.raw(t, "POST", "/webhooks/whatsapp", body, map[string]string{"X-Hub-Signature-256": "sha256=00"})
	if res.StatusCode != 401 {
		t.Fatalf("unsigned webhook: %d %s", res.StatusCode, text)
	}
	res, text = a.raw(t, "POST", "/webhooks/whatsapp", body, map[string]string{"X-Hub-Signature-256": sign(body)})
	if res.StatusCode != 200 || !strings.Contains(text, `"replies":1`) || !strings.Contains(text, `"receipts":1`) {
		t.Fatalf("webhook: %d %s", res.StatusCode, text)
	}
	list = parsed[followUpList](t, a.get(t, "/followups"))
	answers := list.FollowUps[0].CheckIns[0].Answers
	if len(answers) != 2 || answers[1].Question != "mother" || answers[1].Answer != "no" || list.FollowUps[0].Messages[0].Status != "read" {
		t.Fatalf("after webhook: %+v", answers)
	}

	// Meta's subscription handshake.
	res, text = a.raw(t, "GET", "/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=verify-me&hub.challenge=42", "", nil)
	if res.StatusCode != 200 || text != "42" {
		t.Fatalf("verify: %d %q", res.StatusCode, text)
	}
	if res, _ = a.raw(t, "GET", "/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=nope&hub.challenge=42", "", nil); res.StatusCode != 403 {
		t.Fatalf("wrong verify token: %d", res.StatusCode)
	}

	a.post(t, "/followups/"+f.ID+"/stop", map[string]string{"reason": "Readmitted"}).require(t, 200)
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestABHALinkAndFHIRExport(t *testing.T) {
	a, _, _ := newCareAPI(t, "")
	ward1 := parsed[ward.WardView](t, a.get(t, "/ward"))
	e := ward1.Beds[2].Encounter // Meena
	if code := a.post(t, "/encounters/"+e.ID+"/abha", map[string]string{"number": "1234"}).errorCode(t); code != "INVALID_ABHA_NUMBER" {
		t.Fatalf("invalid ABHA: %s", code)
	}
	linked := parsed[struct {
		Encounter ward.Encounter `json:"encounter"`
	}](t, a.post(t, "/encounters/"+e.ID+"/abha", map[string]string{"number": "91 2345 6789 0123", "address": "Meena.Devi@abdm"}))
	if linked.Encounter.ABHA == nil || linked.Encounter.ABHA.Number != "91-2345-6789-0123" || linked.Encounter.ABHA.Verified {
		t.Fatalf("link: %+v", linked.Encounter.ABHA)
	}
	audit := string(a.get(t, "/audit?type=abha_linked").body)
	if strings.Contains(audit, "6789-0123") || !strings.Contains(audit, "0123") {
		t.Fatalf("audit must mask the ABHA number: %s", audit)
	}
	res, body := a.raw(t, "GET", "/api/v1/encounters/"+e.ID+"/fhir", "", map[string]string{"Authorization": "Bearer nurse-test"})
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), fhir.MediaType) {
		t.Fatalf("fhir: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	for _, want := range []string{`"resourceType":"Bundle"`, `"type":"document"`, `"https://healthid.ndhm.gov.in"`, `"55283-6"`, `"15508-5"`} {
		if !strings.Contains(body, want) {
			t.Errorf("FHIR bundle lacks %s", want)
		}
	}
	a.get(t, "/encounters/nope/fhir").require(t, 404)
	a.get(t, "/encounters/"+e.ID+"/fhir?profile=us-core").require(t, 422)
	res, body = a.raw(t, "GET", "/api/v1/encounters/"+e.ID+"/fhir?profile=abdm", "", map[string]string{"Authorization": "Bearer nurse-test"})
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Disposition"), "discharge-summary-") {
		t.Fatalf("abdm export: %d %s", res.StatusCode, res.Header.Get("Content-Disposition"))
	}
	for _, want := range []string{fhir.ProfileDocumentBundle, fhir.ProfileDischargeSummary, `"373942005"`, `"versionId":"1"`} {
		if !strings.Contains(body, want) {
			t.Errorf("ABDM bundle lacks %s", want)
		}
	}
}

func TestSentinelInsightsEndpoint(t *testing.T) {
	a, _, _ := newCareAPI(t, "")
	insights := parsed[struct {
		Insights []ward.Insight `json:"insights"`
	}](t, a.get(t, "/insights"))
	if len(insights.Insights) != 1 || insights.Insights[0].Code != "REFERRAL_READY" || insights.Insights[0].Bed != 4 {
		t.Fatalf("Pooja's stalled labour prepares a packet: %+v", insights.Insights)
	}
	a.post(t, "/demo/advance", map[string]int{"minutes": 65}).require(t, 200)
	insights = parsed[struct {
		Insights []ward.Insight `json:"insights"`
	}](t, a.get(t, "/insights"))
	if insights.Insights[0].Code != "CERVIX_WATCH" || insights.Insights[0].Bed != 3 || insights.Insights[0].RemainingMinutes != 45 {
		t.Fatalf("countdowns sort first, soonest first: %+v", insights.Insights[0])
	}
}

func TestSameOriginWebApp(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>Pehli Saans</title>"), 0o644)
	os.WriteFile(filepath.Join(dir, "assets", "app-1a2b.js"), []byte("console.log(1)"), 0o644)
	os.WriteFile(filepath.Join(dir, "manifest.webmanifest"), []byte(`{"name":"Pehli Saans"}`), 0o644)
	a, _, _ := newCareAPI(t, dir)

	for _, path := range []string{"/", "/app/ward", "/features"} {
		res, body := a.raw(t, "GET", path, "", nil)
		if res.StatusCode != 200 || !strings.Contains(body, "Pehli Saans") || res.Header.Get("Content-Security-Policy") == "" ||
			res.Header.Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: %d %q %v", path, res.StatusCode, body, res.Header)
		}
	}
	res, _ := a.raw(t, "GET", "/assets/app-1a2b.js", "", nil)
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: %d %v", res.StatusCode, res.Header)
	}
	if res, _ = a.raw(t, "GET", "/manifest.webmanifest", "", nil); res.Header.Get("Content-Type") != "application/manifest+json" {
		t.Fatalf("manifest type: %s", res.Header.Get("Content-Type"))
	}
	if res, _ = a.raw(t, "GET", "/assets/missing.js", "", nil); res.StatusCode != 404 {
		t.Fatalf("missing asset: %d", res.StatusCode)
	}
	res, body := a.raw(t, "GET", "/api/v1/nope", "", map[string]string{"Authorization": "Bearer nurse-test"})
	if res.StatusCode != 404 || !strings.Contains(body, "NOT_FOUND") {
		t.Fatalf("API 404 must stay JSON: %d %s", res.StatusCode, body)
	}

	// The served app calls the API from its own origin without PEHLI_ORIGIN.
	headers := map[string]string{"Authorization": "Bearer nurse-test", "Content-Type": "application/json",
		"Idempotency-Key": "same-origin", "Origin": a.base}
	if res, body = a.raw(t, "POST", "/api/v1/demo/advance", `{"minutes":1}`, headers); res.StatusCode != 200 {
		t.Fatalf("same-origin write: %d %s", res.StatusCode, body)
	}
	headers["Origin"], headers["Idempotency-Key"] = "http://evil.example", "cross-origin"
	if res, _ = a.raw(t, "POST", "/api/v1/demo/advance", `{"minutes":1}`, headers); res.StatusCode != 403 {
		t.Fatalf("cross-origin write: %d", res.StatusCode)
	}
}
