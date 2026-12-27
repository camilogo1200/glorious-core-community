package keyboard

import (
	"gmmkctl/hid"
	"gmmkctl/protocol"
	"testing"
)

func TestOverlayGates(t *testing.T) {
	k := Keyboard{Info: hid.Info{ProductID: 0xb315, VendorID: vendorID, FeatureLen: 65}, Link: LinkDongle, DryRun: true}
	if k.SetOverlay(protocol.Overlay{}) == nil {
		t.Fatal("receiver accepted")
	}
	k.Link = LinkCable
	count := 0
	k.Trace = func(dir string, f []byte) {
		count++
		if dir != "skip" {
			t.Fatal("dry run wrote")
		}
	}
	if err := k.SetOverlay(protocol.Overlay{}); err != nil || count != 12 {
		t.Fatal(err, count)
	}
	for _, f := range protocol.PerKeyFrames(protocol.Overlay{}) {
		if k.Write(f) == nil {
			t.Fatal("raw matrix report accepted")
		}
	}
}
