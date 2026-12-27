package protocol

import (
	"fmt"
	"strings"
)

// Zone is a group of LEDs with its own lighting command.
type Zone int

const (
	ZoneKeys Zone = iota // key backlight
	ZoneSide             // the two side light bars
)

func (z Zone) String() string {
	if z == ZoneSide {
		return "side lights"
	}
	return "key backlight"
}

func (z Zone) opcode() Opcode {
	if z == ZoneSide {
		return OpSideLight
	}
	return OpKeyLight
}

// Effect is the firmware's lighting effect number.
type Effect byte

const (
	EffectOff    Effect = 0
	EffectStatic Effect = 7 // "Normally On" in Glorious CORE
)

// EffectInfo names one firmware effect.
type EffectInfo struct {
	Name   string // name used on the command line
	Effect Effect
	Label  string // name shown in Glorious CORE
}

// Effects lists every effect Glorious CORE can select, in firmware order.
var Effects = []EffectInfo{
	{"off", 0, "LED Off"},
	{"glorious", 1, "Glorious Mode"},
	{"wave1", 2, "Wave #1"},
	{"wave2", 3, "Wave #2"},
	{"spiral", 4, "Spiraling Wave"},
	{"acid", 5, "Acid Mode"},
	{"breathing", 6, "Breathing"},
	{"static", 7, "Normally On"},
	{"ripple", 8, "Ripple Graff"},
	{"pass", 9, "Pass Without Trace"},
	{"fastrun", 10, "Fast Run Without Trace"},
	{"matrix2", 11, "Matrix 2"},
	{"matrix3", 12, "Matrix 3"},
	{"rainbow", 13, "Rainbow"},
	{"heartbeat", 14, "Heartbeat Sensor"},
	{"digital", 15, "Digital Times"},
	{"kamehameha", 16, "Kamehemeha"},
	{"pingpong", 17, "Pingpong"},
	{"surmount", 18, "Surmount"},
}

// EffectByName finds an effect by its command-line name.
func EffectByName(name string) (EffectInfo, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, e := range Effects {
		if e.Name == name {
			return e, true
		}
	}
	return EffectInfo{}, false
}

// EffectName returns the command-line name of an effect number.
func EffectName(e Effect) string {
	for _, info := range Effects {
		if info.Effect == e {
			return info.Name
		}
	}
	return fmt.Sprintf("effect-%d", byte(e))
}

// Colour modes Glorious CORE sends in the low nibble of the option byte.
const (
	colourModeCycle  = 8 // firmware cycles through colours
	colourModeCustom = 9 // use the R, G, B bytes
)

// Steps is how many speed and brightness levels the firmware has.
const Steps = 20

// Lighting describes one zone's effect.
type Lighting struct {
	Effect     Effect
	Speed      int  // percent, 0-100
	Brightness int  // percent, 0-100
	Rainbow    bool // let the firmware cycle colours instead of using R, G, B
	R, G, B    byte
}

func clampPercent(p int) int {
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

// levelFromPercent maps 0-100 percent to 0-20 firmware steps, rounding up.
func levelFromPercent(p int) byte {
	return byte((clampPercent(p)*Steps + 99) / 100)
}

// BrightnessLevel is the firmware brightness step (0-20) for l.
func (l Lighting) BrightnessLevel() byte { return levelFromPercent(l.Brightness) }

// SpeedLevel is the firmware speed value for l; 0 is fastest, 20 slowest.
func (l Lighting) SpeedLevel() byte { return Steps - levelFromPercent(l.Speed) }

// LightFrame builds the report that applies l to zone.
func LightFrame(zone Zone, l Lighting) []byte {
	report, cmd := newReport()
	mode := byte(colourModeCustom)
	if l.Rainbow {
		mode = colourModeCycle
	}
	cmd[0] = byte(zone.opcode())
	cmd[1] = byte(l.Effect)
	cmd[2] = l.SpeedLevel()
	cmd[3] = l.BrightnessLevel()
	cmd[4] = mode
	cmd[5], cmd[6], cmd[7] = l.R, l.G, l.B
	cmd[8] = checksum(cmd[:8])
	return report
}
