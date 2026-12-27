package protocol

import (
	"encoding/binary"
	"fmt"
)

// ParseVersion decodes the payload of an OpGetVersion reply, e.g. "KBv104".
func ParseVersion(payload []byte) (string, error) {
	if len(payload) < 2 {
		return "", fmt.Errorf("version reply payload is %d bytes, want at least 2", len(payload))
	}
	return fmt.Sprintf("KBv%x", binary.LittleEndian.Uint16(payload)), nil
}

// Profile is the active onboard profile and layer, both zero-based.
type Profile struct {
	Profile int
	Layer   int
}

// ParseProfile decodes the payload of an OpGetProfile reply.
func ParseProfile(payload []byte) (Profile, error) {
	if len(payload) < 2 {
		return Profile{}, fmt.Errorf("profile reply payload is %d bytes, want at least 2", len(payload))
	}
	return Profile{Profile: int(payload[0]), Layer: int(payload[1])}, nil
}

// Battery is the keyboard's battery reply.
//
// Level and State follow the table in Glorious CORE, which that program only
// applies to an earlier hardware revision. Whether the table is right for the
// 0x3794 revision has not been confirmed, so Raw is kept alongside.
type Battery struct {
	Raw   [2]byte
	Level int    // percent, if the table applies
	State string // discharging, charging, full, error or unknown
}

var batteryStates = []string{"discharging", "charging", "full", "error"}

// ParseBattery decodes the payload of an OpGetBattery reply.
func ParseBattery(payload []byte) (Battery, error) {
	if len(payload) < 2 {
		return Battery{}, fmt.Errorf("battery reply payload is %d bytes, want at least 2", len(payload))
	}
	b := Battery{Raw: [2]byte{payload[0], payload[1]}, Level: int(payload[0]), State: "unknown"}
	if int(payload[1]) < len(batteryStates) {
		b.State = batteryStates[payload[1]]
	}
	return b, nil
}
