package domain

import (
	"fmt"
	"slices"
	"sync"
	"time"
)

// Status describes transport, never a physical or optical acknowledgement.
type Status struct {
	Profile  int
	Revision int
	Phase    string
	Error    string
}
type Service struct {
	ports        Ports
	periods      map[int]int
	previous     *State
	dry          *Snapshot
	livePrevious *State
	testing      bool
	trial        *Trial
	codes        []string
	mu           sync.Mutex
	current      State
	status       Status
	online       bool
	pending      Changes
	wake         chan struct{}
	stop         chan struct{}
	done         chan struct{}
}

func New(ports Ports, codes []string, profile int, online bool) (*Service, error) {
	if ports.Store == nil || ports.Device == nil || ports.Observations == nil || ports.Profiles == nil {
		return nil, fmt.Errorf("incomplete lighting ports")
	}
	st, err := ports.Store.Load(profile)
	if err != nil {
		return nil, err
	}
	if err = st.Validate(codes); err != nil {
		return nil, err
	}
	s := &Service{ports: ports, codes: slices.Clone(codes), current: st, online: online,
		status: Status{Profile: profile, Phase: "loaded"}, wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	prior, legacy, err := ports.Store.LegacyOverlay(profile)
	if err != nil {
		return nil, err
	}
	s.periods, err = ports.Store.WavePeriods(profile)
	if err != nil {
		return nil, err
	}
	s.pending.Overlay = legacy && st.needsOverlayRepair(prior, codes)
	if !online {
		s.status.Phase = "offline"
	}
	s.kick()
	go s.run()
	return s, nil
}
func (s *Service) State() State   { s.mu.Lock(); defer s.mu.Unlock(); return s.current.Copy() }
func (s *Service) Status() Status { s.mu.Lock(); defer s.mu.Unlock(); return s.status }
func (d *Changes) merge(o Changes) {
	d.Keys = d.Keys || o.Keys
	d.Side = d.Side || o.Side
	d.Overlay = d.Overlay || o.Overlay
}
func (s *Service) kick() {
	if !s.online || !s.pending.Any() {
		return
	}
	s.status.Phase = "pending"
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) snapshotLocked() Snapshot {
	return Snapshot{State: s.current.Copy(), Status: s.status, CanUndo: s.previous != nil}
}
func (s *Service) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

func (s *Service) Edit(c Command) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.testing {
		return Snapshot{}, fmt.Errorf("stop the LED check before editing")
	}
	var st State
	if c.Action == Undo {
		if s.previous == nil {
			return Snapshot{}, fmt.Errorf("nothing to undo")
		}
		st = *s.previous
	} else {
		var err error
		st, err = s.current.Apply(c, s.codes)
		if err != nil {
			return Snapshot{}, err
		}
	}
	// Persist before publication. A failed save cannot change the view,
	// the undo target or any pending hardware writes.
	if s.dry != nil {
		if err := s.ports.Device.(Simulator).Simulate(st, Between(s.current, st)); err != nil {
			return Snapshot{}, err
		}
	} else if err := s.ports.Store.Save(s.status.Profile, st); err != nil {
		return Snapshot{}, err
	}
	if c.Action == Undo {
		s.previous = nil
	} else if !c.Continue || s.previous == nil {
		prior := s.current
		s.previous = &prior
	}
	d := Between(s.current, st)
	s.current = st
	if d.Any() && s.dry == nil {
		s.status.Revision++
		s.pending.merge(d)
		s.kick()
	}
	return s.snapshotLocked(), nil
}

// Dry runs use an isolated working state. Discard all simulated edits on exit.
type Simulator interface{ Simulate(State, Changes) error }

func (s *Service) DryRun(enabled bool) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if (s.dry != nil) == enabled {
		return s.snapshotLocked(), nil
	}
	if s.testing || s.status.Phase == "sending" || (s.online && s.pending.Any()) {
		return Snapshot{}, fmt.Errorf("finish pending lighting operations first")
	}
	if enabled {
		if _, ok := s.ports.Device.(Simulator); !ok {
			return Snapshot{}, fmt.Errorf("dry run unavailable")
		}
		saved := s.snapshotLocked()
		s.dry = &saved
		s.livePrevious = s.previous
		s.previous = nil
		s.status.Phase = "dry"
	} else {
		s.current = s.dry.State
		s.status = s.dry.Status
		s.previous = s.livePrevious
		s.dry = nil
		s.livePrevious = nil
	}
	return s.snapshotLocked(), nil
}
func (s *Service) Reconnect() (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reconnectLocked()
}
func (s *Service) reconnectLocked() (Status, error) {
	if s.testing || s.dry != nil {
		return s.status, fmt.Errorf("stop the LED check before reconnecting")
	}
	if s.online {
		return s.status, nil
	}
	profile, err := s.ports.Profiles.Profile()
	if err != nil {
		return s.status, err
	}
	if profile != s.status.Profile {
		return s.status, fmt.Errorf("profile changed to %d, reopen to load its settings", profile+1)
	}
	s.online = true
	s.status.Error = ""
	s.status.Phase = "loaded"
	s.kick()
	return s.status, nil
}

// Reapply sends the complete local lighting, even if no edit is pending.
// Use the ordinary worker so profile checks, pacing and retry are unchanged.
func (s *Service) Reapply() (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkRecovery(); err != nil {
		return s.status, err
	}
	if _, err := s.reconnectLocked(); err != nil {
		return s.status, err
	}
	s.status.Revision++
	s.pending = Changes{Keys: true, Side: true, Overlay: true}
	s.kick()
	return s.status, nil
}

func (s *Service) checkRecovery() error {
	if s.testing || s.dry != nil || s.status.Phase == "pending" || s.status.Phase == "sending" {
		return fmt.Errorf("finish lighting changes and LED tests, then leave dry run")
	}
	if !s.online && s.status.Phase != "failed" {
		return fmt.Errorf("select a keyboard connected by USB")
	}
	return nil
}

// DisconnectForReset excludes new edits, dry runs and trials until the
// transfer finishes. Failed lighting edits remain saved but must not replay
// on shutdown or reconnect after a reset.
func (s *Service) DisconnectForReset(reset func(int) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkRecovery(); err != nil {
		return err
	}
	if err := reset(s.status.Profile); err != nil {
		return err
	}
	s.online = false
	s.pending = Changes{}
	s.status.Phase, s.status.Error = "offline", ""
	return nil
}
func (s *Service) flush() {
	s.mu.Lock()
	if !s.online || !s.pending.Any() {
		s.mu.Unlock()
		return
	}
	st, d, p := s.current, s.pending, s.status.Profile
	s.pending = Changes{}
	s.status.Phase = "sending"
	s.mu.Unlock()
	err := s.ports.Device.Send(p, st, d)
	if err == nil {
		err = s.ports.Store.MarkSent(p, st)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.pending.merge(d)
		s.status.Error = err.Error()
		s.status.Phase = "failed"
		s.online = false
		return
	}
	s.status.Phase = "sent"
	if s.pending.Any() {
		s.status.Phase = "pending"
	}
}
func (s *Service) run() {
	defer close(s.done)
	for {
		select {
		case <-s.stop:
			s.flush()
			return
		case <-s.wake:
			// Wait for slider/coalesced colour events to settle.
			for {
				select {
				case <-s.stop:
					s.flush()
					return
				case <-s.wake:
					continue
				case <-time.After(135 * time.Millisecond):
					s.flush()
				}
				break
			}
		}
	}
}
func (s *Service) Close() { close(s.stop); <-s.done }
