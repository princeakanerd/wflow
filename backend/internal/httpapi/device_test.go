package httpapi_test

import (
	"encoding/json"
	"testing"

	"pehli-saans/backend/internal/ward"
)

// TestDeviceRecordedOnEveryAuditRow covers BFR-USR-05: the device is kept
// apart from the clinician on proposals and on every audit row.
func TestDeviceRecordedOnEveryAuditRow(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	withDevice := func(method, path string, body any, device string) result {
		raw, _ := json.Marshal(body)
		return a.send(t, method, path, raw, map[string]string{"Idempotency-Key": ward.NewID(), "X-Device-ID": device})
	}
	bad := withDevice("POST", "/shifts", map[string]any{}, "tablet 1!")
	bad.require(t, 422)
	if bad.errorCode(t) != "INVALID_DEVICE_ID" {
		t.Fatalf("invalid header accepted: %s", bad.body)
	}
	mismatch := withDevice("POST", "/shifts", map[string]any{"deviceId": "tablet-2"}, "tablet-1")
	if mismatch.errorCode(t) != "DEVICE_MISMATCH" {
		t.Fatalf("mismatched device accepted: %s", mismatch.body)
	}
	// The body may omit deviceId when the header carries it.
	withDevice("POST", "/shifts", map[string]any{}, "tablet-1").require(t, 201)

	// A request without the header falls back to the open shift's device.
	p := asProposal(t, a.post(t, "/voice/interpret", map[string]any{"sessionId": "d1", "transcript": "Bed 1 FHR 140"}))
	if p.DeviceID != "tablet-1" {
		t.Fatalf("proposal device %q, want the shift's", p.DeviceID)
	}
	a.confirm(t, p)
	// An explicit header wins over the shift.
	p2 := asProposal(t, withDevice("POST", "/voice/interpret",
		map[string]any{"sessionId": "d2", "transcript": "Bed 2 FHR 150"}, "phone-7"))
	if p2.DeviceID != "phone-7" {
		t.Fatalf("proposal device %q, want the header's", p2.DeviceID)
	}

	type audit struct {
		Events []map[string]any `json:"events"`
	}
	rows := parsed[audit](t, a.get(t, "/audit?limit=1000")).Events
	recorded := 0
	for _, row := range rows {
		if row["type"] == "observation_record" {
			recorded++
		}
	}
	if recorded != 1 {
		t.Fatalf("want one recorded observation row, got %d", recorded)
	}
	if len(rows) == 0 {
		t.Fatal("no audit rows")
	}
	for _, row := range rows {
		if _, ok := row["deviceId"]; !ok {
			t.Fatalf("audit row without deviceId: %v", row)
		}
		if row["type"] == "observation_record" && (row["deviceId"] != "tablet-1" || row["deviceSource"] != "shift") {
			t.Fatalf("recorded row device: %v", row)
		}
	}
	filtered := parsed[audit](t, a.get(t, "/audit?deviceId=tablet-1")).Events
	if len(filtered) == 0 {
		t.Fatal("device filter returned nothing")
	}
	for _, row := range filtered {
		if row["deviceId"] != "tablet-1" {
			t.Fatalf("device filter leaked %v", row)
		}
	}
}
