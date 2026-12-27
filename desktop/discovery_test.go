package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	devicedata "gmmkctl/desktop/features/device/data"
	device "gmmkctl/desktop/features/device/domain"
	"gmmkctl/desktop/platform"
	"gmmkctl/hid"
	"gmmkctl/keyboard"
)

func inventoryForTest(t *testing.T, offline bool) *Discovery {
	t.Helper()
	path := filepath.Join(t.TempDir(), "keyboard.sqlite")
	db, e := platform.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	d, e := newDiscovery(db, path, offline)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(d.close)
	d.checkAccess = func() error { return nil }
	return d
}

func TestPauseWhileCoreRuns(t *testing.T) {
	d := inventoryForTest(t, false)
	d.checkAccess = func() error { return keyboard.ErrCoreRunning }
	calls := 0
	d.inventory = func() ([]hid.Info, error) { calls++; return nil, nil }
	d.measureInTray()
	scan, err := d.Scan()
	if err != nil || scan.AccessIssue == "" || len(scan.Items) != 0 {
		t.Fatal(scan, err)
	}
	if _, err := d.Present("existing"); !errors.Is(err, keyboard.ErrCoreRunning) {
		t.Fatal("treated a paused keyboard as disconnected", err)
	}
	if err := d.Select("existing"); !errors.Is(err, keyboard.ErrCoreRunning) || calls != 0 {
		t.Fatal("accessed hardware during pause", calls, err)
	}
	d.checkAccess = func() error { return nil }
	if scan, err = d.Scan(); err != nil || scan.AccessIssue != "" || calls != 1 {
		t.Fatal("could not resume", scan, err)
	}
}

func TestTrayYieldsAndResumes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		blocked, scans := true, 0
		var changes []bool
		d := &Discovery{
			inventory: func() ([]hid.Info, error) { scans++; return nil, nil },
			checkAccess: func() error {
				if blocked {
					return keyboard.ErrCoreRunning
				}
				return nil
			},
		}
		d.active.Store(&workspace{bus: &platform.Device{Offline: true}})
		go d.monitor(ctx, true, func(paused bool) { changes = append(changes, paused) })
		advance := func(delta time.Duration) {
			time.Sleep(delta)
			synctest.Wait()
		}
		advance(6 * time.Minute)
		if scans != 0 || len(changes) != 1 || !changes[0] {
			t.Fatal("tray did not start paused", scans, changes)
		}
		blocked = false
		advance(10 * time.Second)
		if scans != 1 || len(changes) != 2 || changes[1] {
			t.Fatal("tray did not resume promptly", scans, changes)
		}
		advance(5 * time.Minute)
		if scans != 2 {
			t.Fatal("unexpected battery polling cadence", scans)
		}
		blocked = true
		advance(6 * time.Minute)
		if scans != 2 || len(changes) != 3 || !changes[2] {
			t.Fatal("tray kept polling while CORE was running", scans, changes)
		}
	})
}

func TestInventoryNeverSelectsByPosition(t *testing.T) {
	d := inventoryForTest(t, false)
	key := hid.Info{VendorID: 0x3794, ProductID: 0xb315, Path: "alpha", UsagePage: 0xffff, Usage: 2, FeatureLen: 65}
	second := key
	second.Path = "beta"
	mouse := hid.Info{VendorID: 0x046d, Product: "USB Mouse", UsagePage: 1, Usage: 2, Path: "mouse"}
	inputs := []hid.Info{key, second, mouse}
	d.inventory = func() ([]hid.Info, error) { return inputs, nil }
	scan, e := d.Scan()
	if e != nil || len(scan.Items) != 3 {
		t.Fatal(scan, e)
	}
	if e = d.Select(scan.Items[2].ID); e == nil {
		t.Fatal("selected mouse as keyboard")
	}
	if e = d.Select("alpha"); e == nil {
		t.Fatal("accepted a raw path")
	}
	inputs = []hid.Info{mouse}
	if e = d.Select(scan.Items[0].ID); e == nil || !d.active.Load().bus.Offline {
		t.Fatal("stale selection")
	}
	if ok, e := d.Present(scan.Items[0].ID); ok || e != nil {
		t.Fatal(ok, e)
	}
	d.inventory = func() ([]hid.Info, error) { return nil, errors.New("test error") }
	if _, e := d.Present(scan.Items[0].ID); e == nil {
		t.Fatal("enumeration failure lost")
	}
}

func TestIndependentProfilesAndNames(t *testing.T) {
	d := inventoryForTest(t, false)
	a := hid.Info{VendorID: 0x3794, ProductID: 0xb315, Path: "a", UsagePage: 0xffff, Usage: 2, FeatureLen: 65}
	b := a
	b.Path = "b"
	d.inventory = func() ([]hid.Info, error) { return []hid.Info{a, b}, nil }
	list, _, e := d.targets()
	if e != nil || len(list) != 2 {
		t.Fatal(list, e)
	}
	for i, v := range list {
		db, err := d.database(v, true)
		if err != nil || (db == d.db) != (i == 0) {
			t.Fatal(i, err)
		}
		if err = (devicedata.Store{DB: db}).Save(device.Preferences{Name: v.Cable}); err != nil {
			t.Fatal(err)
		}
	}
	scan, e := d.Scan()
	if e != nil || len(scan.Items) != 2 || scan.Items[0].Name != list[0].Cable || scan.Items[1].Name != list[1].Cable {
		t.Fatal(scan, e)
	}
}

func TestReceiverRemainsPluggedInAcrossDisconnect(t *testing.T) {
	d := inventoryForTest(t, false)
	receiver := hid.Info{VendorID: 0x3794, ProductID: 0xb316, Path: "radio", UsagePage: 0xffff, Usage: 2, FeatureLen: 65}
	mouse := hid.Info{VendorID: 0x046d, Product: "USB Mouse", UsagePage: 1, Usage: 2, Path: "mouse"}
	d.inventory = func() ([]hid.Info, error) { return []hid.Info{receiver, mouse}, nil }
	charge := 88
	level := &charge
	d.read = func(string) *int { return level }
	before, err := d.Scan()
	if err != nil || len(before.Items) != 2 || before.Items[0].Link != "2.4 GHz" {
		t.Fatal(before, err)
	}
	id := before.Items[0].ID
	level = nil
	off, err := d.Scan()
	if err != nil || len(off.Items) != 1 || off.Items[0].ID != before.Items[1].ID {
		t.Fatal("expected only the mouse", off, err)
	}
	if err := d.Select(id); err == nil {
		t.Fatal("selected a disconnected keyboard")
	}
	level = &charge
	after, err := d.Scan()
	if err != nil || len(after.Items) != 2 || after.Items[0].ID != id {
		t.Fatal("keyboard did not return", after, err)
	}
	level = nil
	if ok, err := d.Present(id); err != nil || ok {
		t.Fatal("editor retained a disconnected keyboard", ok, err)
	}
}

func TestWirelessPresenceCadence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		all := []hid.Info{{VendorID: 0x3794, ProductID: 0xb316, Path: "radio", UsagePage: 0xffff, Usage: 2, FeatureLen: 65}}
		level, reads := 94, 0
		d := &Discovery{
			checkAccess: func() error { return nil },
			inventory:   func() ([]hid.Info, error) { return all, nil },
			read: func(string) *int {
				reads++
				if reads > 1 {
					return nil
				}
				return &level
			},
		}
		d.active.Store(&workspace{bus: &platform.Device{Target: &platform.Target{ID: "one", Receiver: "radio"}}})
		check := func(want bool) {
			t.Helper()
			if present, err := d.Present("one"); present != want || err != nil {
				t.Fatal("presence", present, err)
			}
		}
		for range 10 {
			check(true)
			time.Sleep(3 * time.Second)
		}
		if reads != 1 {
			t.Fatal("too many receiver requests", reads)
		}
		check(false)
		if reads != 2 {
			t.Fatal("missed radio disconnect", reads)
		}
		d.nextRadioCheck = time.Now().Add(radioInterval)
		all = nil
		check(false)
		if reads != 2 {
			t.Fatal("polled an unplugged receiver")
		}
	})
}

func TestSeparateReceiverSettings(t *testing.T) {
	d := inventoryForTest(t, false)
	c := hid.Info{VendorID: 0x3794, ProductID: 0xb315, Path: "usb", UsagePage: 0xffff, Usage: 2, FeatureLen: 65}
	r := c
	r.Path, r.ProductID = "radio", 0xb316
	level, probes := 72, 0
	d.read = func(string) *int { probes++; return &level }
	// If the receiver was previously the sole connection, assigning it to a
	// second keyboard must still isolate its settings from the USB keyboard.
	d.inventory = func() ([]hid.Info, error) { return []hid.Info{r}, nil }
	list, _, e := d.targets()
	if e != nil || len(list) != 1 {
		t.Fatal(e, list)
	}
	if db, e := d.database(list[0], true); e != nil || db != d.db {
		t.Fatal("initial receiver", e)
	}
	d.inventory = func() ([]hid.Info, error) { return []hid.Info{c, r}, nil }
	scan, e := d.Scan()
	if e != nil || len(scan.Items) != 1 || !scan.Ambiguous || scan.Items[0].Level == nil || *scan.Items[0].Level != 72 {
		t.Fatal(scan, e)
	}
	if e = d.SeparateReceiver(true); e != nil {
		t.Fatal(e)
	}
	scan, e = d.Scan()
	if e != nil || !scan.Separate || len(scan.Items) != 2 || scan.Items[0].Level != nil || probes != 3 {
		t.Fatal(scan, e, probes)
	}
	list, _, e = d.targets()
	if e != nil || len(list) != 2 {
		t.Fatal(e, list)
	}
	if db, e := d.database(list[1], true); e != nil || db == d.db {
		t.Fatal("split settings", e)
	}
	d.read = func(string) *int { return nil }
	if d.Select(list[1].ID) == nil {
		t.Fatal("accepted stale receiver")
	}
	scan, e = d.Scan()
	if e != nil || len(scan.Items) != 1 || scan.Items[0].Link != "USB cable" {
		t.Fatal(scan, e)
	}
}

func TestOfflineDiscovery(t *testing.T) {
	d := inventoryForTest(t, true)
	d.inventory = func() ([]hid.Info, error) { t.Fatal("enumerated hardware in preview"); return nil, nil }
	d.measureInTray()
	scan, e := d.Scan()
	if e != nil || scan.Items == nil || len(scan.Items) != 0 {
		t.Fatal(scan, e)
	}
	if e = d.Select("invalid"); e == nil {
		t.Fatal("selected hardware in preview")
	}
}

func TestTrayBatteryWithoutEditor(t *testing.T) {
	d := inventoryForTest(t, false)
	receiver := hid.Info{VendorID: 0x3794, ProductID: 0xb316, Path: "radio", UsagePage: 0xffff, Usage: 2, FeatureLen: 65}
	other := receiver
	other.Path = "other"
	devices := []hid.Info{receiver, other}
	d.inventory = func() ([]hid.Info, error) { return devices, nil }
	charge, alerts := 18, 0
	d.read = func(string) *int { level := charge; return &level }
	d.notify = func(string, string) error { alerts++; return nil }
	d.measureInTray()
	if d.trayMonitor != nil || len(d.primary) != 0 {
		t.Fatal("guessed a keyboard")
	}
	devices = devices[:1]
	d.measureInTray()
	charge = 17
	d.measureInTray()
	if !d.active.Load().bus.Offline || alerts != 1 || d.trayMonitor == nil {
		t.Fatal("unexpected editor activation or notification count", alerts)
	}
	live, err := d.trayMonitor.Current()
	if err != nil || len(live.Latest) != 1 || *live.Latest[0].Level != 17 {
		t.Fatal(live, err)
	}
}

// Opt in to an inventory-only smoke test. No editor is opened on the device.
func TestConnectedInventory(t *testing.T) {
	if os.Getenv("GMMK_CHECK_DISCOVERY") != "1" {
		t.Skip("requires local hardware")
	}
	d := inventoryForTest(t, false)
	d.checkAccess = keyboard.CheckAccess
	scan, err := d.Scan()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range scan.Items {
		t.Log(item.Kind, item.Name, item.Link, "battery reading", item.Level != nil)
	}
	t.Log(len(scan.Items), "devices, ambiguous receiver", scan.Ambiguous)
}
