package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gmmkctl/protocol"
)

// zoneState is what was last applied to one lighting zone. The keyboard has
// no known command to read its lighting back, so the tool remembers it. That
// lets "--brightness 30" keep the colour and effect chosen earlier.
type zoneState struct {
	On         bool   `json:"on"`
	Effect     string `json:"effect"`
	Rainbow    bool   `json:"rainbow"`
	Color      string `json:"color"` // rrggbb
	Brightness int    `json:"brightness"`
	Speed      int    `json:"speed"`
}

type state struct {
	Keys zoneState `json:"keys"`
	Side zoneState `json:"side"`
}

func defaultZone() zoneState {
	return zoneState{On: true, Effect: "static", Color: "ffffff", Brightness: 50, Speed: 50}
}

func (s *state) zone(z protocol.Zone) *zoneState {
	if z == protocol.ZoneSide {
		return &s.Side
	}
	return &s.Keys
}

func statePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gmmkctl", "state.json"), nil
}

// loadState returns the remembered lighting, or defaults if none is saved.
func loadState() state {
	s := state{Keys: defaultZone(), Side: defaultZone()}
	path, err := statePath()
	if err != nil {
		return s
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	var saved state
	if json.Unmarshal(data, &saved) == nil {
		s = saved
	}
	return s
}

func saveState(s state) error {
	path, err := statePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// parseColor accepts "rrggbb" or "#rrggbb".
func parseColor(s string) (r, g, b byte, err error) {
	hex := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(hex) != 6 {
		return 0, 0, 0, fmt.Errorf("colour %q: want six hex digits such as ff8800", s)
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("colour %q: want six hex digits such as ff8800", s)
	}
	return byte(v >> 16), byte(v >> 8), byte(v), nil
}

// lighting converts the remembered state into a protocol value.
func (z zoneState) lighting() (protocol.Lighting, error) {
	l := protocol.Lighting{Speed: z.Speed, Brightness: z.Brightness, Rainbow: z.Rainbow}
	if z.Color != "" {
		r, g, b, err := parseColor(z.Color)
		if err != nil {
			return l, err
		}
		l.R, l.G, l.B = r, g, b
	}
	if !z.On {
		l.Effect = protocol.EffectOff
		return l, nil
	}
	info, ok := protocol.EffectByName(z.Effect)
	if !ok {
		return l, fmt.Errorf("unknown effect %q (see: gmmkctl effects)", z.Effect)
	}
	l.Effect = info.Effect
	return l, nil
}

func (z zoneState) describe() string {
	if !z.On || z.Effect == "off" {
		return "off"
	}
	colour := "#" + z.Color
	if z.Rainbow {
		colour = "colour cycling"
	}
	return fmt.Sprintf("%s, %s, brightness %d%%, speed %d%%", z.Effect, colour, z.Brightness, z.Speed)
}
