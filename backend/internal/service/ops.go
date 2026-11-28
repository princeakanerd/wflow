package service

import (
	"context"
	"time"

	"pehli-saans/backend/internal/ward"
)

// Readiness describes whether the backend can serve clinical traffic.
type Readiness struct {
	Ready         bool   `json:"ready"`
	SchemaVersion int    `json:"schemaVersion"`
	Database      string `json:"database"`
	Voice         any    `json:"voice"`
}

func (app *Service) Ready(ctx context.Context) Readiness {
	r := Readiness{Database: "ok", Voice: app.VoiceProviders(ctx)}
	version, err := app.store.Health(ctx)
	if err != nil {
		r.Database = "unavailable"
		return r
	}
	r.Ready, r.SchemaVersion = true, version
	return r
}

// ExpireProposals runs one expiry pass and returns the number of proposals expired.
func (app *Service) ExpireProposals(ctx context.Context) (int, error) {
	count := 0
	err := app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		wall := app.clock()
		count = len(s.ExpireProposals(s.Now(wall), wall))
		return count > 0, nil
	})
	if err == nil && count > 0 {
		app.metrics.Add("pehli_proposals_expired_total", "Pending proposals whose reply window lapsed unconfirmed.", float64(count))
	}
	return count, err
}

// RunSweeper runs the background work on an interval until ctx is
// cancelled: it expires lapsed proposals and advances postpartum follow-up
// (starting check-ins, sending queued messages). One failing job does not
// stop the other.
func (app *Service) RunSweeper(ctx context.Context, interval time.Duration, report func(error)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, job := range []func(context.Context) error{
				func(ctx context.Context) error { _, err := app.ExpireProposals(ctx); return err },
				app.RunFollowUps,
			} {
				if err := job(ctx); err != nil && ctx.Err() == nil && report != nil {
					report(err)
				}
			}
		}
	}
}
