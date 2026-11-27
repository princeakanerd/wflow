package sqlite

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/service"
	"pehli-saans/backend/internal/ward"
)

func requireFault(t *testing.T, err error, code string) {
	t.Helper()
	var problem *fault.Error
	if !errors.As(err, &problem) || problem.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}

func TestStoreRollbackIdempotencyAndRestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "ward.sqlite")
	ctx := t.Context()
	s, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	actor := ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}
	body := []byte(`{"bed":5,"name":"Test"}`)
	apply := func(state *ward.State, _ service.AudioTransaction) (map[string]any, error) {
		e, _, err := state.Admit(actor, ward.AdmitInput{Bed: 5, Name: "Test"}, state.Now(time.Now()))
		return map[string]any{"encounter": e}, err
	}
	response, err := s.Command(ctx, actor, "receipt", "admit:", body, apply)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Command(ctx, actor, "failed", "rollback:", body, func(state *ward.State, _ service.AudioTransaction) (map[string]any, error) {
		state.Encounters = nil
		return nil, fault.Conflict("TEST", "rollback")
	})
	requireFault(t, err, "TEST")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	replay, err := s.Command(ctx, actor, "receipt", "admit:", []byte(`{"name":"Test","bed":5}`), nil)
	if err != nil || string(response) != string(replay) {
		t.Fatalf("replay: %s %v", replay, err)
	}
	_, err = s.Command(ctx, actor, "receipt", "admit:", []byte(`{"bed":6}`), nil)
	requireFault(t, err, "IDEMPOTENCY_CONFLICT")
	state, err := s.Load(ctx)
	if err != nil || len(state.Encounters) != 5 {
		t.Fatal("lost committed data")
	}
}

func TestAudioAndWardCommandRollBackTogether(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := t.Context()
	actor := ward.Actor{ID: "demo-nurse", Initials: "DN", Role: "nurse"}
	now := time.Now()
	const transcript = "Bed 3 FHR 140"
	clipID, err := store.StageClip(ctx, actor.ID, transcript, "audio/wav", []byte("synthetic"), now)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Command(ctx, actor, "failed", "voice", []byte(`{}`), func(s *ward.State, audio service.AudioTransaction) (map[string]any, error) {
		bound, err := audio.BindClip(ctx, clipID, "discarded", actor.ID, transcript, now)
		if err != nil || !bound {
			t.Fatalf("initial bind: %t, %v", bound, err)
		}
		return nil, fault.Conflict("TEST", "rollback")
	})
	requireFault(t, err, "TEST")
	_, err = store.Command(ctx, actor, "retry", "voice", []byte(`{}`), func(s *ward.State, audio service.AudioTransaction) (map[string]any, error) {
		bound, err := audio.BindClip(ctx, clipID, "retry-proposal", actor.ID, transcript, now)
		if err != nil || !bound {
			t.Fatalf("bind after rollback: %t, %v", bound, err)
		}
		return map[string]any{"clipId": clipID}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
