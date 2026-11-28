package service

import (
	"context"
	"encoding/json"

	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/stream"
	"pehli-saans/backend/internal/ward"
)

// StreamEngine adapts the service to a recognition stream for one actor:
// partial and final transcripts use the failover chain, and interpreted
// utterances go through the same idempotent path as /voice/command.
func (app *Service) StreamEngine(actor ward.Actor) stream.Engine {
	return streamEngine{app: app, actor: actor}
}

type streamEngine struct {
	app   *Service
	actor ward.Actor
}

func (e streamEngine) Transcribe(ctx context.Context, wav []byte, language string) (speech.Transcription, error) {
	return e.app.Transcribe(ctx, e.actor, wav, "audio/wav", language, false)
}

func (e streamEngine) Command(ctx context.Context, key string, wav []byte, start stream.Start) (any, speech.Transcription, error) {
	result, err := e.app.VoiceCommand(ctx, e.actor, key, wav, "audio/wav", VoiceCommandInput{
		Language: start.Language, SessionID: start.SessionID, BedAssignments: start.BedAssignments})
	if err != nil {
		return nil, speech.Transcription{}, err
	}
	// Results are either a stored receipt (raw JSON) or a read-only answer;
	// both carry the transcription that produced them.
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, speech.Transcription{}, err
	}
	var body struct {
		Transcription speech.Transcription `json:"transcription"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, speech.Transcription{}, err
	}
	return json.RawMessage(raw), body.Transcription, nil
}
