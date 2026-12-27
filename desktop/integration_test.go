package main

import (
	"errors"
	"fmt"
	battery "gmmkctl/desktop/features/battery/data"
	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/features/lighting/ui"
	"gmmkctl/desktop/platform"
	"gmmkctl/protocol"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRGB(t *testing.T) {
	for _, colour := range domain.Palette {
		for n := 0; n <= 100; n++ {
			l := domain.Light{On: true, Colour: colour, Level: n, FX: "Static"}
			raw := l.RGB(false)
			for i, v := range l.RGB(true) {
				if v != byte(math.Round(float64(raw[i])*float64(n)/100)) {
					t.Fatal(l)
				}
			}
		}
	}
	for _, code := range data.Codes() {
		for _, colour := range domain.Palette {
			for _, level := range domain.Levels {
				st := (domain.Trial{Code: code, Colour: colour, Level: level}).State(domain.Default())
				if err := st.Validate(data.Codes()); err != nil {
					t.Fatal(err)
				}
				frames := protocol.PerKeyFrames(data.Overlay(st))
				for _, k := range protocol.ANSI75() {
					m := frames[9+k.Slot/56][9+k.Slot%56]
					if (m == 1) != (k.Code == code) {
						t.Fatal(k, code)
					}
				}
			}
		}
	}
}

type fake struct {
	profile int
	mu      sync.Mutex
	calls   int
	fail    bool
	last    domain.State
	mask    domain.Changes
}

func (f *fake) Send(_ int, s domain.State, d domain.Changes) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.last = s
	f.mask = d
	if f.fail {
		return errors.New("unavailable")
	}
	return nil
}
func (f *fake) Profile() (int, error) { return f.profile, nil }
func testPorts(store data.Store, device *fake) domain.Ports {
	return domain.Ports{Store: store, Device: device, Profiles: device, Observations: store}
}
func TestQueuePersistenceAndHistory(t *testing.T) {
	path := t.TempDir() + "/keyboard.sqlite"
	db, err := platform.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	out := &fake{}
	store := data.Store{DB: db}
	s, e := domain.New(testPorts(store, out), data.Codes(), 0, true)
	if e != nil {
		t.Fatal(e)
	}
	edit := func(c domain.Command) {
		t.Helper()
		if _, err := s.Edit(c); err != nil {
			t.Fatal(err)
		}
	}
	edit(domain.Command{Action: domain.Finish, Value: 2})
	edit(domain.Command{Action: domain.Theme})
	edit(domain.Command{Action: domain.Effect, Zone: 1, Text: "Wave"})
	edit(domain.Command{Action: domain.Colour, Code: "KeyA", Text: "#FF8800"})
	for i := 0; i <= 100; i++ {
		edit(domain.Command{Action: domain.Brightness, Code: "KeyA", Value: i, Continue: i > 0})
	}
	edit(domain.Command{Action: domain.Colour, Code: "KeyQ", Text: "#00FF00"})
	edit(domain.Command{Action: domain.Brightness, Code: "KeyQ", Value: 37})
	st := s.State()
	if st.Finish != 2 || !st.LightTheme || st.Zones[1].FX != "Wave" || st.Keys["KeyA"].Colour != "#FF8800" || st.Keys["KeyQ"].Colour != "#00FF00" {
		t.Fatal(st)
	}
	s.Close()
	if out.calls >= 102 || out.calls < 1 || out.last.Keys["KeyQ"].Level != 37 || out.last.Keys["KeyA"].Level != 100 {
		t.Fatal(out.calls)
	}
	db.Close()
	db, e = platform.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	store = data.Store{DB: db}
	got, e := store.Load(0)
	if e != nil || !reflect.DeepEqual(st, got) {
		t.Fatal(e, got)
	}
	if other, _ := store.Load(1); len(other.Keys) != 0 {
		t.Fatal("profile leak")
	}
	h := battery.Store{DB: db}
	rows := "time,link,level,raw,error\n2026-01-02T12:00:00Z,dongle,75,01 4b,\n2026-01-02T12:00:00Z,cable,,64 03,\n"
	for i := 0; i < 2; i++ {
		if err = h.Import(strings.NewReader(rows)); err != nil {
			t.Fatal(err)
		}
	}
	r, e := h.History(0, 1)
	if e != nil || len(r) != 2 || r[0].Level != nil || *r[1].Level != 75 {
		t.Fatal(e, r)
	}
}
func TestValidationAndFailure(t *testing.T) {
	db, e := platform.Open(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	out := &fake{fail: true}
	store := data.Store{DB: db}
	s, e := domain.New(testPorts(store, out), data.Codes(), 0, true)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	for _, id := range []string{"Fake", "KeyA"} {
		if _, e := s.Edit(domain.Command{Action: domain.Brightness, Code: id, Value: 101}); e == nil {
			t.Fatal(id)
		}
	}
	if _, e = s.Edit(domain.Command{Action: domain.Brightness, Code: "KeyA", Value: 42}); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 100 && s.Status().Phase != "failed"; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if s.Status().Phase != "failed" {
		t.Fatal(s.Status())
	}
	var sent *string
	if e = db.QueryRow("SELECT sent FROM lighting").Scan(&sent); e != nil || sent != nil {
		t.Fatal(e, sent)
	}
	out.profile = 1
	if _, e = s.Reconnect(); e == nil {
		t.Fatal("accepted different profile")
	}
	out.mu.Lock()
	out.fail = false
	out.mu.Unlock()
	out.profile = 0
	if _, e = s.Reconnect(); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 100 && s.Status().Phase != "sent"; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if s.Status().Phase != "sent" {
		t.Fatal(fmt.Sprint(s.Status()))
	}
}
func TestDiagnosticRestoration(t *testing.T) {
	db, e := platform.Open(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	store := data.Store{DB: db}
	out := &fake{}
	s, e := domain.New(testPorts(store, out), data.Codes(), 0, true)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctrl := ui.New(s, data.Codes(), false)
	if e := ctrl.Trial(ui.Trial{Code: "KeyA", Colour: "#00FF00", Level: 20}); e != nil {
		t.Fatal(e)
	}
	if _, e := ctrl.Edit(ui.Edit{Action: domain.Theme}); e == nil {
		t.Fatal("concurrent edit")
	}
	if e := ctrl.Observe("match", ""); e != nil {
		t.Fatal(e)
	}
	if !s.TrialActive() {
		t.Fatal("closing to tray allowed before lighting was restored")
	}
	if e := ctrl.EndTrial(); e != nil {
		t.Fatal(e)
	}
	if s.TrialActive() || out.calls != 2 || len(out.last.Keys) != 0 {
		t.Fatal(out.calls)
	}
	var n int
	if err := db.QueryRow("SELECT count(*) FROM observations").Scan(&n); err != nil || n != 1 {
		t.Fatal(err, n)
	}
	out.fail = true
	if err := ctrl.Trial(ui.Trial{Code: "KeyA", Colour: "#FF0000", Level: 100}); err == nil {
		t.Fatal("accepted a failed transfer")
	}
	if !s.TrialActive() {
		t.Fatal("closing to tray allowed after incomplete transfer")
	}
	if err := ctrl.Observe("match", ""); err == nil {
		t.Fatal("accepted a visual result for an incomplete transfer")
	}
	if _, err := ctrl.Edit(ui.Edit{Action: domain.Theme}); err == nil {
		t.Fatal("edits allowed with restore outstanding")
	}
	out.fail = false
	if err := ctrl.EndTrial(); err != nil || len(out.last.Keys) != 0 {
		t.Fatal("could not restore after failed transfer", err)
	}
}
