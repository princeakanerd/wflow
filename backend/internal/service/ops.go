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
				func(ctx context.Context) error { _, err := app.PruneReceipts(ctx); return err },
				func(ctx context.Context) error { _, err := app.ArchiveProposals(ctx); return err },
			} {
				if err := job(ctx); err != nil && ctx.Err() == nil && report != nil {
					report(err)
				}
			}
		}
	}
}

// ReceiptPruner is implemented by stores that can drop old receipts.
type ReceiptPruner interface {
	PruneReceipts(ctx context.Context, cutoff time.Time) (int64, error)
}

// DefaultReceiptRetention keeps idempotency receipts for 30 days: longer
// than any offline device should queue events, because a replay after its
// receipt is gone would write again.
const DefaultReceiptRetention = 30 * 24 * time.Hour

// WithReceiptRetention sets how long receipts are kept; zero keeps them.
func (app *Service) WithReceiptRetention(d time.Duration) *Service {
	app.receiptRetention = d
	return app
}

// PruneReceipts drops receipts older than the retention period, at most
// once an hour.
func (app *Service) PruneReceipts(ctx context.Context) (int64, error) {
	p, ok := app.store.(ReceiptPruner)
	if !ok || app.receiptRetention <= 0 {
		return 0, nil
	}
	now := app.clock()
	app.pruneMu.Lock()
	due := app.lastPrune.IsZero() || now.Sub(app.lastPrune) >= time.Hour
	if due {
		app.lastPrune = now
	}
	app.pruneMu.Unlock()
	if !due {
		return 0, nil
	}
	n, err := p.PruneReceipts(ctx, now.Add(-app.receiptRetention))
	if n > 0 {
		app.metrics.Add("pehli_receipts_pruned_total", "Idempotency receipts removed after the retention period.", float64(n))
	}
	return n, err
}

// ProposalArchiver is implemented by stores that can archive proposals.
type ProposalArchiver interface {
	ArchiveProposals(ctx context.Context, cutoff time.Time) (int, error)
}

// DefaultProposalArchive keeps finished proposals in the ward snapshot for
// six hours: long enough for "undo the last entry", short enough that a
// busy ward's snapshot stops growing with every proposal.
const DefaultProposalArchive = 6 * time.Hour

// WithProposalArchive sets how long finished proposals stay in the snapshot
// and how often archiving runs; zero retention disables it.
func (app *Service) WithProposalArchive(retention, every time.Duration) *Service {
	app.archiveRetention, app.archiveEvery = retention, every
	return app
}

// ArchiveProposals moves old finished proposals out of the snapshot.
func (app *Service) ArchiveProposals(ctx context.Context) (int, error) {
	a, ok := app.store.(ProposalArchiver)
	if !ok || app.archiveRetention <= 0 {
		return 0, nil
	}
	now := app.clock()
	app.pruneMu.Lock()
	due := app.lastArchive.IsZero() || now.Sub(app.lastArchive) >= app.archiveEvery
	if due {
		app.lastArchive = now
	}
	app.pruneMu.Unlock()
	if !due {
		return 0, nil
	}
	n, err := a.ArchiveProposals(ctx, now.Add(-app.archiveRetention))
	if n > 0 {
		app.metrics.Add("pehli_proposals_archived_total", "Finished proposals moved out of the ward snapshot.", float64(n))
	}
	return n, err
}
