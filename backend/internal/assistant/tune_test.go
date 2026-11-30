package assistant

import "testing"

// TestTuneOnlyForReasoningModels: the local model's request is unchanged; a
// hosted reasoning model gets reasoning_effort and room to think.
func TestTuneOnlyForReasoningModels(t *testing.T) {
	plain := (&Client{}).tune(map[string]any{"max_tokens": 300})
	if _, ok := plain["reasoning_effort"]; ok || plain["max_tokens"] != 300 {
		t.Fatalf("local body changed: %v", plain)
	}
	hosted := (&Client{Reasoning: "low"}).tune(map[string]any{"max_tokens": 300})
	if hosted["reasoning_effort"] != "low" || hosted["max_tokens"] != 2348 {
		t.Fatalf("hosted body: %v", hosted)
	}
}
