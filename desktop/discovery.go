package main

import (
	"database/sql"
	"errors"
	"fmt"
	batterydata "gmmkctl/desktop/features/battery/data"
	battery "gmmkctl/desktop/features/battery/domain"
	devicedata "gmmkctl/desktop/features/device/data"
	device "gmmkctl/desktop/features/device/domain"
	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/platform"
	"gmmkctl/hid"
	"gmmkctl/keyboard"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The three Wails services resolve one workspace per call. A target and its
// database stay together for the lifetime of an editor, even on disconnect.
type workspace struct {
	bus       *platform.Device
	engine    *domain.Service
	manager   *device.Service
	telemetry *battery.Monitor
	reset     func(int) error
}

func newWorkspace(db *sql.DB, bus *platform.Device, notify func(string, string) error) (*workspace, error) {
	store := data.Store{DB: db}
	p := store.Latest()
	online := !bus.Offline && bus.Target != nil && bus.Target.Cable != ""
	if online {
		var err error
		p, err = bus.Profile()
		if err != nil {
			return nil, err
		}
	}
	hardware := devicedata.Hardware{Bus: bus, Profile: p}
	var engine *domain.Service
	hardware.Dry = func() bool { return engine.Status().Phase == "dry" }
	manager, err := device.New(hardware, devicedata.Store{DB: db}, devicedata.Log{Activity: &bus.Activity})
	if err != nil {
		return nil, err
	}
	engine, err = domain.Load(domain.Ports{Store: store, Device: data.USB{Bus: bus}, Profiles: bus, Observations: store}, data.Codes(), p, online)
	if err != nil {
		return nil, err
	}
	history := batterydata.Store{DB: db}
	monitor := &battery.Monitor{Service: battery.Service{Store: history, Sensor: batterydata.Sensor{Bus: bus}}, Prefs: history, Notify: notify}
	monitor.Brightness = func() *int {
		snapshot := engine.Snapshot()
		if snapshot.Status.Phase != "sent" && snapshot.Status.Phase != "loaded" && snapshot.Status.Phase != "offline" {
			return nil
		}
		k := snapshot.State.Zones[0]
		if !k.On {
			k.Level = 0
		}
		return &k.Level
	}
	return &workspace{bus, engine, manager, monitor, func(profile int) error {
		return bus.FactoryReset(profile, store.InvalidateReceipts)
	}}, nil
}

type Item struct {
	ID, Kind, Name, Finish, Link string
	Level                        *int
}
type Inventory struct {
	Items               []Item
	Ambiguous, Separate bool
	AccessIssue         string
}
type Discovery struct {
	mu             sync.Mutex
	active         atomic.Pointer[workspace]
	db             *sql.DB
	path           string
	offline        bool
	notify         func(string, string) error
	primary        map[string]string
	extra          map[string]*sql.DB
	separate       bool
	inventory      func() ([]hid.Info, error)
	checkAccess    func() error
	read           func(string) *int
	trayMonitor    *battery.Monitor
	trayTarget     platform.Target
	nextRadioCheck time.Time
}

func newDiscovery(db *sql.DB, path string, offline bool) (*Discovery, error) {
	d := &Discovery{db: db, path: path, offline: offline, inventory: platform.Inventory, read: platform.ReceiverLevel, checkAccess: keyboard.CheckAccess,
		primary: map[string]string{}, extra: map[string]*sql.DB{}}
	if err := platform.LoadPreference(db, "primaryEndpoints", &d.primary); err != nil {
		return nil, err
	}
	if err := platform.LoadPreference(db, "separateReceiver", &d.separate); err != nil {
		return nil, err
	}
	// Until a validated selection is made, even an unexpected UI call cannot
	// send settings. The same local workspace serves --preview and --verify.
	w, err := newWorkspace(db, &platform.Device{Offline: true}, nil)
	if err != nil {
		return nil, err
	}
	w.engine.Start(false)
	d.active.Store(w)
	return d, nil
}

// AccessIssue also drives the pause message for an already open editor.
// Every actual command handle independently checks at open time.
func (d *Discovery) AccessIssue() string {
	if !d.offline {
		if err := d.checkAccess(); err != nil {
			return err.Error()
		}
	}
	return ""
}

func (d *Discovery) close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	w := d.active.Load()
	if e := w.engine.EndTrial(); e != nil {
		log.Print(e)
	}
	w.engine.Close()
	for _, db := range d.extra {
		db.Close()
	}
}
func (d *Discovery) measure() {
	d.mu.Lock()
	defer d.mu.Unlock()
	w := d.active.Load()
	if !w.bus.Offline && d.AccessIssue() == "" {
		if err := w.telemetry.Measure(); err != nil {
			log.Print(err)
		}
	}
}

// A sign-in launch must never start an editor or run a legacy lighting repair.
// Use just the battery reader until the user opens a keyboard. Avoid guessing
// which keyboard to monitor if several are connected.
func (d *Discovery) measureInTray() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.offline || !d.active.Load().bus.Offline || d.AccessIssue() != "" {
		return
	}
	list, _, err := d.targets()
	if err != nil {
		log.Print(err)
		return
	}
	var target *platform.Target
	for i := range list {
		if list[i].Mouse == "" {
			if target != nil {
				return
			}
			target = &list[i]
		}
	}
	if target == nil {
		return
	}
	if d.trayMonitor == nil || d.trayTarget.ID != target.ID || d.trayTarget.Receiver != target.Receiver || d.trayTarget.Independent != target.Independent {
		db, err := d.database(*target, true)
		if err != nil {
			log.Print(err)
			return
		}
		store := batterydata.Store{DB: db}
		d.trayTarget = *target
		d.trayMonitor = &battery.Monitor{Service: battery.Service{Store: store}, Prefs: store, Notify: d.notify}
	}
	d.trayMonitor.Sensor = batterydata.Sensor{Bus: &platform.Device{Target: target}, FromScan: true}
	if err := d.trayMonitor.Measure(); err != nil {
		log.Print(err)
	}
}

func (d *Discovery) targets() ([]platform.Target, bool, error) {
	if d.offline {
		return nil, false, nil
	}
	all, e := d.inventory()
	if e != nil {
		return nil, false, e
	}
	bus := d.active.Load().bus
	bus.Mu.Lock()
	defer bus.Mu.Unlock()
	// The receiver's USB path survives a radio disconnect. Recheck the link
	// once per scan, including the scan that validates a selection.
	found, ambiguous := platform.Targets(all, d.separate, d.read)
	return found, ambiguous, nil
}

// Preserve keyboard.sqlite for the original board. Store additional boards
// separately, including timers, names, profiles, battery and wave timing.
func (d *Discovery) database(t platform.Target, create bool) (*sql.DB, error) {
	kind := "cable"
	if t.Cable == "" {
		kind = "receiver"
	}
	if d.primary[kind] == t.ID && !t.Independent {
		return d.db, nil
	}
	if db := d.extra[t.ID]; db != nil {
		return db, nil
	}
	file := filepath.Join(filepath.Dir(d.path), "keyboard-"+t.ID+".sqlite")
	_, err := os.Stat(file)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if os.IsNotExist(err) {
		if d.primary[kind] == "" && !t.Independent {
			if create {
				d.primary[kind] = t.ID
				if e := platform.SavePreference(d.db, "primaryEndpoints", d.primary); e != nil {
					delete(d.primary, kind)
					return nil, e
				}
			}
			return d.db, nil
		}
		if !create {
			return nil, nil
		}
	}
	if d.path == ":memory:" {
		file = d.path
	}
	db, e := platform.Open(file)
	if e == nil {
		d.extra[t.ID] = db
	}
	return db, e
}
func (d *Discovery) Scan() (Inventory, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if issue := d.AccessIssue(); issue != "" {
		return Inventory{Items: []Item{}, AccessIssue: issue, Separate: d.separate}, nil
	}
	targets, ambiguous, e := d.targets()
	result := Inventory{Items: []Item{}, Ambiguous: ambiguous, Separate: d.separate}
	if e != nil {
		return result, e
	}
	for _, t := range targets {
		item := Item{ID: t.ID, Name: t.Mouse, Kind: "Mouse", Link: t.Link, Level: t.Level}
		if strings.EqualFold(t.Mouse, "USB Receiver") {
			item.Name = "Wireless mouse"
		}
		if t.Mouse == "" {
			item.Name = "GMMK 3 PRO HE 75%"
			item.Kind = "Keyboard"
			item.Finish = "Clay"
			db, err := d.database(t, false)
			if err != nil {
				return result, err
			}
			if db != nil {
				prefs, err := (devicedata.Store{DB: db}).Load()
				if err != nil {
					return result, err
				}
				if prefs.Name != "" {
					item.Name = prefs.Name
				}
				store := data.Store{DB: db}
				if state, err := store.Load(store.Latest()); err == nil {
					switch state.Finish {
					case 1:
						item.Finish = "Graphite"
					case 2:
						item.Finish = "Silver"
					}
				}
				if len(prefs.Look) > 0 {
					item.Finish = map[string]string{"#EEEEF2": "Clay", "#2A2B31": "Graphite", "#A3A5AD": "Silver", "#34333F": "Atomic", "#25252B": "Pixel Punk"}[prefs.Look[0]]
					if item.Finish == "" {
						item.Finish = "Custom"
					}
				}
			}
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

func (d *Discovery) SeparateReceiver(separate bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if e := platform.SavePreference(d.db, "separateReceiver", separate); e != nil {
		return e
	}
	d.separate = separate
	return nil
}

func (d *Discovery) Present(id string) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.offline {
		return true, nil
	}
	if err := d.checkAccess(); err != nil {
		return false, err
	}
	// Check for a physical unplug on each UI tick. The receiver stays
	// enumerated when the keyboard sleeps, so check its radio separately.
	w := d.active.Load()
	if active := w.bus.Target; active != nil && active.ID == id {
		all, e := d.inventory()
		if e != nil {
			return false, e
		}
		for _, candidate := range keyboard.Candidates(all) {
			if active.Cable != "" {
				if candidate.Link == keyboard.LinkCable && candidate.Info.Path == active.Cable {
					return true, nil
				}
				continue
			}
			if candidate.Link == keyboard.LinkDongle && candidate.Info.Path == active.Receiver {
				if time.Now().Before(d.nextRadioCheck) {
					return true, nil
				}
				w.bus.Mu.Lock()
				level := d.read(active.Receiver)
				w.bus.Mu.Unlock()
				if level == nil {
					return false, nil
				}
				d.nextRadioCheck = time.Now().Add(radioInterval)
				return true, nil
			}
		}
		return false, nil
	}
	targets, _, e := d.targets()
	if e != nil {
		return false, e
	}
	for _, t := range targets {
		if t.ID == id {
			return true, nil
		}
	}
	return false, nil
}

const radioInterval = 30 * time.Second

// FactoryReset is tied to the selection that was shown at confirmation.
// Serialize it with Select, tray monitoring and shutdown. Never accept a
// device path, a raw report or a reset for an unselected keyboard.
func (d *Discovery) FactoryReset(id string, confirmed bool) error {
	if !confirmed {
		return errors.New("confirm the loss of onboard profiles before resetting")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	w := d.active.Load()
	t := w.bus.Target
	if d.offline || w.bus.Offline || id == "" || t == nil || t.ID != id || t.Cable == "" || t.Mouse != "" {
		return errors.New("select the keyboard connected by USB before resetting")
	}
	if err := d.checkAccess(); err != nil {
		return err
	}
	return w.engine.DisconnectForReset(w.reset)
}

func (d *Discovery) Select(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.offline {
		if err := d.checkAccess(); err != nil {
			return err
		}
	}
	list, _, err := d.targets()
	if err != nil {
		return err
	}
	for _, target := range list {
		if target.ID != id || target.Mouse != "" {
			continue
		}
		old := d.active.Load()
		switch old.engine.Status().Phase {
		case "pending", "sending", "dry":
			return errors.New("Finish lighting changes or leave dry run before switching devices.")
		}
		if err = old.engine.EndTrial(); err != nil {
			return err
		}
		db, e := d.database(target, true)
		if e != nil {
			return e
		}
		w, e := newWorkspace(db, &platform.Device{Target: &target}, d.notify)
		if e != nil {
			return e
		}
		// Carry threshold history into the selected keyboard without
		// duplicating low battery reminders when the editor opens.
		if d.trayMonitor != nil && d.trayTarget.ID == target.ID && d.trayTarget.Independent == target.Independent {
			d.trayMonitor.Sensor = w.telemetry.Sensor
			d.trayMonitor.Brightness = w.telemetry.Brightness
			w.telemetry = d.trayMonitor
		}
		d.trayMonitor = nil
		old.engine.Close()
		w.engine.Start(target.PreloadCaps)
		d.active.Store(w)
		// Selection just verified the radio link during discovery.
		d.nextRadioCheck = time.Now().Add(radioInterval)
		if e = w.telemetry.Measure(); e != nil {
			log.Print(e)
		}
		return nil
	}
	return fmt.Errorf("Device disconnected. Search again.")
}
