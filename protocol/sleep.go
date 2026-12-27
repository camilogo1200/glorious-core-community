package protocol

import (
	"encoding/binary"
	"fmt"
)

const (
	// SleepNever is CORE's standby-off request. Firmware behavior varies by state.
	SleepNever uint16 = 0
	// DeepSleepMax is CORE's raw deep setting. No timed effect has been
	// confirmed in the archived RF image. See research/SLEEP.md.
	DeepSleepMax uint16 = 0xFFFF
)

// LinkTimers holds CORE's settings for one connection type.
type LinkTimers struct {
	Sleep     uint16 // requested idle timeout in seconds
	DeepSleep uint16 // raw experimental setting
}

// SleepTimers holds the timers of every connection type.
type SleepTimers struct {
	Bluetooth LinkTimers
	Wireless  LinkTimers // 2.4 GHz dongle
	USB       LinkTimers // May be unreported padding on wireless models.
}

// Offsets inside the reply payload and, shifted by the 8-byte header, inside
// the write command.
const (
	offBluetoothSleep = 0
	offWirelessSleep  = 2
	offBluetoothDeep  = 4
	offWirelessDeep   = 6
	offUSBSleep       = 8
	offUSBDeep        = 10
	sleepPayloadLen   = 12
)

// ParseSleep decodes the payload of an OpGetSleep reply.
func ParseSleep(payload []byte) (SleepTimers, error) {
	if len(payload) < sleepPayloadLen {
		return SleepTimers{}, fmt.Errorf("sleep reply payload is %d bytes, want at least %d", len(payload), sleepPayloadLen)
	}
	u16 := func(off int) uint16 { return binary.LittleEndian.Uint16(payload[off:]) }
	return SleepTimers{
		Bluetooth: LinkTimers{Sleep: u16(offBluetoothSleep), DeepSleep: u16(offBluetoothDeep)},
		Wireless:  LinkTimers{Sleep: u16(offWirelessSleep), DeepSleep: u16(offWirelessDeep)},
		USB:       LinkTimers{Sleep: u16(offUSBSleep), DeepSleep: u16(offUSBDeep)},
	}, nil
}

// SleepFrame encodes all six fields. Some firmware handles only the first four.
func SleepFrame(t SleepTimers) []byte {
	report, cmd := newReport()
	cmd[0] = byte(OpSetSleep)
	cmd[7] = checksum(cmd[:7])
	payload := cmd[8:]
	put := func(off int, v uint16) { binary.LittleEndian.PutUint16(payload[off:], v) }
	put(offBluetoothSleep, t.Bluetooth.Sleep)
	put(offWirelessSleep, t.Wireless.Sleep)
	put(offBluetoothDeep, t.Bluetooth.DeepSleep)
	put(offWirelessDeep, t.Wireless.DeepSleep)
	put(offUSBSleep, t.USB.Sleep)
	put(offUSBDeep, t.USB.DeepSleep)
	return report
}
