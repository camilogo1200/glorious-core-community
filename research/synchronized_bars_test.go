package research

import (
	"bytes"
	"testing"

	"gmmkctl/protocol"
)

// Compare full reports in memory, without any transport. Every visible side
// position has a static override. Unlit positions are explicitly black.
func TestSynchronizedBars(t *testing.T) {
	var base protocol.Overlay
	base.Keys[0] = protocol.Pixel{Enabled: true, RGB: [3]byte{123, 57, 56}}
	base.Badge = protocol.Pixel{Enabled: true, Breathing: true, RGB: [3]byte{78, 90, 123}}
	for i := 0; i < 20; i++ {
		base.SideSlots[i].Enabled = true
	}
	palette := [][3]byte{{255, 255, 255}, {0, 204, 255}, {173, 85, 255}, {255, 118, 28}}
	prev := protocol.PerKeyFrames(base)
	var totals [12]int
	frames := 0
	for _, color := range palette {
		for step := 1; step <= 20; step++ {
			state := base
			for led := 0; led < 10; led++ {
				if step > led && step <= led+10 {
					state.SideSlots[led].RGB = color
					state.SideSlots[led+10].RGB = color
				}
			}
			current := protocol.PerKeyFrames(state)
			changed := make(map[int]bool)
			for p, report := range current {
				if bytes.Equal(report, prev[p]) {
					continue
				}
				if p != 6 && p != 7 {
					t.Fatalf("unexpected change outside RGB pages 6 and 7 on page %d", p)
				}
				totals[p]++
				for i, value := range report {
					if value != prev[p][i] {
						if i < 9 {
							t.Fatal("header changed")
						}
						changed[(p*56+i-9)/3] = true
					}
				}
			}
			row := (step - 1) % 10
			if len(changed) != 2 || !changed[128+row] || !changed[138+row] {
				t.Fatalf("unexpected slots in step %d: %v", step, changed)
			}
			frames++
			prev = current
		}
	}
	if totals[6] != 24 || totals[7] != 80 {
		t.Fatalf("unexpected page counts: %v", totals)
	}
	t.Logf("%d states, %d full reports, RGB[6] differs %d times, RGB[7] differs %d times. No USB access.",
		frames, frames*12, totals[6], totals[7])
}
