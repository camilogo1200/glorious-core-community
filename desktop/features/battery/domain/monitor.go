package domain

import (
	"fmt"
	"sync"
	"time"
)

type Options struct{ Keep, Low, Critical, Full bool }
type Preferences interface {
	Options() (Options, error)
	SaveOptions(Options) error
	Clear() error
	RecordInterval([]Sample, *int) error
}
type Monitor struct {
	Service
	Prefs      Preferences
	Brightness func() *int
	Notify     func(string, string) error
	mu         sync.Mutex
	checked    bool
	last       []Sample
	alert      string
	previous   int
}
type Live struct {
	Options Options
	Latest  []Sample
	Checked bool
	Alert   string
}
type Monitoring interface {
	History
	Current() (Live, error)
	Measure() error
	Configure(Options) error
	Clear() error
}

func (m *Monitor) Current() (Live, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	opts, e := m.Prefs.Options()
	return Live{opts, m.last, m.checked, m.alert}, e
}
func (m *Monitor) Configure(p Options) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Prefs.SaveOptions(p)
}
func (m *Monitor) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Prefs.Clear()
}
func (m *Monitor) Measure() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Sensor == nil {
		return nil
	}
	opts, e := m.Prefs.Options()
	if e != nil {
		return e
	}
	var brightness *int
	if m.Brightness != nil {
		brightness = m.Brightness()
	}
	rows := m.Sensor.Read(time.Now())
	m.last = rows
	m.checked = true
	m.alert = ""
	for _, r := range rows {
		if !r.Reliable() {
			continue
		}
		pct := *r.Level
		prev := m.previous
		m.previous = pct
		title := ""
		switch {
		case pct <= 5 && opts.Critical && (prev > 5 || prev == 0):
			title = "Time to plug in"
		case pct > 5 && pct <= 20 && opts.Low && (prev > 20 || prev == 0):
			title = "Keyboard battery is low"
		case pct == 100 && opts.Full && prev != 0 && prev < 100:
			title = "Keyboard fully charged"
		}
		if title != "" {
			m.alert = fmt.Sprintf("%s · Receiver estimate %d%%", title, pct)
			if m.Notify != nil {
				if err := m.Notify(title, fmt.Sprintf("GMMK 3 PRO HE 75 · Receiver estimate %d%%", pct)); err != nil {
					m.alert += " · Windows notification unavailable"
				}
			}
		}
	}
	if opts.Keep {
		return m.Prefs.RecordInterval(rows, brightness)
	}
	return nil
}
