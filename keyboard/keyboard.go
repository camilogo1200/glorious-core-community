// Package keyboard talks to a Glorious GMMK 3 PRO HE through its vendor HID
// collection: one request at a time, with reply checking and retries.
package keyboard

import (
	"errors"
	"fmt"
	"time"

	"gmmkctl/hid"
	"gmmkctl/protocol"
)

// Link is how the computer reaches the keyboard.
type Link string

const (
	LinkCable  Link = "cable"
	LinkDongle Link = "dongle"
)

// vendorID and products identify the GMMK 3 PRO HE 75 Wireless (hardware
// revision with USB vendor 0x3794). Bluetooth uses a different framing and is
// not supported.
const vendorID = 0x3794

var products = map[uint16]Link{
	0xB315: LinkCable,
	0xB316: LinkDongle,
}

// The command channel is the vendor collection with 65-byte feature reports.
const (
	commandUsagePage = 0xFFFF
	commandUsage     = 0x02
)

// Candidate is a command channel that was found.
type Candidate struct {
	Link Link
	Info hid.Info
}

// Find lists the command channels of every connected keyboard or dongle,
// cable first.
func Find() ([]Candidate, error) {
	all, err := hid.Enumerate()
	if err != nil {
		return nil, err
	}
	return Candidates(all), nil
}

// Candidates filters a single HID inventory using the same checks as Find.
func Candidates(all []hid.Info) []Candidate {
	var cable, dongle []Candidate
	for _, info := range all {
		link, known := products[info.ProductID]
		if !known || info.VendorID != vendorID {
			continue
		}
		if info.UsagePage != commandUsagePage || info.Usage != commandUsage || info.FeatureLen != protocol.ReportLen {
			continue
		}
		c := Candidate{Link: link, Info: info}
		if link == LinkCable {
			cable = append(cable, c)
		} else {
			dongle = append(dongle, c)
		}
	}
	return append(cable, dongle...)
}

// ErrNotFound means no supported keyboard is connected.
var ErrNotFound = errors.New("no GMMK 3 PRO HE found (looked for USB 3794:B315 on a cable and 3794:B316 as a dongle)")

// ErrCoreRunning is a recoverable pause, not a disconnection.
var ErrCoreRunning = errors.New("Glorious CORE is running. Quit it from the Windows system tray to resume keyboard access.")

// Keyboard is an open connection.
type Keyboard struct {
	Link Link
	Info hid.Info

	// DryRun makes Write log the frame and send nothing. Reads still happen.
	DryRun bool
	// Trace, if set, receives every frame: dir is "send", "recv" or "skip".
	Trace func(dir string, frame []byte)

	dev    hid.Device
	settle time.Duration
}

// Open connects to the keyboard. An empty prefer picks the cable when present.
func Open(prefer Link) (*Keyboard, error) {
	return OpenPath(prefer, "")
}

// OpenPath rechecks the supported command channel on every open. A nonempty
// path must match exactly, even when another keyboard is the only one left.
func OpenPath(prefer Link, path string) (*Keyboard, error) {
	if err := CheckAccess(); err != nil {
		return nil, err
	}
	all, err := hid.EnumeratePath(path)
	if err != nil {
		return nil, err
	}
	return openCandidate(Candidates(all), prefer, path, hid.Open)
}

func openCandidate(candidates []Candidate, prefer Link, path string, open func(hid.Info) (hid.Device, error)) (*Keyboard, error) {
	for _, c := range candidates {
		if prefer != "" && c.Link != prefer || path != "" && c.Info.Path != path {
			continue
		}
		dev, err := open(c.Info)
		if err != nil {
			return nil, err
		}
		return &Keyboard{Link: c.Link, Info: c.Info, dev: dev, settle: 300 * time.Millisecond}, nil
	}
	if prefer != "" {
		return nil, fmt.Errorf("no GMMK 3 PRO HE reachable by %s", prefer)
	}
	return nil, ErrNotFound
}

// Close releases the connection.
func (k *Keyboard) Close() error { return k.dev.Close() }

func (k *Keyboard) trace(dir string, frame []byte) {
	if k.Trace != nil {
		k.Trace(dir, frame)
	}
}

const readAttempts = 3

// read sends a read request and returns the reply payload. Another program
// polling the keyboard can make a reply answer its request instead of ours,
// so a mismatched reply is retried.
func (k *Keyboard) read(op protocol.Opcode) ([]byte, error) {
	request, err := protocol.Get(op)
	if err != nil {
		return nil, err
	}
	var lastErr error
	for attempt := 1; attempt <= readAttempts; attempt++ {
		if attempt > 1 {
			time.Sleep(700 * time.Millisecond)
		}
		k.trace("send", request)
		if err := k.dev.SetFeature(request); err != nil {
			return nil, err
		}
		time.Sleep(k.settle)
		reply := make([]byte, protocol.ReportLen)
		if err := k.dev.GetFeature(reply); err != nil {
			return nil, err
		}
		k.trace("recv", reply)
		payload, err := protocol.Payload(op, reply)
		if err == nil {
			return payload, nil
		}
		lastErr = err
	}
	if k.Link == LinkDongle {
		return nil, fmt.Errorf("%w: the 2.4 GHz dongle answers read requests with its own version instead of the keyboard's reply, even with the keyboard linked and awake; plug in the cable to read settings", lastErr)
	}
	return nil, fmt.Errorf("%w: another program may be talking to the keyboard (is Glorious CORE running?)", lastErr)
}

// Write sends a report built by the protocol package. Only lighting and sleep
// reports are accepted.
func (k *Keyboard) Write(report []byte) error {
	op, err := protocol.OpcodeOf(report)
	if err != nil {
		return err
	}
	if !protocol.IsWrite(op) {
		return fmt.Errorf("refusing to send opcode 0x%02X: not on the write allowlist", byte(op))
	}
	if k.DryRun {
		k.trace("skip", report)
		return nil
	}
	k.trace("send", report)
	if err := k.dev.SetFeature(report); err != nil {
		return err
	}
	wait := k.settle
	// The HE handler in CORE waits 550 ms after each preset report,
	// including the second report of a keys + side lights pair.
	if (op == protocol.OpKeyLight || op == protocol.OpSideLight) && wait < 550*time.Millisecond {
		wait = 550 * time.Millisecond
	}
	time.Sleep(wait)
	return nil
}

// Status is everything that can be read from the keyboard.
type Status struct {
	Link     Link
	Product  string
	USBID    string
	Firmware string
	Profile  protocol.Profile
	Battery  protocol.Battery
	Sleep    protocol.SleepTimers
	// DongleBattery is set instead of Firmware, Profile, Battery and Sleep
	// when the link is the 2.4 GHz dongle, which answers nothing else.
	DongleBattery *protocol.DongleBattery `json:",omitempty"`
}

// Status reads firmware version, active profile, battery and sleep timers.
// Over the 2.4 GHz dongle only the battery level can be read.
func (k *Keyboard) Status() (Status, error) {
	s := Status{
		Link:    k.Link,
		Product: k.Info.Product,
		USBID:   fmt.Sprintf("%04X:%04X", k.Info.VendorID, k.Info.ProductID),
	}
	if k.Link == LinkDongle {
		b, err := k.DongleBattery()
		if err != nil {
			return s, fmt.Errorf("battery: %w", err)
		}
		s.DongleBattery = &b
		return s, nil
	}
	payload, err := k.read(protocol.OpGetVersion)
	if err != nil {
		return s, fmt.Errorf("firmware version: %w", err)
	}
	if s.Firmware, err = protocol.ParseVersion(payload); err != nil {
		return s, err
	}
	if payload, err = k.read(protocol.OpGetProfile); err != nil {
		return s, fmt.Errorf("active profile: %w", err)
	}
	if s.Profile, err = protocol.ParseProfile(payload); err != nil {
		return s, err
	}
	if s.Battery, err = k.Battery(); err != nil {
		return s, fmt.Errorf("battery: %w", err)
	}
	if s.Sleep, err = k.Sleep(); err != nil {
		return s, err
	}
	return s, nil
}

// Battery reads the keyboard's own battery reply. It only works on the cable.
func (k *Keyboard) Battery() (protocol.Battery, error) {
	payload, err := k.read(protocol.OpGetBattery)
	if err != nil {
		return protocol.Battery{}, err
	}
	return protocol.ParseBattery(payload)
}

// DongleBattery asks the 2.4 GHz dongle for the keyboard's battery level.
// The dongle's replies carry no opcode, so its version is requested first:
// a battery answer is then recognised by the reply having changed.
func (k *Keyboard) DongleBattery() (protocol.DongleBattery, error) {
	if k.Link != LinkDongle {
		return protocol.DongleBattery{}, errors.New("the battery request for the dongle needs the 2.4 GHz dongle (--via dongle)")
	}
	version, err := protocol.Get(protocol.OpGetVersion)
	if err != nil {
		return protocol.DongleBattery{}, err
	}
	before, err := k.exchange(version)
	if err != nil {
		return protocol.DongleBattery{}, err
	}
	after, err := k.exchange(protocol.DongleBatteryFrame())
	if err != nil {
		return protocol.DongleBattery{}, err
	}
	return protocol.ParseDongleBattery(before, after)
}

// exchange sends one read request and returns the raw feature report, without
// checking which request it answers.
func (k *Keyboard) exchange(request []byte) ([]byte, error) {
	k.trace("send", request)
	if err := k.dev.SetFeature(request); err != nil {
		return nil, err
	}
	time.Sleep(k.settle)
	reply := make([]byte, protocol.ReportLen)
	if err := k.dev.GetFeature(reply); err != nil {
		return nil, err
	}
	k.trace("recv", reply)
	return reply, nil
}

// Sleep reads the sleep timers.
func (k *Keyboard) Sleep() (protocol.SleepTimers, error) {
	payload, err := k.read(protocol.OpGetSleep)
	if err != nil {
		return protocol.SleepTimers{}, fmt.Errorf("sleep timers: %w", err)
	}
	return protocol.ParseSleep(payload)
}

// SetLight applies a lighting effect to one zone.
func (k *Keyboard) SetLight(zone protocol.Zone, l protocol.Lighting) error {
	return k.Write(protocol.LightFrame(zone, l))
}

// SetSleep writes all sleep timers.
func (k *Keyboard) SetSleep(t protocol.SleepTimers) error {
	return k.Write(protocol.SleepFrame(t))
}

// ReceiverVersion reads the receiver's own version. Its response has no opcode.
func (k *Keyboard) ReceiverVersion() (string, error) {
	if k.Link != LinkDongle {
		return "", errors.New("receiver required")
	}
	request, err := protocol.Get(protocol.OpGetVersion)
	if err != nil {
		return "", err
	}
	reply, err := k.exchange(request)
	if err != nil {
		return "", err
	}
	if reply[1] == 0 && reply[2] == 0 {
		return "", errors.New("empty receiver version")
	}
	return fmt.Sprintf("V%x", uint16(reply[1])<<8|uint16(reply[2])), nil
}
