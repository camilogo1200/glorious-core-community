// Package protocol builds and parses the vendor HID feature reports of the
// Glorious GMMK 3 PRO HE keyboards. It does no I/O.
//
// Every report is 65 bytes: a zero report ID followed by a 64-byte command
// that starts with an opcode. Most requests use an 8-byte header (opcode, six
// parameter bytes, checksum) followed by an optional payload. Lighting
// requests are a 9-byte packet (opcode, seven data bytes, checksum). The byte
// layouts follow the encoders in Glorious CORE 2.1.24. A successful HID
// transfer reports transport status only.
package protocol

import "fmt"

// ReportLen is the feature report length including the report ID byte.
const ReportLen = 65

// Opcode identifies a command. A read opcode is the matching write opcode
// with the top bit set.
type Opcode byte

const (
	OpFactoryReset Opcode = 0x02 // restricted to the dedicated USB operation
	OpKeyLight     Opcode = 0x07 // key backlight effect
	OpSideLight    Opcode = 0x08 // side light bars effect
	OpSetSleep     Opcode = 0x12 // sleep and deep-sleep timers
	OpGetBattery   Opcode = 0x83
	OpGetProfile   Opcode = 0x85
	OpGetSleep     Opcode = 0x92
	OpLEDVersion   Opcode = 0xAE // LED controller firmware, CORE 2.1.24
	OpGetVersion   Opcode = 0xF0
)

// IsRead reports whether op only reads state from the keyboard.
func IsRead(op Opcode) bool {
	switch op {
	case OpGetBattery, OpGetProfile, OpGetSleep, OpGetVersion, OpLEDVersion:
		return true
	}
	return false
}

// IsWrite reports whether op can be sent by the single-report Write API.
// Factory reset, calibration, key mapping and firmware commands are
// deliberately absent.
func IsWrite(op Opcode) bool {
	switch op {
	case OpKeyLight, OpSideLight, OpSetSleep:
		return true
	}
	return false
}

// OpcodeOf returns the opcode of a full report.
func OpcodeOf(report []byte) (Opcode, error) {
	if len(report) != ReportLen {
		return 0, fmt.Errorf("report is %d bytes, want %d", len(report), ReportLen)
	}
	if report[0] != 0 {
		return 0, fmt.Errorf("report ID is 0x%02X, want 0x00", report[0])
	}
	return Opcode(report[1]), nil
}

// checksum is 255 minus the low byte of the sum of b.
func checksum(b []byte) byte {
	var sum byte
	for _, v := range b {
		sum += v
	}
	return 255 - sum
}

// newReport returns a zeroed report and its command part (everything after
// the report ID).
func newReport() (report, cmd []byte) {
	report = make([]byte, ReportLen)
	return report, report[1:]
}

// Get builds the request for a read opcode.
func Get(op Opcode) ([]byte, error) {
	if !IsRead(op) {
		return nil, fmt.Errorf("opcode 0x%02X is not a read command", byte(op))
	}
	return emptyCommand(op), nil
}

// FactoryResetFrame matches CORE 2.1.24's GMMK3HE PrepareReset. There is
// no profile parameter. Treat this as erasing the entire keyboard.
func FactoryResetFrame() []byte { return emptyCommand(OpFactoryReset) }

func emptyCommand(op Opcode) []byte {
	report, cmd := newReport()
	cmd[0] = byte(op)
	cmd[7] = checksum(cmd[:7])
	return report
}

// MismatchError means the keyboard's reply answers a different opcode than
// the one requested, usually because another program is talking to the
// keyboard at the same time.
type MismatchError struct {
	Want, Got Opcode
}

func (e *MismatchError) Error() string {
	return fmt.Sprintf("reply is for opcode 0x%02X, want 0x%02X", byte(e.Got), byte(e.Want))
}

// Payload checks that reply answers op and returns the bytes after the opcode.
func Payload(op Opcode, reply []byte) ([]byte, error) {
	if len(reply) < 2 {
		return nil, fmt.Errorf("reply is %d bytes, too short", len(reply))
	}
	if got := Opcode(reply[1]); got != op {
		return nil, &MismatchError{Want: op, Got: got}
	}
	return reply[2:], nil
}
