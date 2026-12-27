package domain

import (
	"reflect"
	"testing"
)

func TestIndividualColourAndZoneRules(t *testing.T) {
	codes := []string{"KeyV", "Minus"}
	state := Default()
	apply := func(c Command) {
		t.Helper()
		old := state.Copy()
		next, err := state.Apply(c, codes)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(state, old) {
			t.Fatal("mutated previous state")
		}
		state = next
	}
	apply(Command{Action: Colour, Code: "KeyV", Text: "#FF00FF"})
	apply(Command{Action: Colour, Code: "Minus", Text: "#FF0000"})
	apply(Command{Action: Enable, Code: "KeyV", Enabled: false})
	if _, ok := state.KeyOverride("KeyV"); ok {
		t.Fatal("disabled override still active")
	}
	if dash, ok := state.KeyOverride("Minus"); !ok || dash.Colour != "#FF0000" {
		t.Fatal("unrelated key changed")
	}
	apply(Command{Action: Enable, Code: "KeyV", Enabled: true})
	if v, ok := state.KeyOverride("KeyV"); !ok || v.Colour != "#FF00FF" {
		t.Fatal("lost preset")
	}
	apply(Command{Action: Brightness, Code: "KeyV", Value: 0})
	if v, ok := state.KeyOverride("KeyV"); !ok || v.RGB(true) != [3]byte{} {
		t.Fatal("0% is a deliberate dark override")
	}
	apply(Command{Action: Enable, Code: "KeyV", Enabled: false})
	before := state.Copy()
	for _, c := range []Command{
		{Action: Effect, Zone: 1, Text: "Wave"}, {Action: Effect, Zone: 2, Text: "Breathing"},
		{Action: Effect, Text: "Glorious"}, {Action: Brightness, Value: 37}, {Action: Speed, Value: 42},
		{Action: ZonePower, Zone: 0, Enabled: false}, {Action: Power, Enabled: true}, {Action: Finish, Value: 2}, {Action: Theme},
	} {
		apply(c)
		if !reflect.DeepEqual(state.Keys, before.Keys) {
			t.Fatal("lost overrides", c)
		}
	}
	before = state.Copy()
	apply(Command{Action: Effect, Text: "Breathing"})
	if len(state.Keys) != 0 || !reflect.DeepEqual(before.Zones[1:], state.Zones[1:]) {
		t.Fatal(state)
	}
	state = before.Copy()
	apply(Command{Action: Forget, Code: "KeyV"})
	if _, ok := state.Keys["KeyV"]; ok || len(state.Keys) != 1 {
		t.Fatal(state)
	}
	apply(Command{Action: Colour, Text: "#0A84FF"})
	if state.Zones[0].FX != "Static" || state.Zones[0].Cycle || len(state.Keys) != 0 {
		t.Fatal("implicit effect change", state)
	}
}
func TestInvalidCommands(t *testing.T) {
	s := Default()
	for _, cmd := range []Command{
		{Action: Effect, Code: "KeyV", Text: "Glorious"}, {Action: Colour, Text: "000000"},
		{Action: Brightness, Value: -1}, {Action: Brightness, Value: 101}, {Action: Speed, Value: 101},
		{Action: Forget}, {Action: "invalid"}, {Action: Enable, Code: "NoKey"},
		{Action: Enable, Code: "KeyV", Zone: 2}, {Action: Effect, Zone: 3, Text: "Wave"},
		{Action: Enable, Code: "KeyV", Zone: 1}, {Action: Enable, Code: "Right1", Zone: 0},
		{Action: Enable, Code: "Left0", Zone: 1}, {Action: Enable, Code: "Right11", Zone: 1},
		{Action: Enable, Code: "Left1", Zone: 2}, {Action: Effect, Zone: 1, Code: "Left1", Text: "Wave"},
	} {
		if _, err := s.Apply(cmd, []string{"KeyV"}); err == nil {
			t.Error("accepted", cmd)
		}
	}
}
