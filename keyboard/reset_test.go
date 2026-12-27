package keyboard

import (
	"bytes"
	"errors"
	"gmmkctl/hid"
	"gmmkctl/protocol"
	"testing"
)

type resetRecorder struct {
	frames [][]byte
	err    error
}

func (r *resetRecorder) SetFeature(frame []byte) error {
	r.frames = append(r.frames, bytes.Clone(frame))
	return r.err
}
func (*resetRecorder) GetFeature([]byte) error { panic("unexpected read") }
func (*resetRecorder) Close() error            { return nil }

func TestResetReportAndGates(t *testing.T) {
	device := &resetRecorder{}
	info := hid.Info{VendorID: 0x3794, ProductID: 0xb315, UsagePage: 0xffff, Usage: 2, FeatureLen: 65}
	k := Keyboard{Info: info, Link: LinkCable, dev: device}
	want := [65]byte{1: 0x02, 8: 0xfd}
	if k.Write(want[:]) == nil || protocol.IsWrite(0x02) || protocol.IsRead(0x02) {
		t.Fatal("reset allowed by generic report API")
	}
	for _, change := range []func(*Keyboard){
		func(k *Keyboard) { k.Link = LinkDongle },
		func(k *Keyboard) { k.DryRun = true },
		func(k *Keyboard) { k.Info.VendorID++ },
		func(k *Keyboard) { k.Info.ProductID = 0xb316 },
		func(k *Keyboard) { k.Info.UsagePage-- },
		func(k *Keyboard) { k.Info.Usage-- },
		func(k *Keyboard) { k.Info.FeatureLen-- },
	} {
		bad := k
		change(&bad)
		if bad.FactoryReset() == nil || len(device.frames) != 0 {
			t.Fatal("invalid reset allowed")
		}
	}
	if err := k.FactoryReset(); err != nil || len(device.frames) != 1 || !bytes.Equal(device.frames[0], want[:]) {
		t.Fatal(err, device.frames)
	}
	device.err = errors.New("interrupted")
	if err := k.FactoryReset(); !errors.Is(err, device.err) || len(device.frames) != 2 {
		t.Fatal("hid error lost or write retried", err, len(device.frames))
	}
}
