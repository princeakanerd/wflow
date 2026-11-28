package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/ward"
)

func (app *Service) Execute(ctx context.Context, actor ward.Actor, key, operation, target string, body []byte) (json.RawMessage, error) {
	data, err := app.store.Command(ctx, actor, key, operation+":"+target, body,
		func(s *ward.State, audio Tx) (map[string]any, error) {
			wall := app.clock()
			return apply(ctx, audio, s, actor, operation, target, body, s.Now(wall), wall)
		})
	app.countCommand(operation, err)
	return data, err
}

// countCommand records the outcome of a command by operation and error code.
func (app *Service) countCommand(operation string, err error) {
	outcome := "ok"
	if err != nil {
		outcome = "error"
		var failure *fault.Error
		if errors.As(err, &failure) {
			outcome = failure.Code
		}
	}
	app.metrics.Inc("pehli_commands_total", "Commands by operation and outcome code.", "operation", operation, "outcome", outcome)
}

func apply(ctx context.Context, audio Tx, s *ward.State, actor ward.Actor, op, target string,
	body []byte, now ward.Instant, wall time.Time) (map[string]any, error) {
	switch op {
	case "admit":
		in, err := input.Decode[ward.AdmitInput](body)
		if err != nil {
			return nil, err
		}
		e, assignment, err := s.Admit(actor, in, now)
		return map[string]any{"encounter": e, "assignment": assignment}, err
	case "move":
		in, err := input.Decode[MoveInput](body)
		if err != nil {
			return nil, err
		}
		e, assignment, err := s.Move(actor, target, in.Bed, in.ExpectedRevision, now)
		return map[string]any{"encounter": e, "assignment": assignment}, err
	case "defer":
		in, err := input.Decode[ward.DeferInput](body)
		if err != nil {
			return nil, err
		}
		out, err := s.Defer(actor, target, in, now)
		return map[string]any{"deferral": out}, err
	case "proposal":
		in, err := input.Decode[ward.ProposalInput](body)
		if err != nil {
			return nil, err
		}
		p, err := s.Propose(actor, in, now, wall)
		if err != nil {
			return nil, err
		}
		return ward.Preview(p, "en-IN"), nil
	case "arm", "cancel":
		ref, err := input.Decode[ward.ProposalRef](body)
		if err != nil {
			return nil, err
		}
		p, err := s.PendingProposal(actor, target, ref, wall)
		if err != nil {
			return nil, err
		}
		if op == "arm" {
			err = p.Arm(wall)
		} else {
			p.Status = "cancelled"
		}
		return map[string]any{"proposal": p}, err
	case "revise":
		in, err := input.Decode[ward.RevisionInput](body)
		if err != nil {
			return nil, err
		}
		p, err := s.PendingProposal(actor, target, in.ProposalRef, wall)
		if err != nil {
			return nil, err
		}
		if _, err := s.ReviseProposal(p, in, now, wall); err != nil {
			return nil, err
		}
		return ward.Preview(p, "en-IN"), nil
	case "confirm":
		in, err := input.Decode[ward.Confirmation](body)
		if err != nil {
			return nil, err
		}
		p, err := s.PendingProposal(actor, target, in.ProposalRef, wall)
		if err != nil {
			return nil, err
		}
		return commitResult(ctx, audio, s, actor, p, in.VerifiedExceptions, now, wall)
	case "offline-record":
		in, err := input.Decode[ward.OfflineRecord](body)
		if err != nil {
			return nil, err
		}
		result, err := s.RecordOffline(actor, in, now, wall)
		return recordData(result), err
	case "alert-event":
		in, err := input.Decode[ward.AlertInput](body)
		if err != nil {
			return nil, err
		}
		alert, err := s.RecordAlertEvent(actor, target, in, now)
		return map[string]any{"alert": alert}, err
	case "advance":
		in, err := input.Decode[AdvanceInput](body)
		if err != nil {
			return nil, err
		}
		next, alerts, err := s.Advance(in.Minutes, wall)
		if err == nil {
			// Start any check-in the jump made due, without waiting for the sweeper.
			s.FollowUpWork(next)
		}
		return map[string]any{"asOf": next, "changedAlerts": alerts}, err
	case "shift-start":
		in, err := input.Decode[ShiftStartInput](body)
		if err != nil {
			return nil, err
		}
		shift, err := s.StartShift(actor, in.DeviceID, now)
		return map[string]any{"shift": shift}, err
	case "shift-pause", "shift-resume", "shift-end":
		if _, err := input.Decode[Empty](body); err != nil {
			return nil, err
		}
		shift, err := s.ChangeShift(actor, target, strings.TrimPrefix(op, "shift-"), now, wall)
		return map[string]any{"shift": shift}, err
	case "clock":
		in, err := input.Decode[ClockInput](body)
		if err != nil {
			return nil, err
		}
		next, alerts, err := s.SetClock(in.Mode, wall)
		return map[string]any{"asOf": next, "mode": s.ClockMode(), "changedAlerts": alerts}, err
	case "handover-ack":
		in, err := input.Decode[ward.HandoverAckInput](body)
		if err != nil {
			return nil, err
		}
		ack, err := s.AcknowledgeHandover(actor, in, now)
		return map[string]any{"acknowledgement": ack}, err
	case "set-language":
		in, err := input.Decode[LanguageInput](body)
		if err != nil {
			return nil, err
		}
		e, err := s.SetLanguage(actor, target, in.Language, now)
		return map[string]any{"encounter": e}, err
	case "reset", "restore":
		return replaceWard(ctx, audio, s, actor, op, body, now, wall)
	default:
		if data, ok, err := careOperation(s, actor, op, target, body, now); ok {
			return data, err
		}
		return nil, fault.Conflict("UNSUPPORTED_SYNC_OPERATION", "This event cannot be synchronized.")
	}
}

// replaceWard resets the demo fixtures or restores a stored backup. The
// current ward is always backed up first, in the same transaction, and any
// pending proposal is cancelled so no reply context survives the swap
// [DEM-008, EXP-010, EXP-011].
func replaceWard(ctx context.Context, audio Tx, s *ward.State, actor ward.Actor, op string, body []byte,
	now ward.Instant, wall time.Time) (map[string]any, error) {
	in, err := input.Decode[ReplaceInput](body)
	if err != nil {
		return nil, err
	}
	word := map[string]string{"reset": "RESET", "restore": "RESTORE"}[op]
	if in.Confirm != word {
		return nil, fault.Invalid("CONFIRMATION_REQUIRED", fmt.Sprintf(`Send "confirm": %q to replace the ward.`, word))
	}
	var next *ward.State
	if op == "reset" {
		next = ward.DemoState()
	} else {
		if !input.ID(in.BackupID) {
			return nil, fault.Invalid("INVALID_ID", "Backup ID must be a stable identifier.")
		}
		data, err := audio.Backup(ctx, in.BackupID)
		if err != nil {
			return nil, err
		}
		next = new(ward.State)
		if err := json.Unmarshal(data, next); err != nil {
			return nil, fault.Conflict("BACKUP_UNREADABLE", "The backup cannot be read.")
		}
		if v := ward.Validate(next); !v.Valid {
			return nil, fault.Conflict("BACKUP_INVALID", "The backup failed validation: "+strings.Join(v.Problems, "; "))
		}
	}
	cancelled := s.CancelPending("ward "+op, now)
	snapshot, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	backupID := ward.NewID()
	if err := audio.SaveBackup(ctx, backupID, "before "+op, snapshot, wall); err != nil {
		return nil, err
	}
	next.Revision = s.Revision
	*s = *next
	asOf := s.Now(wall)
	revived := s.CancelPending("restored from backup", asOf)
	s.Record(actor, "ward_"+op, "", asOf, map[string]any{"backupId": backupID, "restoredFrom": in.BackupID})
	return map[string]any{"backupId": backupID, "asOf": asOf, "cancelledProposals": cancelled,
		"cancelledRestoredProposals": revived}, nil
}

func recordData(data ward.RecordResult) map[string]any {
	return map[string]any{"proposal": data.Proposal, "observations": data.Observations,
		"encounters": data.Encounters, "changedAlerts": data.ChangedAlerts}
}

func commitResult(ctx context.Context, audio Tx, s *ward.State, actor ward.Actor, p *ward.Proposal, verified bool,
	now ward.Instant, wall time.Time) (map[string]any, error) {
	result, err := s.ConfirmProposal(p, actor, verified, now)
	if err != nil {
		return nil, err
	}
	if err := retainClips(ctx, audio, result, wall); err != nil {
		return nil, err
	}
	return recordData(result), nil
}
