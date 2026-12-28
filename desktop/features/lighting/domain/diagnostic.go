package domain

import (
	"fmt"
	"slices"
)

// The diagnostic palette includes primary and secondary channels, full white,
// and amber. The editor also accepts arbitrary 24-bit sRGB colours.
var Palette = []string{"#FF0000", "#00FF00", "#0000FF", "#FFFF00", "#00FFFF", "#FF00FF", "#FFFFFF", "#FF9F0A"}
var Levels = []int{0, 20, 40, 60, 80, 100}

type Trial struct {
	Code   string
	Colour string
	Level  int
}

func (t Trial) State(base State) State {
	st := base.Copy()
	target := st.Keys
	if slices.Contains(SideCodes[:], t.Code) {
		target = st.Sides
	}
	target[t.Code] = Light{On: true, FX: "Static", Level: t.Level, Colour: t.Colour}
	return st
}

type Observation struct {
	Trial
	Result   string
	Observed string
}

// A trial remains active between steps and after a failed restore.
func (s *Service) TrialActive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.testing
}

// A trial can only start on an idle connection. While it is active, edits
// and reconnects must wait until the original overlay has been restored.
func (s *Service) Trial(t Trial) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	side := slices.Contains(SideCodes[:], t.Code)
	if (!side && !slices.Contains(s.codes, t.Code)) || !slices.Contains(Palette, t.Colour) || !slices.Contains(Levels, t.Level) {
		return fmt.Errorf("invalid test point")
	}
	if s.trial != nil {
		return fmt.Errorf("finish the current step first")
	}
	if s.status.Phase != "loaded" && s.status.Phase != "sent" {
		return fmt.Errorf("wait for USB connection and pending changes")
	}
	if s.capsApplied {
		return fmt.Errorf("turn off Caps Lock before testing LEDs")
	}
	if side && s.current.SideMasked() {
		return fmt.Errorf("enable side lights above 0%% before testing")
	}
	if !side && !s.current.Zones[0].On {
		return fmt.Errorf("enable key lighting before testing")
	}
	// A partially written table still needs to be restored on failure.
	s.testing = true
	if err := s.ports.Device.Send(s.status.Profile, t.State(s.current), Changes{Overlay: true}); err != nil {
		return err
	}
	s.trial = &t
	return nil
}

func (s *Service) Observe(result, observed string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.trial == nil || !slices.Contains([]string{"match", "other", "dark", "neighbour"}, result) || len(observed) > 64 {
		return fmt.Errorf("invalid observation")
	}
	if err := s.ports.Observations.Observe(s.status.Profile, Observation{Trial: *s.trial, Result: result, Observed: observed}); err != nil {
		return err
	}
	s.trial = nil
	return nil
}
func (s *Service) EndTrial() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.testing {
		return nil
	}
	if err := s.ports.Device.Send(s.status.Profile, s.current, Changes{Overlay: true}); err != nil {
		return err
	}
	s.testing = false
	s.trial = nil
	return nil
}
