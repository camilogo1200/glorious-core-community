package domain

import (
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strings"
)

const Count = 80

// LEDv104 sweep order, top to bottom on each bar. The remaining ten
// entries in CORE's side table produced no visible light on this model.
var SideCodes = [...]string{
	"Left1", "Left2", "Left3", "Left4", "Left5", "Left6", "Left7", "Left8", "Left9", "Left10",
	"Right1", "Right2", "Right3", "Right4", "Right5", "Right6", "Right7", "Right8", "Right9", "Right10",
}

type Light struct {
	On     bool
	Colour string
	Level  int
	FX     string
	Cycle  bool
	Speed  int
}
type State struct {
	Zones      []Light
	Keys       map[string]Light
	Sides      map[string]Light
	Finish     int
	LightTheme bool
}

// Copy keeps history, pending USB sends and the view independent.
func (s State) Copy() State {
	s.Zones = slices.Clone(s.Zones)
	s.Keys = maps.Clone(s.Keys)
	s.Sides = maps.Clone(s.Sides)
	return s
}

func Default() State {
	return State{Zones: []Light{
		{true, "#FF0000", 100, "Glorious", true, 50},
		{true, "#FF0000", 100, "Glorious", true, 50},
		{false, "#0A84FF", 60, "Static", false, 45},
	}, Keys: map[string]Light{}, Sides: map[string]Light{}}
}
func (l Light) RGB(scaled bool) (c [3]byte) {
	hex.Decode(c[:], []byte(strings.TrimPrefix(l.Colour, "#")))
	if scaled {
		if !l.On {
			return [3]byte{}
		}
		for i, v := range c {
			c[i] = byte((int(v)*l.Level + 50) / 100)
		}
	}
	return c
}
func (l Light) valid(individual bool) bool {
	if len(l.Colour) != 7 || l.Colour[0] != '#' || l.Level < 0 || l.Level > 100 || l.Speed < 0 || l.Speed > 100 {
		return false
	}
	if _, err := hex.DecodeString(l.Colour[1:]); err != nil {
		return false
	}
	if individual {
		return !l.Cycle && (l.FX == "Static" || l.FX == "Breathing")
	}
	switch l.FX {
	case "Static", "Breathing", "Wave", "Spiral", "Ripple", "Rainbow", "Glorious":
		return true
	}
	return false
}
func (s State) Validate(codes []string) error {
	if len(s.Zones) != 3 || s.Finish < 0 || s.Finish > 2 || s.Keys == nil || s.Sides == nil {
		return fmt.Errorf("invalid lighting state")
	}
	for i, z := range s.Zones {
		if !z.valid(i == 2) {
			return fmt.Errorf("invalid zone %d", i)
		}
	}
	for code, l := range s.Keys {
		found := false
		for _, id := range codes {
			if id == code {
				found = true
				break
			}
		}
		if !found || !l.valid(true) {
			return fmt.Errorf("invalid key %q", code)
		}
	}
	for code, l := range s.Sides {
		if !slices.Contains(SideCodes[:], code) || !l.valid(true) {
			return fmt.Errorf("invalid side LED %q", code)
		}
	}
	return nil
}

// An inactive key remembers its colour but follows the key backlight.
// Zero brightness on an active override explicitly requests a dark key.
func (s State) KeyOverride(code string) (Light, bool) {
	l := s.Keys[code]
	active := l.On
	// When Keys is off, retain active overrides as dark masks.
	l.On = active && s.Zones[0].On
	return l, active
}

// A dark side zone must override the key pattern on both bars.
func (s State) SideMasked() bool {
	return !s.Zones[1].On || s.Zones[1].Level == 0
}

func (s State) SideOverride(code string) (Light, bool) {
	l := s.Sides[code]
	return l, l.On && !s.SideMasked()
}

// Repair only a matching old profile. Never replace an offline edit or
// reinterpret an intentionally active zero-brightness override.
func (s State) needsOverlayRepair(prior State, codes []string) bool {
	if prior.Validate(codes) != nil || Between(prior, s).Any() {
		return false
	}
	for _, key := range prior.Keys {
		if !key.On {
			return true
		}
	}
	return false
}

type Changes struct {
	Keys, Side, Overlay bool
	// Set only on the outgoing transaction, never by an edit or a dry run.
	CapsLock bool
	// Keep the red table installed behind the Off preset between toggles.
	PreloadCaps bool
	// Remove a hidden red table before switching the normal backlight on.
	ClearPreload bool
}

func (d Changes) CapsPresetOnly() bool {
	return d.PreloadCaps && d.Keys && !d.Side && !d.Overlay
}

// Indicator belongs to the USB receipt, separate from editable colours.
// Active includes a hidden red table that still needs restoring on exit.
type Indicator struct {
	Enabled bool
	Active  bool
}

func (s State) KeysDark() bool { return !s.Zones[0].On || s.Zones[0].Level == 0 }

func Between(a, b State) Changes {
	// Send even an empty table when releasing the last override, including
	// the black mask left behind when the side lights were off.
	return Changes{
		Keys: a.Zones[0] != b.Zones[0],
		Side: a.Zones[1] != b.Zones[1],
		Overlay: a.SideMasked() != b.SideMasked() ||
			!maps.Equal(a.Sides, b.Sides) ||
			a.Zones[0].FX != b.Zones[0].FX || !maps.Equal(a.Keys, b.Keys) ||
			a.Zones[2] != b.Zones[2] || (len(b.Keys) > 0 && a.Zones[0].On != b.Zones[0].On),
	}
}
func (d Changes) Any() bool { return d.Keys || d.Side || d.Overlay }
