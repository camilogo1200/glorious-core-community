package data

import (
	"errors"
	"fmt"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/protocol"
	"slices"
	"testing"
)

func TestSideLEDWireMap(t *testing.T) {
	base := domain.Default()
	base.Zones[2].On = true
	base.Keys["Space"] = domain.Light{On: true, FX: "Static", Colour: "#FF0000", Level: 100}
	base.Keys["Backspace"] = domain.Light{On: true, FX: "Breathing", Colour: "#FF0000", Level: 100}
	original := Overlay(base)
	st := base
	for i := 0; i < 20; i++ {
		code := fmt.Sprintf("%s%d", []string{"Left", "Right"}[i/10], i%10+1)
		colour := fmt.Sprintf("#%02X80FF", i+1)
		next, err := st.Apply(domain.Command{Action: domain.Colour, Zone: 1, Code: code, Text: colour}, Codes())
		if err != nil {
			t.Fatal(err)
		}
		if d := domain.Between(st, next); d != (domain.Changes{Overlay: true}) {
			t.Fatal("unexpected transfers", code, d)
		}
		st = next
	}
	st, err := st.Apply(domain.Command{Action: domain.Effect, Zone: 1, Code: "Right10", Text: "Breathing"}, Codes())
	if err != nil {
		t.Fatal(err)
	}
	st, err = st.Apply(domain.Command{Action: domain.Brightness, Zone: 1, Code: "Left10", Value: 50}, Codes())
	if err != nil {
		t.Fatal(err)
	}
	var dev traceDevice
	if err := sendLighting(&dev, st, domain.Between(base, st)); err != nil || len(dev.trace) != 12 {
		t.Fatal(err, dev.trace)
	}
	if dev.overlay.Keys != original.Keys || dev.overlay.Badge != original.Badge {
		t.Fatal("changed keys or badge")
	}
	reports := protocol.PerKeyFrames(dev.overlay)
	for i := 0; i < 30; i++ {
		slot := 128 + i
		var rgb [3]byte
		for j := range rgb {
			n := slot*3 + j
			rgb[j] = reports[n/56][9+n%56]
		}
		mode := reports[11][9+slot-112]
		var wantRGB [3]byte
		var wantMode byte
		if i < 20 {
			wantRGB, wantMode = [3]byte{byte(i + 1), 128, 255}, 1
		}
		if i == 9 {
			wantRGB = [3]byte{5, 64, 128}
		}
		if i == 19 {
			wantMode = 2
		}
		if rgb != wantRGB || mode != wantMode {
			t.Fatal(slot, rgb, mode)
		}
	}
	for _, cmd := range []domain.Command{
		{Action: domain.ZonePower, Zone: 1}, {Action: domain.Brightness, Zone: 1}, {Action: domain.Power},
	} {
		off, err := st.Apply(cmd, Codes())
		if err != nil {
			t.Fatal(err)
		}
		o := Overlay(off)
		if !o.Side.Enabled || o.Side.RGB != [3]byte{} || o.SideSlots != [protocol.SideSlotCount]protocol.Pixel{} || len(off.Sides) != 20 {
			t.Fatal("side mask", cmd)
		}
		cmd.Enabled, cmd.Value = true, 100
		on, err := off.Apply(cmd, Codes())
		if err != nil || Overlay(on).SideSlots != dev.overlay.SideSlots {
			t.Fatal("restore", cmd, err)
		}
	}
}

func TestDarkReleaseAndLastSideColour(t *testing.T) {
	base := domain.Default()
	edits := []domain.Command{
		{Action: domain.Brightness, Zone: 1, Code: "Right1", Value: 0},
		{Action: domain.Enable, Zone: 1, Code: "Right1", Enabled: false},
		{Action: domain.Enable, Zone: 1, Code: "Right1", Enabled: true},
		{Action: domain.Forget, Zone: 1, Code: "Right1"},
	}
	for i, cmd := range edits {
		st, err := base.Apply(cmd, Codes())
		if err != nil {
			t.Fatal(err)
		}
		var dev traceDevice
		if err := sendLighting(&dev, st, domain.Between(base, st)); err != nil || len(dev.trace) != 12 {
			t.Fatal(err, dev.trace)
		}
		if got := dev.overlay.SideSlots[10]; got != (protocol.Pixel{Enabled: i%2 == 0}) {
			t.Fatal(cmd, got)
		}
		base = st
	}
	if len(base.Sides) != 0 {
		t.Fatal("last override still stored")
	}
}

type traceDevice struct {
	trace    []byte
	side     protocol.Lighting
	overlay  protocol.Overlay
	failSide bool
}

func (d *traceDevice) SetLight(zone protocol.Zone, l protocol.Lighting) error {
	d.trace = append(d.trace, protocol.LightFrame(zone, l)[1])
	if zone == protocol.ZoneSide {
		d.side = l
		if d.failSide {
			return errors.New("bar transfer failed")
		}
	}
	return nil
}
func (d *traceDevice) SetOverlay(o protocol.Overlay) error {
	d.overlay = o
	for _, f := range protocol.PerKeyFrames(o) {
		d.trace = append(d.trace, f[1])
	}
	return nil
}

func TestSidePowerMasksAndReleasesBothBars(t *testing.T) {
	for _, custom := range []bool{false, true} {
		base := domain.Default()
		base.Zones[0].FX = "Wave"
		if custom {
			base.Zones[2].On = true
			base = (domain.Trial{Code: "KeyQ", Colour: "#FF00FF", Level: 60}).State(base)
		}
		for _, action := range []domain.Action{domain.ZonePower, domain.Enable, domain.Brightness} {
			before := base
			for _, on := range []bool{false, true} {
				cmd := domain.Command{Action: action, Zone: 1, Enabled: on}
				if on {
					cmd.Value = base.Zones[1].Level
				}
				after, err := before.Apply(cmd, Codes())
				if err != nil {
					t.Fatal(err)
				}
				var dev traceDevice
				if err := sendLighting(&dev, after, domain.Between(before, after)); err != nil {
					t.Fatal(err)
				}
				if len(dev.trace) != 13 || dev.trace[0] != 8 || dev.trace[12] != 0x51 {
					t.Fatalf("%s on=%t custom=%t: expected side preset and full table, got %v", action, on, custom, dev.trace)
				}
				want := Overlay(base)
				preset := Zone(base.Zones[1])
				if !on {
					want.Side = protocol.Pixel{Enabled: true}
					preset = protocol.Lighting{Effect: protocol.EffectOff, Speed: base.Zones[1].Speed}
				}
				if dev.side != preset || dev.overlay != want {
					t.Fatalf("%s on=%t: preset %+v, side %+v, key or badge mismatch=%t", action, on, dev.side, dev.overlay.Side, dev.overlay.Keys != want.Keys || dev.overlay.Badge != want.Badge)
				}
				before = after
			}
		}
	}
}

func TestSideOffSurvivesOtherLightingEdits(t *testing.T) {
	before := domain.Default()
	before.Zones[1].On = false
	for _, edit := range []domain.Command{
		{Action: domain.Brightness, Zone: 0, Value: 75},
		{Action: domain.Effect, Zone: 0, Text: "Static"},
		{Action: domain.Colour, Zone: 2, Text: "#FF00FF"},
		{Action: domain.Colour, Code: "KeyA", Text: "#00FF00"},
	} {
		after, err := before.Apply(edit, Codes())
		if err != nil {
			t.Fatal(err)
		}
		var dev traceDevice
		if err := sendLighting(&dev, after, domain.Between(before, after)); err != nil {
			t.Fatal(err)
		}
		if dev.overlay.Side != (protocol.Pixel{Enabled: true}) || slices.Contains(dev.trace, 8) {
			t.Fatalf("edit %+v lost side mask or resent side preset: %v", edit, dev.trace)
		}
	}
}

func TestLightingSequence(t *testing.T) {
	base := domain.Default()
	base = (domain.Trial{Code: "KeyQ", Colour: "#0000FF", Level: 60}).State(base)
	st := (domain.Trial{Code: "KeyA", Colour: "#00FF00", Level: 37}).State(base)
	pages := []byte{12, 12, 12, 12, 12, 12, 12, 12, 12, 81, 81, 81}
	var dev traceDevice
	if err := sendLighting(&dev, st, domain.Between(base, st)); err != nil || !slices.Equal(dev.trace, pages) {
		t.Fatal(dev.trace, err)
	}
	for i, key := range protocol.ANSI75() {
		pixel := dev.overlay.Keys[i]
		switch key.Code {
		case "KeyA":
			if pixel.RGB != [3]byte{0, 94, 0} {
				t.Fatal(pixel)
			}
		case "KeyQ":
			if pixel.RGB != [3]byte{0, 0, 153} {
				t.Fatal(pixel)
			}
		default:
			if pixel.Enabled {
				t.Fatal("unrelated key", key)
			}
		}
	}
	dev.trace = nil
	change := domain.Changes{Keys: true, Side: true}
	if err := sendLighting(&dev, st, change); err != nil || !slices.Equal(dev.trace, append([]byte{7, 8}, pages...)) {
		t.Fatal(dev.trace, err)
	}
	dev.trace = nil
	dev.failSide = true
	if err := sendLighting(&dev, st, change); err == nil || !slices.Equal(dev.trace, []byte{7, 8}) {
		t.Fatal(dev.trace, err)
	}
	dev.trace = nil
	base.Finish = 1
	visual := base
	visual.LightTheme = true
	if err := sendLighting(&dev, visual, domain.Between(base, visual)); err != nil || len(dev.trace) != 0 {
		t.Fatal("appearance sent over USB")
	}
}

func TestDisabledKeyInheritsButZeroLevelMasks(t *testing.T) {
	s := domain.Default()
	v := domain.Light{Colour: "#FF00FF", Level: 100, FX: "Breathing", On: false}
	s.Keys["KeyV"] = v
	s.Keys["Minus"] = domain.Light{Colour: "#FF0000", Level: 100, FX: "Static", On: true}
	mode := func(slot int) byte {
		pages := protocol.PerKeyFrames(Overlay(s))
		return pages[9+slot/56][9+slot%56]
	}
	if mode(34) != 0 || mode(67) != 1 {
		t.Fatal("V must inherit and Minus must remain static")
	}
	if s.Keys["KeyV"] != v {
		t.Fatal("saved per-key attributes changed")
	}
	v.On = true
	s.Keys["KeyV"] = v
	if mode(34) != 2 {
		t.Fatal("V should now breathe")
	}
	v.Level = 0
	v.FX = "Static"
	s.Keys["KeyV"] = v
	if mode(34) != 1 || Overlay(s).Keys[slices.Index(Codes(), "KeyV")].RGB != [3]byte{} {
		t.Fatal("explicit 0% must stay black")
	}
}

func TestGlobalEffectReleasesOverrides(t *testing.T) {
	before := domain.Default()
	before.Zones[2].On = true
	after := domain.Default()
	after.Zones[2].On = true
	after.Zones[0].FX = "Breathing"
	for _, withKeys := range []bool{false, true} {
		if withKeys {
			before = (domain.Trial{Code: "KeyV", Level: 100, Colour: "#FF00FF"}).State(before)
		}
		var dev traceDevice
		if err := sendLighting(&dev, after, domain.Between(before, after)); err != nil {
			t.Fatal(err)
		}
		if len(dev.trace) != 13 || dev.trace[0] != 7 || dev.trace[12] != 0x51 {
			t.Fatal("missing key effect or release table", dev.trace)
		}
		for _, key := range dev.overlay.Keys {
			if key.Enabled {
				t.Fatal("active key after changing the main effect")
			}
		}
		if !dev.overlay.Badge.Enabled {
			t.Fatal("lost badge override")
		}
		if withKeys {
			if err := sendLighting(&dev, before, domain.Between(after, before)); err != nil {
				t.Fatal(err)
			}
			if !dev.overlay.Keys[slices.Index(Codes(), "KeyV")].Enabled {
				t.Fatal("undo lost key")
			}
		}
	}
}
