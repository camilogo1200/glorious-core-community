package keyboard

import (
	"gmmkctl/hid"
	"gmmkctl/protocol"
	"testing"
	"time"
)

type capsReader struct {
	resetRecorder
	version byte
	profile byte
}

func (r *capsReader) GetFeature(reply []byte) error {
	reply[1] = r.frames[len(r.frames)-1][1]
	switch protocol.Opcode(reply[1]) {
	case protocol.OpGetVersion:
		reply[2], reply[3] = r.version, 1
	case protocol.OpGetProfile:
		reply[2] = r.profile
	}
	return nil
}

func TestCapsProfile(t *testing.T) {
	reader := &capsReader{version: 4, profile: 2}
	info := hid.Info{VendorID: vendorID, ProductID: 0xb315, Version: 0x0104, FeatureLen: 65, UsagePage: 0xffff, Usage: 2}
	k := Keyboard{Link: LinkCable, Info: info, dev: reader, settle: 300 * time.Millisecond}
	p, err := k.CapsProfile()
	if err != nil || p.Profile != 2 || len(reader.frames) != 2 || reader.frames[0][1] != 0xf0 ||
		reader.frames[1][1] != 0x85 || k.settle != 300*time.Millisecond {
		t.Fatal("profile check or normal pacing changed", p, err, reader.frames, k.settle)
	}
	reader.profile = 3
	if _, err := k.CapsProfile(); err == nil {
		t.Fatal("invalid profile accepted")
	}
	reader.version = 3
	if _, err := k.CapsProfile(); err == nil {
		t.Fatal("wrong firmware accepted")
	}
	reader.frames = nil
	k.Info.Version--
	if _, err := k.CapsProfile(); err == nil || len(reader.frames) != 0 {
		t.Fatal("unverified revision queried")
	}
	k.Info, k.Link = info, LinkDongle
	if _, err := k.CapsProfile(); err == nil || len(reader.frames) != 0 {
		t.Fatal("receiver queried")
	}
}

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
