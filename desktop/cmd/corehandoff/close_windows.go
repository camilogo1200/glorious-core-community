package main

import (
	"errors"
	"os"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const coreWindow = "Chrome_WidgetWin_1"

func firmwareTool(name string) bool {
	switch strings.ToLower(name) {
	case "glorious_upgrade_tool.exe", "updatemouse.exe", "updatedock.exe", "updatedongle.exe":
		return true
	}
	return false
}

// Report all CORE processes in this login session, including tray-only and
// renderer processes. A firmware update takes precedence over closing CORE.
func processes() ([]uint32, int) {
	var session uint32
	if windows.ProcessIdToSessionId(uint32(os.Getpid()), &session) != nil {
		return nil, stillRunning
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, stillRunning
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	var ids []uint32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if firmwareTool(name) {
			return nil, updating
		}
		if strings.EqualFold(name, exeName) || strings.EqualFold(name, "GloriousCore.exe") {
			var sid uint32
			if windows.ProcessIdToSessionId(entry.ProcessID, &sid) == nil && sid == session {
				ids = append(ids, entry.ProcessID)
			}
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, stillRunning
	}
	return ids, 0
}

func expectedProcess(pid uint32, paths []string) bool {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(p)
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(p, 0, &buf[0], &n) != nil {
		return false
	}
	actual := windows.UTF16ToString(buf[:n])
	for _, path := range paths {
		if strings.EqualFold(path, actual) {
			return true
		}
	}
	return false
}

type target struct {
	window windows.HWND
	pid    uint32
}

// Electron's main window may be hidden at sign-in. Enumerate top-level
// windows, never broadcast WM_CLOSE or send it based on a title alone.
func findWindows(ids []uint32, paths []string, class string) ([]target, error) {
	var found []target
	callback := windows.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
		var pid uint32
		windows.GetWindowThreadProcessId(hwnd, &pid)
		for _, id := range ids {
			if pid != id {
				continue
			}
			var name [128]uint16
			if n, err := windows.GetClassName(hwnd, &name[0], int32(len(name))); err == nil &&
				windows.UTF16ToString(name[:n]) == class && expectedProcess(pid, paths) {
				found = append(found, target{hwnd, pid})
			}
			break
		}
		return 1
	})
	err := windows.EnumWindows(callback, nil)
	return found, err
}

func (w target) requestClose() bool {
	var owner uint32
	windows.GetWindowThreadProcessId(w.window, &owner)
	if owner != w.pid || owner == 0 {
		return false
	}
	const wmClose = 0x0010
	post := windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW")
	ok, _, _ := post.Call(uintptr(w.window), wmClose, 0, 0)
	return ok != 0
}

func closeCore(paths []string) int {
	ids, issue := processes()
	if issue != 0 || len(ids) == 0 {
		return issue
	}
	wins, err := findWindows(ids, paths, coreWindow)
	if err != nil || len(wins) == 0 {
		return stillRunning
	}
	for _, w := range wins {
		w.requestClose()
	}
	// Give the application time to save its data and shut down its children.
	// If it refuses or its close button minimizes to the tray, leave it alone.
	for until := time.Now().Add(10 * time.Second); time.Now().Before(until); {
		time.Sleep(250 * time.Millisecond)
		ids, issue = processes()
		if issue != 0 || len(ids) == 0 {
			return issue
		}
	}
	return stillRunning
}
