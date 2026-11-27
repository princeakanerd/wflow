package ward

import (
	"encoding/json"
	"errors"
	"time"

	"pehli-saans/backend/internal/fault"
)

// Instant keeps the API's UTC millisecond representation stable across runtimes.
type Instant struct{ time.Time }

const timestampLayout = "2006-01-02T15:04:05.000Z"

func At(t time.Time) Instant { return Instant{t.UTC().Truncate(time.Millisecond)} }

func (t Instant) MarshalJSON() ([]byte, error) { return json.Marshal(t.UTC().Format(timestampLayout)) }

func (t *Instant) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	parsed, err := time.Parse(timestampLayout, value)
	if err != nil {
		parsed, err = time.Parse("2006-01-02T15:04:05Z", value)
	}
	if err != nil {
		return errors.New("expected ISO UTC time with optional milliseconds")
	}
	if parsed.Format(timestampLayout) != value && parsed.Format("2006-01-02T15:04:05Z") != value {
		return errors.New("expected canonical ISO UTC time")
	}
	*t = At(parsed)
	return nil
}

func (s *State) Now(wall time.Time) Instant {
	if s.DemoNow != nil {
		ms := *s.DemoNow
		if s.DemoAnchorMS != nil {
			ms += max(0, wall.UnixMilli()-*s.DemoAnchorMS)
		}
		return At(time.UnixMilli(ms))
	}
	return At(wall)
}

// ClockMode reports "paused", "running" (simulated time flows with the wall
// clock) or "real".
func (s *State) ClockMode() string {
	switch {
	case s.DemoNow == nil:
		return "real"
	case s.DemoAnchorMS != nil:
		return "running"
	default:
		return "paused"
	}
}

// SetClock switches the demonstration clock [DEM-007, TIM-013]. Switching to
// real time is refused when it would move time backwards, which would make
// recorded observations appear to lie in the future [TIM-012].
func (s *State) SetClock(mode string, wall time.Time) (Instant, []string, error) {
	now := s.Now(wall)
	ms := now.UnixMilli()
	switch mode {
	case "paused":
		s.DemoNow, s.DemoAnchorMS = &ms, nil
	case "running":
		anchor := wall.UnixMilli()
		s.DemoNow, s.DemoAnchorMS = &ms, &anchor
	case "real":
		if wall.Before(now.Time) {
			return now, nil, fault.Conflict("CLOCK_BACKWARD", "Real time is earlier than the simulated clock; recorded data would appear to be in the future.")
		}
		s.DemoNow, s.DemoAnchorMS = nil, nil
	default:
		return now, nil, fault.Invalid("INVALID_OPTION", "Clock mode must be paused, running or real.")
	}
	next := s.Now(wall)
	s.audit(Actor{"system", "SYS", "system"}, "clock_"+mode, "", next, nil)
	return next, s.RefreshAlerts(next), nil
}

func (s *State) Advance(minutes int, wall time.Time) (Instant, []string, error) {
	if minutes < 1 || minutes > 1440 {
		return Instant{}, nil, fault.Invalid("INVALID_NUMBER", "Minutes must be from 1 to 1440.")
	}
	if s.DemoNow == nil {
		return Instant{}, nil, fault.Conflict("REAL_CLOCK", "Only the synthetic clock can advance.")
	}
	*s.DemoNow += int64(minutes) * 60_000
	next := s.Now(wall)
	return next, s.RefreshAlerts(next), nil
}
