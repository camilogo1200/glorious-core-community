package keyboard

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

func isCoreProcess(name string) bool {
	return strings.EqualFold(name, "Glorious Core.exe") || strings.EqualFold(name, "GloriousCore.exe")
}

// CheckAccess yields to the official controller, including a hidden tray
// instance. Inspect names only. Never terminate processes or change startup.
func CheckAccess() error {
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return fmt.Errorf("cannot check whether Glorious CORE is running: %w", err)
	}
	defer syscall.CloseHandle(snapshot)
	var p syscall.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	for err = syscall.Process32First(snapshot, &p); err == nil; err = syscall.Process32Next(snapshot, &p) {
		if isCoreProcess(syscall.UTF16ToString(p.ExeFile[:])) {
			return ErrCoreRunning
		}
	}
	if err != syscall.ERROR_NO_MORE_FILES {
		return fmt.Errorf("cannot check whether Glorious CORE is running: %w", err)
	}
	return nil
}
