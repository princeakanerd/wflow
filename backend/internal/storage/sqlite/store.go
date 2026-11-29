package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"pehli-saans/backend/internal/ward"
)

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	dsn := ":memory:"
	if path != ":memory:" {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		// SQLite URIs need forward slashes and a leading "/" before a Windows
		// drive letter (file:///C:/...); otherwise "C:" is parsed as a host.
		uriPath := filepath.ToSlash(absolute)
		if !strings.HasPrefix(uriPath, "/") {
			uriPath = "/" + uriPath
		}
		dsn = (&url.URL{Scheme: "file", Path: uriPath, RawQuery: "_txlock=immediate"}).String()
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db}
	if err := s.initialize(); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := readState(context.Background(), db); err != nil {
		db.Close()
		return nil, fmt.Errorf("read persisted ward: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func readState(ctx context.Context, db queryer) (*ward.State, error) {
	var snapshot string
	if err := db.QueryRowContext(ctx, "SELECT state FROM ward WHERE id=1").Scan(&snapshot); err != nil {
		return nil, err
	}
	s := new(ward.State)
	if err := json.Unmarshal([]byte(snapshot), s); err != nil {
		return nil, err
	}
	if s.Name == "" || s.Timezone == "" || s.Encounters == nil || s.Assignments == nil || s.Revision < 0 {
		return nil, errors.New("invalid ward snapshot")
	}
	return s, nil
}

func writeState(ctx context.Context, tx *sql.Tx, state *ward.State) error {
	state.Revision++
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE ward SET state=? WHERE id=1", string(data))
	return err
}

func (s *Store) Snapshot(ctx context.Context, clock func() time.Time) (*ward.State, ward.Instant, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, ward.Instant{}, err
	}
	defer tx.Rollback()
	state, err := readState(ctx, tx)
	if err != nil {
		return nil, ward.Instant{}, err
	}
	wall := clock()
	now := state.Now(wall)
	if _, err = tx.ExecContext(ctx, "DELETE FROM audio_clips WHERE expires_at<=?", wall.UnixMilli()); err != nil {
		return nil, ward.Instant{}, err
	}
	if len(state.RefreshAlerts(now)) > 0 {
		if err := writeState(ctx, tx, state); err != nil {
			return nil, ward.Instant{}, err
		}
	}
	return state, now, tx.Commit()
}

func (s *Store) Load(ctx context.Context) (*ward.State, error) {
	return readState(ctx, s.db)
}

// Mutate applies a system change that needs no idempotency receipt, such as
// background expiry. The state is written only when apply reports a change.
func (s *Store) Mutate(ctx context.Context, apply func(*ward.State) (bool, error)) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	state, err := readState(ctx, tx)
	if err != nil {
		return err
	}
	changed, err := apply(state)
	if err != nil || !changed {
		return err
	}
	if err = writeState(ctx, tx, state); err != nil {
		return err
	}
	return tx.Commit()
}

// Health reports the schema version after verifying the ward row is readable.
func (s *Store) Health(ctx context.Context) (int, error) {
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, err
	}
	if _, err := readState(ctx, s.db); err != nil {
		return 0, err
	}
	return version, nil
}

// ArchiveProposals moves finished proposals older than cutoff out of the
// ward snapshot into proposals_archive, in one transaction [BFR-NXT-08].
func (s *Store) ArchiveProposals(ctx context.Context, cutoff time.Time) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	state, err := readState(ctx, tx)
	if err != nil {
		return 0, err
	}
	gone := state.CompactProposals(cutoff)
	if len(gone) == 0 {
		return 0, nil
	}
	now := time.Now().UnixMilli()
	for _, p := range gone {
		data, err := json.Marshal(p)
		if err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO proposals_archive VALUES (?,?,?,?)", p.ID, p.Status, now, string(data)); err != nil {
			return 0, err
		}
	}
	if err := writeState(ctx, tx, state); err != nil {
		return 0, err
	}
	return len(gone), tx.Commit()
}
