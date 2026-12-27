package domain

import (
	"fmt"
	"maps"
)

// Measured cycle lengths are preview preferences. Never send them to the
// keyboard or include them in lighting history and undo.
func (s *Service) WavePeriods() map[int]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.periods)
}
func (s *Service) SetWavePeriod(step, ms int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if step < 0 || step > 20 || (ms != 0 && (ms < 250 || ms > 60000)) {
		return fmt.Errorf("invalid Wave timing")
	}
	if err := s.ports.Store.SetWavePeriod(s.status.Profile, step, ms); err != nil {
		return err
	}
	if ms == 0 {
		delete(s.periods, step)
	} else {
		s.periods[step] = ms
	}
	return nil
}
