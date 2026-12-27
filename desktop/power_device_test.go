package main

import (
	"errors"
	"reflect"
	"testing"
	"time"

	batterydata "gmmkctl/desktop/features/battery/data"
	battery "gmmkctl/desktop/features/battery/domain"
	devicedata "gmmkctl/desktop/features/device/data"
	device "gmmkctl/desktop/features/device/domain"
	lightdata "gmmkctl/desktop/features/lighting/data"
	light "gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/platform"
)

type chargeSensor struct {
	at    int64
	level int
}

func (s *chargeSensor) Read(time.Time) []battery.Sample {
	s.at += 300000
	if s.level < 0 {
		return nil
	}
	level := s.level
	return []battery.Sample{{At: s.at, Link: "dongle", Level: &level}, {At: s.at, Link: "cable"}}
}
func TestBatteryPreferencesAndThresholds(t *testing.T) {
	db, err := platform.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := batterydata.Store{DB: db}
	sensor := &chargeSensor{}
	var alerts []int
	brightness := 83
	monitor := &battery.Monitor{Service: battery.Service{Store: store, Sensor: sensor}, Prefs: store, Brightness: func() *int { return &brightness }, Notify: func(title, body string) error { alerts = append(alerts, sensor.level); return nil }}
	sample := func(levels ...int) {
		for _, v := range levels {
			sensor.level = v
			if err := monitor.Measure(); err != nil {
				t.Fatal(err)
			}
		}
	}
	sample(100, 94, 21, 20, 19, 0, 5, 4, 0, 4, 99, 100, 100, 19)
	if !reflect.DeepEqual(alerts, []int{20, 5, 100, 19}) {
		t.Fatal(alerts)
	}
	rows, err := store.History(0, 100)
	if err != nil || len(rows) != 28 || rows[0].Lights == nil || *rows[0].Lights != brightness {
		t.Fatalf("history %v, %v", rows, err)
	}
	paused := battery.Options{Keep: false, Critical: false}
	if e := monitor.Configure(paused); e != nil {
		t.Fatal(e)
	}
	sample(4, 100, 20)
	live, err := monitor.Current()
	if err != nil || !live.Checked || len(live.Latest) != 2 || *live.Latest[0].Level != 20 || len(alerts) != 4 {
		t.Fatalf("live while paused %+v, %v", live, err)
	}
	if rows, e := store.History(0, 100); e != nil || len(rows) != 28 {
		t.Fatal("paused history changed", e)
	}
	sample(-1)
	live, err = monitor.Current()
	if err != nil || !live.Checked || len(live.Latest) != 0 {
		t.Fatal("disconnected receiver retained charge")
	}
	if e := monitor.Clear(); e != nil {
		t.Fatal(e)
	}
	var count int
	if e := db.QueryRow("SELECT (SELECT COUNT(*) FROM battery)+(SELECT COUNT(*) FROM battery_lighting)").Scan(&count); e != nil || count != 0 {
		t.Fatal("did not clear history", e)
	}
	if saved, e := store.Options(); e != nil || saved != paused {
		t.Fatal("lost preferences", e)
	}
}

type timerFixture struct {
	schedule device.Schedule
	calls    int
}

func (h *timerFixture) Inspect() (device.Info, error) {
	copy := h.schedule
	return device.Info{Cable: true, Timers: &copy}, nil
}
func (h *timerFixture) Change(old, next device.Schedule) error {
	if h.schedule != old {
		return errors.New("stale timers")
	}
	h.calls++
	h.schedule = next
	return nil
}
func TestWirelessIdle(t *testing.T) {
	db, err := platform.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	initial := device.Schedule{{Idle: 420, Deep: 65535}, {Idle: 600, Deep: 1680}, {Idle: 300, Deep: 0}}
	hw := &timerFixture{schedule: initial}
	manager, err := device.New(hw, devicedata.Store{DB: db}, devicedata.Log{Activity: &platform.Activity{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.SetWirelessIdle(); err == nil || hw.calls != 0 {
		t.Fatal("wrote timers before a USB read")
	}
	if _, err := manager.Inspect(); err != nil {
		t.Fatal(err)
	}
	want := initial
	want[0].Idle, want[1].Idle = 120, 120
	for range 2 {
		got, err := manager.SetWirelessIdle()
		if err != nil || hw.schedule != want || hw.calls != 1 || got.Previous == nil || *got.Previous != initial {
			t.Fatal("expected one verified edit preserving USB, both deep values and undo", err, hw)
		}
	}
	if _, err := manager.Restore(); err != nil || hw.schedule != initial || hw.calls != 2 {
		t.Fatal("failed to restore the entire original schedule", err, hw)
	}
	hw.schedule[1].Deep = 120
	if _, err := manager.SetWirelessIdle(); err == nil || hw.calls != 2 {
		t.Fatal("overwrote an external change")
	}
	if _, err := manager.Inspect(); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.SetWirelessIdle(); err == nil || hw.calls != 2 {
		t.Fatal("failed to respect a shorter deep timer")
	}
}

func TestTimerRoundTripAndDeviceSettings(t *testing.T) {
	db, err := platform.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	defaults := device.Schedule{{Idle: 420, Deep: 65535}, {Idle: 420, Deep: 65535}, {}}
	hw := &timerFixture{schedule: defaults}
	log := devicedata.Log{Activity: &platform.Activity{}}
	prefs := devicedata.Store{DB: db}
	manager, err := device.New(hw, prefs, log)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := manager.EditTimer(0, false, 120); e == nil {
		t.Fatal("accepted timer before inspecting")
	}
	if _, err := manager.Inspect(); err != nil {
		t.Fatal(err)
	}
	if _, e := manager.EditTimer(2, true, 1200); e == nil {
		t.Fatal("allowed USB deep sleep")
	}
	if _, e := manager.EditTimer(0, true, 120); e == nil {
		t.Fatal("deep sleep before idle")
	}
	if hw.calls != 0 {
		t.Fatal("sent an invalid change")
	}
	if _, e := manager.EditTimer(1, true, 1800); e != nil {
		t.Fatal(e)
	}
	want := defaults
	want[1].Deep = 1800
	if hw.schedule != want {
		t.Fatal(hw.schedule)
	}
	if _, e := manager.Restore(); e != nil || hw.schedule != defaults {
		t.Fatal("restore", e)
	}
	hw.schedule[0].Idle = 300
	if _, e := manager.EditTimer(1, false, 120); e == nil || hw.calls != 2 {
		t.Fatal("overwrote concurrent change")
	}
	if v, e := manager.Inspect(); e != nil || v.Previous != nil {
		t.Fatal("retained stale restore", e)
	}
	good := device.Preferences{Name: "Desk", Log: true, Look: []string{"#445566", "#ffffff", "#000000", "#123456", "#987654"}}
	if e := manager.Configure(good); e != nil {
		t.Fatal(e)
	}
	if e := manager.Configure(device.Preferences{Look: []string{"#bad"}}); e == nil {
		t.Fatal("invalid appearance accepted")
	}
	if p, e := prefs.Load(); e != nil || !reflect.DeepEqual(good, p) {
		t.Fatal(p, e)
	}
	record := log.Trace("USB")
	for i := 0; i < 215; i++ {
		record("send", []byte{0, 0x92, byte(i)})
	}
	record("recv", []byte{0, 0x92})
	if v := manager.Frames(); len(v) != 200 || v[0].Direction != "recv" || v[0].Description != "Read sleep timers" {
		t.Fatal("incorrect activity log")
	}
	record("send", []byte{0, 0xae})
	record("recv", []byte{0, 0x92})
	if got := manager.Frames()[0].Description; got != "Unexpected reply 92 (expected AE)" {
		t.Fatal("incorrectly labelled stale reply", got)
	}
	receiver := log.Trace("2.4 GHz")
	receiver("send", []byte{0, 0xf0})
	receiver("recv", []byte{0, 1, 6})
	if got := manager.Frames()[0].Description; got != "Firmware" {
		t.Fatal("receiver responses do not echo the request", got)
	}
	manager.Clear()
	if e := manager.Configure(device.Preferences{}); e != nil {
		t.Fatal(e)
	}
	record("send", []byte{0, 0x92})
	if len(manager.Frames()) != 0 {
		t.Fatal("recording while disabled")
	}
}
func TestPreviewReportsLeaveProfileAndUndoIntact(t *testing.T) {
	db, err := platform.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := lightdata.Store{DB: db}
	bus := &platform.Device{Offline: true}
	bus.Activity.Enable(true)
	engine, err := light.New(light.Ports{Store: store, Device: lightdata.USB{Bus: bus}, Profiles: bus, Observations: store}, lightdata.Codes(), 0, false)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	before, err := engine.Edit(light.Command{Action: light.Finish, Value: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = engine.DryRun(true); err != nil {
		t.Fatal(err)
	}
	if _, err = engine.Edit(light.Command{Action: light.Colour, Code: "KeyV", Text: "#FF00FF"}); err != nil {
		t.Fatal(err)
	}
	frames := bus.Activity.Frames()
	if len(frames) != 12 {
		t.Fatalf("expected 12 overlay reports, got %d", len(frames))
	}
	for _, f := range frames {
		if f.Direction != "skip" {
			t.Fatal(f)
		}
	}
	saved, err := store.Load(0)
	if err != nil || !reflect.DeepEqual(saved, before.State) {
		t.Fatal("dry run stored lighting", err)
	}
	restored, err := engine.DryRun(false)
	if err != nil || !reflect.DeepEqual(restored, before) {
		t.Fatal("dry run lost profile or undo", err)
	}
}
