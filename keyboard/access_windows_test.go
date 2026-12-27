package keyboard

import (
	"errors"
	"os"
	"testing"
)

func TestCoreNames(t *testing.T) {
	for name, want := range map[string]bool{
		"Glorious Core.exe": true, "GLORIOUS CORE.EXE": true, "GloriousCore.exe": true,
		"GloriousCoreCommunity.exe": false, "Glorious Core Community.exe": false, "Core.exe": false,
	} {
		if isCoreProcess(name) != want {
			t.Errorf("misclassified %q", name)
		}
	}
}

func TestInstalledCoreRunning(t *testing.T) {
	if os.Getenv("COMMUNITY_TEST_RUNNING_CORE") != "1" {
		t.Skip("requires official Glorious CORE already running")
	}
	// A nonexistent path ensures that even a failed guard cannot select a device.
	if _, err := OpenPath(LinkCable, "nonexistent-test-path"); !errors.Is(err, ErrCoreRunning) {
		t.Fatal("expected the official process to pause access", err)
	}
}
