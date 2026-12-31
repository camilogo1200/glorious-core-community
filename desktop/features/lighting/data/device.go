package data

import (
	"fmt"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/platform"
	"gmmkctl/protocol"
)

func Codes() []string {
	codes := make([]string, 0, protocol.KeyCount)
	for _, a := range protocol.ANSI75() {
		codes = append(codes, a.Code)
	}
	return codes
}
func pixel(l domain.Light) protocol.Pixel {
	return protocol.Pixel{Enabled: true, Breathing: l.FX == "Breathing", RGB: l.RGB(true)}
}
func Overlay(s domain.State) protocol.Overlay {
	var o protocol.Overlay
	for i, a := range protocol.ANSI75() {
		if l, active := s.KeyOverride(a.Code); active {
			o.Keys[i] = pixel(l)
		}
	}
	// Request black in CORE's side entries as well as the side preset.
	// Some firmware omits these entries from its per-key transfer.
	if s.SideMasked() {
		o.Side = protocol.Pixel{Enabled: true}
	} else {
		for i, code := range domain.SideCodes {
			if l, active := s.SideOverride(code); active {
				o.SideSlots[i] = pixel(l)
			}
		}
	}
	if s.Zones[2].On {
		o.Badge = pixel(s.Zones[2])
	}
	return o
}
func Zone(l domain.Light) protocol.Lighting {
	name := l.FX
	if name == "Wave" {
		name = "wave1"
	}
	if !l.On || l.Level == 0 {
		name = "off"
	}
	effect, _ := protocol.EffectByName(name)
	c := l.RGB(false)
	return protocol.Lighting{Effect: effect.Effect, Speed: l.Speed, Brightness: l.Level, Rainbow: l.Cycle || l.FX == "Rainbow", R: c[0], G: c[1], B: c[2]}
}

// SidePreset also serves diagnostics restoring the user's saved side zone.
func SidePreset(s domain.State) protocol.Lighting {
	if s.SideMasked() {
		return protocol.Lighting{Effect: protocol.EffectOff, Speed: s.Zones[1].Speed}
	}
	return Zone(s.Zones[1])
}

type USB struct{ Bus *platform.Device }

func (u USB) Send(profile int, s domain.State, d domain.Changes) error {
	if err := s.Validate(Codes()); err != nil {
		return err
	}
	u.Bus.Mu.Lock()
	defer u.Bus.Mu.Unlock()
	open := u.Bus.Cable
	if d.PreloadCaps {
		open = u.Bus.CapsCable
	}
	kb, p, err := open()
	if err != nil {
		return err
	}
	defer kb.Close()
	if p != profile {
		return fmt.Errorf("keyboard changed to profile %d, reconnect to load it", p+1)
	}
	return sendLighting(kb, s, d)
}

// Keep the complete lighting transaction on one handle.
type lightingDevice interface {
	SetLight(protocol.Zone, protocol.Lighting) error
	SetOverlay(protocol.Overlay) error
}

func sendLighting(kb lightingDevice, s domain.State, d domain.Changes) error {
	// Normally presets come first. Clear the prepared table while it is
	// still hidden so switching the lights on cannot briefly reveal red.
	if d.ClearPreload {
		if err := kb.SetOverlay(Overlay(s)); err != nil {
			return err
		}
	}
	if d.Keys {
		keys := Zone(s.Zones[0])
		if d.CapsLock && s.KeysDark() {
			// LEDv104 skips the key table when the base effect is Off.
			// A black Static preset lets just the indicator shine through.
			keys = protocol.Lighting{Effect: protocol.EffectStatic, Speed: 50, Brightness: 100}
		}
		if err := kb.SetLight(protocol.ZoneKeys, keys); err != nil {
			return err
		}
	}
	if d.Side {
		if err := kb.SetLight(protocol.ZoneSide, SidePreset(s)); err != nil {
			return err
		}
	}
	if d.ClearPreload || d.CapsPresetOnly() {
		return nil
	}
	if d.CapsLock || d.PreloadCaps {
		o := Overlay(s)
		if s.KeysDark() {
			clear(o.Keys[:])
		}
		for i, key := range protocol.ANSI75() {
			if key.Code == "CapsLock" {
				o.Keys[i] = protocol.Pixel{Enabled: true, RGB: [3]byte{255, 0, 0}}
				break
			}
		}
		// With Static, the firmware blanks the bars on the dark half
		// of each blink and uses the table for the lit half.
		clear(o.SideSlots[:])
		o.Side = protocol.Pixel{Enabled: true, RGB: [3]byte{128, 0, 0}}
		return kb.SetOverlay(o)
	}
	if d.Overlay || (d.Keys || d.Side) && (len(s.Keys) > 0 || len(s.Sides) > 0 || s.SideMasked() || s.Zones[2].On) {
		return kb.SetOverlay(Overlay(s))
	}
	return nil
}

type simulation struct{ trace func(string, []byte) }

func (s simulation) SetLight(zone protocol.Zone, l protocol.Lighting) error {
	s.trace("skip", protocol.LightFrame(zone, l))
	return nil
}
func (s simulation) SetOverlay(o protocol.Overlay) error {
	for _, f := range protocol.PerKeyFrames(o) {
		s.trace("skip", f)
	}
	return nil
}
func (u USB) Simulate(st domain.State, d domain.Changes) error {
	if err := st.Validate(Codes()); err != nil {
		return err
	}
	return sendLighting(simulation{u.Bus.Activity.Trace("Preview")}, st, d)
}
