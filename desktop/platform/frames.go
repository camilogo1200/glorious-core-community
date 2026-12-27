package platform

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

type Frame struct {
	At                                  int64
	Link, Direction, Bytes, Description string
}
type Activity struct {
	mu      sync.Mutex
	enabled bool
	rows    []Frame
}

func (a *Activity) Enable(enabled bool) { a.mu.Lock(); defer a.mu.Unlock(); a.enabled = enabled }
func (a *Activity) Clear()              { a.mu.Lock(); defer a.mu.Unlock(); a.rows = nil }
func (a *Activity) Frames() []Frame     { a.mu.Lock(); defer a.mu.Unlock(); return slices.Clone(a.rows) }
func (a *Activity) Trace(link string) func(string, []byte) {
	var last string
	var expected byte
	return func(dir string, frame []byte) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(frame) < 2 {
			return
		}
		if dir != "recv" {
			expected = frame[1]
			last = map[byte]string{0x02: "Factory reset request", 0x07: "Key lighting", 0x08: "Side lights", 0x12: "Write sleep timers", 0x83: "Battery", 0x85: "Active profile", 0x92: "Read sleep timers", 0xae: "LED firmware", 0xf0: "Firmware", 0xf7: "Receiver battery", 0x0c: "Per-key colours", 0x51: "Per-key modes"}[frame[1]]
			if last == "" {
				last = fmt.Sprintf("Report %02X", frame[1])
			}
		}
		if !a.enabled {
			return
		}
		description := last
		// Cable responses echo the opcode. Receiver responses have a different layout.
		if dir == "recv" && (link == "USB" || link == "cable") && expected != 0 && frame[1] != expected {
			description = fmt.Sprintf("Unexpected reply %02X (expected %02X)", frame[1], expected)
		}
		f := Frame{At: time.Now().UnixMilli(), Link: link, Direction: dir, Bytes: strings.ToUpper(fmt.Sprintf("% x", frame)), Description: description}
		if len(a.rows) == 200 {
			a.rows = a.rows[:199]
		}
		a.rows = append(a.rows, Frame{})
		copy(a.rows[1:], a.rows)
		a.rows[0] = f
	}
}
