package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/ward"
)

func (app *Service) Sync(ctx context.Context, actor ward.Actor, body []byte) ([]map[string]any, error) {
	type event struct {
		Key       string          `json:"key"`
		Operation string          `json:"operation"`
		Target    string          `json:"target"`
		Body      json.RawMessage `json:"body"`
	}
	in, err := input.Decode[struct {
		Events []json.RawMessage `json:"events"`
	}](body)
	if err != nil {
		return nil, err
	}
	if len(in.Events) == 0 || len(in.Events) > 50 {
		return nil, fault.Invalid("INVALID_BATCH", "Supply one to fifty events.")
	}
	results := []map[string]any{}
	for _, raw := range in.Events {
		var data json.RawMessage
		e, err := input.Decode[event](raw)
		if err == nil {
			switch {
			case !slices.Contains([]string{"admit", "move", "defer", "alert-event", "offline-record"}, e.Operation):
				err = fault.Conflict("UNSUPPORTED_SYNC_OPERATION", "This event cannot be synchronized.")
			case slices.Contains([]string{"move", "defer", "alert-event"}, e.Operation) && !input.ID(e.Target):
				err = fault.Invalid("INVALID_ID", "Target ID must be a stable identifier.")
			default:
				data, err = app.Execute(ctx, actor, e.Key, e.Operation, e.Target, e.Body)
			}
		}
		if err != nil {
			var failure *fault.Error
			if !errors.As(err, &failure) {
				return nil, err
			}
			status := "rejected"
			if failure.Status == 409 {
				status = "conflict"
			}
			results = append(results, map[string]any{"key": e.Key, "status": status, "error": failure})
		} else {
			results = append(results, map[string]any{"key": e.Key, "status": "acknowledged", "result": data})
		}
	}
	return results, nil
}
