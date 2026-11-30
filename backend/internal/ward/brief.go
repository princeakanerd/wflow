package ward

import (
	"fmt"
	"strings"

	"pehli-saans/backend/internal/i18n"
)

// ChartBrief is the whole ward in plain English for the voice assistant
// [BFR-LNG-25]: every bed with its latest confirmed readings and their age,
// what is due or overdue, open review alerts, Sentinel countdowns, the
// nurse's latest notes, and the mothers at home on follow-up with any
// danger signs and ASHA tasks. It is built from the same views the screens
// show, so the assistant can only say what the chart says.
//
// The bed lines are in the reply language (names already written in its
// script), so the model need not translate clinical phrasing or guess at a
// name; the rest is English, which it reads well.
func (s *State) ChartBrief(now Instant, locale string) string {
	en := i18n.Get(locale)
	loc := s.location()
	view := s.View(now)
	var b strings.Builder
	fmt.Fprintf(&b, "Ward time: %s. Beds: %d.\n", clockTime(now, loc), len(view.Beds))
	for _, bed := range view.Beds {
		if bed.Encounter == nil {
			fmt.Fprintf(&b, "Bed %d: empty.\n", bed.Bed)
			continue
		}
		e := bed.Encounter
		line := bedSentence(bed, now, loc, en)
		var extra []string
		if e.Age != nil {
			extra = append(extra, fmt.Sprintf("%d years", *e.Age))
		}
		if e.Parity != nil {
			if *e.Parity == 0 {
				extra = append(extra, "first baby")
			} else {
				extra = append(extra, fmt.Sprintf("para %d", *e.Parity))
			}
		}
		extra = append(extra, "admitted "+clockTime(e.AdmittedAt, loc))
		for _, in := range bed.Insights {
			if m := in.Messages["en-IN"]; m != "" {
				extra = append(extra, "Sentinel: "+m)
			}
		}
		notes, _ := s.EncounterNotes(e.ID)
		if len(notes) > 2 {
			notes = notes[len(notes)-2:]
		}
		for _, n := range notes {
			extra = append(extra, fmt.Sprintf("nurse's note at %s: %q", clockTime(n.CreatedAt, loc), n.Text))
		}
		fmt.Fprintf(&b, "%s (%s)\n", line, strings.Join(extra, "; "))
	}
	due := DueSummary(view)[locale]
	if due == "" {
		due = DueSummary(view)["en-IN"]
	}
	b.WriteString("Due now: " + due + "\n")
	for _, f := range s.FollowUps {
		if f.Status != "active" {
			continue
		}
		var checks []string
		for _, c := range f.CheckIns {
			st := c.Status
			if c.Outcome != "" {
				st = c.Outcome
			}
			if len(c.DangerSigns) > 0 {
				st += " (danger signs: " + strings.Join(c.DangerSigns, ", ") + ")"
			}
			checks = append(checks, c.Label+" "+st)
		}
		fmt.Fprintf(&b, "At home: %s, follow-up in %s; check-ins: %s.\n", f.MotherName, i18n.Get(f.Language).Name, strings.Join(checks, "; "))
	}
	for _, t := range s.CommunityTasks {
		if t.Status == "closed" {
			continue
		}
		asha := "no ASHA named"
		if t.ASHA != nil {
			asha = "ASHA " + t.ASHA.Name
		}
		fmt.Fprintf(&b, "ASHA task: %s, %s, %s, status %s.\n", t.MotherName, t.Priority, asha, t.Status)
	}
	return b.String()
}
