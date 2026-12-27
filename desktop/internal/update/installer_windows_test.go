package update

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Opt-in only. The test build redirects Run to a disposable key and omits
// Start menu shortcuts and post-install launches. No keyboard is accessed.
func TestWindowsInstaller(t *testing.T) {
	compiler := os.Getenv("COMMUNITY_TEST_ISCC")
	if compiler == "" {
		t.Skip("set COMMUNITY_TEST_ISCC to the absolute ISCC.exe path to test setup")
	}
	root := t.TempDir()
	var token [10]byte
	if _, err := rand.Read(token[:]); err != nil {
		t.Fatal(err)
	}
	id := "GloriousCoreCommunityTest" + hex.EncodeToString(token[:])
	dir := filepath.Join(root, "App with spaces")
	app := filepath.Join(dir, "GloriousCoreCommunity.exe")
	uninstaller := filepath.Join(dir, "unins000.exe")
	script, err := filepath.Abs("../../installer/windows.iss")
	if err != nil {
		t.Fatal(err)
	}
	run := func(cmd *exec.Cmd) {
		t.Helper()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s failed: %v\n%s", cmd, err, out)
		}
	}
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	version := strings.TrimSpace(string(read("../../version.txt")))
	payload := os.Getenv("COMMUNITY_TEST_PAYLOAD")
	if payload == "" {
		payload = "../../../bin/GloriousCoreCommunity.exe"
	}
	binary, err := filepath.Abs(payload)
	if err != nil {
		t.Fatal(err)
	}
	compile := func(ver, path string) string {
		t.Helper()
		run(exec.Command(compiler, "/Q", "/DTestID="+id, "/DTestPayload="+path, "/DWithFeed=1", "/DVersion="+ver, "/O"+root, script))
		return filepath.Join(root, Filename(ver))
	}
	// A stand-in payload with no PE version lets the test distinguish an
	// actual replacement from simply installing the same bytes twice.
	old := filepath.Join(root, "old.txt")
	if err := os.WriteFile(old, []byte("older payload"), 0600); err != nil {
		t.Fatal(err)
	}
	before := compile("0.0.0", old)
	after := compile(version, binary)
	silent := []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/SP-", "/DIR=" + dir}
	cleanup := sync.OnceFunc(func() {
		t.Helper()
		if _, err := os.Stat(uninstaller); err == nil {
			run(exec.Command(uninstaller, "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART"))
		}
	})
	t.Cleanup(cleanup)
	startup := func(enabled bool) {
		t.Helper()
		k, err := registry.OpenKey(registry.CURRENT_USER, "Software\\"+id, registry.QUERY_VALUE)
		if err == registry.ErrNotExist && !enabled {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		value, _, err := k.GetStringValue("Glorious Core Community")
		if enabled && (err != nil || value != "\""+app+"\" --tray") || !enabled && err != registry.ErrNotExist {
			t.Fatal("unexpected sign-in value", value, err)
		}
	}
	setupLog := filepath.Join(root, "install.log")
	run(exec.Command(before, append(silent, "/LOG="+setupLog)...))
	handoff := func(log string, want bool) {
		t.Helper()
		// The TestID installer substitutes a log message for the entire
		// helper invocation. It cannot close CORE or change its startup.
		if got := bytes.Contains(read(log), []byte("Test handoff requested")); got != want {
			t.Fatalf("CORE handoff requested = %v, want %v", got, want)
		}
	}
	handoff(setupLog, true)
	startup(true)
	if !bytes.Equal(read(app), read(old)) {
		t.Fatal("initial install failed")
	}
	src, _ := localFeed(t, version, read(after), "")
	src.Dir, src.Current = dir, "0.0.0"
	p, err := src.Check(t.Context())
	if err != nil || p == nil {
		t.Fatal("stage signed release", err)
	}
	cmd, err := p.command(true)
	if err != nil {
		t.Fatal(err)
	}
	upgradeLog := filepath.Join(root, "upgrade.log")
	cmd.Args = append(cmd.Args, "/LOG="+upgradeLog)
	run(cmd)
	handoff(upgradeLog, false)
	startup(true)
	if !bytes.Equal(read(app), read(binary)) {
		t.Fatal("updated executable differs from build")
	}
	marker := filepath.Join(dir, "automatic-updates.enabled")
	read(marker)
	if err := exec.Command(before, silent...).Run(); err == nil || !bytes.Equal(read(app), read(binary)) {
		t.Fatal("downgrade succeeded")
	}
	// Simulate a first install without the installed-version marker, this
	// time with startup disabled. Only the disposable test tree is used.
	if err := os.Remove(filepath.Join(dir, "installed.txt")); err != nil {
		t.Fatal(err)
	}
	optOutLog := filepath.Join(root, "optout.log")
	run(exec.Command(after, append(silent, "/TASKS=", "/LOG="+optOutLog)...))
	handoff(optOutLog, false)
	startup(false)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("automatic updates still enabled")
	}
	run(exec.Command(after, silent...))
	startup(false)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("automatic update opt-out lost")
	}
	run(exec.Command(after, append(silent, "/TASKS=startup,updates")...))
	startup(true)
	cleanup()
	startup(false)
	if _, err := os.Stat(app); !os.IsNotExist(err) {
		t.Fatal("installed executable remains")
	}
}
