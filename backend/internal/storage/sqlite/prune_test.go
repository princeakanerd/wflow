package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"pehli-saans/backend/internal/ward"

	_ "modernc.org/sqlite"
)

// TestReceiptsMigrateAndPrune covers BFR-NXT-09: a version-3 database gains
// receipt timestamps (old rows count from the migration), and pruning
// removes only receipts older than the cutoff.
func TestReceiptsMigrateAndPrune(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.sqlite")
	fresh, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	fresh.Close()
	// Roll the receipts table back to schema version 3, with one receipt.
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`DROP INDEX receipts_created; ALTER TABLE receipts DROP COLUMN created_at; DROP TABLE proposals_archive;
		INSERT INTO receipts VALUES ('a','old','f','{}'); PRAGMA user_version=3;`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if v, err := store.Health(context.Background()); err != nil || v != 4 {
		t.Fatalf("schema %d %v", v, err)
	}
	ctx := context.Background()
	if n, err := store.PruneReceipts(ctx, time.Now().Add(-time.Hour)); err != nil || n != 0 {
		t.Fatalf("a migrated receipt must not be pruned early: %d %v", n, err)
	}
	if n, err := store.PruneReceipts(ctx, time.Now().Add(time.Minute)); err != nil || n != 1 {
		t.Fatalf("an old receipt must be pruned: %d %v", n, err)
	}
}

func TestArchiveProposalsKeepsTotals(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "a.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	old := time.Now().Add(-7 * time.Hour).UnixMilli()
	err = store.Mutate(ctx, func(s *ward.State) (bool, error) {
		s.Proposals = append(s.Proposals,
			&ward.Proposal{ID: "p1", Status: "confirmed", ExpiresAtMS: old, Source: ward.Source{Kind: "speech"}},
			&ward.Proposal{ID: "p2", Status: "cancelled", ExpiresAtMS: old, Source: ward.Source{Kind: "typed"}},
			&ward.Proposal{ID: "p3", Status: "confirmed", ExpiresAtMS: time.Now().UnixMilli(), Source: ward.Source{Kind: "typed"}},
			&ward.Proposal{ID: "p4", Status: "pending", ExpiresAtMS: old, Source: ward.Source{Kind: "typed"}})
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := store.Load(ctx)
	pilotBefore := before.Pilot(before.Now(time.Now())).Proposals
	n, err := store.ArchiveProposals(ctx, time.Now().Add(-6*time.Hour))
	if err != nil || n != 2 {
		t.Fatalf("archived %d: %v", n, err)
	}
	after, _ := store.Load(ctx)
	ids := []string{}
	for _, p := range after.Proposals {
		ids = append(ids, p.ID)
	}
	if strings.Join(ids, ",") != "p3,p4" {
		t.Fatalf("kept %v: pending and recent proposals must stay", ids)
	}
	if got := after.Pilot(after.Now(time.Now())).Proposals; !reflect.DeepEqual(got, pilotBefore) {
		t.Fatalf("pilot totals changed: %v -> %v", pilotBefore, got)
	}
	var archived int
	if err := store.db.QueryRow("SELECT count(*) FROM proposals_archive").Scan(&archived); err != nil || archived != 2 {
		t.Fatalf("archive rows %d %v", archived, err)
	}
	if n, _ := store.ArchiveProposals(ctx, time.Now().Add(-6*time.Hour)); n != 0 {
		t.Fatal("archiving is idempotent")
	}
}
