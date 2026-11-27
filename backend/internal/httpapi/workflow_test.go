package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"pehli-saans/backend/internal/ward"
)

func TestConfigEncountersAndDue(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	cfg := a.get(t, "/config")
	cfg.require(t, 200)
	if body := cfg.object(t); body["profileId"] == "" || body["clockMode"] != "paused" || body["alertRepeatMinutes"] != 5.0 {
		t.Fatalf("config: %s", cfg.body)
	}
	list := parsed[struct {
		Encounters []struct {
			Name string `json:"name"`
			Bed  *int   `json:"bed"`
		} `json:"encounters"`
	}](t, a.get(t, "/encounters?status=active"))
	if len(list.Encounters) != 4 || list.Encounters[0].Bed == nil {
		t.Fatalf("active encounters: %+v", list)
	}
	a.get(t, "/encounters?status=bogus").require(t, 422)
	due := a.get(t, "/due")
	answer, _ := due.object(t)["answer"].(map[string]any)
	if en, _ := answer["en-IN"].(string); !strings.HasPrefix(en, "Bed 2: FHR overdue by 20 min") {
		t.Fatalf("due answer: %s", due.body)
	}
	all := parsed[struct {
		Tasks []ward.DueTask `json:"tasks"`
	}](t, a.get(t, "/due?fields=all"))
	if len(all.Tasks) <= 3 {
		t.Fatalf("all-field due list too short: %d", len(all.Tasks))
	}
	a.get(t, "/due?fields=everything").require(t, 422)
}

func TestVoiceQueriesSpeakAnswers(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	bed := a.post(t, "/voice/interpret", map[string]any{"sessionId": "q", "transcript": "बेड चार का हाल"})
	bed.require(t, 200)
	answer, _ := bed.object(t)["answer"].(map[string]any)
	if hi, _ := answer["hi-IN"].(string); !strings.Contains(hi, "5 घंटे 10 मिनट") {
		t.Fatalf("bed query answer: %s", bed.body)
	}
	speech := a.get(t, "/handover/speech?language=en-IN&bed=2")
	speech.require(t, 200)
	chunks, _ := speech.object(t)["chunks"].([]any)
	if len(chunks) != 1 {
		t.Fatalf("handover speech: %s", speech.body)
	}
	a.get(t, "/handover/speech?language=fr-FR").require(t, 422)
	a.get(t, "/handover/speech?bed=6").require(t, 404)
}

func TestShiftsOverHTTP(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	a.get(t, "/shifts/current").require(t, 404)
	start := a.post(t, "/shifts", map[string]any{"deviceId": "tablet-1"})
	start.require(t, 201)
	shift, _ := start.object(t)["shift"].(map[string]any)
	id, _ := shift["id"].(string)
	a.get(t, "/shifts/current").require(t, 200)
	a.post(t, "/voice/interpret", map[string]any{"sessionId": "s", "transcript": "Bed 1 FHR 140"}).require(t, 200)
	blocked := a.post(t, "/shifts/"+id+"/end", map[string]any{})
	blocked.require(t, 409)
	if blocked.errorCode(t) != "CONFIRMATION_PENDING" {
		t.Fatal("shift ended with a pending proposal")
	}
	observer := a.send(t, "POST", "/shifts", []byte(`{"deviceId":"x1"}`),
		map[string]string{"Authorization": "Bearer observer-test", "Idempotency-Key": "obs-shift"})
	observer.require(t, 403)
}

func TestClockResetRestoreAndBackups(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	a.post(t, "/demo/clock", map[string]any{"mode": "running"}).require(t, 200)
	if a.get(t, "/config").object(t)["clockMode"] != "running" {
		t.Fatal("clock not running")
	}
	a.post(t, "/demo/clock", map[string]any{"mode": "paused"}).require(t, 200)
	admit := a.post(t, "/encounters", map[string]any{"name": "Extra", "bed": 5})
	admit.require(t, 201)
	pending := a.post(t, "/voice/interpret", map[string]any{"sessionId": "r", "transcript": "Bed 5 FHR 140"})
	pending.require(t, 200)
	missing := a.post(t, "/demo/reset", map[string]any{})
	missing.require(t, 422)
	if missing.errorCode(t) != "CONFIRMATION_REQUIRED" {
		t.Fatal("reset without confirmation")
	}
	reset := a.post(t, "/demo/reset", map[string]any{"confirm": "RESET"})
	reset.require(t, 200)
	body := reset.object(t)
	backupID, _ := body["backupId"].(string)
	if backupID == "" || body["cancelledProposals"] != 1.0 {
		t.Fatalf("reset: %s", reset.body)
	}
	if got := a.get(t, "/encounters").object(t)["encounters"].([]any); len(got) != 4 {
		t.Fatalf("reset did not restore the fixtures: %d encounters", len(got))
	}
	backups := parsed[[]struct {
		ID     string `json:"id"`
		Reason string `json:"reason"`
	}](t, a.get(t, "/demo/backups"))
	if len(backups) != 1 || backups[0].ID != backupID || backups[0].Reason != "before reset" {
		t.Fatalf("backups: %+v", backups)
	}
	restore := a.post(t, "/demo/restore", map[string]any{"confirm": "RESTORE", "backupId": backupID})
	restore.require(t, 200)
	if got := a.get(t, "/encounters").object(t)["encounters"].([]any); len(got) != 5 {
		t.Fatalf("restore lost the admitted encounter: %d", len(got))
	}
	// The pending proposal in the backup was cancelled before backup, so the
	// old reply context cannot be confirmed after restore.
	p := asProposal(t, pending)
	a.post(t, "/proposals/"+p.ID+"/arm", map[string]any{"sessionId": "r", "version": 1}).require(t, 409)
	a.post(t, "/demo/restore", map[string]any{"confirm": "RESTORE", "backupId": "nope"}).require(t, 404)
	if rows := parsed[struct {
		Events []map[string]any `json:"events"`
	}](t, a.get(t, "/audit?type=ward_restore")); len(rows.Events) != 1 {
		t.Fatalf("restore not audited: %+v", rows)
	}
}

func TestExportAndImportPreview(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	export := a.get(t, "/export/backup")
	export.require(t, 200)
	var backup ward.Backup
	if err := json.Unmarshal(export.body, &backup); err != nil || backup.Schema != ward.BackupSchema || backup.State == nil {
		t.Fatalf("export: %v", err)
	}
	preview := a.send(t, "POST", "/import/preview", export.body, nil)
	preview.require(t, 200)
	validation, _ := preview.object(t)["validation"].(map[string]any)
	if validation["valid"] != true || preview.object(t)["changesApplied"] != false {
		t.Fatalf("valid backup rejected: %s", preview.body)
	}
	backup.State.Encounters = append(backup.State.Encounters, backup.State.Encounters[0])
	broken, _ := json.Marshal(backup)
	bad := a.send(t, "POST", "/import/preview", broken, nil)
	bad.require(t, 200)
	if v, _ := bad.object(t)["validation"].(map[string]any); v["valid"] != false {
		t.Fatalf("duplicate encounter accepted: %s", bad.body)
	}
	backup.SchemaVersion = 99
	future, _ := json.Marshal(backup)
	a.send(t, "POST", "/import/preview", future, nil).require(t, 422)
}

func TestHandoverAckMuteAuditAndPilot(t *testing.T) {
	a := newTestAPI(t, nil, nil)
	revision := a.get(t, "/handover").object(t)["wardRevision"].(float64)
	ack := a.post(t, "/handover/acknowledgements", map[string]any{"wardRevision": revision, "outgoing": "Sister A", "incoming": "Sister B"})
	ack.require(t, 201)
	if body, _ := ack.object(t)["acknowledgement"].(map[string]any); body["stale"] != false {
		t.Fatalf("fresh handover marked stale: %s", ack.body)
	}
	notes := parsed[struct {
		Alerts []ward.Notification `json:"alerts"`
	}](t, a.get(t, "/notifications"))
	if len(notes.Alerts) == 0 {
		t.Fatal("expected a fixture alert")
	}
	n := notes.Alerts[0]
	a.post(t, "/alerts/"+n.AlertID+"/events", map[string]any{"type": "mute", "expectedVersion": n.AlertVersion, "minutes": 10}).require(t, 200)
	after := parsed[struct {
		Alerts []ward.Notification `json:"alerts"`
	}](t, a.get(t, "/notifications"))
	for _, x := range after.Alerts {
		if x.AlertID == n.AlertID {
			t.Fatal("muted alert still queued for audio")
		}
	}
	audit := parsed[struct {
		Events []map[string]any `json:"events"`
	}](t, a.get(t, "/audit?type=alert_mute"))
	if len(audit.Events) != 1 {
		t.Fatalf("mute not audited: %+v", audit)
	}
	a.get(t, "/audit?from=yesterday").require(t, 422)
	pilot := a.get(t, "/metrics/pilot")
	pilot.require(t, 200)
	if strings.Contains(string(pilot.body), "Pooja") || pilot.object(t)["definitions"] == nil {
		t.Fatalf("pilot metrics must be de-identified and defined: %s", pilot.body)
	}
}
