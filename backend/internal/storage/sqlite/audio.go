package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/ward"
)

type clipTransaction struct{ tx *sql.Tx }

func (s *Store) StageClip(ctx context.Context, actorID, text, mime string, audio []byte, now time.Time) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM audio_clips WHERE expires_at<=?", now.UnixMilli()); err != nil {
		return "", err
	}
	var total int
	if err := tx.QueryRowContext(ctx, "SELECT COALESCE(SUM(length(bytes)),0) FROM audio_clips").Scan(&total); err != nil {
		return "", err
	}
	if total+len(audio) > 32_000_000 {
		return "", fault.New(507, "AUDIO_STORAGE_FULL", "Audio storage is full. Continue without retaining the clip.")
	}
	clipID := ward.NewID()
	_, err = tx.ExecContext(ctx, "INSERT INTO audio_clips (id,actor,transcript,mime,bytes,expires_at) VALUES (?,?,?,?,?,?)",
		clipID, actorID, text, mime, audio, now.Add(5*time.Minute).UnixMilli())
	if err != nil {
		return "", err
	}
	return clipID, tx.Commit()
}

func (audio clipTransaction) BindClip(ctx context.Context, clipID, proposalID, actorID, transcript string, now time.Time) (bool, error) {
	result, err := audio.tx.ExecContext(ctx, `UPDATE audio_clips SET proposal=? WHERE id=? AND actor=? AND transcript=?
		AND expires_at>? AND proposal IS NULL`, proposalID, clipID, actorID, transcript, now.UnixMilli())
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (audio clipTransaction) RetainClip(ctx context.Context, clipID, proposalID string, now time.Time) (bool, error) {
	result, err := audio.tx.ExecContext(ctx, "UPDATE audio_clips SET retained=1,expires_at=? WHERE id=? AND proposal=? AND expires_at>?",
		now.Add(24*time.Hour).UnixMilli(), clipID, proposalID, now.UnixMilli())
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (s *Store) Clip(ctx context.Context, id string, now time.Time) (string, []byte, error) {
	var mime string
	var audio []byte
	err := s.db.QueryRowContext(ctx, "SELECT mime,bytes FROM audio_clips WHERE id=? AND retained=1 AND expires_at>?",
		id, now.UnixMilli()).Scan(&mime, &audio)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, fault.New(404, "AUDIO_CLIP_UNAVAILABLE", "The audio was not retained or has expired.")
	}
	return mime, audio, err
}

func (s *Store) ClipAvailable(ctx context.Context, id string, now time.Time) (bool, error) {
	var available bool
	err := s.db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM audio_clips WHERE id=? AND retained=1 AND expires_at>?)", id, now.UnixMilli()).Scan(&available)
	return available, err
}

// SaveBackup stores a ward snapshot inside the command's transaction.
func (audio clipTransaction) SaveBackup(ctx context.Context, id, reason string, state []byte, now time.Time) error {
	_, err := audio.tx.ExecContext(ctx, "INSERT INTO backups (id,created_at,reason,state) VALUES (?,?,?,?)",
		id, now.UnixMilli(), reason, string(state))
	return err
}

// Backup reads a stored snapshot inside the command's transaction.
func (audio clipTransaction) Backup(ctx context.Context, id string) ([]byte, error) {
	var state string
	err := audio.tx.QueryRowContext(ctx, "SELECT state FROM backups WHERE id=?", id).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fault.New(404, "BACKUP_NOT_FOUND", "Backup not found.")
	}
	return []byte(state), err
}

// BackupInfo describes a stored backup without its contents.
type BackupInfo struct {
	ID        string `json:"id"`
	CreatedAt int64  `json:"createdAtMs"`
	Reason    string `json:"reason"`
	Bytes     int    `json:"bytes"`
}

// Backups lists stored backups, newest first.
func (s *Store) Backups(ctx context.Context) (any, error) { return s.backupList(ctx) }

func (s *Store) backupList(ctx context.Context) ([]BackupInfo, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id,created_at,reason,length(state) FROM backups ORDER BY created_at DESC LIMIT 50")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BackupInfo{}
	for rows.Next() {
		var b BackupInfo
		if err := rows.Scan(&b.ID, &b.CreatedAt, &b.Reason, &b.Bytes); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
