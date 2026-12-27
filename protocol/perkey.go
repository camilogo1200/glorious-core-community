package protocol

// The GMMK 3 PRO HE 75 Wireless ANSI uses a sparse hardware matrix. The
// public indices below follow the 80 caps on the 3D model, in reading order.
const KeyCount = 80
const SideSlotCount = 30 // CORE table entries, not a physical LED count
const matrixSize = 168
const pageSize = 56

type KeyAddress struct {
	Code string
	Slot int
}

func ANSI75() [KeyCount]KeyAddress {
	return [KeyCount]KeyAddress{
		{"Escape", 0}, {"F1", 12}, {"F2", 18}, {"F3", 24}, {"F4", 30}, {"F5", 36}, {"F6", 42}, {"F7", 48}, {"F8", 54}, {"F9", 60}, {"F10", 66}, {"F11", 72}, {"F12", 78},
		{"Backquote", 1}, {"Digit1", 7}, {"Digit2", 13}, {"Digit3", 19}, {"Digit4", 25}, {"Digit5", 31}, {"Digit6", 37}, {"Digit7", 43}, {"Digit8", 49}, {"Digit9", 55}, {"Digit0", 61}, {"Minus", 67}, {"Equal", 73}, {"Backspace", 79}, {"Delete", 85},
		{"Tab", 2}, {"KeyQ", 8}, {"KeyW", 14}, {"KeyE", 20}, {"KeyR", 26}, {"KeyT", 32}, {"KeyY", 38}, {"KeyU", 44}, {"KeyI", 50}, {"KeyO", 56}, {"KeyP", 62}, {"BracketLeft", 68}, {"BracketRight", 74}, {"Backslash", 80}, {"PageUp", 86},
		{"CapsLock", 3}, {"KeyA", 9}, {"KeyS", 15}, {"KeyD", 21}, {"KeyF", 27}, {"KeyG", 33}, {"KeyH", 39}, {"KeyJ", 45}, {"KeyK", 51}, {"KeyL", 57}, {"Semicolon", 63}, {"Quote", 69}, {"Enter", 81}, {"PageDown", 87},
		{"ShiftLeft", 4}, {"KeyZ", 16}, {"KeyX", 22}, {"KeyC", 28}, {"KeyV", 34}, {"KeyB", 40}, {"KeyN", 46}, {"KeyM", 52}, {"Comma", 58}, {"Period", 64}, {"Slash", 70}, {"ShiftRight", 76}, {"ArrowUp", 82}, {"End", 88},
		{"ControlLeft", 5}, {"MetaLeft", 17}, {"AltLeft", 23}, {"Space", 35}, {"AltRight", 47}, {"Fn", 53}, {"ArrowLeft", 77}, {"ArrowDown", 83}, {"ArrowRight", 89},
	}
}

// A disabled override inherits the preset. An enabled black override is off.
type Pixel struct {
	Enabled, Breathing bool
	RGB                [3]byte
}
type Overlay struct {
	Keys        [KeyCount]Pixel
	Side, Badge Pixel
	// Enabled entries take precedence over the shared side colour.
	SideSlots [SideSlotCount]Pixel
}

// PerKeyFrames mirrors CORE 2.1.24's Magneton encoder. RGB triples can
// straddle pages. The checksum covers the header before adding the payload.
func PerKeyFrames(o Overlay) [12][]byte {
	var colors [matrixSize * 3]byte
	var modes [matrixSize]byte
	set := func(i int, p Pixel) {
		if !p.Enabled {
			return
		}
		copy(colors[3*i:], p.RGB[:])
		modes[i] = 1
		if p.Breathing {
			modes[i] = 2
		}
	}
	for i, a := range ANSI75() {
		set(a.Slot, o.Keys[i])
	}
	for i, p := range o.SideSlots {
		if !p.Enabled {
			p = o.Side
		}
		set(128+i, p)
	}
	set(158, o.Badge)
	var frames [12][]byte
	for i := range frames {
		f, c := newReport()
		if i < 9 {
			c[0], c[2], c[3], c[4] = 0x0c, 0x80, 1, byte(i)
			copy(c[8:], colors[i*pageSize:(i+1)*pageSize])
		} else {
			c[0], c[1] = 0x51, byte(i-9)
			copy(c[8:], modes[(i-9)*pageSize:(i-8)*pageSize])
		}
		c[7] = checksum(c[:7])
		frames[i] = f
	}
	return frames
}
