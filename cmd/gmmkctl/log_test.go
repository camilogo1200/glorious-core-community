package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLogRow(t *testing.T) {
	got := logRow("2026-12-21T15:00:00-05:00", "dongle", "97", []byte{0x01, 0x61, 0x64, 0, 1, 1, 1}, nil)
	want := []string{"2026-12-21T15:00:00-05:00", "dongle", "97", "01 61 64 00 01 01 01", ""}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("row = %q", got)
	}
	// Nothing read: the raw column stays empty rather than showing zeros.
	got = logRow("t", "dongle", "", make([]byte, 7), errors.New("no answer, sorry"))
	if got[3] != "" || got[4] != "no answer, sorry" {
		t.Errorf("failed row = %q", got)
	}
}

func TestAppendRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "battery.csv")
	for _, level := range []string{"97", "96"} {
		if err := appendRows(path, [][]string{{"t", "dongle", level, "01 61", "a, b"}}); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "time,link,level,raw,error\nt,dongle,97,01 61,\"a, b\"\nt,dongle,96,01 61,\"a, b\"\n"
	if string(data) != want {
		t.Errorf("file = %q", data)
	}
}
