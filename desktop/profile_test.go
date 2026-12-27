package main

import (
	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/features/lighting/ui"
	"gmmkctl/desktop/platform"
	"reflect"
	"testing"
)

// Saved using the original application, including the post-repair marker.
// Deliberately independent of both new Go mappers.
const savedProfile = `{"zones":[{"on":true,"colour":"#FF0000","level":100,"fx":"Glorious","cycle":true,"speed":50},{"on":true,"colour":"#FF0000","level":100,"fx":"Glorious","cycle":true,"speed":50},{"on":true,"colour":"#FF00FF","level":80,"fx":"Breathing","cycle":false,"speed":45}],"keys":{"KeyV":{"on":false,"colour":"#FF00FF","level":100,"fx":"Breathing","cycle":false,"speed":50},"Minus":{"on":false,"colour":"#FF0000","level":100,"fx":"Static","cycle":false,"speed":50}},"finish":0,"light":false}`

func TestSideLightingProfileUpgrade(t *testing.T) {
	db, err := platform.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("INSERT INTO lighting(profile,desired,changed) VALUES(0,?,1)", savedProfile); err != nil {
		t.Fatal(err)
	}
	store := data.Store{DB: db}
	out := &fake{}
	s, err := domain.New(testPorts(store, out), data.Codes(), 0, true)
	if err != nil {
		t.Fatal(err)
	}
	ctrl := ui.New(s, data.Codes(), false)
	start := ctrl.Startup()
	if len(start.SideCodes) != 20 || len(start.State.Sides) != 0 || len(start.ActiveSides) != 0 {
		t.Fatal(start.SideCodes)
	}
	for _, cmd := range []ui.Edit{
		{Action: domain.Colour, Zone: 1, Code: "Left1", Text: "#FF5500"},
		{Action: domain.Enable, Zone: 1, Code: "Left1", Enabled: false},
		{Action: domain.Colour, Zone: 1, Code: "Right10", Text: "#00DDFF"},
		{Action: domain.Effect, Zone: 1, Code: "Right10", Text: "Breathing"},
	} {
		if _, err := ctrl.Edit(cmd); err != nil {
			s.Close()
			t.Fatal(err)
		}
	}
	s.Close()
	saved, err := store.ConfirmedLighting(0)
	if err != nil || !reflect.DeepEqual(saved, out.last) || saved.Sides["Left1"].Colour != "#FF5500" ||
		saved.Sides["Left1"].On || saved.Sides["Right10"].FX != "Breathing" || len(saved.Keys) != 2 {
		t.Fatal(err, saved)
	}
	other, err := store.Load(1)
	if err != nil || len(other.Sides) != 0 {
		t.Fatal(err, other.Sides)
	}
	s, err = domain.New(testPorts(store, out), data.Codes(), 0, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	reopened := ui.New(s, data.Codes(), false).Startup()
	if len(reopened.ActiveSides) != 1 || reopened.ActiveSides["Right10"].Colour != "#00DDFF" ||
		!reflect.DeepEqual(reopened.State.Keys, start.State.Keys) || !reflect.DeepEqual(reopened.State.Zones, start.State.Zones) {
		t.Fatal(reopened.State)
	}
	if err := s.Trial(domain.Trial{Code: "Left1", Colour: "#00FF00", Level: 60}); err != nil {
		t.Fatal(err)
	}
	if out.last.Sides["Left1"].Colour != "#00FF00" || !reflect.DeepEqual(saved.Keys, out.last.Keys) {
		t.Fatal("trial failed")
	}
	if err := s.EndTrial(); err != nil || !reflect.DeepEqual(out.last, saved) {
		t.Fatal("failed to restore", err)
	}
}

func TestSavedProfileAndEditor(t *testing.T) {
	db, err := platform.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sent := savedProfile[:len(savedProfile)-1] + `,"overlayVersion":1}`
	if _, err := db.Exec("INSERT INTO lighting(profile,desired,sent,changed) VALUES(0,?,?,1)", savedProfile, sent); err != nil {
		t.Fatal(err)
	}
	out := &fake{}
	store := data.Store{DB: db}
	newService := func() *domain.Service {
		s, err := domain.New(testPorts(store, out), data.Codes(), 0, true)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := newService()
	s.Close()
	if out.calls != 0 {
		t.Fatal("already repaired profile was resent on startup")
	}
	s = newService()
	defer s.Close()
	ctrl := ui.New(s, data.Codes(), false)
	initial := ctrl.Startup()
	if len(initial.ActiveKeys) != 0 || len(initial.State.Keys) != 2 || initial.State.Zones[2].Level != 80 || initial.State.Keys["KeyV"].Colour != "#FF00FF" {
		t.Fatal(initial)
	}
	edit := func(c ui.Edit) ui.Snapshot {
		t.Helper()
		snap, err := ctrl.Edit(c)
		if err != nil {
			t.Fatal(err)
		}
		return snap
	}
	edit(ui.Edit{Action: domain.Effect, Code: "KeyV", Text: "Static"})
	both := edit(ui.Edit{Action: domain.Enable, Code: "Minus", Enabled: true})
	if len(both.ActiveKeys) != 2 {
		t.Fatal(both)
	}
	off := edit(ui.Edit{Action: domain.ZonePower, Enabled: false})
	if off.ActiveKeys["KeyV"].On || !off.State.Keys["KeyV"].On {
		t.Fatal("power mask", off)
	}
	if undo := edit(ui.Edit{Action: domain.Undo}); !reflect.DeepEqual(undo.State, both.State) {
		t.Fatal(undo)
	}
	one := edit(ui.Edit{Action: domain.Enable, Code: "KeyV", Enabled: false})
	if len(one.ActiveKeys) != 1 || one.ActiveKeys["Minus"].Colour != "#FF0000" {
		t.Fatal(one)
	}
	all := edit(ui.Edit{Action: domain.Effect, Text: "Breathing"})
	if len(all.ActiveKeys) != 0 || len(all.State.Keys) != 0 || all.State.Zones[2] != initial.State.Zones[2] {
		t.Fatal(all)
	}
	undo := edit(ui.Edit{Action: domain.Undo})
	if undo.CanUndo || !reflect.DeepEqual(undo.State, one.State) || !reflect.DeepEqual(undo.ActiveKeys, one.ActiveKeys) {
		t.Fatal(undo)
	}
	for n := 0; n <= 100; n++ {
		edit(ui.Edit{Action: domain.Brightness, Code: "Minus", Value: n, Continue: n > 0})
	}
	if undo := edit(ui.Edit{Action: domain.Undo}); !reflect.DeepEqual(undo.State, one.State) {
		t.Fatal("slider undo", undo)
	}
	// A rejected command and a failed SQLite write must not change the model.
	if _, err := ctrl.Edit(ui.Edit{Action: domain.Brightness, Value: 101}); err == nil {
		t.Fatal("accepted invalid brightness")
	}
	if _, err := db.Exec("CREATE TRIGGER blocked BEFORE UPDATE OF desired ON lighting BEGIN SELECT RAISE(FAIL,'write blocked'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := ctrl.Edit(ui.Edit{Action: domain.Effect, Text: "Breathing"}); err == nil {
		t.Fatal("ignored save failure")
	}
	if got := ctrl.Startup(); !reflect.DeepEqual(got.State, one.State) || got.CanUndo {
		t.Fatal("failed edit committed", got)
	}
}
