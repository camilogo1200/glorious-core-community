package platform

import (
	"gmmkctl/hid"
	"gmmkctl/keyboard"
	"testing"
)

func channel(path string, product uint16) hid.Info {
	return hid.Info{Path: path, VendorID: 0x3794, ProductID: product, UsagePage: 0xffff, Usage: 2, FeatureLen: 65}
}

func TestDiscoveryPairing(t *testing.T) {
	c, r := channel("usb", 0xb315), channel("receiver", 0xb316)
	charge := 84
	read := func(path string) *int {
		if path != r.Path {
			t.Fatal("queried non-receiver", path)
		}
		return &charge
	}
	for _, tc := range []struct {
		name, cable, receiver string
		separate, ambiguous   bool
		want                  int
	}{
		{"no serial", "", "", false, true, 1},
		{"explicit split", "", "", true, true, 2},
		{"matched serial", "a", "a", true, false, 1},
		{"different serials", "a", "b", false, false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c.Serial, r.Serial = tc.cable, tc.receiver
			got, ambiguous := Targets([]hid.Info{r, c, c}, tc.separate, read)
			if ambiguous != tc.ambiguous || len(got) != tc.want || got[0].Cable != "usb" {
				t.Fatal(got, ambiguous)
			}
			last := got[len(got)-1]
			if last.Receiver != "receiver" || last.Level != &charge {
				t.Fatal(got)
			}
			if tc.want == 2 && (got[0].Receiver != "" || got[0].Level != nil || last.Cable != "" || last.ID == got[0].ID) {
				t.Fatal(got)
			}
		})
	}
	got, _ := Targets([]hid.Info{r}, false, func(string) *int { return nil })
	if len(got) != 0 {
		t.Fatal("unresponsive receiver", got)
	}
}

func TestDiscoveryDistinctEndpoints(t *testing.T) {
	a, b := channel("one", 0xb315), channel("two", 0xb315)
	bogus := channel("invalid", 0xb315)
	bogus.FeatureLen = 1
	m := hid.Info{Path: "hid#vid_046d&pid_c539&col01#abc&001#guid", Product: "USB Receiver", VendorID: 0x046d, UsagePage: 1, Usage: 2}
	duplicate := m
	duplicate.Path = "hid#vid_046d&pid_c539&col02#abc&002#guid"
	kbMouse := m
	kbMouse.Path, kbMouse.VendorID, kbMouse.ProductID = "kbdmouse", 0x3794, 0xb315
	pad := m
	pad.Path, pad.Product = "pad", "Virtual Touchpad Mouse"
	list, _ := Targets([]hid.Info{a, b, m, duplicate, kbMouse, pad, bogus}, false, nil)
	if len(list) != 3 || list[0].ID == list[1].ID || list[0].Cable == list[1].Cable || list[2].Mouse != "USB Receiver" {
		t.Fatal(list)
	}
	swapped, _ := Targets([]hid.Info{b, a}, false, nil)
	if swapped[0].ID != list[0].ID || swapped[1].ID != list[1].ID {
		t.Fatal("unstable ordering")
	}
	for _, v := range swapped {
		bus := &Device{Target: &v}
		if v.path(keyboard.LinkCable) != v.Cable {
			t.Fatal(v)
		}
		if _, e := bus.Open(keyboard.LinkDongle); e == nil {
			t.Fatal("missing endpoint must not fall back")
		}
	}
}
