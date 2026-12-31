//go:build !windows

package hid

// Enumerate lists every present HID collection.
func Enumerate() ([]Info, error) { return nil, ErrUnsupported }

func EnumeratePath(string) ([]Info, error) { return nil, ErrUnsupported }

// Open opens a collection for feature reports.
func Open(info Info) (Device, error) { return nil, ErrUnsupported }
