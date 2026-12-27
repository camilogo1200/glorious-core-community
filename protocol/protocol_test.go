package protocol

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

// unhex turns "00 92 a4" into bytes.
func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// wantPrefix checks that report starts with the given bytes and is zero after.
func wantPrefix(t *testing.T, report []byte, prefix string) {
	t.Helper()
	want := make([]byte, ReportLen)
	copy(want, unhex(t, prefix))
	if !bytes.Equal(report, want) {
		t.Errorf("report\n got  % x\n want % x", report, want)
	}
}

func TestGet(t *testing.T) {
	// These are the requests that were sent to a real keyboard and answered.
	cases := map[Opcode]string{
		OpGetVersion: "00 f0 00 00 00 00 00 00 0f",
		OpLEDVersion: "00 ae 00 00 00 00 00 00 51",
		OpGetBattery: "00 83 00 00 00 00 00 00 7c",
		OpGetProfile: "00 85 00 00 00 00 00 00 7a",
		OpGetSleep:   "00 92 00 00 00 00 00 00 6d",
	}
	for op, want := range cases {
		report, err := Get(op)
		if err != nil {
			t.Fatalf("Get(0x%02X): %v", byte(op), err)
		}
		wantPrefix(t, report, want)
	}
}

func TestGetRejectsWrites(t *testing.T) {
	for _, op := range []Opcode{OpKeyLight, OpSideLight, OpSetSleep, 0x02, 0x1C} {
		if _, err := Get(op); err == nil {
			t.Errorf("Get(0x%02X) succeeded, want an error", byte(op))
		}
	}
}

func TestWriteAllowlist(t *testing.T) {
	allowed := map[Opcode]bool{OpKeyLight: true, OpSideLight: true, OpSetSleep: true}
	for op := 0; op < 256; op++ {
		if got := IsWrite(Opcode(op)); got != allowed[Opcode(op)] {
			t.Errorf("IsWrite(0x%02X) = %v", op, got)
		}
	}
}

func TestLightFrame(t *testing.T) {
	// Glorious Mode, speed 50, brightness 100, colour cycling, as stored in
	// the CORE profile: the bytes CORE's own encoder produces.
	glorious := Lighting{Effect: 1, Speed: 50, Brightness: 100, Rainbow: true, R: 255}
	wantPrefix(t, LightFrame(ZoneKeys, glorious), "00 07 01 0a 14 08 ff 00 00 d2")
	wantPrefix(t, LightFrame(ZoneSide, glorious), "00 08 01 0a 14 08 ff 00 00 d1")

	off := Lighting{Effect: EffectOff, Speed: 50}
	wantPrefix(t, LightFrame(ZoneSide, off), "00 08 00 0a 00 09 00 00 00 e4")

	dimOrange := Lighting{Effect: EffectStatic, Speed: 50, Brightness: 30, R: 0xFF, G: 0x88}
	wantPrefix(t, LightFrame(ZoneSide, dimOrange), "00 08 07 0a 06 09 ff 88 00 50")
}

func TestLevels(t *testing.T) {
	cases := []struct {
		percent    int
		brightness byte
		speed      byte
	}{
		{-5, 0, 20}, {0, 0, 20}, {1, 1, 19}, {5, 1, 19}, {6, 2, 18},
		{50, 10, 10}, {99, 20, 0}, {100, 20, 0}, {250, 20, 0},
	}
	for _, c := range cases {
		l := Lighting{Brightness: c.percent, Speed: c.percent}
		if got := l.BrightnessLevel(); got != c.brightness {
			t.Errorf("brightness %d%% = step %d, want %d", c.percent, got, c.brightness)
		}
		if got := l.SpeedLevel(); got != c.speed {
			t.Errorf("speed %d%% = value %d, want %d", c.percent, got, c.speed)
		}
	}
}

func TestEffectNames(t *testing.T) {
	seen := map[string]bool{}
	for i, e := range Effects {
		if int(e.Effect) != i {
			t.Errorf("effect %q has number %d at index %d", e.Name, e.Effect, i)
		}
		if seen[e.Name] {
			t.Errorf("duplicate effect name %q", e.Name)
		}
		seen[e.Name] = true
		if got, ok := EffectByName(strings.ToUpper(e.Name)); !ok || got.Effect != e.Effect {
			t.Errorf("EffectByName(%q) = %v, %v", e.Name, got, ok)
		}
	}
	if _, ok := EffectByName("nope"); ok {
		t.Error("EffectByName accepted an unknown name")
	}
}

// realSleepReply was read from a GMMK 3 PRO HE 75 Wireless (KBv104) over USB.
const realSleepReply = "00 92 a4 01 a4 01 ff ff ff ff 00 00 00 00"

func TestParseSleep(t *testing.T) {
	payload, err := Payload(OpGetSleep, unhex(t, realSleepReply))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseSleep(payload)
	if err != nil {
		t.Fatal(err)
	}
	want := SleepTimers{
		Bluetooth: LinkTimers{Sleep: 420, DeepSleep: DeepSleepMax},
		Wireless:  LinkTimers{Sleep: 420, DeepSleep: DeepSleepMax},
		USB:       LinkTimers{Sleep: 0, DeepSleep: 0},
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if _, err := ParseSleep(payload[:5]); err == nil {
		t.Error("ParseSleep accepted a short payload")
	}
}

func TestSleepFrame(t *testing.T) {
	// What CORE writes for a 7 minute standby timer on every link.
	core := SleepTimers{
		Bluetooth: LinkTimers{Sleep: 420, DeepSleep: DeepSleepMax},
		Wireless:  LinkTimers{Sleep: 420, DeepSleep: DeepSleepMax},
		USB:       LinkTimers{Sleep: 420, DeepSleep: DeepSleepMax},
	}
	wantPrefix(t, SleepFrame(core),
		"00 12 00 00 00 00 00 00 ed a4 01 a4 01 ff ff ff ff a4 01 ff ff")
}

func TestSleepRoundTrip(t *testing.T) {
	in := SleepTimers{
		Bluetooth: LinkTimers{Sleep: 120, DeepSleep: 1800},
		Wireless:  LinkTimers{Sleep: 60, DeepSleep: 900},
		USB:       LinkTimers{Sleep: 300, DeepSleep: DeepSleepMax},
	}
	// The reply payload has the same layout as the write payload.
	out, err := ParseSleep(SleepFrame(in)[9:])
	if err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Errorf("round trip: got %+v, want %+v", out, in)
	}
}

func TestParseStatusReplies(t *testing.T) {
	payload, err := Payload(OpGetVersion, unhex(t, "00 f0 04 01 00 00 00 00 0f"))
	if err != nil {
		t.Fatal(err)
	}
	if v, err := ParseVersion(payload); err != nil || v != "KBv104" {
		t.Errorf("version = %q, %v", v, err)
	}

	payload, _ = Payload(OpGetProfile, unhex(t, "00 85 02 01 00 00 00 00 7a"))
	if p, err := ParseProfile(payload); err != nil || p != (Profile{Profile: 2, Layer: 1}) {
		t.Errorf("profile = %+v, %v", p, err)
	}

	payload, _ = Payload(OpGetBattery, unhex(t, "00 83 01 03 00 00 00 00 7c"))
	b, err := ParseBattery(payload)
	if err != nil {
		t.Fatal(err)
	}
	if b.Raw != [2]byte{1, 3} || b.Level != 1 || b.State != "error" {
		t.Errorf("battery = %+v", b)
	}
}

func TestParseDongleBattery(t *testing.T) {
	// Replies read from the dongle (V106) on 2026-12-21, keyboard on 2.4 GHz.
	version := unhex(t, "00 01 06 64 00 01 01 01 00")
	b, err := ParseDongleBattery(version, unhex(t, "00 01 61 64 00 01 01 01 00"))
	if err != nil || b.Level != 97 || b.Raw != [7]byte{0x01, 0x61, 0x64, 0x00, 0x01, 0x01, 0x01} {
		t.Errorf("battery = %+v, %v", b, err)
	}
	// Before any battery answer the report holds only the version.
	if _, err := ParseDongleBattery(nil, unhex(t, "00 01 06 00 00 00 00 00 00")); !errors.Is(err, ErrNoDongleBattery) {
		t.Errorf("version-only reply: err = %v", err)
	}
	// A report that did not change after the request is the stale version reply.
	if _, err := ParseDongleBattery(version, version); !errors.Is(err, ErrNoDongleBattery) {
		t.Errorf("unchanged reply: err = %v", err)
	}
	if _, err := ParseDongleBattery(version, unhex(t, "00 01 c8 64 00 01 01 01 00")); err == nil {
		t.Error("level 200 accepted")
	}
	if f := DongleBatteryFrame(); len(f) != ReportLen || f[1] != 0xF7 || f[8] != 0 {
		t.Errorf("frame = % x", f[:10])
	}
}

func TestDongleLinkWithRetainedCharge(t *testing.T) {
	// V106 with only the receiver plugged in, then the same keyboard awake.
	for _, tc := range []struct {
		report string
		linked bool
		level  int
	}{
		{"00 00 64 64 01 01 01 01", false, 100},
		{"00 01 58 64 00 01 01 01", true, 88},
	} {
		b, err := ParseDongleBattery(nil, unhex(t, tc.report))
		if err != nil || b.Linked() != tc.linked || b.Level != tc.level {
			t.Fatalf("reply %s: %+v, %v", tc.report, b, err)
		}
	}
}

func TestPayloadMismatch(t *testing.T) {
	// The dongle answers every request with its own version bytes.
	_, err := Payload(OpGetSleep, unhex(t, "00 01 06 00"))
	var mismatch *MismatchError
	if !errors.As(err, &mismatch) || mismatch.Got != 0x01 || mismatch.Want != OpGetSleep {
		t.Errorf("err = %v", err)
	}
}

func TestOpcodeOf(t *testing.T) {
	report := LightFrame(ZoneSide, Lighting{})
	if op, err := OpcodeOf(report); err != nil || op != OpSideLight {
		t.Errorf("OpcodeOf = 0x%02X, %v", byte(op), err)
	}
	if _, err := OpcodeOf(report[:10]); err == nil {
		t.Error("OpcodeOf accepted a short report")
	}
}
