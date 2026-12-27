package main

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Read-only probe for the reference PC. No close message is posted and no
// registry value is written, even when the official application is running.
func TestInstalledCore(t *testing.T) {
	if os.Getenv("COMMUNITY_TEST_CORE_2124") != "1" {
		t.Skip("requires the installed and running reference CORE")
	}
	path, err := machine[0].installation()
	if path == "" || err != nil {
		t.Fatal(path, err)
	}
	if flags := machine[0].scan([]string{path}, false); flags != needAdmin {
		t.Fatalf("unexpected startup flags %d", flags)
	}
	ids, issue := processes()
	wins, err := findWindows(ids, []string{path}, coreWindow)
	if issue != 0 || len(wins) == 0 || err != nil {
		t.Fatal("no verified CORE window", len(ids), issue, err)
	}
	t.Logf("Matched the machine startup command, %d process(es) and %d main window(s)", len(ids), len(wins))
}

func TestStartupCommands(t *testing.T) {
	const path = `C:\Program Files (x86)\Glorious CORE\Glorious Core.exe`
	for _, value := range []string{path, path + " --hide", `"` + path + `" --hide`, `"` + path + `"`} {
		if !matches(value, path) {
			t.Error("missed", value)
		}
	}
	for _, value := range []string{path + " /other", path + ".bak", `"C:\temp\Glorious Core.exe" --hide`, "GloriousCoreCommunity.exe --tray"} {
		if matches(value, path) {
			t.Error("matched", value)
		}
	}
}

func TestStartup(t *testing.T) {
	if os.Getenv("COMMUNITY_TEST_ISCC") == "" {
		t.Skip("enable installer integration tests for disposable HKCU writes")
	}
	const path = `C:\Program Files (x86)\Glorious CORE\Glorious Core.exe`
	root := fmt.Sprintf(`Software\GloriousCoreCommunityHandoffTest%d`, os.Getpid())
	key, existed, err := registry.CreateKey(registry.CURRENT_USER, root, registry.ALL_ACCESS)
	if err != nil || existed {
		t.Fatal(existed, err)
	}
	defer registry.DeleteKey(registry.CURRENT_USER, root)
	defer key.Close()
	for _, dir := range []string{`Software`, `Software\Microsoft`, `Software\Microsoft\Windows`, `Software\Microsoft\Windows\CurrentVersion`, run, `Software\Glorious Core Community`, backup} {
		defer registry.DeleteKey(key, dir)
	}
	k, _, err := registry.CreateKey(key, run, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	s := scope{root: key}
	paths := []string{path}
	for name, cmd := range map[string]string{"Glorious Core": path + " --hide", "Glorious Core Community": "Community.exe --tray", "Other": "keep"} {
		if err := k.SetStringValue(name, cmd); err != nil {
			t.Fatal(err)
		}
	}
	if s.scan(nil, true) != startupFailed || s.scan(paths, false) != needAdmin {
		t.Fatal("unverified or read-only scan")
	}
	if s.scan(paths, true) != 0 || s.scan(paths, true) != 0 {
		t.Fatal("not repeatable")
	}
	if _, _, err := k.GetStringValue("Glorious Core"); err != registry.ErrNotExist {
		t.Fatal("CORE still registered", err)
	}
	for name, want := range map[string]string{"Glorious Core Community": "Community.exe --tray", "Other": "keep"} {
		if v, _, _ := k.GetStringValue(name); v != want {
			t.Fatal("unrelated registration changed", name)
		}
	}
	b, err := registry.OpenKey(key, backup, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if v, _, _ := b.GetStringValue("Glorious Core"); v != path+" --hide" {
		t.Fatal("missing backup", v)
	}
}

// Use a hidden top-level window in the test process. Never target a real app.
func TestCloseHiddenWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user32 := windows.NewLazySystemDLL("user32.dll")
	class := windows.StringToUTF16Ptr("Static")
	h, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 64, 64, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(err)
	}
	defer user32.NewProc("DestroyWindow").Call(h)
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	pid := uint32(os.Getpid())
	find := func(path string) []target {
		wins, e := findWindows([]uint32{pid}, []string{path}, "Static")
		if e != nil {
			t.Fatal(e)
		}
		return wins
	}
	if len(find(bin+".other")) != 0 {
		t.Fatal("accepted unrelated executable")
	}
	wins := find(bin)
	if len(wins) != 1 || uintptr(wins[0].window) != h || !wins[0].requestClose() {
		t.Fatal("missed hidden test window", wins)
	}
	// PeekMessageW restricted to this test window and WM_CLOSE.
	var msg [64]byte
	ok, _, _ := user32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&msg[0])), h, 0x10, 0x10, 1)
	if ok == 0 {
		t.Fatal("test window received no WM_CLOSE")
	}
}

func TestFirmwareGuard(t *testing.T) {
	if !firmwareTool("Glorious_upgrade_tool.exe") || !firmwareTool("UPDATEdongle.exe") || firmwareTool("Glorious Core.exe") {
		t.Fatal("unexpected firmware tool detection")
	}
}
