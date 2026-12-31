package main

import (
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/platform"
)

func waitLighting(t *testing.T, s *domain.Service, phase string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if s.Status().Phase == phase {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("expected", phase, s.Status())
}

func TestCapsPreloadAndToggles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db, err := platform.Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		store := data.Store{DB: db}
		base := domain.Default()
		for i := range base.Zones {
			base.Zones[i].On = false
		}
		base.Sides["Left1"] = domain.Light{On: true, Colour: "#00FF00", Level: 30, FX: "Static"}
		if err := store.MarkSent(0, base); err != nil {
			t.Fatal(err)
		}
		out := &fake{}
		ports := testPorts(store, out)
		ports.Device = recoveryOutput{out}
		open := func() *domain.Service {
			t.Helper()
			s, err := domain.Load(ports, data.Codes(), 0, true)
			if err != nil {
				t.Fatal(err)
			}
			s.Start(true)
			return s
		}
		s := open()
		if s.Status().Phase != "loaded" {
			t.Fatal("preloaded without opt-in")
		}
		if _, err := s.EnableCapsKey(true); err != nil {
			t.Fatal(err)
		}
		waitLighting(t, s, "sent")
		preload := domain.Changes{Keys: true, Overlay: true, PreloadCaps: true}
		if out.calls != 1 || out.mask != preload {
			t.Fatal("expected a hidden table", out.calls, out.mask)
		}
		for i, on := range []bool{true, false, true, false} {
			start := time.Now()
			s.CapsLockChanged(on)
			s.CapsLockChanged(on)
			waitLighting(t, s, "sent")
			if time.Since(start) > 20*time.Millisecond || out.calls != i+2 ||
				out.mask != (domain.Changes{Keys: true, CapsLock: on, PreloadCaps: true}) {
				t.Fatal("expected one prompt preset", time.Since(start), out.calls, out.mask)
			}
		}
		if flag, err := store.Indicator(0); err != nil || !flag.Enabled || !flag.Active {
			t.Fatal("hidden table lost its recovery marker", flag, err)
		}
		if _, err := s.Reapply(); err != nil {
			t.Fatal(err)
		}
		waitLighting(t, s, "sent")
		if !out.mask.Overlay || !out.mask.PreloadCaps || !out.mask.Side {
			t.Fatal("reapply reused the table", out.mask)
		}
		if _, err := s.DryRun(true); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Edit(domain.Command{Action: domain.Power, Enabled: true}); err != nil {
			t.Fatal(err)
		}
		s.Close()
		restore := domain.Changes{Keys: true, Overlay: true}
		if out.calls != 7 || out.mask != restore || !reflect.DeepEqual(out.last, base) {
			t.Fatal("quit in dry run did not restore the live settings", out.calls, out.mask, out.last)
		}

		s = open()
		defer s.Close()
		waitLighting(t, s, "sent")
		if out.mask != preload {
			t.Fatal("saved opt-in did not prepare on selection", out.mask)
		}
		out.fail = true
		s.CapsLockChanged(true)
		waitLighting(t, s, "failed")
		out.fail = false
		s.CapsLockChanged(false)
		if _, err := s.Reconnect(); err != nil {
			t.Fatal(err)
		}
		waitLighting(t, s, "sent")
		if out.mask != preload {
			t.Fatal("reconnect trusted a stale table", out.mask)
		}
		if _, err := s.Edit(domain.Command{Action: domain.ZonePower, Zone: 0, Enabled: true}); err != nil {
			t.Fatal(err)
		}
		waitLighting(t, s, "sent")
		if !out.mask.ClearPreload || out.mask.PreloadCaps || !out.mask.Overlay {
			t.Fatal("normal lighting would expose the hidden table", out.mask)
		}
		s.CapsLockChanged(true)
		waitLighting(t, s, "sent")
		if out.mask != (domain.Changes{CapsLock: true, Overlay: true}) {
			t.Fatal("lit profile lost its normal overlay", out.mask)
		}
		s.CapsLockChanged(false)
		waitLighting(t, s, "sent")
		if _, err := s.Edit(domain.Command{Action: domain.Undo}); err != nil {
			t.Fatal(err)
		}
		waitLighting(t, s, "sent")
		if out.mask != preload {
			t.Fatal("returning to all lights off did not refresh the indicator", out.mask)
		}
		if _, err := s.EnableCapsKey(false); err != nil {
			t.Fatal(err)
		}
		waitLighting(t, s, "sent")
		if flag, err := store.Indicator(0); err != nil || flag != (domain.Indicator{}) || out.mask != restore {
			t.Fatal("disabling did not clear the hidden table", flag, err, out.mask)
		}
	})
}

type blockingIndicator struct {
	*fake
	entered chan struct{}
	release chan struct{}
}

func (b blockingIndicator) Send(p int, st domain.State, d domain.Changes) error {
	if d.CapsLock {
		close(b.entered)
		<-b.release
	}
	return b.fake.Send(p, st, d)
}

func TestCapsKeyReleaseDuringUSBTransfer(t *testing.T) {
	db, err := platform.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := data.Store{DB: db}
	out := blockingIndicator{&fake{}, make(chan struct{}), make(chan struct{})}
	ports := testPorts(store, out.fake)
	ports.Device = out
	s, err := domain.New(ports, data.Codes(), 0, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Reapply(); err != nil {
		t.Fatal(err)
	}
	waitLighting(t, s, "sent")
	if _, err := s.EnableCapsKey(true); err != nil {
		t.Fatal(err)
	}
	s.CapsLockChanged(true)
	select {
	case <-out.entered:
	case <-time.After(3 * time.Second):
		close(out.release)
		t.Fatal(s.Status())
	}
	s.CapsLockChanged(false)
	close(out.release)
	waitLighting(t, s, "sent")
	if out.calls != 3 || out.mask != (domain.Changes{Overlay: true}) {
		t.Fatal("missed a release while applying the red key", out.calls, out.mask)
	}
}

func TestCapsKeyProfileAndRestore(t *testing.T) {
	db, err := platform.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := data.Store{DB: db}
	out := &fake{}
	ports := testPorts(store, out)
	ports.Device = recoveryOutput{out}
	open := func(p int, online bool) *domain.Service {
		t.Helper()
		s, err := domain.New(ports, data.Codes(), p, online)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	base := domain.Default()
	for i := range base.Zones {
		base.Zones[i].On = false
	}
	base.Keys["CapsLock"] = domain.Light{On: true, Colour: "#00FF00", Level: 30, FX: "Breathing"}
	if err := store.Save(0, base); err != nil {
		t.Fatal(err)
	}
	s := open(0, true)
	if _, err := s.EnableCapsKey(true); err == nil {
		t.Fatal("enabled without a restore point")
	}
	if err := store.MarkSent(0, base); err != nil {
		t.Fatal(err)
	}
	s.CapsLockChanged(true)
	if status, err := s.EnableCapsKey(true); err != nil || !status.CapsKey {
		t.Fatal(status, err)
	}
	if _, err := s.DryRun(true); err != nil {
		t.Fatal(err)
	}
	s.CapsLockChanged(true)
	if _, err := s.DryRun(false); err != nil {
		t.Fatal(err)
	}
	s.CapsLockChanged(true)
	s.CapsLockChanged(false)
	s.Close()
	for _, other := range []*domain.Service{open(1, true), open(0, false)} {
		other.CapsLockChanged(true)
		other.Close()
	}
	if out.calls != 0 {
		t.Fatal("sent during dry run, cancelled toggle, offline or on a different profile")
	}
	s = open(0, true)
	s.CapsLockChanged(true)
	waitLighting(t, s, "sent")
	s.CapsLockChanged(true)
	if out.calls != 1 || out.mask != (domain.Changes{Keys: true, CapsLock: true, Overlay: true}) ||
		!reflect.DeepEqual(out.last, base) || s.Snapshot().CanUndo || s.Status().Revision != 0 {
		t.Fatal("indicator changed the profile or was sent twice", out.calls, out.mask, s.Snapshot())
	}
	if state, err := store.ConfirmedLighting(0); err != nil || !reflect.DeepEqual(state, base) {
		t.Fatal("indicator overwrote saved lighting", state, err)
	}
	if _, err := s.DryRun(true); err == nil {
		t.Fatal("dry run could strand an active indicator")
	}
	// Edits while locked must survive the overlay and be restored at release.
	next, err := s.Edit(domain.Command{Action: domain.Colour, Code: "CapsLock", Text: "#0000FF"})
	if err != nil {
		t.Fatal(err)
	}
	waitLighting(t, s, "sent")
	if !out.mask.CapsLock {
		t.Fatal("edit lost the indicator")
	}
	s.CapsLockChanged(false)
	waitLighting(t, s, "sent")
	if out.calls != 3 || out.mask != (domain.Changes{Keys: true, Overlay: true}) || !reflect.DeepEqual(out.last, next.State) {
		t.Fatal("release did not restore current settings", out.calls, out.mask, out.last)
	}
	s.CapsLockChanged(true)
	waitLighting(t, s, "sent")
	s.Close()
	if out.calls != 5 || out.mask.CapsLock || !reflect.DeepEqual(out.last, next.State) {
		t.Fatal("quit did not restore the latest edit")
	}
	s = open(0, true)
	out.fail = true
	s.CapsLockChanged(true)
	waitLighting(t, s, "failed")
	s.Close()
	out.fail = false
	s = open(0, true)
	waitLighting(t, s, "sent")
	if out.calls != 7 || out.mask.CapsLock || !reflect.DeepEqual(out.last, next.State) {
		t.Fatal("fresh selection did not repair an interrupted indicator")
	}
	if _, err := s.EnableCapsKey(false); err != nil {
		t.Fatal(err)
	}
	s.CapsLockChanged(true)
	s.Close()
	if flag, err := store.Indicator(0); err != nil || flag != (domain.Indicator{}) || out.calls != 7 {
		t.Fatal("disable did not persist", flag, err, out.calls)
	}
}
