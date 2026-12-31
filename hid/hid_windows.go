//go:build windows

package hid

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// systemDLL loads a DLL from System32 by full path, so a file with the same
// name next to the executable is never picked up.
func systemDLL(name string) *syscall.LazyDLL {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return syscall.NewLazyDLL(filepath.Join(root, "System32", name))
}

var (
	hidDLL   = systemDLL("hid.dll")
	setupDLL = systemDLL("setupapi.dll")

	procGetHidGuid       = hidDLL.NewProc("HidD_GetHidGuid")
	procGetAttributes    = hidDLL.NewProc("HidD_GetAttributes")
	procGetProductString = hidDLL.NewProc("HidD_GetProductString")
	procGetSerialString  = hidDLL.NewProc("HidD_GetSerialNumberString")
	procGetPreparsedData = hidDLL.NewProc("HidD_GetPreparsedData")
	procFreePreparsed    = hidDLL.NewProc("HidD_FreePreparsedData")
	procGetCaps          = hidDLL.NewProc("HidP_GetCaps")
	procSetFeature       = hidDLL.NewProc("HidD_SetFeature")
	procGetFeature       = hidDLL.NewProc("HidD_GetFeature")

	procGetClassDevs    = setupDLL.NewProc("SetupDiGetClassDevsW")
	procEnumInterfaces  = setupDLL.NewProc("SetupDiEnumDeviceInterfaces")
	procInterfaceDetail = setupDLL.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procDestroyInfoList = setupDLL.NewProc("SetupDiDestroyDeviceInfoList")
)

const (
	digcfPresent         = 0x02
	digcfDeviceInterface = 0x10
	hidpStatusSuccess    = 0x00110000
	invalidHandle        = ^uintptr(0)
)

type guid struct {
	data1 uint32
	data2 uint16
	data3 uint16
	data4 [8]byte
}

// interfaceData is SP_DEVICE_INTERFACE_DATA.
type interfaceData struct {
	cbSize    uint32
	classGUID guid
	flags     uint32
	reserved  uintptr
}

// attributes is HIDD_ATTRIBUTES.
type attributes struct {
	size      uint32
	vendorID  uint16
	productID uint16
	version   uint16
}

// caps is HIDP_CAPS.
type caps struct {
	usage      uint16
	usagePage  uint16
	inputLen   uint16
	outputLen  uint16
	featureLen uint16
	reserved   [17]uint16
	counts     [10]uint16
}

// The HidD_* functions return a one-byte BOOLEAN and the SetupDi* functions a
// 32-bit BOOL; the rest of the return register is undefined.
func boolean(r uintptr) bool { return byte(r) != 0 }
func bool32(r uintptr) bool  { return uint32(r) != 0 }

// Enumerate lists every present HID collection.
func Enumerate() ([]Info, error) {
	return EnumeratePath("")
}

// EnumeratePath still requires a present device interface. With a pinned
// path, skip opening unrelated HID collections to query their metadata.
func EnumeratePath(want string) ([]Info, error) {
	var hidGUID guid
	procGetHidGuid.Call(uintptr(unsafe.Pointer(&hidGUID)))

	set, _, err := procGetClassDevs.Call(uintptr(unsafe.Pointer(&hidGUID)), 0, 0, digcfPresent|digcfDeviceInterface)
	if set == invalidHandle {
		return nil, fmt.Errorf("SetupDiGetClassDevs: %w", err)
	}
	defer procDestroyInfoList.Call(set)

	var found []Info
	for index := uintptr(0); ; index++ {
		var ifd interfaceData
		ifd.cbSize = uint32(unsafe.Sizeof(ifd))
		ok, _, _ := procEnumInterfaces.Call(set, 0, uintptr(unsafe.Pointer(&hidGUID)), index, uintptr(unsafe.Pointer(&ifd)))
		if !bool32(ok) {
			break // ERROR_NO_MORE_ITEMS
		}
		path, err := interfacePath(set, &ifd)
		if err != nil || (want != "" && path != want) {
			continue
		}
		info, err := describe(path)
		if err != nil {
			continue // some collections refuse even a query-only open
		}
		found = append(found, info)
		if want != "" {
			break
		}
	}
	return found, nil
}

func interfacePath(set uintptr, ifd *interfaceData) (string, error) {
	var need uint32
	procInterfaceDetail.Call(set, uintptr(unsafe.Pointer(ifd)), 0, 0, uintptr(unsafe.Pointer(&need)), 0)
	if need < 8 {
		return "", errors.New("no interface detail")
	}
	// SP_DEVICE_INTERFACE_DETAIL_DATA_W: a uint32 cbSize, then the path as
	// UTF-16. cbSize is the size of the fixed part: 8 on 64-bit, 6 on 32-bit.
	buf := make([]uint16, need/2+2)
	cbSize := uint32(8)
	if unsafe.Sizeof(uintptr(0)) == 4 {
		cbSize = 6
	}
	*(*uint32)(unsafe.Pointer(&buf[0])) = cbSize
	ok, _, err := procInterfaceDetail.Call(set, uintptr(unsafe.Pointer(ifd)), uintptr(unsafe.Pointer(&buf[0])), uintptr(need), 0, 0)
	if !bool32(ok) {
		return "", fmt.Errorf("SetupDiGetDeviceInterfaceDetail: %w", err)
	}
	return syscall.UTF16ToString(buf[2:]), nil
}

func open(path string, access uint32) (syscall.Handle, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return syscall.InvalidHandle, err
	}
	// Inventory needs only metadata. Deny competing readers and writers
	// while a command handle owns the vendor collection, including all
	// pages of a lighting transaction.
	var share uint32
	if access == 0 {
		share = syscall.FILE_SHARE_READ | syscall.FILE_SHARE_WRITE
	}
	return syscall.CreateFile(p, access, share, nil, syscall.OPEN_EXISTING, 0, 0)
}

// describe reads identity and report sizes through a handle with no access
// rights, which works even for collections Windows reserves for itself.
func describe(path string) (Info, error) {
	h, err := open(path, 0)
	if err != nil {
		return Info{}, err
	}
	defer syscall.CloseHandle(h)

	attr := attributes{size: uint32(unsafe.Sizeof(attributes{}))}
	if ok, _, err := procGetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attr))); !boolean(ok) {
		return Info{}, fmt.Errorf("HidD_GetAttributes: %w", err)
	}

	var preparsed uintptr
	if ok, _, err := procGetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&preparsed))); !boolean(ok) {
		return Info{}, fmt.Errorf("HidD_GetPreparsedData: %w", err)
	}
	defer procFreePreparsed.Call(preparsed)

	var c caps
	if status, _, _ := procGetCaps.Call(preparsed, uintptr(unsafe.Pointer(&c))); uint32(status) != hidpStatusSuccess {
		return Info{}, fmt.Errorf("HidP_GetCaps: status 0x%08X", uint32(status))
	}

	info := Info{
		Path:       path,
		VendorID:   attr.vendorID,
		ProductID:  attr.productID,
		Version:    attr.version,
		UsagePage:  c.usagePage,
		Usage:      c.usage,
		InputLen:   c.inputLen,
		OutputLen:  c.outputLen,
		FeatureLen: c.featureLen,
	}
	var name [127]uint16
	if ok, _, _ := procGetProductString.Call(uintptr(h), uintptr(unsafe.Pointer(&name[0])), unsafe.Sizeof(name)); boolean(ok) {
		info.Product = syscall.UTF16ToString(name[:])
	}
	if info.VendorID == 0x3794 && info.UsagePage == 0xffff && info.Usage == 2 {
		var serial [127]uint16
		if ok, _, _ := procGetSerialString.Call(uintptr(h), uintptr(unsafe.Pointer(&serial[0])), unsafe.Sizeof(serial)); boolean(ok) {
			info.Serial = syscall.UTF16ToString(serial[:])
		}
	}
	return info, nil
}

type device struct {
	handle syscall.Handle
}

// Open requests exclusive read/write access for a feature-report transaction.
func Open(info Info) (Device, error) {
	h, err := open(info.Path, syscall.GENERIC_READ|syscall.GENERIC_WRITE)
	if err != nil {
		if errors.Is(err, syscall.Errno(32)) { // ERROR_SHARING_VIOLATION
			return nil, fmt.Errorf("keyboard is busy. Quit other keyboard tools and try again: %w", err)
		}
		return nil, fmt.Errorf("open HID collection: %w", err)
	}
	return &device{handle: h}, nil
}

func (d *device) SetFeature(report []byte) error {
	if len(report) == 0 {
		return errors.New("empty feature report")
	}
	ok, _, err := procSetFeature.Call(uintptr(d.handle), uintptr(unsafe.Pointer(&report[0])), uintptr(len(report)))
	if !boolean(ok) {
		return fmt.Errorf("HidD_SetFeature: %w", err)
	}
	return nil
}

func (d *device) GetFeature(report []byte) error {
	if len(report) == 0 {
		return errors.New("empty feature report buffer")
	}
	ok, _, err := procGetFeature.Call(uintptr(d.handle), uintptr(unsafe.Pointer(&report[0])), uintptr(len(report)))
	if !boolean(ok) {
		return fmt.Errorf("HidD_GetFeature: %w", err)
	}
	return nil
}

func (d *device) Close() error {
	return syscall.CloseHandle(d.handle)
}
