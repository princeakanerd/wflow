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
// cancelled. One failing job does not stop the others.
func (app *Service) RunSweeper(ctx context.Context, interval time.Duration, report func(error)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, err := range app.SweepOnce(ctx) {
				if ctx.Err() == nil && report != nil {
					report(err)
				}
			}
		}
	}
}

// SweepOnce performs one pass of the background work: it re-checks every
// chart against the clock, expires lapsed proposals, advances postpartum
// follow-up (starting check-ins, sending queued messages), and trims
// storage. It returns the jobs' errors.
func (app *Service) SweepOnce(ctx context.Context) []error {
	var errs []error
	for _, job := range []func(context.Context) error{
		func(ctx context.Context) error { _, err := app.WatchWard(ctx); return err },
		func(ctx context.Context) error { _, err := app.ExpireProposals(ctx); return err },
		app.RunFollowUps,
		app.RunABDM,
		func(ctx context.Context) error { _, err := app.PruneReceipts(ctx); return err },
		func(ctx context.Context) error { _, err := app.ArchiveProposals(ctx); return err },
	} {
		if err := job(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

// WatchWard re-evaluates every chart against the clock [BFR-SEN-05].
// Time-based findings (cervical lag, a long second stage, an overdue
// postpartum check) need no new reading to appear. Without this pass they
// were detected only when someone next opened the ward, so on an
// unattended screen an alert was late by however long nobody looked, and
// so was its detection time. It returns how many alerts were raised.
func (app *Service) WatchWard(ctx context.Context) (int, error) {
	raised := 0
	err := app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		before := len(s.Alerts)
		changed := s.RefreshAlerts(s.Now(app.clock()))
		raised = len(s.Alerts) - before
		return len(changed) > 0, nil
	})
	if raised > 0 {
		app.metrics.Add("pehli_sentinel_alerts_raised_total", "Review alerts raised by the background watch, with no request in flight.", float64(raised))
	}
	return raised, err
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
