package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

func TestSingleDesktop(t *testing.T) {
	name := fmt.Sprintf("GloriousCoreCommunity.Test%d", os.Getpid())
	first, err := claimDesktop(name, true)
	if err != nil || first == nil {
		t.Fatal(err)
	}
	for _, tray := range []bool{true, false, false, true} {
		other, err := claimDesktop(name, tray)
		if err != nil || other != nil {
			t.Fatal(other, err)
		}
		got, err := windows.WaitForSingleObject(first.open, 0)
		if err != nil || (got == windows.WAIT_OBJECT_0) == tray {
			t.Fatal("only an explicit launch should show the editor", got, err)
		}
	}
	first.close()
	second, err := claimDesktop(name, false)
	if err != nil || second == nil {
		t.Fatal("could not relaunch after quit", err)
	}
	second.close()
}

// Opt-in test using a temporary WebView2 profile, no services and no device I/O.
func TestNativeTray(t *testing.T) {
	if os.Getenv("COMMUNITY_TEST_TRAY") != "1" {
		t.Skip("set COMMUNITY_TEST_TRAY=1 to run the native Windows shell test")
	}
	// WebView2 can hold its profile until the host process exits. Let the
	// parent own the directory and remove it after the test child exits.
	profile := os.Getenv("COMMUNITY_TEST_WEBVIEW")
	if profile == "" {
		child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestNativeTray$", "-test.timeout=30s")
		child.Env = append(os.Environ(), "COMMUNITY_TEST_WEBVIEW="+t.TempDir())
		if out, err := child.CombinedOutput(); err != nil {
			t.Fatalf("tray test failed: %v\n%s", err, out)
		}
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Go tests run on a different thread than Wails' package initialiser.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil {
		t.Fatal(err)
	}
	defer windows.CoUninitialize()
	name := fmt.Sprintf("GloriousCoreCommunity.TrayTest%d", os.Getpid())
	shell, err := claimDesktop(name, true)
	if err != nil || shell == nil {
		t.Fatal(err)
	}
	defer shell.close()
	app := application.New(application.Options{
		Name:    productName + " test",
		Windows: application.WindowsOptions{DisableQuitOnLastWindowClosed: true, WebviewUserDataPath: profile},
		Assets: application.AssetOptions{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<title>Tray lifecycle check</title>Glorious Core Community")
		})},
	})
	shell.attach(app, application.WebviewWindowOptions{Title: "Tray lifecycle check", Width: 340, Height: 140, URL: "/?tray=1"}, true, "test")
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer app.Quit()
		application.InvokeSync(func() {})
		launch := func(tray bool) {
			if other, err := claimDesktop(name, tray); err != nil || other != nil {
				t.Errorf("duplicate instance %v %v", other, err)
			}
		}
		launch(true)
		time.Sleep(350 * time.Millisecond)
		if len(app.Window.GetAll()) != 0 {
			t.Error("tray-only startup created a webview")
			return
		}
		wait := func(visible bool) application.Window {
			for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
				all := app.Window.GetAll()
				if len(all) == 1 && all[0].IsVisible() == visible {
					return all[0]
				}
				time.Sleep(50 * time.Millisecond)
			}
			t.Errorf("expected one editor with visible=%v", visible)
			return nil
		}
		launch(false)
		window := wait(true)
		if window == nil {
			return
		}
		window.Close()
		if wait(false) != window {
			return
		}
		launch(false)
		if wait(true) != window {
			t.Error("did not restore the original editor")
		}
	}()
	if err := app.Run(); err != nil {
		t.Fatal(err)
	}
	<-done
}
