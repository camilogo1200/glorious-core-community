package keyboard

import (
	"errors"
	"gmmkctl/protocol"
)

// FactoryReset sends a single destructive feature report. Never retry it:
// the keyboard may disappear from USB as it processes the request.
// The caller must keep other traffic off the device while it restarts.
func (k *Keyboard) FactoryReset() error {
	if k.DryRun {
		return errors.New("leave dry run before resetting the keyboard")
	}
	if k.Link != LinkCable || k.Info.VendorID != vendorID || k.Info.ProductID != 0xb315 ||
		k.Info.UsagePage != commandUsagePage || k.Info.Usage != commandUsage || k.Info.FeatureLen != protocol.ReportLen {
		return errors.New("factory reset requires the USB 3794:B315 command interface")
	}
	report := protocol.FactoryResetFrame()
	k.trace("send", report)
	return k.dev.SetFeature(report)
}
