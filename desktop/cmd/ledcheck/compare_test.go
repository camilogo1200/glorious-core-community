package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"gmmkctl/protocol"
)

func TestCompare(t *testing.T) {
	var lines strings.Builder
	lines.WriteString("GMMK 3 PRO HE SendReportToDevice 7 00 85\n")
	var overlay protocol.Overlay
	for i, key := range protocol.ANSI75() {
		if key.Code == "KeyA" {
			overlay.Keys[i] = protocol.Pixel{Enabled: true, RGB: [3]byte{255, 0, 0}}
		}
	}
	frames := protocol.PerKeyFrames(overlay)
	sequence := append([][]byte{protocol.LightFrame(protocol.ZoneKeys, bluePreset()), protocol.LightFrame(protocol.ZoneSide, bluePreset())}, frames[:]...)
	for _, f := range sequence {
		fmt.Fprintf(&lines, "GMMK 3 PRO HE SendReportToDevice 7 % x\n", f)
	}
	raw := lines.String()
	want, err := expectedLighting(0, "both")
	if err != nil {
		t.Fatal(err)
	}
	if err := compareReports(strings.NewReader(raw), want); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{"", strings.Replace(raw, "ff cb", "ff ca", 1), strings.Replace(raw, "00 08", "00 07", 1), raw + raw, raw[:len(raw)-5]} {
		if err := compareReports(strings.NewReader(input), want); err == nil {
			t.Fatal("accepted incomplete or mismatched sequence")
		}
	}
}

// Captured at the CORE HE handler's call to its native HID library.
// Relative times replace wall-clock timestamps. No device IDs are retained.
func TestCOREBluePreset(t *testing.T) {
	checkCapture(t, "core-blue", "preset")
}

func checkCapture(t *testing.T, name, part string) {
	t.Helper()
	f, err := os.Open("testdata/" + name + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	want, err := expectedLighting(0, part)
	if err != nil {
		t.Fatal(err)
	}
	if err = compareReports(f, want); err != nil {
		t.Fatal(err)
	}
}
