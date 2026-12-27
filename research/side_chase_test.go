package research

import (
	"bytes"
	"testing"

	"gmmkctl/protocol"
)

// This is an offline comparison. It assumes RGB values can be retained while
// an LED inherits the zone effect. The keyboard has not confirmed that it
// retains those values or accepts a mode page outside a full transfer.
func TestSideChaseWithRetainedRGB(t *testing.T) {
	const count = 20
	var base protocol.Overlay
	base.Keys[0] = protocol.Pixel{Enabled: true, RGB: [3]byte{12, 34, 56}}
	base.Badge = protocol.Pixel{Enabled: true, Breathing: true, RGB: [3]byte{78, 90, 123}}
	white := protocol.Pixel{Enabled: true, RGB: [3]byte{255, 255, 255}}

	// Use the normal encoder to obtain a hypothetical resident RGB table.
	// No device is opened and no reports are sent.
	resident := base
	for i := 0; i < count; i++ {
		resident.SideSlots[i] = white
	}
	table := protocol.PerKeyFrames(resident)
	frame := func(at int) [12][]byte {
		step := base
		step.SideSlots[at] = white
		return protocol.PerKeyFrames(step)
	}
	previous := frame(count - 1)
	for i := 0; i < count; i++ {
		current := frame(i)
		changed := 0
		for page := 9; page < 12; page++ {
			for j, mode := range current[page][9:] {
				if previous[page][9+j] != mode {
					changed++
					if page != 11 {
						t.Fatalf("step %d changes mode page %d", i, page-9)
					}
				}
				if mode == 0 {
					continue // inherit the base effect regardless of stored RGB
				}
				slot := 56*(page-9) + j
				for channel := 0; channel < 3; channel++ {
					offset := 3*slot + channel
					if table[offset/56][9+offset%56] != current[offset/56][9+offset%56] {
						t.Fatalf("step %d changes visible RGB at slot %d", i, slot)
					}
				}
			}
		}
		if changed != 2 {
			t.Fatalf("step %d changes %d modes, expected two", i, changed)
		}
		var expected [20]byte
		expected[i] = 1
		if !bytes.Equal(current[11][9+16:9+36], expected[:]) {
			t.Fatalf("step %d does not select only slot %d", i, 128+i)
		}
		previous = current
	}
	t.Log("All 20 transitions, including both handoffs, change two mode bytes in the same page when RGB is retained.")
}
