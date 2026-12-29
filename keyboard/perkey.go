package keyboard

import (
	"fmt"
	"gmmkctl/protocol"
	"time"
)

// LEDVersion asks the LED controller for its own firmware revision.
func (k *Keyboard) LEDVersion() (string, error) {
	if k.Link != LinkCable {
		return "", fmt.Errorf("requires USB")
	}
	reply, err := k.read(protocol.OpLEDVersion)
	if err != nil {
		return "", err
	}
	if len(reply) < 2 {
		return "", fmt.Errorf("empty LED firmware reply")
	}
	return fmt.Sprintf("LEDv%x", int(reply[0])|int(reply[1])<<8), nil
}

// ActiveProfile verifies that this connection answers keyboard requests.
// In receiver mode the USB device sometimes returns a stale firmware reply.
func (k *Keyboard) ActiveProfile() (protocol.Profile, error) {
	p, err := k.read(protocol.OpGetProfile)
	if err != nil {
		return protocol.Profile{}, err
	}
	profile, err := protocol.ParseProfile(p)
	if err == nil && (profile.Profile > 2 || profile.Layer > 2) {
		err = fmt.Errorf("invalid profile reply %v", profile)
	}
	return profile, err
}

// Only the B315 revision studied in research/verify_b315.py has been
// checked for retaining a hidden indicator across Off/Static changes.
func (c Candidate) SupportsCapsPreload() bool {
	return c.Link == LinkCable && c.Info.VendorID == vendorID && c.Info.ProductID == 0xb315 && c.Info.Version == 0x0104
}

// CapsProfile runs on the handle that will send the preset. Require a
// different reply first so a previous profile response cannot pass as fresh.
// The shorter wait is local to these reads. Keep normal write pacing.
func (k Keyboard) CapsProfile() (protocol.Profile, error) {
	c := Candidate{Link: k.Link, Info: k.Info}
	if !c.SupportsCapsPreload() {
		return protocol.Profile{}, fmt.Errorf("reselect the keyboard after a hardware change")
	}
	k.settle = 15 * time.Millisecond
	payload, err := k.read(protocol.OpGetVersion)
	if err != nil {
		return protocol.Profile{}, err
	}
	version, err := protocol.ParseVersion(payload)
	if err != nil || version != "KBv104" {
		return protocol.Profile{}, fmt.Errorf("unexpected keyboard firmware, reselect the keyboard")
	}
	return k.ActiveProfile()
}

// SetOverlay intentionally keeps the two paged opcodes out of Write's raw
// allowlist. They can only be sent as a complete, strongly typed USB update.
func (k *Keyboard) SetOverlay(o protocol.Overlay) error {
	if k.Link != LinkCable || k.Info.ProductID != 0xb315 || k.Info.VendorID != vendorID || k.Info.FeatureLen != protocol.ReportLen {
		return fmt.Errorf("per-key lighting requires USB 3794:B315")
	}
	if !k.DryRun {
		time.Sleep(750 * time.Millisecond)
	}
	for i, f := range protocol.PerKeyFrames(o) {
		if k.DryRun {
			k.trace("skip", f)
			continue
		}
		k.trace("send", f)
		if err := k.dev.SetFeature(f); err != nil {
			return fmt.Errorf("LED report %d/12 failed: %w", i+1, err)
		}
		wait := 150 * time.Millisecond
		if i >= 9 {
			wait = 100 * time.Millisecond
		}
		time.Sleep(wait)
	}
	return nil
}
