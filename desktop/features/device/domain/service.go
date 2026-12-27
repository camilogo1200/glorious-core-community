package domain

import (
	"errors"
	"fmt"
	"regexp"
	"sync"
)

type Timers struct{ Idle, Deep uint16 }
type Schedule [3]Timers // 2.4 GHz, Bluetooth, USB
type Info struct {
	Cable, Receiver                                    bool
	Firmware, LED, USBID, ReceiverID, ReceiverFirmware string
	Profile, Layer                                     int
	Timers                                             *Schedule
	Warning                                            string
}
type Preferences struct {
	Log  bool
	Name string
	// Empty means the lighting profile's built-in finish.
	Look []string
}
type Frame struct {
	At                                  int64
	Link, Direction, Bytes, Description string
}
type Hardware interface {
	Inspect() (Info, error)
	Change(before, after Schedule) error
}
type Repository interface {
	Load() (Preferences, error)
	Save(Preferences) error
}
type Log interface {
	Enable(bool)
	Clear()
	Frames() []Frame
}
type Service struct {
	mu       sync.Mutex
	hw       Hardware
	repo     Repository
	log      Log
	prefs    Preferences
	current  Info
	previous *Schedule
}
type Snapshot struct {
	Info     Info
	Settings Preferences
	Previous *Schedule
}
type Manager interface {
	Inspect() (Snapshot, error)
	Settings() Preferences
	Configure(Preferences) error
	EditTimer(int, bool, uint16) (Snapshot, error)
	SetWirelessIdle() (Snapshot, error)
	Restore() (Snapshot, error)
	Frames() []Frame
	Clear()
}

func New(hw Hardware, repo Repository, log Log) (*Service, error) {
	p, e := repo.Load()
	if e != nil {
		return nil, e
	}
	if e = validate(p); e != nil {
		return nil, e
	}
	log.Enable(p.Log)
	return &Service{hw: hw, repo: repo, log: log, prefs: p}, nil
}

var colour = regexp.MustCompile("^#[a-fA-F0-9]{6}$")

func validate(p Preferences) error {
	if len([]rune(p.Name)) > 40 {
		return errors.New("keyboard name is too long")
	}
	if len(p.Look) != 0 && len(p.Look) != 5 {
		return errors.New("select all five surfaces")
	}
	for _, c := range p.Look {
		if !colour.MatchString(c) {
			return fmt.Errorf("invalid finish colour")
		}
	}
	return nil
}
func (s *Service) Settings() Preferences { s.mu.Lock(); defer s.mu.Unlock(); return s.prefs }
func (s *Service) Configure(p Preferences) error {
	if err := validate(p); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.repo.Save(p); err != nil {
		return err
	}
	s.prefs = p
	s.log.Enable(p.Log)
	return nil
}
func (s *Service) Frames() []Frame    { return s.log.Frames() }
func (s *Service) Clear()             { s.log.Clear() }
func (s *Service) snapshot() Snapshot { return Snapshot{s.current, s.prefs, s.previous} }
func (s *Service) Inspect() (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, e := s.hw.Inspect()
	if e != nil {
		s.current = Info{}
		return Snapshot{}, e
	}
	if v.Timers == nil || s.current.Timers == nil || *v.Timers != *s.current.Timers {
		s.previous = nil
	}
	s.current = v
	return s.snapshot(), nil
}
func (s *Service) EditTimer(link int, deep bool, seconds uint16) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current.Timers == nil {
		return Snapshot{}, errors.New("read the timers over USB first")
	}
	if link < 0 || link > 2 || deep && link == 2 {
		return Snapshot{}, errors.New("unsupported timer")
	}
	if seconds < 60 && (deep || seconds != 0) || (seconds == 65535 && !deep) {
		return Snapshot{}, errors.New("invalid timeout")
	}
	next := *s.current.Timers
	if deep {
		next[link].Deep = seconds
	} else {
		next[link].Idle = seconds
	}
	if link != 2 && !validWirelessTimers(next[link]) {
		return Snapshot{}, errors.New("choose an idle timeout shorter than the experimental deep-sleep setting")
	}
	return s.change(next)
}

// The archived RF image reads one shared idle field. Set both CORE-labelled
// wireless fields in one transaction so one Restore reverses the whole edit.
func (s *Service) SetWirelessIdle() (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current.Timers == nil || !s.current.Cable {
		return Snapshot{}, errors.New("read the timers over USB first")
	}
	next := *s.current.Timers
	for i := 0; i < 2; i++ {
		next[i].Idle = 120
		if !validWirelessTimers(next[i]) {
			return Snapshot{}, errors.New("a wireless deep-sleep setting is two minutes or less. No timers were changed")
		}
	}
	return s.change(next)
}

func validWirelessTimers(t Timers) bool {
	return t.Idle == 65535 || t.Deep == 0 || t.Deep == 65535 || t.Deep > t.Idle
}

func (s *Service) Restore() (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.previous == nil || s.current.Timers == nil {
		return Snapshot{}, errors.New("no previous timers")
	}
	return s.change(*s.previous)
}
func (s *Service) change(next Schedule) (Snapshot, error) {
	if *s.current.Timers == next {
		return s.snapshot(), nil
	}
	if e := s.hw.Change(*s.current.Timers, next); e != nil {
		return Snapshot{}, e
	}
	s.previous = s.current.Timers
	s.current.Timers = &next
	return s.snapshot(), nil
}
