package data

import (
	"crypto/sha256"
	"fmt"
	"hash"
	"testing"

	"gmmkctl/desktop/features/lighting/domain"
	"gmmkctl/protocol"
)

// Fingerprints of the USB sequences. Include every byte,
// including report IDs, empty slots, unused pages, and the order of writes.
type reportCapture struct {
	hash.Hash
	count int
}

func (c *reportCapture) add(f []byte) { c.Write(f); c.count++ }
func (c *reportCapture) SetLight(z protocol.Zone, l protocol.Lighting) error {
	c.add(protocol.LightFrame(z, l))
	return nil
}
func (c *reportCapture) SetOverlay(o protocol.Overlay) error {
	for _, f := range protocol.PerKeyFrames(o) {
		c.add(f)
	}
	return nil
}
func (c *reportCapture) check(t *testing.T, count int, want string) {
	t.Helper()
	if got := fmt.Sprintf("%x", c.Sum(nil)); c.count != count || got != want {
		t.Errorf("got %d reports, digest %s", c.count, got)
	}
}
func TestHardwareCompatibility(t *testing.T) {
	base := domain.Default()
	base.Zones[2] = domain.Light{On: true, Colour: "#FF00FF", Level: 80, FX: "Breathing", Speed: 45}
	previous := base
	capture := &reportCapture{Hash: sha256.New()}
	send := func(next domain.State) {
		t.Helper()
		if err := sendLighting(capture, next, domain.Between(previous, next)); err != nil {
			t.Fatal(err)
		}
		previous = next
	}
	// Exercise the new editor commands against the pre-refactor sequence.
	edit := func(st domain.State, cmd domain.Command) domain.State {
		t.Helper()
		result, err := st.Apply(cmd, Codes())
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	v := edit(base, domain.Command{Action: domain.Colour, Code: "KeyV", Text: "#FF00FF"})
	both := edit(v, domain.Command{Action: domain.Colour, Code: "Minus", Text: "#FF0000"})
	send(both)
	one := edit(both, domain.Command{Action: domain.Enable, Code: "KeyV", Enabled: false})
	send(one)
	all := edit(one, domain.Command{Action: domain.Effect, Text: "Breathing"})
	send(all)
	send(edit(all, domain.Command{Action: domain.Effect, Text: "Glorious"}))
	capture.check(t, 50, "846671a7b38de15131778dfda4e790394964ceb67e00d3cde13a49c31b36b241")
	capture = &reportCapture{Hash: sha256.New()}
	for _, code := range Codes() {
		for _, colour := range domain.Palette {
			for _, level := range domain.Levels {
				send((domain.Trial{Code: code, Colour: colour, Level: level}).State(base))
			}
		}
	}
	capture.check(t, 46080, "2e21d5c74b526e10f3cb07e44e6854e11eb0b1269b2ed96f9da58da73e499259")
	capture = &reportCapture{Hash: sha256.New()}
	for _, fx := range []string{"Static", "Breathing", "Wave", "Spiral", "Ripple", "Rainbow", "Glorious"} {
		for level := 0; level <= 100; level++ {
			next := domain.Default()
			for i := 0; i < 2; i++ {
				next.Zones[i] = domain.Light{On: true, Colour: "#0A84FF", Level: level, Speed: 100 - level, FX: fx, Cycle: i == 1}
			}
			send(next)
		}
	}
	// 0.1.5 masks the 30 side slots at 0% and releases them at 1%.
	// Each effect now adds 12 release pages to the original 1,498 reports.
	capture.check(t, 1582, "132a9477ccebe97dab76fc696cfe78ea3dba2bf3367ecf04e30add38b7456920")
}
