// Package service coordinates ward operations, persistence, and speech providers.
package service

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"pehli-saans/backend/internal/abdm"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/telemetry"
	"pehli-saans/backend/internal/translate"
	"pehli-saans/backend/internal/ward"
)

// Tx gives a ward command access to storage that must commit atomically with
// it: source audio clips and ward backups.
type Tx interface {
	BindClip(ctx context.Context, clipID, proposalID, actorID, transcript string, now time.Time) (bool, error)
	RetainClip(ctx context.Context, clipID, proposalID string, now time.Time) (bool, error)
	SaveBackup(ctx context.Context, id, reason string, state []byte, now time.Time) error
	Backup(ctx context.Context, id string) ([]byte, error)
}

type Mutation func(*ward.State, Tx) (map[string]any, error)

type Store interface {
	Load(context.Context) (*ward.State, error)
	Snapshot(context.Context, func() time.Time) (*ward.State, ward.Instant, error)
	Command(ctx context.Context, actor ward.Actor, key, operation string, body []byte, apply Mutation) (json.RawMessage, error)
	StageClip(ctx context.Context, actorID, text, mime string, audio []byte, now time.Time) (string, error)
	Clip(ctx context.Context, id string, now time.Time) (string, []byte, error)
	ClipAvailable(ctx context.Context, id string, now time.Time) (bool, error)
	Mutate(ctx context.Context, apply func(*ward.State) (bool, error)) error
	Health(ctx context.Context) (int, error)
	Replay(ctx context.Context, actor ward.Actor, key, operation string, body []byte) (json.RawMessage, bool, error)
}

type Service struct {
	store        Store
	voice        speech.Provider
	llmReasoning string
	clock        func() time.Time
	voiceSlots   chan struct{}
	metrics      *telemetry.Registry
	translator   translate.Translator
	// receiptRetention bounds the receipts table; lastPrune throttles it.
	receiptRetention time.Duration
	pruneMu          sync.Mutex
	lastPrune        time.Time
	archiveRetention time.Duration
	archiveEvery     time.Duration
	lastArchive      time.Time
	narrations       narrations
	followUps        FollowUpConfig
	callAudio        callAudio
	hfrID            string
	abdm             *abdm.Gateway
	settings         *settingsStore
	pendingCommands  pendingCommands
	wisprURL         string
}

// WithTranslator attaches a machine translator for notes; nil disables it.
func (s *Service) WithTranslator(t translate.Translator) *Service {
	s.translator = t
	return s
}

func New(store Store, voice speech.Provider, clock func() time.Time) *Service {
	if clock == nil {
		clock = time.Now
	}
	return &Service{store: store, voice: voice, clock: clock, voiceSlots: make(chan struct{}, 4),
		receiptRetention: DefaultReceiptRetention, archiveRetention: DefaultProposalArchive, archiveEvery: 10 * time.Minute}
}

func (s *Service) VoiceStatus() speech.Status { return s.voice.Status() }

// WithMetrics attaches a telemetry registry. A nil registry disables metrics.
func (s *Service) WithMetrics(r *telemetry.Registry) *Service {
	s.metrics = r
	return s
}

func (s *Service) Metrics() *telemetry.Registry { return s.metrics }
