package service

import (
	"context"
	"sync"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/ward"
)

// Narration sessions keep a reading position on the server so a blind user
// can move through a screen with "next", "previous" and "repeat" alone
// [BFR-ACC-01, BFR-ACC-03]. Sessions belong to one clinician, hold only
// chart-derived sentences, and lapse after 30 minutes.

const (
	narrationTTL      = 30 * time.Minute
	maxNarrations     = 200
	narrationsPerUser = 4
)

type narration struct {
	ID      string       `json:"sessionId"`
	ActorID string       `json:"-"`
	View    string       `json:"view"`
	Bed     int          `json:"bed,omitempty"`
	Locale  string       `json:"language"`
	Chunks  []ward.Chunk `json:"-"`
	Cursor  int          `json:"cursor"`
	Expires time.Time    `json:"expiresAt"`
}

type narrations struct {
	mu   sync.Mutex
	byID map[string]*narration
}

// NarrationInput starts a narration.
type NarrationInput struct {
	View     string `json:"view"`
	Bed      int    `json:"bed,omitempty"`
	Language string `json:"language"`
}

// NarrationView is what the client receives after every move.
type NarrationView struct {
	*narration
	Total int        `json:"total"`
	Chunk ward.Chunk `json:"chunk"`
	AtEnd bool       `json:"atEnd"`
}

func (n *narration) view() NarrationView {
	return NarrationView{narration: n, Total: len(n.Chunks), Chunk: n.Chunks[n.Cursor], AtEnd: n.Cursor == len(n.Chunks)-1}
}

// StartNarration builds the chunks for a view and opens a session at the first one.
func (app *Service) StartNarration(ctx context.Context, actor ward.Actor, view string, bed int, locale string) (NarrationView, error) {
	if !i18n.Has(locale) {
		return NarrationView{}, fault.Invalid("INVALID_OPTION", "Use a language from GET /languages.")
	}
	s, now, err := app.snapshot(ctx)
	if err != nil {
		return NarrationView{}, err
	}
	chunks, err := s.Narrate(view, bed, now, app.clock(), locale)
	if err != nil {
		return NarrationView{}, err
	}
	n := &narration{ID: ward.NewID(), ActorID: actor.ID, View: view, Bed: bed, Locale: locale, Chunks: chunks,
		Expires: app.clock().Add(narrationTTL)}
	app.narrations.mu.Lock()
	defer app.narrations.mu.Unlock()
	if app.narrations.byID == nil {
		app.narrations.byID = map[string]*narration{}
	}
	app.pruneNarrations(actor.ID)
	app.narrations.byID[n.ID] = n
	return n.view(), nil
}

// pruneNarrations drops expired sessions and keeps per-user and total caps.
// The caller holds the lock.
func (app *Service) pruneNarrations(actor string) {
	now := app.clock()
	mine := []*narration{}
	for id, n := range app.narrations.byID {
		if now.After(n.Expires) {
			delete(app.narrations.byID, id)
		} else if n.ActorID == actor {
			mine = append(mine, n)
		}
	}
	for len(mine) >= narrationsPerUser || len(app.narrations.byID) >= maxNarrations && len(mine) > 0 {
		oldest := 0
		for i, n := range mine {
			if n.Expires.Before(mine[oldest].Expires) {
				oldest = i
			}
		}
		delete(app.narrations.byID, mine[oldest].ID)
		mine = append(mine[:oldest], mine[oldest+1:]...)
	}
}

func (app *Service) narration(actor ward.Actor, id string) (*narration, error) {
	n, ok := app.narrations.byID[id]
	if !ok || n.ActorID != actor.ID || app.clock().After(n.Expires) {
		return nil, fault.New(404, "NARRATION_NOT_FOUND", "This narration has ended. Start it again.")
	}
	return n, nil
}

// MoveNarration moves the cursor: next, previous, repeat, first or last.
func (app *Service) MoveNarration(actor ward.Actor, id, action string) (NarrationView, error) {
	app.narrations.mu.Lock()
	defer app.narrations.mu.Unlock()
	n, err := app.narration(actor, id)
	if err != nil {
		return NarrationView{}, err
	}
	switch action {
	case "next":
		n.Cursor = min(n.Cursor+1, len(n.Chunks)-1)
	case "previous":
		n.Cursor = max(n.Cursor-1, 0)
	case "first":
		n.Cursor = 0
	case "last":
		n.Cursor = len(n.Chunks) - 1
	case "repeat":
	default:
		return NarrationView{}, fault.Invalid("INVALID_OPTION", "action must be next, previous, repeat, first or last.")
	}
	n.Expires = app.clock().Add(narrationTTL)
	return n.view(), nil
}

// narrationText returns a chunk's text for speech, for its owner only.
func (app *Service) narrationText(actor ward.Actor, id string, index *int) (string, string, error) {
	app.narrations.mu.Lock()
	defer app.narrations.mu.Unlock()
	n, err := app.narration(actor, id)
	if err != nil {
		return "", "", err
	}
	i := n.Cursor
	if index != nil {
		i = *index
	}
	if i < 0 || i >= len(n.Chunks) {
		return "", "", fault.Invalid("INVALID_NUMBER", "chunk is outside the narration.")
	}
	return n.Chunks[i].Text, n.Locale, nil
}
