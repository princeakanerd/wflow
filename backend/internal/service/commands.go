package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/ward"
)

func (app *Service) Execute(ctx context.Context, actor ward.Actor, key, operation, target string, body []byte) (json.RawMessage, error) {
	data, err := app.store.Command(ctx, actor, key, operation+":"+target, body,
		func(s *ward.State, audio AudioTransaction) (map[string]any, error) {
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

func apply(ctx context.Context, audio AudioTransaction, s *ward.State, actor ward.Actor, op, target string,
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
		in, err := input.Decode[struct {
			Bed              int `json:"bed"`
			ExpectedRevision int `json:"expectedRevision"`
		}](body)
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
		in, err := input.Decode[struct {
			Minutes int `json:"minutes"`
		}](body)
		if err != nil {
			return nil, err
		}
		next, alerts, err := s.Advance(in.Minutes, wall)
		return map[string]any{"asOf": next, "changedAlerts": alerts}, err
	default:
		return nil, fault.Conflict("UNSUPPORTED_SYNC_OPERATION", "This event cannot be synchronized.")
	}
}

func recordData(data ward.RecordResult) map[string]any {
	return map[string]any{"proposal": data.Proposal, "observations": data.Observations,
		"encounters": data.Encounters, "changedAlerts": data.ChangedAlerts}
}

func commitResult(ctx context.Context, audio AudioTransaction, s *ward.State, actor ward.Actor, p *ward.Proposal, verified bool,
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
