package keyboard

import (
	"gmmkctl/hid"
	"testing"
)

func TestPinnedKeyboard(t *testing.T) {
	first := Candidate{Link: LinkCable, Info: hid.Info{Path: "a"}}
	second := Candidate{Link: LinkCable, Info: hid.Info{Path: "b"}}
	received := ""
	open := func(info hid.Info) (hid.Device, error) { received = info.Path; return nil, nil }
	kb, err := openCandidate([]Candidate{first, second}, LinkCable, "b", open)
	if err != nil || received != "b" || kb.Info.Path != "b" {
		t.Fatal(kb, err, received)
	}
	received = ""
	if _, err = openCandidate([]Candidate{first}, LinkCable, "b", open); err == nil || received != "" {
		t.Fatal("opened a different keyboard", received)
	}
	if _, err = openCandidate([]Candidate{second}, LinkDongle, "b", open); err == nil || received != "" {
		t.Fatal("opened the wrong transport", received)
	}
}
