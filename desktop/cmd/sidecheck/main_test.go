package main

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/desktop/platform"
	"gmmkctl/protocol"
)

func fixture() domain.State {
	s := domain.Default()
	s.Zones[0].FX = "Wave"
	s.Zones[1].On = false
	s.Zones[2].On = true
	s.Keys["KeyQ"] = s.Zones[2]
	return s
}

func TestReadOnlyRestorePoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile 1.sqlite")
	db, err := platform.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := data.Store{DB: db}
	s := fixture()
	if err = store.Save(0, s); err != nil {
		t.Fatal(err)
	}
	if _, err = load(path, 0); err == nil {
		t.Fatal("missing receipt accepted")
	}
	if err = store.MarkSent(0, s); err != nil {
		t.Fatal(err)
	}
	if st, e := load(path, 0); e != nil || !reflect.DeepEqual(st, s) {
		t.Fatal(st, e)
	}
	s.Zones[1].On = true
	if err = store.Save(0, s); err != nil {
		t.Fatal(err)
	}
	if _, err = load(path, 0); err == nil {
		t.Fatal("unconfirmed edit accepted")
	}
}

func TestPatterns(t *testing.T) {
	base := data.Overlay(fixture())
	steps := patterns(fixture())
	if len(steps) != 7 || protocol.ANSI75()[0].Code != "Escape" {
		t.Fatal("marker or step count")
	}
	for index, s := range steps {
		o := s.lights
		if o.Badge != base.Badge || !o.Keys[0].Enabled {
			t.Fatal(s.label)
		}
		for i := 1; i < len(o.Keys); i++ {
			if o.Keys[i] != base.Keys[i] {
				t.Fatal("changed another key")
			}
		}
		f := protocol.PerKeyFrames(o)
		seen := map[[3]byte]bool{}
		for i, p := range o.SideSlots {
			slot := 128 + i
			mode := f[9+slot/56][9+slot%56]
			if index == 0 && mode != 0 || index > 0 && mode != 1 {
				t.Fatal(slot, mode)
			}
			for j, v := range p.RGB {
				n := slot*3 + j
				if f[n/56][9+n%56] != v {
					t.Fatal(slot, j)
				}
			}
			seen[p.RGB] = true
		}
		if len(seen) != []int{1, 1, 2, 2, 30, 2, 2}[index] {
			t.Fatal(s.label, seen)
		}
		if f[11][9+158-112] != 1 {
			t.Fatal("badge clobbered")
		}
	}
}

type stub struct {
	profile   int
	sidesOnly bool
	failAt    int
	sent      []protocol.Overlay
	presets   []protocol.Lighting
}

func (s *stub) ActiveProfile() (protocol.Profile, error) {
	return protocol.Profile{Profile: s.profile}, nil
}
func (s *stub) SetLight(z protocol.Zone, l protocol.Lighting) error {
	if s.sidesOnly && z != protocol.ZoneSide || !s.sidesOnly && int(z) != len(s.presets)%2 {
		return errors.New("preset order")
	}
	s.presets = append(s.presets, l)
	return nil
}
func (s *stub) SetOverlay(o protocol.Overlay) error {
	s.sent = append(s.sent, o)
	if s.failAt == len(s.sent) {
		return errors.New("transfer interrupted")
	}
	return nil
}
func TestLocate(t *testing.T) {
	steps := locatePatterns(fixture())
	if len(steps) != 8 {
		t.Fatal("invalid number of steps")
	}
	for i, s := range steps {
		frames := protocol.PerKeyFrames(s.lights)
		if !s.lights.Keys[14+i].Enabled || s.lights.Keys[14+i].RGB != [3]byte{255, 255, 255} {
			t.Fatal("number marker", i)
		}
		for j := 0; j < 30; j++ {
			if frames[11][9+16+j] != 1 {
				t.Fatal("inactive side slot", i, j)
			}
			var got [3]byte
			for k := range got {
				offset := (128+j)*3 + k
				got[k] = frames[offset/56][9+offset%56]
			}
			var want [3]byte
			switch {
			case i < 2 && j == i*29:
				want = [3]byte{255, 255, 255}
			case i >= 2 && j == 0:
				want[i%2] = 255
			case (i == 2 || i == 3) && j == 1, (i == 4 || i == 5) && j == 3, i >= 6:
				want[1-i%2] = 255
			}
			if got != want {
				t.Fatal(s.label, j, got, want)
			}
		}
	}
}

func TestSweep(t *testing.T) {
	s := fixture()
	steps := sweepPatterns(s)
	if len(steps) != 30 {
		t.Fatal("incomplete sweep")
	}
	for slot, want := range map[int]string{
		128: "left 1/10", 137: "left 10/10",
		138: "right 1/10", 147: "right 10/10",
		148: "no visible bar light", 157: "no visible bar light",
	} {
		if got := steps[slot-128].label; !strings.HasSuffix(got, want) {
			t.Fatal(slot, got, want)
		}
	}
	for i, st := range steps {
		o := st.lights
		if o.Badge != data.Overlay(s).Badge {
			t.Fatal(st.label, "badge changed")
		}
		for j, p := range o.Keys {
			want := protocol.Pixel{Enabled: true}
			switch j {
			case 1 + i/10: // F1 to F3 in ANSI75 reading order
				want.RGB = [3]byte{255, 100, 0}
			case 14 + i%10: // 1 to 0
				want.RGB = [3]byte{255, 255, 255}
			}
			if p != want {
				t.Fatal(st.label, "key", j, p, want)
			}
		}
		f := protocol.PerKeyFrames(o)
		for j := 0; j < 30; j++ {
			slot := 128 + j
			if f[11][9+slot-112] != 1 {
				t.Fatal(st.label, "inactive slot", slot)
			}
			var want byte
			if j == i {
				want = 255
			}
			for channel := 0; channel < 3; channel++ {
				n := 3*slot + channel
				if f[n/56][9+n%56] != want {
					t.Fatal(st.label, "unexpected colour", slot)
				}
			}
		}
	}
}

func TestAlternating(t *testing.T) {
	s := fixture()
	s.Sides["Left1"] = domain.Light{On: true, FX: "Breathing", Colour: "#FF00FF", Level: 50}
	before := s.Copy()
	p, err := alternating(s)
	if err != nil || p.sideOnly == nil || len(p.steps) != 3 || !reflect.DeepEqual(before, s) {
		t.Fatal("invalid alternating sequence", err)
	}
	want := [3][2][3]byte{
		{{255, 0, 0}, {0, 0, 255}},
		{{0, 255, 0}, {}},
		{{}, {0, 255, 0}},
	}
	for i, step := range p.steps {
		o := data.Overlay(s)
		o.Side = protocol.Pixel{}
		for j := 0; j < 20; j++ {
			o.SideSlots[j] = protocol.Pixel{Enabled: true, RGB: want[i][j%2]}
		}
		if step.lights != o {
			t.Fatal("wrong bar colours or unrelated edit", step.label)
		}
	}
	p.hold = 0
	for i := 0; i <= 3; i++ {
		d := &stub{sidesOnly: true, failAt: i}
		err := test(context.Background(), d, 0, s, p)
		if (err != nil) != (i > 0) || len(d.presets) != 2 || d.presets[1] != data.SidePreset(s) || d.sent[len(d.sent)-1] != data.Overlay(s) {
			t.Fatal("failed to restore", i, err)
		}
	}
}

func TestTwentyColours(t *testing.T) {
	s := fixture()
	s.Keys["Space"] = domain.Light{On: true, Colour: "#FF0000", Level: 100, FX: "Static"}
	s.Keys["Backspace"] = domain.Light{On: true, Colour: "#FF0000", Level: 100, FX: "Breathing"}
	s.Sides["Right10"] = s.Keys["Backspace"]
	before := s.Copy()
	p, err := colours(s)
	if err != nil || len(p.steps) != 20 || p.sideOnly == nil || !reflect.DeepEqual(before, s) {
		t.Fatal("invalid plan", err)
	}
	base := data.Overlay(s)
	seen := map[[3]byte]bool{}
	for i, step := range p.steps {
		o := step.lights
		if o.Keys != base.Keys || o.Badge != base.Badge || o.Side.Enabled {
			t.Fatal("unrelated change", i)
		}
		for j, light := range o.SideSlots {
			if light.Enabled != (j < 20) || light.Breathing || (light.RGB == [3]byte{}) != (j > i) {
				t.Fatal(i, j, light)
			}
			if j < i && light != p.steps[i-1].lights.SideSlots[j] {
				t.Fatal("lost colour", i, j)
			}
		}
		seen[o.SideSlots[i].RGB] = true
	}
	if len(seen) != 20 {
		t.Fatal("duplicate colours")
	}
	p.hold, p.finalHold = 0, 0
	for i := 0; i <= 20; i++ {
		d := &stub{sidesOnly: true, failAt: i}
		err := test(context.Background(), d, 0, s, p)
		if (err != nil) != (i > 0) || len(d.presets) != 2 || d.presets[1] != data.SidePreset(s) || d.sent[len(d.sent)-1] != base {
			t.Fatal("restore", i, err)
		}
	}
}

func TestAutoRestore(t *testing.T) {
	s := fixture()
	for _, sequence := range []func(domain.State) []step{patterns, locatePatterns, sweepPatterns} {
		steps := sequence(s)
		for i := 0; i <= len(steps); i++ {
			d := &stub{failAt: i}
			err := test(context.Background(), d, 0, s, plan{steps: steps})
			if (err != nil) != (i > 0) || len(d.presets) != 4 || d.presets[2] != data.Zone(s.Zones[0]) || d.presets[3] != data.SidePreset(s) || d.sent[len(d.sent)-1] != data.Overlay(s) {
				t.Fatal(i, err)
			}
		}
	}
	d := &stub{profile: 1}
	if test(context.Background(), d, 0, s, plan{steps: patterns(s)}) == nil || len(d.presets)+len(d.sent) != 0 {
		t.Fatal("wrong profile")
	}
}
