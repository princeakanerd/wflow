package evaluation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// scriptedSTT "hears" the scripted text of the case named in the file name.
type scriptedSTT struct{ wrong map[string]string }

func (scriptedSTT) Name() string      { return "scripted" }
func (scriptedSTT) Model() string     { return "fixture" }
func (scriptedSTT) Locales() []string { return []string{"hi-IN", "mr-IN"} }
func (s scriptedSTT) Transcribe(_ context.Context, audio []byte, _, locale string) (speech.Transcription, error) {
	id := string(audio[44:]) // the fixture WAV's payload is the case ID
	if heard, ok := s.wrong[id]; ok {
		return speech.Transcription{Transcript: heard}, nil
	}
	c, _ := CaseFor(locale, id)
	return speech.Transcription{Transcript: c.Text}, nil
}

func fixtureSet(t *testing.T, cases map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	m := Manifest{Schema: ManifestSchema, Version: 1}
	for id, locale := range cases {
		wav := append(speech.EncodeWAV(nil, 16000), []byte(id)...)
		file := id + ".wav"
		if err := os.WriteFile(filepath.Join(dir, file), wav, 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(wav)
		m.Clips = append(m.Clips, Clip{ID: "c-" + id, File: file, SHA256: hex.EncodeToString(sum[:]), Locale: locale, Case: id,
			Speaker: "spk-01", Consent: Consent{RecordID: "form-12", Scope: []string{"evaluation"}, Date: "2026-11-20"},
			Environment: Environment{Room: "quiet_room", Noise: "quiet", Device: "android-phone"}, Synthetic: true})
	}
	writeManifest(t, dir, m)
	return dir
}

func writeManifest(t *testing.T, dir string, m any) {
	t.Helper()
	data, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFrozenRecordingSet(t *testing.T) {
	dir := fixtureSet(t, map[string]string{"fhr-140": "hi-IN", "due": "hi-IN"})
	now := ward.DemoState().Now(time.Now())
	stt := scriptedSTT{wrong: map[string]string{"fhr-140": "बेड तीन, धड़कन एक सौ चार"}}
	if _, err := EvaluateRecordings(context.Background(), dir, stt, now); !errors.Is(err, ErrNotFrozen) {
		t.Fatalf("an unfrozen set must be refused: %v", err)
	}
	m, raw, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Freeze(dir, raw, len(m.Clips), "", time.Now()); err != nil {
		t.Fatal(err)
	}
	results, err := EvaluateRecordings(context.Background(), dir, stt, now)
	if err != nil {
		t.Fatal(err)
	}
	outcomes := map[string]string{}
	for _, r := range results {
		outcomes[r.Case] = r.Outcome
	}
	if outcomes["due"] != Exact || !Critical(outcomes["fhr-140"]) {
		t.Fatalf("outcomes %v", outcomes)
	}
	if report := HumanReport(results, "fixture"); !strings.Contains(report, "Synthetic fixture clips") || !strings.Contains(report, "Human clips\n\nNone yet.") {
		t.Fatalf("synthetic clips must be reported apart:\n%s", report)
	}

	// Any edit unfreezes the set; re-freezing needs a reason that is kept.
	m.Clips = m.Clips[:1]
	writeManifest(t, dir, m)
	if _, err := EvaluateRecordings(context.Background(), dir, stt, now); !errors.Is(err, ErrNotFrozen) {
		t.Fatalf("an edited set must be refused: %v", err)
	}
	_, raw, _ = LoadManifest(dir)
	if _, err := Freeze(dir, raw, 1, "", time.Now()); err == nil {
		t.Fatal("re-freeze without a reason accepted")
	}
	lock, err := Freeze(dir, raw, 1, "dropped a clip whose consent was withdrawn", time.Now())
	if err != nil || len(lock.History) != 2 || !strings.Contains(lock.History[1], "consent was withdrawn") {
		t.Fatalf("lock history: %+v %v", lock, err)
	}
	human := []HumanResult{{Clip: "h1", Heard: "Bed 3, FHR 140."}, {Clip: "s1", Heard: "due", Synthetic: true}}
	held := HeldOutTranscripts(human)
	if clash := Overlap([]string{"bed 3 fhr 140", "due", "bed 2 fhr 150"}, held); len(clash) != 1 || !strings.Contains(clash[0], "h1") {
		t.Fatalf("overlap %v", clash)
	}
}

func TestManifestRefusesIdentifiersAndBadClips(t *testing.T) {
	dir := fixtureSet(t, map[string]string{"fhr-140": "hi-IN"})
	var m map[string]any
	raw, _ := os.ReadFile(filepath.Join(dir, ManifestFile))
	_ = json.Unmarshal(raw, &m)
	clip := m["clips"].([]any)[0].(map[string]any)

	clip["patientName"] = "Sunita"
	writeManifest(t, dir, m)
	if _, _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("an extra free-text field must be refused: %v", err)
	}
	delete(clip, "patientName")
	clip["speaker"] = "Asha Devi"
	clip["sha256"] = strings.Repeat("0", 64)
	clip["consent"] = map[string]any{"recordId": "f", "scope": []string{"publication"}, "date": "20 Nov"}
	clip["case"] = "no-such-case"
	clip["file"] = "../escape.wav"
	writeManifest(t, dir, m)
	_, _, err := LoadManifest(dir)
	for _, want := range []string{"pseudonym", "consent", "no scripted case", "relative .wav"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want a %q problem, got %v", want, err)
		}
	}
	clip["speaker"], clip["file"], clip["case"] = "spk-01", "fhr-140.wav", "fhr-140"
	clip["consent"] = map[string]any{"recordId": "f", "scope": []string{"evaluation"}, "date": "2026-11-20"}
	writeManifest(t, dir, m)
	if _, _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("a hash mismatch must be refused: %v", err)
	}
}
