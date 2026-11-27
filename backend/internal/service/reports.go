package service

import (
	"context"

	"pehli-saans/backend/internal/ward"
)

func (app *Service) Ward(ctx context.Context) (ward.WardView, error) {
	s, now, err := app.store.Snapshot(ctx, app.clock)
	if err != nil {
		return ward.WardView{}, err
	}
	return s.View(now), nil
}

func (app *Service) Due(ctx context.Context) (map[string]any, error) {
	s, now, err := app.store.Snapshot(ctx, app.clock)
	if err != nil {
		return nil, err
	}
	return dueData(s, now), nil
}

func dueData(s *ward.State, now ward.Instant) map[string]any {
	return map[string]any{"asOf": now, "tasks": ward.DueList(s.View(now))}
}

func (app *Service) Notifications(ctx context.Context) (map[string]any, error) {
	s, now, err := app.store.Snapshot(ctx, app.clock)
	if err != nil {
		return nil, err
	}
	return map[string]any{"asOf": now, "alerts": s.Notifications(now)}, nil
}

func (app *Service) Handover(ctx context.Context, bed int) (map[string]any, error) {
	s, now, err := app.store.Snapshot(ctx, app.clock)
	if err != nil {
		return nil, err
	}
	return s.Handover(now, bed, app.clock())
}

func (app *Service) Report(ctx context.Context, encounterID string, includeAudioAvailability bool) (ward.EncounterReport, error) {
	s, now, err := app.store.Snapshot(ctx, app.clock)
	if err != nil {
		return ward.EncounterReport{}, err
	}
	report, err := s.Report(encounterID, now)
	if err != nil || !includeAudioAvailability {
		return report, err
	}
	wall := app.clock()
	for _, o := range report.Revisions {
		if o.Source.AudioClipID == "" {
			continue
		}
		o.Source.AudioAvailable, err = app.store.ClipAvailable(ctx, o.Source.AudioClipID, wall)
		if err != nil {
			return ward.EncounterReport{}, err
		}
	}
	return report, nil
}

func (app *Service) Clip(ctx context.Context, id string) (string, []byte, error) {
	return app.store.Clip(ctx, id, app.clock())
}
