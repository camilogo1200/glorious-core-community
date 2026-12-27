package hid

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Exercise the actual Windows share modes against a temporary file without
// sending feature reports or opening a user's HID devices.
func TestExclusiveTransaction(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test-channel")
	if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	info := Info{Path: path}
	client, err := Open(info)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := Open(info); err == nil {
		other.Close()
		t.Error("second command handle was admitted")
	}
	if h, err := open(path, 0); err != nil {
		t.Error("metadata query blocked", err)
	} else {
		syscall.CloseHandle(h)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	other, err := Open(info)
	if err != nil {
		t.Fatal("collection not released", err)
	}
	other.Close()
}
