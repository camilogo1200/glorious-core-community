package main

import (
	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/platform"
	"gmmkctl/protocol"
	"reflect"
	"testing"
)

func TestLegacyOverlayRepair(t *testing.T) {
	db, err := platform.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := data.Store{DB: db}
	base := domain.Default()
	base.Zones[2] = domain.Light{On: true, Colour: "#FF00FF", Level: 80, FX: "Breathing", Speed: 45}
	base.Keys["KeyV"] = domain.Light{Colour: "#FF00FF", Level: 100, FX: "Breathing", Speed: 50}
	base.Keys["Minus"] = domain.Light{Colour: "#FF0000", Level: 100, FX: "Static", Speed: 50}
	if err := store.Save(0, base); err != nil {
		t.Fatal(err)
	}
	// A pre-fix app saved the same JSON in both columns, but sent two black masks.
	if _, err := db.Exec("UPDATE lighting SET sent=desired WHERE profile=0"); err != nil {
		t.Fatal(err)
	}
	out := &fake{fail: true}
	start := func(p int, online bool) *domain.Service {
		t.Helper()
		s, err := domain.New(testPorts(store, out), data.Codes(), p, online)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	start(1, true).Close()
	start(0, false).Close()
	if out.calls != 0 {
		t.Fatal("wrote to inactive profile or offline device")
	}
	s := start(0, true)
	s.Close()
	if s.Status().Phase != "failed" || out.calls != 1 {
		t.Fatal(s.Status(), out.calls)
	}
	out.fail = false
	s = start(0, false)
	out.profile = 1
	if _, err := s.Reconnect(); err == nil {
		t.Fatal("wrong profile")
	}
	out.profile = 0
	if _, err := s.Reconnect(); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s.Status().Phase != "sent" || out.calls != 2 || out.mask != (domain.Changes{Overlay: true}) || !reflect.DeepEqual(out.last, base) {
		t.Fatal(s.Status(), out.calls, out.mask, out.last)
	}
	frames := protocol.PerKeyFrames(data.Overlay(out.last))
	mode := func(i int) byte { return frames[9+i/56][9+i%56] }
	if mode(34) != 0 || mode(67) != 0 || mode(158) != 2 {
		t.Fatal("incorrect release or badge")
	}
	start(0, true).Close()
	if out.calls != 2 {
		t.Fatal("repair replayed")
	}
	st, err := store.Load(0)
	if err != nil || !reflect.DeepEqual(st, base) {
		t.Fatal("altered desired state", st, err)
	}
}

func TestSkipUnrelatedOverlayRepairs(t *testing.T) {
	db, err := platform.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := data.Store{DB: db}
	st := domain.Default()
	st.Keys["KeyV"] = domain.Light{On: true, Colour: "#FF00FF", Level: 0, FX: "Static"}
	if err := store.Save(0, st); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		out := &fake{}
		s, err := domain.New(testPorts(store, out), data.Codes(), 0, true)
		if err != nil {
			t.Fatal(err)
		}
		s.Close()
		if out.calls != 0 {
			t.Fatal("unexpected startup write")
		}
	}
	check() // no USB receipt
	if _, err := db.Exec("UPDATE lighting SET sent=desired"); err != nil {
		t.Fatal(err)
	}
	check() // intentional 0% on an active key
	st.Keys["Minus"] = domain.Light{Colour: "#FF0000", Level: 100, FX: "Static"}
	if err := store.Save(0, st); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE lighting SET sent=desired"); err != nil {
		t.Fatal(err)
	}
	st.Zones[0].FX = "Breathing"
	if err := store.Save(0, st); err != nil {
		t.Fatal(err)
	}
	check() // conflicting offline edit
	if _, err := db.Exec("UPDATE lighting SET sent='invalid'"); err != nil {
		t.Fatal(err)
	}
	check()
}
