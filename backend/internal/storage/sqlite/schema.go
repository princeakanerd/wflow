package sqlite

import (
	"encoding/json"
	"fmt"
	"time"

	"pehli-saans/backend/internal/ward"
)

func (s *Store) initialize() error {
	if _, err := s.db.Exec("PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL;"); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > 4 {
		return fmt.Errorf("unsupported database schema version %d", version)
	}
	if version == 0 {
		_, err = tx.Exec(`
			CREATE TABLE ward (id INTEGER PRIMARY KEY CHECK(id=1), state TEXT NOT NULL);
			CREATE TABLE receipts (
				actor TEXT NOT NULL, key TEXT NOT NULL, fingerprint TEXT NOT NULL, response TEXT NOT NULL,
				PRIMARY KEY(actor, key)
			)`)
		if err != nil {
			return err
		}
		seed, err := json.Marshal(ward.DemoState())
		if err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT INTO ward VALUES (1, ?)", string(seed)); err != nil {
			return err
		}
	}
	if version < 2 {
		_, err = tx.Exec(`
			CREATE TABLE audio_clips (
				id TEXT PRIMARY KEY, actor TEXT NOT NULL, transcript TEXT NOT NULL,
				mime TEXT NOT NULL, bytes BLOB NOT NULL, expires_at INTEGER NOT NULL,
				proposal TEXT, retained INTEGER NOT NULL DEFAULT 0
			);
			PRAGMA user_version=2;`)
		if err != nil {
			return err
		}
	}
	if version < 3 {
		// Backups protect existing work before a demo reset or restore
		// [EXP-011, DEM-008].
		_, err = tx.Exec(`
			CREATE TABLE backups (
				id TEXT PRIMARY KEY, created_at INTEGER NOT NULL, reason TEXT NOT NULL, state TEXT NOT NULL
			);
			PRAGMA user_version=3;`)
		if err != nil {
			return err
		}
	}
	if version < 4 {
		// Receipts gain a creation time so they can be pruned after the
		// retention period [BFR-NXT-09]. Existing rows count from now, so
		// nothing is pruned earlier than it would have been.
		_, err = tx.Exec(fmt.Sprintf(`
			ALTER TABLE receipts ADD COLUMN created_at INTEGER NOT NULL DEFAULT 0;
			UPDATE receipts SET created_at = %d;
			CREATE INDEX receipts_created ON receipts(created_at);
			CREATE TABLE IF NOT EXISTS proposals_archive (
				id TEXT PRIMARY KEY, status TEXT NOT NULL, archived_at INTEGER NOT NULL, proposal TEXT NOT NULL
			);
			PRAGMA user_version=4;`, time.Now().UnixMilli()))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
