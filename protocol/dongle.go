package protocol

import (
	"bytes"
	"errors"
	"fmt"
)

// OpDongleBattery asks the 2.4 GHz dongle itself for the keyboard's battery
// level. The dongle does not pass ordinary read requests on to the keyboard,
// but it answers this one.
const OpDongleBattery Opcode = 0xF7

// ErrNoDongleBattery means the dongle's feature report did not hold a fresh
// battery answer.
var ErrNoDongleBattery = errors.New("the dongle did not answer the battery request")

// DongleBatteryFrame builds the battery request for the dongle. Unlike
// requests to the keyboard it carries no checksum; that is how Glorious CORE
// sends it to the older dongle model.
func DongleBatteryFrame() []byte {
	report := make([]byte, ReportLen)
	report[1] = byte(OpDongleBattery)
	return report
}

// DongleBattery is the dongle's answer to OpDongleBattery.
//
// Level is a provisional percentage. The receiver can retain this byte
// even when there is no longer a radio link to the keyboard.
type DongleBattery struct {
	Level int     // percent
	Raw   [7]byte // reply bytes after the report ID
}

// Linked reports whether the V106 receiver sees a keyboard on 2.4 GHz.
// Its first payload byte is 01 while linked and 00 with the keyboard off.
func (b DongleBattery) Linked() bool { return b.Raw[0] == 1 }

// ParseDongleBattery decodes the feature report read after sending
// DongleBatteryFrame.
//
// The dongle's replies carry no opcode and share one buffer: its version
// reply overwrites only the first two bytes. previous is the feature report
// as it was read just before the battery request (pass nil to skip that
// check); a report that did not change, or whose bytes after the level are
// all zero, is the version reply and not a battery answer.
func ParseDongleBattery(previous, report []byte) (DongleBattery, error) {
	if len(report) < 8 {
		return DongleBattery{}, fmt.Errorf("dongle reply is %d bytes, want at least 8", len(report))
	}
	var b DongleBattery
	copy(b.Raw[:], report[1:8])
	if bytes.Equal(report[3:8], make([]byte, 5)) {
		return b, fmt.Errorf("%w: reply % x is its version", ErrNoDongleBattery, b.Raw[:2])
	}
	if len(previous) >= 3 && bytes.Equal(previous[1:3], report[1:3]) {
		return b, fmt.Errorf("%w: reply % x is unchanged from before the request", ErrNoDongleBattery, b.Raw[:])
	}
	if report[2] > 100 {
		return b, fmt.Errorf("dongle battery level byte is %d, want 0 to 100 (reply % x)", report[2], b.Raw[:])
	}
	b.Level = int(report[2])
	return b, nil
}
