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
	CapsKey  bool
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
	capsLock     bool
	capsApplied  bool
	canPreload   bool
	capsPrepared bool
	closing      bool
	pending      Changes
	wake         chan struct{}
	stop         chan struct{}
	done         chan struct{}
}

func New(ports Ports, codes []string, profile int, online bool) (*Service, error) {
	s, err := Load(ports, codes, profile, online)
	if err != nil {
		return nil, err
	}
	s.Start(false)
	return s, nil
}

// Load validates a selection without starting USB work. Start it once the
// previous editor has finished restoring its indicator on the same device.
func Load(ports Ports, codes []string, profile int, online bool) (*Service, error) {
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
	if online {
		indicator, err := ports.Store.Indicator(profile)
		if err != nil {
			return nil, err
		}
		s.status.CapsKey = indicator.Enabled
		if indicator.Active {
			// A previous session lost USB or exited before it could restore.
			s.pending.merge(Changes{Keys: st.KeysDark(), Overlay: true})
		}
	} else {
		s.status.Phase = "offline"
	}
	return s, nil
}

func (s *Service) Start(canPreload bool) {
	s.canPreload = canPreload
	s.kick()
	go s.run()
}

func (s *Service) State() State   { s.mu.Lock(); defer s.mu.Unlock(); return s.current.Copy() }
func (s *Service) Status() Status { s.mu.Lock(); defer s.mu.Unlock(); return s.status }
func (d *Changes) merge(o Changes) {
	d.Keys = d.Keys || o.Keys
	d.Side = d.Side || o.Side
	d.Overlay = d.Overlay || o.Overlay
}

func (s *Service) preloadCaps() bool {
	z := s.current.Zones
	return s.canPreload && s.status.CapsKey && !s.closing && !z[0].On && !z[1].On && !z[2].On
}

func (s *Service) kick() {
	if !s.online || (!s.pending.Any() && s.capsLock == s.capsApplied && s.preloadCaps() == s.capsPrepared) {
		return
	}
	if s.status.Phase != "sending" {
		s.status.Phase = "pending"
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Only the Windows input monitor supplies lock state. The WebView may opt
// into the feature, but cannot simulate a physical toggle or request a frame.
func (s *Service) CapsLockChanged(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || !s.status.CapsKey || s.testing || s.dry != nil || on == s.capsLock {
		return
	}
	s.capsLock = on
	s.kick()
}

func (s *Service) EnableCapsKey(enabled bool) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.online || s.closing || s.checkRecovery() != nil {
		return s.status, fmt.Errorf("wait for an idle USB connection and leave dry run")
	}
	if err := s.ports.Store.SetIndicator(s.status.Profile, Indicator{Enabled: enabled, Active: s.capsApplied || s.capsPrepared}); err != nil {
		return s.status, err
	}
	s.status.CapsKey = enabled
	if !enabled {
		s.capsLock = false
	}
	s.kick()
	return s.status, nil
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
	if s.capsApplied {
		return Snapshot{}, fmt.Errorf("turn off Caps Lock before starting a dry run")
	}
	if s.testing || s.status.Phase == "sending" || s.status.Phase == "pending" {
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
	s.capsLock, s.capsApplied, s.capsPrepared, s.status.CapsKey = false, false, false, false
	s.pending = Changes{}
	s.status.Phase, s.status.Error = "offline", ""
	return nil
}
func (s *Service) flush() {
	s.mu.Lock()
	if !s.online || s.testing || s.dry != nil {
		s.mu.Unlock()
		return
	}
	prepare := s.preloadCaps()
	indicator := Indicator{Enabled: s.status.CapsKey, Active: s.capsLock || prepare}
	transition := s.capsLock != s.capsApplied || prepare != s.capsPrepared
	if !s.pending.Any() && !transition {
		// A quick on/off pair can cancel during the debounce interval.
		if s.status.Phase == "pending" {
			s.status.Phase = "loaded"
		}
		s.mu.Unlock()
		return
	}
	st, d, p := s.current, s.pending, s.status.Profile
	d.CapsLock, d.PreloadCaps = s.capsLock, prepare
	d.ClearPreload = s.capsPrepared && !s.capsLock && !st.KeysDark()
	if transition || prepare {
		// Only a pure toggle after a successful preload can reuse the table.
		// Edits, reapply, recovery and retries always send complete pages.
		reuse := prepare && s.capsPrepared && !d.Any()
		d.merge(Changes{Keys: st.KeysDark(), Overlay: !reuse})
	}
	// Journal the need to restore before a temporary write. A simultaneous
	// profile edit has its own unsent desired state and is never auto-replayed.
	var err error
	if indicator.Active && !s.capsApplied && !s.capsPrepared && (!s.pending.Any() || s.status.Revision == 0) {
		err = s.ports.Store.SetIndicator(p, indicator)
	}
	s.pending = Changes{}
	s.status.Phase = "sending"
	s.mu.Unlock()
	if err == nil {
		err = s.ports.Device.Send(p, st, d)
	}
	if err == nil {
		err = s.ports.Store.RecordSent(p, st, indicator)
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
	s.capsApplied, s.capsPrepared = d.CapsLock, d.PreloadCaps
	s.status.Phase = "sent"
	s.kick()
}
func (s *Service) run() {
	defer close(s.done)
	for {
		select {
		case <-s.stop:
			s.flush()
			return
		case <-s.wake:
			// Coalesce slider edits, but let a lock change through promptly.
			for {
				s.mu.Lock()
				delay := 135 * time.Millisecond
				if !s.pending.Any() && s.capsLock != s.capsApplied {
					delay = 10 * time.Millisecond
				}
				s.mu.Unlock()
				select {
				case <-s.stop:
					s.flush()
					return
				case <-s.wake:
					continue
				case <-time.After(delay):
					s.flush()
				}
				break
			}
		}
	}
}
func (s *Service) Close() {
	s.mu.Lock()
	s.closing = true
	s.capsLock = false
	if s.dry != nil && s.capsPrepared {
		// A simulated edit must never become the shutdown restore point.
		s.current, s.status, s.dry = s.dry.State, s.dry.Status, nil
	}
	s.mu.Unlock()
	close(s.stop)
	<-s.done
}
