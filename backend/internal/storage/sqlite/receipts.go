package sqlite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/ward"
)

func (s *Store) Command(ctx context.Context, actor ward.Actor, key, operation string, body []byte, apply service.Mutation) (json.RawMessage, error) {
	if !input.ID(key) {
		return nil, fault.Invalid("INVALID_ID", "Idempotency-Key must be a stable identifier.")
	}
	fingerprint, err := requestHash(operation, body)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var previous, response string
	err = tx.QueryRowContext(ctx, "SELECT fingerprint,response FROM receipts WHERE actor=? AND key=?", actor.ID, key).
		Scan(&previous, &response)
	if err == nil {
		if previous != fingerprint {
			return nil, fault.Conflict("IDEMPOTENCY_CONFLICT", "This key was already used for a different request.")
		}
		return json.RawMessage(response), nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	state, err := readState(ctx, tx)
	if err != nil {
		return nil, err
	}
	data, err := apply(state, clipTransaction{tx})
	if err != nil {
		return nil, err
	}
	if err = writeState(ctx, tx, state); err != nil {
		return nil, err
	}
	data["wardRevision"] = state.Revision
	encoded, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO receipts (actor, key, fingerprint, response, created_at) VALUES (?,?,?,?,?)",
		actor.ID, key, fingerprint, string(encoded), time.Now().UnixMilli()); err != nil {
		return nil, err
	}
	return encoded, tx.Commit()
}

func requestHash(operation string, body []byte) (string, error) {
	var input any
	if err := json.Unmarshal(body, &input); err != nil {
		return "", fault.New(400, "INVALID_JSON", "The request body is not valid JSON.")
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode([]any{operation, input}); err != nil {
		return "", err
	}
	hash := sha256.Sum256(bytes.TrimSuffix(out.Bytes(), []byte("\n")))
	return hex.EncodeToString(hash[:]), nil
}

// Replay returns a stored response for (actor, key) when the request
// fingerprint matches. It lets expensive work such as transcription be skipped
// on a retry. A different payload under the same key is a conflict.
func (s *Store) Replay(ctx context.Context, actor ward.Actor, key, operation string, body []byte) (json.RawMessage, bool, error) {
	if !input.ID(key) {
		return nil, false, fault.Invalid("INVALID_ID", "Idempotency-Key must be a stable identifier.")
	}
	fingerprint, err := requestHash(operation, body)
	if err != nil {
		return nil, false, err
	}
	var previous, response string
	err = s.db.QueryRowContext(ctx, "SELECT fingerprint,response FROM receipts WHERE actor=? AND key=?", actor.ID, key).
		Scan(&previous, &response)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if previous != fingerprint {
		return nil, false, fault.Conflict("IDEMPOTENCY_CONFLICT", "This key was already used for a different request.")
	}
	return json.RawMessage(response), true, nil
}

// PruneReceipts deletes idempotency receipts created before cutoff and
// reports how many went [BFR-NXT-09].
func (s *Store) PruneReceipts(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, "DELETE FROM receipts WHERE created_at < ?", cutoff.UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
