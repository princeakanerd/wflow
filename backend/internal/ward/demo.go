package ward

import (
	"time"
)

func DemoState() *State {
	now := At(time.Date(2026, 11, 27, 5, 10, 0, 0, time.UTC))
	ms := now.UnixMilli()
	s := &State{Timezone: "Asia/Kolkata", Name: "District Hospital Sitapur · demo", DemoNow: &ms,
		Encounters: []*Encounter{}, Assignments: []*Assignment{}, Observations: []*Observation{},
		Proposals: []*Proposal{}, Alerts: []*Alert{}, Deferrals: []Deferral{}, Audit: []map[string]any{}}
	seed := Actor{ID: "seed", Initials: "DEMO", Role: "seed", DeviceID: "seed"}
	// Parity follows the prototype brief: Sunita's second baby, Rukhsana's
	// and Pooja's first, Meena's third.
	fixtures := []struct {
		name                                     string
		age, parity, bed, cm, since, fhr, ageFHR int
	}{
		{"Sunita", 24, 1, 1, 5, 160, 136, 30}, {"Rukhsana", 19, 0, 2, 5, 50, 132, 50},
		{"Meena", 28, 2, 3, 7, 70, 142, 20}, {"Pooja", 22, 0, 4, 6, 310, 138, 35},
	}
	for _, fixture := range fixtures {
		start := At(now.Add(-time.Duration(fixture.since) * time.Minute))
		e, _, err := s.Admit(seed, AdmitInput{Name: fixture.name, Age: &fixture.age, Parity: &fixture.parity,
			Bed: fixture.bed, Stage: "first"}, start)
		if err != nil {
			panic(err)
		}
		add := func(field, unit string, value int, at Instant) {
			reading := Reading{Field: field, Unit: &unit, Value: float64(value)}
			o := &Observation{Reading: reading, ID: NewID(), Revision: 1, EncounterID: e.ID,
				Bed: fixture.bed, ObservedAt: at, RecordedAt: at, ActorID: seed.ID,
				Source: Source{Kind: "seed"}, Status: "active"}
			o.RootID = o.ID
			s.Observations = append(s.Observations, o)
		}
		add("dilation", "cm", fixture.cm, start)
		add("fhr", "bpm", fixture.fhr, At(now.Add(-time.Duration(fixture.ageFHR)*time.Minute)))
		if fixture.bed == 4 {
			add("dilation", "cm", 6, At(now.Add(-160*time.Minute)))
			add("dilation", "cm", 6, now)
		}
	}
	return s
}
