package main

import (
	"strings"
	"testing"

	"gmmkctl/protocol"
)

func TestIdleOnlyPreservesRawFields(t *testing.T) {
	original := protocol.SleepTimers{
		Bluetooth: protocol.LinkTimers{Sleep: 420, DeepSleep: 65535},
		Wireless:  protocol.LinkTimers{Sleep: 420, DeepSleep: 1680},
		USB:       protocol.LinkTimers{Sleep: 0, DeepSleep: 0},
	}
	want := original
	want.Bluetooth.Sleep, want.Wireless.Sleep = 120, 120
	got, err := wirelessTimers(original, "2m", "")
	if err != nil || got != want || restoreTimers(original, got) != " --idle 420s" {
		t.Fatalf("idle edit %+v, %v", got, err)
	}
	original.Bluetooth.Sleep = 600
	if restoreTimers(original, got) != "" {
		t.Fatal("offered a restore command for different initial values")
	}
	for _, invalid := range []string{"30s", "60.1s", "28m", "65535s"} {
		if _, err := wirelessTimers(original, invalid, ""); err == nil {
			t.Errorf("accepted %s with a 28 minute deep setting", invalid)
		}
	}
}

func TestDeepOnlyPreservesIdleAndUSB(t *testing.T) {
	original := protocol.SleepTimers{
		Bluetooth: protocol.LinkTimers{Sleep: 420, DeepSleep: 1680},
		Wireless:  protocol.LinkTimers{Sleep: 600, DeepSleep: 1680},
		USB:       protocol.LinkTimers{Sleep: 300, DeepSleep: 42},
	}
	want := original
	want.Bluetooth.DeepSleep, want.Wireless.DeepSleep = 65535, 65535
	for _, name := range []string{"core", "off"} {
		got, err := wirelessTimers(original, "", name)
		if err != nil || got != want || restoreTimers(got, original) != " --deep core" {
			t.Fatalf("%s: %+v, %v", name, got, err)
		}
	}
	if label := fmtDeep(65535); strings.Contains(label, "off") || !strings.Contains(label, "65535") || !strings.Contains(label, "unverified") {
		t.Fatal(label)
	}
}
