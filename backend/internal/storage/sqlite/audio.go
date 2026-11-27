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
