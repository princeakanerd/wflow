package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"pehli-saans/backend/internal/assistant"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// Charting commands read by the language model [BFR-LNG-21]. The nurse says
// what she wants in her own words and order ("heart rate 140, bed 3", "uh,
// out, bed 4 FHR 132"); the model fills the slots; the service asks only for
// what is missing ("Which bed?", or "Which reading for bed 3?") and
// remembers the rest, so her next words complete it. Every number must be in
// what she said, the bed must be occupied, and the result is rewritten into
// the grammar's own wording and parsed by it, so validation, the
// confusable-number warnings and the read-back are exactly as before.

const pendingTTL = 2 * time.Minute

type pendingCommand struct {
	bed      int
	readings []assistant.Spoken
	said     string
	at       time.Time
}

type pendingCommands struct {
	mu sync.Mutex
	m  map[string]pendingCommand
}

func (p *pendingCommands) get(session string, now time.Time) (pendingCommand, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	c, ok := p.m[session]
	if !ok || now.Sub(c.at) > pendingTTL {
		return pendingCommand{}, false
	}
	return c, true
}

func (p *pendingCommands) set(session string, c pendingCommand) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.m == nil {
		p.m = map[string]pendingCommand{}
	}
	p.m[session] = c
}

func (p *pendingCommands) clear(session string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.m, session)
}

func (c pendingCommand) describe() string {
	var parts []string
	if c.bed > 0 {
		parts = append(parts, fmt.Sprintf("bed %d", c.bed))
	}
	for _, r := range c.readings {
		if r.Value != nil {
			parts = append(parts, fmt.Sprintf("%s %v", r.Field, *r.Value))
		} else {
			parts = append(parts, r.Field+" "+r.Text)
		}
	}
	return strings.Join(parts, ", ")
}

// understandCommand asks the model what the nurse said. It returns a
// command to carry out, or a reply asking for what is missing, or
// understood=false to let the grammar decide (no model, a model error, or
// a command the model does not handle).
func (app *Service) understandCommand(ctx context.Context, state *ward.State, in *VoiceInput, captured, now ward.Instant,
	opts speech.Options) (speech.Command, map[string]any, bool) {
	a := app.assistantClient()
	if a == nil {
		return speech.Command{}, nil, false
	}
	wall := app.clock()
	pend, hasPending := app.pendingCommands.get(in.SessionID, wall)
	view := state.View(now)
	var occupied []int
	var beds []string
	for _, b := range view.Beds {
		if b.Encounter != nil {
			occupied = append(occupied, b.Bed)
			beds = append(beds, fmt.Sprintf("%d %s", b.Bed, b.Encounter.Name))
		}
	}
	rctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	r, err := a.ReadCommand(rctx, assistant.CommandContext{Said: in.Transcript, Language: in.Language,
		Beds: strings.Join(beds, ", "), Pending: pend.describe(), ReadbackShown: in.ProposalID != ""})
	if err != nil {
		app.metrics.Inc("pehli_command_model_total", "Charting commands read by the language model, by outcome.", "outcome", "error")
		return speech.Command{}, nil, false
	}
	app.metrics.Inc("pehli_command_model_total", "Charting commands read by the language model, by outcome.", "outcome", r.Intent)
	switch r.Intent {
	case "confirm", "cancel":
		if in.ProposalID != "" {
			return speech.Command{Intent: r.Intent}, nil, true
		}
		return speech.Command{}, nil, false
	case "due", "handover":
		return speech.Command{Intent: r.Intent}, nil, true
	case "query":
		if r.Bed > 0 && len(r.Readings) == 0 && slices.Contains(occupied, r.Bed) {
			return speech.Command{Intent: "query", Bed: r.Bed}, nil, true
		}
	case "record":
	default:
		return speech.Command{}, nil, false
	}

	// A command, possibly finishing an earlier one.
	bed, readings, said := r.Bed, r.Readings, strings.TrimSpace(in.Transcript)
	if hasPending {
		if bed == 0 && pend.bed > 0 && len(readings) > 0 {
			bed = pend.bed
			said = pend.said + " · " + said
		} else if len(readings) == 0 && len(pend.readings) > 0 && bed > 0 {
			readings = pend.readings
			said = pend.said + " · " + said
		}
	}
	if r.Intent == "query" && len(readings) == 0 && bed > 0 {
		// "Bed 3" alone: she is starting a reading, not asking.
		r.Intent = "record"
	}
	// Every number must be one she said (in this or the completing turn).
	heard := speech.SpokenNumbersAny(said)
	// Every number must be one she said. Accepting a value the words do not
	// show was tried and rejected: misspelled number words ("एकशे चाईस")
	// then became wrong values (142 for 140) offered for a quick "haan".
	// Asking again is safer.
	var kept []assistant.Spoken
	for _, x := range readings {
		// A model that wrote the number as text ("132", "ek sau chalis")
		// for a numeric reading: read it, if it is exactly one number.
		if x.Value == nil && x.Field != "liquor" && x.Field != "uterine_tone" && x.Field != "breastfeeding" && x.Field != "skin_to_skin" {
			if ns := speech.SpokenNumbersAny(x.Text); len(uniq(ns)) == 1 {
				v := ns[0]
				x.Value, x.Text = &v, ""
			}
		}
		if !slices.Contains(assistant.Fields, x.Field) {
			continue
		}
		if !grounded(x, heard) {
			continue
		}
		kept = append(kept, x)
	}
	switch {
	case bed > 0 && !slices.Contains(occupied, bed):
		app.pendingCommands.set(in.SessionID, pendingCommand{readings: kept, said: said, at: wall})
		return speech.Command{}, map[string]any{"intent": "clarify", "code": "BED_REQUIRED", "emptyBed": bed}, true
	case bed == 0 && len(kept) > 0:
		app.pendingCommands.set(in.SessionID, pendingCommand{readings: kept, said: said, at: wall})
		return speech.Command{}, map[string]any{"intent": "clarify", "code": "BED_REQUIRED"}, true
	case bed > 0 && len(kept) == 0:
		app.pendingCommands.set(in.SessionID, pendingCommand{bed: bed, said: said, at: wall})
		return speech.Command{}, map[string]any{"intent": "clarify", "code": "READING_REQUIRED", "bed": bed}, true
	case bed == 0:
		return speech.Command{}, nil, false // nothing usable: let the grammar try
	}
	canonical := canonicalCommand(bed, kept)
	cmd := speech.InterpretWith(canonical, captured, opts)
	if cmd.Intent != "record" || len(cmd.Entries) != 1 || len(cmd.Entries[0].Observations) != len(kept) {
		// The grammar did not read the rewrite as intended: never guess.
		return speech.Command{}, nil, false
	}
	for i := range cmd.Entries[0].Observations {
		cmd.Entries[0].Observations[i].Evidence = &said
	}
	in.Transcript = said
	app.pendingCommands.clear(in.SessionID)
	return cmd, nil, true
}

// grounded reports whether a reading's numbers were all said.
func grounded(x assistant.Spoken, heard []float64) bool {
	has := func(v *float64) bool {
		return v != nil && slices.ContainsFunc(heard, func(h float64) bool { return math.Abs(h-*v) < 1e-9 })
	}
	switch x.Field {
	case "liquor", "uterine_tone", "breastfeeding", "skin_to_skin":
		return strings.TrimSpace(x.Text) != ""
	case "bp":
		return has(x.Value) && has(x.Value2)
	}
	return has(x.Value)
}

func num(v *float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", *v), "0"), ".")
}

// canonicalCommand writes the readings in the grammar's own words.
func canonicalCommand(bed int, readings []assistant.Spoken) string {
	parts := []string{fmt.Sprintf("bed %d", bed)}
	var apgar1, apgar5 *float64
	for _, x := range readings {
		switch x.Field {
		case "fhr":
			parts = append(parts, "fhr "+num(x.Value))
		case "pulse":
			parts = append(parts, "pulse "+num(x.Value))
		case "bp":
			parts = append(parts, "bp "+num(x.Value)+" by "+num(x.Value2))
		case "temperature":
			parts = append(parts, "temperature "+num(x.Value))
		case "dilation":
			parts = append(parts, "cervix "+num(x.Value)+" cm")
		case "contractions":
			parts = append(parts, num(x.Value)+" contraction 10 minute mein")
		case "duration":
			parts = append(parts, "duration "+num(x.Value)+" seconds")
		case "liquor":
			parts = append(parts, "liquor "+strings.ToLower(strings.TrimSpace(x.Text)))
		case "blood_loss":
			parts = append(parts, "blood loss "+num(x.Value)+" ml")
		case "uterine_tone":
			parts = append(parts, "uterus "+strings.ToLower(strings.TrimSpace(x.Text)))
		case "apgar1":
			apgar1 = x.Value
		case "apgar5":
			apgar5 = x.Value
		case "birth_weight":
			parts = append(parts, "birth weight "+num(x.Value)+" g")
		case "oxytocin":
			parts = append(parts, "oxytocin "+num(x.Value)+" units")
		case "breastfeeding":
			parts = append(parts, "breastfeeding started")
		case "skin_to_skin":
			parts = append(parts, "skin to skin started")
		}
	}
	switch {
	case apgar1 != nil && apgar5 != nil:
		parts = append(parts, "apgar "+num(apgar1)+" and "+num(apgar5))
	case apgar1 != nil:
		parts = append(parts, "apgar "+num(apgar1))
	case apgar5 != nil:
		parts = append(parts, "apgar5 "+num(apgar5))
	}
	return strings.Join(parts, " , ")
}

func uniq(v []float64) []float64 {
	out := []float64{}
	for _, x := range v {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}
