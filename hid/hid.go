// Package hid is a small transport for HID feature reports. It has no
// dependencies outside the standard library.
package hid

import "errors"

// ErrUnsupported is returned on operating systems without a transport yet.
var ErrUnsupported = errors.New("hid: this operating system is not supported yet")

// Info describes one HID top-level collection.
type Info struct {
	Path       string // operating system path used to open the collection
	Product    string // product string reported by the device, if readable
	Serial     string `json:"-"` // optional hardware identity, never displayed
	VendorID   uint16
	ProductID  uint16
	Version    uint16 // device release number (bcdDevice)
	UsagePage  uint16
	Usage      uint16
	InputLen   uint16 // report lengths in bytes, including the report ID
	OutputLen  uint16
	FeatureLen uint16
}

// Device is an open HID collection.
type Device interface {
	// SetFeature sends a feature report. report[0] is the report ID.
	SetFeature(report []byte) error
	// GetFeature fills report with the device's feature report. report[0]
	// must hold the report ID on entry.
	GetFeature(report []byte) error
	Close() error
}
