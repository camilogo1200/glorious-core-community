package protocol

import (
	"bytes"
	"testing"
)

func TestPerKeyWireFormat(t *testing.T) {
	var o Overlay
	for i, key := range ANSI75() {
		if key.Code == "KeyA" || key.Code == "F2" || key.Code == "F5" || key.Code == "ArrowRight" {
			o.Keys[i] = Pixel{Enabled: true, RGB: [3]byte{0x2a, 0x64, 0xfe}}
		}
	}
	o.Badge = Pixel{Enabled: true, Breathing: true, RGB: [3]byte{0xff, 0, 1}}
	frames := PerKeyFrames(o)
	var rgb, mode []byte
	for i, f := range frames {
		if len(f) != 65 || f[0] != 0 || IsWrite(Opcode(f[1])) {
			t.Fatalf("unexpected page or raw access %d", i)
		}
		if i < 9 {
			if !bytes.Equal(f[1:9], []byte{12, 0, 128, 1, byte(i), 0, 0, byte(114 - i)}) {
				t.Fatalf("colour %d: %x", i, f[:9])
			}
			rgb = append(rgb, f[9:]...)
		} else {
			if !bytes.Equal(f[1:9], []byte{81, byte(i - 9), 0, 0, 0, 0, 0, byte(174 - (i - 9))}) {
				t.Fatalf("mode %d: %x", i, f[:9])
			}
			mode = append(mode, f[9:]...)
		}
	}
	for idx, v := range mode {
		var c []byte
		var m byte
		switch idx {
		case 9, 18, 36, 89:
			m = 1
			c = []byte{42, 100, 254}
		case 158:
			m = 2
			c = []byte{255, 0, 1}
		default:
			c = []byte{0, 0, 0}
		}
		if v != m || !bytes.Equal(rgb[3*idx:3*idx+3], c) {
			t.Fatalf("slot %d", idx)
		}
	}
	wantPrefix(t, PerKeyFrames(Overlay{})[8], "00 0c 00 80 01 08 00 00 6a")
}
func TestBlackSideMaskIsolatedFromKeysAndBadge(t *testing.T) {
	frames := PerKeyFrames(Overlay{Side: Pixel{Enabled: true}})
	for i := 0; i < 9; i++ {
		if !bytes.Equal(frames[i][9:], make([]byte, 56)) {
			t.Fatalf("non-black colour on page %d", i)
		}
	}
	for slot := 0; slot < 168; slot++ {
		var want byte
		if slot >= 128 && slot < 158 {
			want = 1
		}
		if got := frames[9+slot/56][9+slot%56]; got != want {
			t.Fatalf("slot %d mode %d, want %d", slot, got, want)
		}
	}
}

func TestIndividualSideSlots(t *testing.T) {
	var o Overlay
	o.Side = Pixel{Enabled: true, RGB: [3]byte{0, 0, 255}}
	o.Badge = Pixel{Enabled: true, RGB: [3]byte{255, 0, 255}}
	o.Keys[0] = Pixel{Enabled: true, RGB: [3]byte{0, 255, 0}}
	reference := PerKeyFrames(o)
	for i := range o.SideSlots {
		single := o
		single.SideSlots[i] = Pixel{Enabled: true, Breathing: true, RGB: [3]byte{255, 128, 0}}
		got := PerKeyFrames(single)
		slot := 128 + i
		want := reference
		for p := range want {
			want[p] = bytes.Clone(reference[p])
		}
		for ch, v := range single.SideSlots[i].RGB {
			offset := 3*slot + ch
			want[offset/56][9+offset%56] = v
		}
		want[11][9+slot-112] = 2
		for p := range got {
			if !bytes.Equal(got[p], want[p]) {
				t.Fatalf("unexpected change for side slot %d on page %d", slot, p)
			}
		}
	}
}

func TestAllPhysicalKeysUniqueAndIsolated(t *testing.T) {
	seen, used := map[string]bool{}, map[int]bool{}
	for i, key := range ANSI75() {
		if key.Code == "" || seen[key.Code] || used[key.Slot] || key.Slot >= 90 {
			t.Fatal(key)
		}
		seen[key.Code] = true
		used[key.Slot] = true
		var o Overlay
		o.Keys[i] = Pixel{Enabled: true, RGB: [3]byte{255, 127, 33}}
		f := PerKeyFrames(o)
		for n := 0; n < 168; n++ {
			want := byte(0)
			if key.Slot == n {
				want = 1
			}
			if f[9+n/56][9+n%56] != want {
				t.Fatal(i, n)
			}
			for ch, c := range []byte{255, 127, 33} {
				b := n*3 + ch
				if f[b/56][9+b%56] != want*c {
					t.Fatal(i, n, ch)
				}
			}
		}
	}
}
