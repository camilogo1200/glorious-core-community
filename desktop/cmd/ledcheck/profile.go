package main

import (
	"encoding/json"
	"fmt"
	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/protocol"
	"io"
	"os"
	"path/filepath"
	"slices"
)

// Only decode lighting from CORE's local store. Ignore key bindings, macros,
// device identifiers and all other fields. No settings are imported or sent.
type coreProfile struct {
	Order                int
	PresetLightingRecord struct {
		EffectIdentifier  string
		Colors            [][]int
		MulticolorMode    bool
		Speed, Brightness int
	}
	PerKeyLightingRecord struct {
		KeyLightingRecords []struct {
			KeyIdentifier string
			Color         []int
			Breathing     bool
		}
	}
}

func expectedLighting(profile int, part string) ([][]byte, error) {
	if profile < 0 || profile > 3 {
		return nil, fmt.Errorf("-profile must be 1..3 or 0 for the reference pattern")
	}
	if profile == 0 {
		redA := (domain.Trial{Code: "KeyA", Colour: "#FF0000", Level: 100}).State(domain.Default())
		return lightingFrames(bluePreset(), data.Overlay(redA), part)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	file, err := os.Open(filepath.Join(config, "Glorious Core", "datastore", "DeviceProfiles.json"))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return profileLighting(file, profile, part)
}

func coreColor(c []int) (domain.Light, error) {
	if len(c) != 4 || c[3] < 0 || c[3] > 100 {
		return domain.Light{}, fmt.Errorf("invalid CORE RGBA")
	}
	for _, v := range c[:3] {
		if v < 0 || v > 255 {
			return domain.Light{}, fmt.Errorf("invalid CORE RGB")
		}
	}
	return domain.Light{FX: "Static", Colour: fmt.Sprintf("#%02X%02X%02X", c[0], c[1], c[2]), On: true, Level: c[3]}, nil
}

func profileLighting(r io.Reader, profile int, part string) ([][]byte, error) {
	var doc struct{ Profiles []coreProfile }
	if err := json.NewDecoder(r).Decode(&doc); err != nil {
		return nil, err
	}
	var match *coreProfile
	for i, p := range doc.Profiles {
		if p.Order == profile-1 {
			if match != nil {
				return nil, fmt.Errorf("ambiguous profile number")
			}
			match = &doc.Profiles[i]
		}
	}
	if match == nil {
		return nil, fmt.Errorf("no saved CORE profile %d", profile)
	}
	var preset protocol.Lighting
	var overlay protocol.Overlay
	if part != "overlay" {
		p := match.PresetLightingRecord
		// Identifiers indexed by the on-wire effect ID in this HE model.
		fx := slices.Index([]string{"LEDOFF", "GloriousMode", "Wave1", "Wave2", "SpiralingWave", "AcidMode", "Breathing", "NormallyOn", "RippleGraff", "PassWithoutTrace", "FastRunWithoutTrace", "Matrix2", "Matrix3", "Rainbow", "HeartbeatSensor", "DigitalTimes", "Kamehemeha", "Pingpong", "Surmount"}, p.EffectIdentifier)
		if fx < 0 || len(p.Colors) == 0 || p.Speed < 0 || p.Speed > 100 || p.Brightness < 0 || p.Brightness > 100 {
			return nil, fmt.Errorf("unsupported CORE preset")
		}
		l, err := coreColor(p.Colors[0])
		if err != nil {
			return nil, err
		}
		rgb := l.RGB(false)
		preset = protocol.Lighting{Effect: protocol.Effect(fx), Speed: p.Speed, Brightness: (p.Brightness*l.Level + 99) / 100, Rainbow: p.MulticolorMode, R: rgb[0], G: rgb[1], B: rgb[2]}
	}
	if part != "preset" {
		codes := data.Codes()
		for _, k := range match.PerKeyLightingRecord.KeyLightingRecords {
			l, err := coreColor(k.Color)
			if err != nil {
				return nil, err
			}
			px := protocol.Pixel{Enabled: true, Breathing: k.Breathing, RGB: l.RGB(true)}
			id := k.KeyIdentifier
			switch id {
			case "Sidelight":
				overlay.Side = px
				continue
			case "Badge":
				overlay.Badge = px
				continue
			case "Esc":
				id = "Escape"
			case "Return":
				id = "Enter"
			case "Custom_Fnkey":
				id = "Fn"
			}
			i := slices.Index(codes, id)
			if i < 0 {
				return nil, fmt.Errorf("unknown key in CORE profile %q", id)
			}
			overlay.Keys[i] = px
		}
	}
	return lightingFrames(preset, overlay, part)
}

func lightingFrames(preset protocol.Lighting, overlay protocol.Overlay, part string) ([][]byte, error) {
	var frames [][]byte
	if part == "preset" || part == "both" {
		frames = append(frames, protocol.LightFrame(protocol.ZoneKeys, preset), protocol.LightFrame(protocol.ZoneSide, preset))
	}
	if part == "overlay" || part == "both" {
		pages := protocol.PerKeyFrames(overlay)
		frames = append(frames, pages[:]...)
	}
	if len(frames) == 0 {
		return nil, fmt.Errorf("invalid -part, use preset, overlay or both")
	}
	return frames, nil
}
