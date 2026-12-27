package main

import (
	"errors"
	"reflect"
	"testing"

	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/platform"
	"gmmkctl/keyboard"
)

type recoveryOutput struct{ *fake }

func (recoveryOutput) Simulate(domain.State, domain.Changes) error { return nil }

func TestRecoveryRequiresCurrentUSBSelectionAndConfirmation(t *testing.T) {
	d := inventoryForTest(t, false)
	w := d.active.Load()
	if d.FactoryReset("", true) == nil {
		t.Fatal("accepted reset before selection")
	}
	store := data.Store{DB: d.db}
	out := &fake{profile: 1}
	ports := testPorts(store, out)
	ports.Device = recoveryOutput{out}
	editor, err := domain.New(ports, data.Codes(), 1, true)
	if err != nil {
		t.Fatal(err)
	}
	w.engine.Close()
	w.engine = editor
	target := &platform.Target{ID: "second", Cable: "usb"}
	w.bus = &platform.Device{Target: target}
	calls := 0
	failure := errors.New("transfer interrupted")
	w.reset = func(p int) error {
		if p != 1 {
			t.Fatal("wrong profile", p)
		}
		calls++
		return failure
	}
	reject := func() {
		t.Helper()
		if d.FactoryReset(target.ID, true) == nil || calls != 0 {
			t.Fatal("unsafe factory reset")
		}
	}
	if d.FactoryReset(target.ID, false) == nil || d.FactoryReset("first", true) == nil {
		t.Fatal("unconfirmed or stale selection")
	}
	target.Cable = ""
	reject()
	target.Cable = "usb"
	d.offline = true
	reject()
	d.offline = false
	d.checkAccess = func() error { return keyboard.ErrCoreRunning }
	reject()
	d.checkAccess = func() error { return nil }
	if _, err := editor.DryRun(true); err != nil {
		t.Fatal(err)
	}
	reject()
	if _, err := editor.Reapply(); err == nil {
		t.Fatal("reapply in dry run")
	}
	if _, err := editor.DryRun(false); err != nil {
		t.Fatal(err)
	}
	if err := editor.Trial(domain.Trial{Code: "KeyA", Colour: "#FF0000", Level: 20}); err != nil {
		t.Fatal(err)
	}
	reject()
	if err := editor.EndTrial(); err != nil {
		t.Fatal(err)
	}
	if err := d.FactoryReset(target.ID, true); !errors.Is(err, failure) || calls != 1 {
		t.Fatal("failed reset retried or error lost", calls, err)
	}
	failure = nil
	if err := d.FactoryReset(target.ID, true); err != nil || calls != 2 || editor.Status().Phase != "offline" {
		t.Fatal("reset did not disconnect editor", calls, err, editor.Status())
	}
	if d.FactoryReset(target.ID, true) == nil || calls != 2 {
		t.Fatal("repeated reset before fresh selection")
	}
}

func TestReapplyAndResetReceipts(t *testing.T) {
	d := inventoryForTest(t, false)
	store := data.Store{DB: d.db}
	out := &fake{}
	st := domain.Default()
	st.Keys["KeyA"] = domain.Light{On: true, Colour: "#AA2233", FX: "Static", Level: 50}
	for p := range 3 {
		if err := store.Save(p, st); err != nil {
			t.Fatal(err)
		}
		if err := store.MarkSent(p, st); err != nil {
			t.Fatal(err)
		}
	}
	s, err := domain.New(testPorts(store, out), data.Codes(), 0, true)
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.Reapply()
	if err != nil || result.Phase != "pending" {
		t.Fatal(result, err)
	}
	if s.DisconnectForReset(func(int) error { t.Fatal("reset during transfer"); return nil }) == nil {
		t.Fatal("did not reject reset")
	}
	s.Close()
	if out.calls != 1 || !reflect.DeepEqual(out.last, st) || out.mask != (domain.Changes{Keys: true, Side: true, Overlay: true}) {
		t.Fatal("incomplete reapply", out.calls, out.mask)
	}
	if err := store.InvalidateReceipts(); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.db.QueryRow("SELECT count(*) FROM lighting WHERE sent IS NULL AND sent_at IS NULL").Scan(&n); err != nil || n != 3 {
		t.Fatal(err, n)
	}
	for p := range 3 {
		if saved, err := store.Load(p); err != nil || !reflect.DeepEqual(saved, st) {
			t.Fatal("lost local lighting", p, err)
		}
	}
}
