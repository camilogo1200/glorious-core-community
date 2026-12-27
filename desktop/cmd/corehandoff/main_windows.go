// Command corehandoff is extracted by Setup and removed with its temporary
// directory. Only the machine Run entry may require an elevated invocation.
// Never accept a registry key, executable, process ID or command from Setup.
package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	uninstall = `Software\Microsoft\Windows\CurrentVersion\Uninstall\{A717F79A-3E09-4441-B378-86CE25CD64C3}_is1`
	run       = `Software\Microsoft\Windows\CurrentVersion\Run`
	backup    = `Software\Glorious Core Community\DisabledStartup`
	product   = "Glorious CORE"
	exeName   = "Glorious Core.exe"
)

// Exit flags consumed by installer/core.iss.
const (
	needAdmin = 1 << iota
	startupFailed
	stillRunning
	updating
)

type scope struct {
	root registry.Key
	view uint32
}

var machine = []scope{
	{registry.LOCAL_MACHINE, registry.WOW64_32KEY},
	{registry.LOCAL_MACHINE, registry.WOW64_64KEY},
}
var user = []scope{{registry.CURRENT_USER, registry.WOW64_64KEY}}

func (s scope) installation() (string, error) {
	k, err := registry.OpenKey(s.root, uninstall, registry.QUERY_VALUE|s.view)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer k.Close()
	name, _, _ := k.GetStringValue("DisplayName")
	publisher, _, _ := k.GetStringValue("Publisher")
	dir, _, err := k.GetStringValue("InstallLocation")
	if err != nil || !strings.EqualFold(name, product) || !strings.EqualFold(publisher, "Glorious, LLC") ||
		!filepath.IsAbs(dir) || len(filepath.VolumeName(dir)) != 2 {
		return "", errors.New("unrecognized CORE installation")
	}
	path := filepath.Join(dir, exeName)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return "", errors.New("missing CORE binary")
	}
	return path, nil
}

func matches(value, path string) bool {
	value = strings.TrimSpace(value)
	for _, cmd := range []string{path, `"` + path + `"`} {
		if strings.EqualFold(value, cmd) || strings.EqualFold(value, cmd+" --hide") {
			return true
		}
	}
	return false
}

// Keep an exact, non-executing copy in the same hive and registry view.
// Recheck before removal, and do nothing on a repeat run.
func (s scope) disable(name, expected string) error {
	k, err := registry.OpenKey(s.root, run, registry.QUERY_VALUE|registry.SET_VALUE|s.view)
	if err != nil {
		return err
	}
	defer k.Close()
	b, _, err := registry.CreateKey(s.root, backup, registry.SET_VALUE|s.view)
	if err != nil {
		return err
	}
	defer b.Close()
	if err := b.SetStringValue(name, expected); err != nil {
		return err
	}
	if current, kind, err := k.GetStringValue(name); err != nil || kind != registry.SZ || current != expected {
		return errors.New("startup registration changed")
	}
	return k.DeleteValue(name)
}

// Only the known vendor command is eligible. Ignore other apps, including
// Community. Unknown switches or missing installation evidence require review.
func (s scope) scan(paths []string, apply bool) int {
	k, err := registry.OpenKey(s.root, run, registry.QUERY_VALUE|s.view)
	if errors.Is(err, registry.ErrNotExist) {
		return 0
	}
	if err != nil {
		return startupFailed
	}
	defer k.Close()
	result := 0
	for _, name := range []string{"Glorious Core", "GloriousCore", "glorious-core"} {
		value, kind, err := k.GetStringValue(name)
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		ok := false
		for _, path := range paths {
			if matches(value, path) {
				ok = true
				break
			}
		}
		if err != nil || kind != registry.SZ || !ok {
			result |= startupFailed
		} else if !apply {
			result |= needAdmin
		} else if err := s.disable(name, value); err != nil {
			result |= startupFailed
		}
	}
	return result
}

func handoff(machineOnly bool) int {
	result := 0
	var paths []string
	for _, s := range machine {
		if path, err := s.installation(); err != nil {
			result |= startupFailed
		} else if path != "" {
			paths = append(paths, path)
		}
	}
	for _, s := range machine {
		result |= s.scan(paths, machineOnly)
	}
	if machineOnly {
		// This branch can run as a different administrator. It never reads
		// HKCU or sends a message to any desktop.
		return result
	}
	for _, s := range user {
		if path, err := s.installation(); err != nil {
			result |= startupFailed
		} else if path != "" {
			paths = append(paths, path)
		}
	}
	result |= closeCore(paths)
	for _, s := range user {
		result |= s.scan(paths, true)
	}
	return result
}

func main() {
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "--user":
			os.Exit(handoff(false))
		case "--machine":
			os.Exit(handoff(true))
		}
	}
	os.Exit(startupFailed)
}
