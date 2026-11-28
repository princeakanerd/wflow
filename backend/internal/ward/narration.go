package ward

import (
	"fmt"
	"slices"
	"time"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/i18n"
)

// Narration turns a screen into short spoken chunks in any language, for
// blind and low-vision staff and for anyone working hands-free
// [BFR-ACC-01, BFR-ACC-04]. Every sentence comes from chart data through
// the catalogue templates, never from free text.

// Chunk is one sentence or short paragraph to speak.
type Chunk struct {
	Index int    `json:"index"`
	Kind  string `json:"kind"` // overview, bed, trend, due, alert, handover, end
	Bed   int    `json:"bed,omitempty"`
	Text  string `json:"text"`
}

// NarrationViews are the screens that can be narrated.
var NarrationViews = []string{"ward", "bed", "due", "alerts", "handover"}

const trendWindow = 4 * time.Hour

// Trends describes an encounter's recent readings in words: the range of
// each vital sign over the last four hours and the cervical progression.
func (s *State) Trends(encounterID string, now Instant, c *i18n.Catalog) []string {
	window := duration(trendWindow.Minutes(), c)
	var out []string
	for _, field := range []string{"fhr", "pulse", "bp", "temperature"} {
		var values []float64
		var texts []string
		for _, o := range s.currentObservations(encounterID, now) {
			if o.Field != field || now.Sub(o.ObservedAt.Time) > trendWindow {
				continue
			}
			v, ok := number(o.Value)
			if field == "bp" {
				sys, _, okBP := bloodPressure(o.Value)
				v, ok = sys, okBP
			}
			if ok {
				values = append(values, v)
				texts = append(texts, valueText(o))
			}
		}
		name := c.Field(field)
		switch len(values) {
		case 0:
			if field == "fhr" {
				out = append(out, c.Msg("trendNone", name, window))
			}
		case 1:
			out = append(out, c.Msg("trendOne", name, texts[0], window))
		default:
			lo, hi := slices.Min(values), slices.Max(values)
			loText, hiText := fmt.Sprint(lo), fmt.Sprint(hi)
			if field == "bp" {
				loText, hiText = texts[slices.Index(values, lo)], texts[slices.Index(values, hi)]
			}
			out = append(out, c.Msg("trendRange", name, loText, hiText, window, len(values)))
		}
	}
	var cervix []*Observation
	for _, o := range s.currentObservations(encounterID, now) {
		if o.Field == "dilation" {
			cervix = append(cervix, o)
		}
	}
	if len(cervix) >= 2 {
		slices.SortFunc(cervix, func(a, b *Observation) int { return a.ObservedAt.Compare(b.ObservedAt.Time) })
		first, last := cervix[0], cervix[len(cervix)-1]
		fv, _ := number(first.Value)
		lv, _ := number(last.Value)
		out = append(out, c.Msg("cervixTrend", fv, lv, duration(last.ObservedAt.Sub(first.ObservedAt.Time).Minutes(), c)))
	}
	return out
}

// Narrate builds the chunks for a view. bed selects one bed for "bed".
func (s *State) Narrate(view string, bed int, now Instant, wall time.Time, locale string) ([]Chunk, error) {
	c, loc := i18n.Get(locale), s.location()
	w := s.View(now)
	var chunks []Chunk
	add := func(kind string, bed int, text string) {
		chunks = append(chunks, Chunk{Index: len(chunks), Kind: kind, Bed: bed, Text: text})
	}
	switch view {
	case "ward":
		occupied, alerts := 0, 0
		for _, b := range w.Beds {
			if b.Encounter != nil && b.BedDetails != nil {
				occupied++
				for _, a := range b.Alerts {
					if a.Current && a.Status == "open" {
						alerts++
					}
				}
			}
		}
		add("overview", 0, c.Msg("wardOverview", occupied, BedCount, alerts, len(DueTasks(w, true))))
		for _, b := range w.Beds {
			if b.Encounter != nil {
				add("bed", b.Bed, bedSentence(b, now, loc, c))
			}
		}
	case "bed":
		if err := CheckBed(bed); err != nil {
			return nil, err
		}
		b := w.Beds[bed-1]
		if b.Encounter == nil {
			add("bed", bed, c.Msg("bedEmpty", bed))
			break
		}
		add("bed", bed, bedSentence(b, now, loc, c))
		for _, t := range s.Trends(b.Encounter.ID, now, c) {
			add("trend", bed, t)
		}
	case "due":
		add("due", 0, DueSummary(w)[c.Locale])
	case "alerts":
		for _, b := range w.Beds {
			if b.BedDetails == nil {
				continue // empty bed
			}
			for _, a := range b.Alerts {
				if a.Current && (a.Status == "open" || a.Status == "acknowledged") {
					add("alert", b.Bed, c.Msg("bed", b.Bed)+c.Sentence+c.Alert(a.Code)+c.End)
				}
			}
		}
		if len(chunks) == 0 {
			add("alert", 0, c.Msg("noAlerts"))
		}
	case "handover":
		hc, err := s.HandoverSpeech(now, bed, locale, wall)
		if err != nil {
			return nil, err
		}
		for _, h := range hc {
			add("handover", h.Bed, h.Text)
		}
	default:
		return nil, fault.Invalid("INVALID_OPTION", "view must be ward, bed, due, alerts or handover.")
	}
	add("end", 0, c.Msg("narrationEnd"))
	return chunks, nil
}
