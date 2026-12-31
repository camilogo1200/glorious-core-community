package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"

	"gmmkctl/desktop/internal/update"
)

// Inno Setup checks the same session-local mutex before replacing files.
const instanceName = "GloriousCoreCommunity.Desktop"

// Set together by the release build. A local build never contacts a server.
var updateFeed, updatePublicKey string

// Read the toggle bit on the thread that processes Windows input messages.
// This needs neither a keyboard hook nor access to the USB command channel.
func readCapsLock() bool { return w32.GetKeyState(w32.VK_CAPITAL)&1 != 0 }
func capsLockOn() bool   { return application.InvokeSyncWithResult(readCapsLock) }

// The WebView can be suspended when hidden. Keep following Windows for the
// selected USB profile until Quit, independently of preview animation.
func (s *desktopShell) watchCapsLock(ctx context.Context, d *Discovery) {
	s.workers.Go(func() {
		timer := time.NewTimer(0)
		defer timer.Stop()
		sample := make(chan bool, 1)
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			engine := d.active.Load().engine
			if !engine.Status().CapsKey {
				timer.Reset(250 * time.Millisecond)
				continue
			}
			timer.Reset(25 * time.Millisecond)
			application.InvokeAsync(func() { sample <- readCapsLock() })
			select {
			case <-ctx.Done():
				return
			case on := <-sample:
				engine.CapsLockChanged(on)
			}
		}
	})
}

type desktopShell struct {
	lock, open  windows.Handle
	stop        chan struct{}
	workers     sync.WaitGroup
	cancel      context.CancelFunc
	trialActive func() bool
	upgrade     *update.Package
	resumeTray  bool
}

// A second launch can only ask to show the existing window. Create the event
// before competing for the mutex so even a launch during SQLite startup works.
func claimDesktop(name string, tray bool) (*desktopShell, error) {
	open, err := windows.CreateEvent(nil, 0, 0, windows.StringToUTF16Ptr(name+".Open"))
	if err != nil && err != windows.ERROR_ALREADY_EXISTS {
		return nil, err
	}
	lock, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(name))
	if err != nil {
		defer windows.CloseHandle(open)
		if err != windows.ERROR_ALREADY_EXISTS {
			return nil, err
		}
		defer windows.CloseHandle(lock)
		if !tray {
			return nil, windows.SetEvent(open)
		}
		return nil, nil
	}
	return &desktopShell{lock: lock, open: open, stop: make(chan struct{})}, nil
}

func (s *desktopShell) close() {
	if s.cancel != nil {
		s.cancel()
	}
	close(s.stop)
	windows.SetEvent(s.open)
	s.workers.Wait()
	windows.CloseHandle(s.open)
	windows.CloseHandle(s.lock)
	if s.upgrade != nil {
		if err := s.upgrade.Launch(s.resumeTray); err != nil {
			log.Print(err)
		}
	}
}

func (s *desktopShell) attach(app *application.App, options application.WebviewWindowOptions, trayOnly bool, version string) *application.SystemTray {
	ctx, cancel := context.WithCancel(app.Context())
	s.cancel = cancel
	// Window creation and all subsequent window/menu changes run on the UI thread.
	var window *application.WebviewWindow
	show := func() {
		if ctx.Err() != nil {
			return
		}
		if window == nil {
			window = app.Window.NewWithOptions(options)
			window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
				if ctx.Err() == nil {
					event.Cancel()
					if s.trialActive != nil && s.trialActive() {
						app.Dialog.Info().SetTitle(productName).SetMessage("Stop the LED test before closing the window so the app can restore your lighting.").Show()
						return
					}
					window.Hide()
				}
			})
			return
		}
		if window.IsMinimised() {
			window.UnMinimise()
		}
		window.Show()
		window.Focus()
	}
	if !trayOnly {
		show()
	}
	requestOpen := func() { application.InvokeAsync(show) }
	s.workers.Go(func() {
		for {
			if _, err := windows.WaitForSingleObject(s.open, windows.INFINITE); err != nil {
				log.Print(err)
				return
			}
			select {
			case <-s.stop:
				return
			default:
				requestOpen()
			}
		}
	})

	tray := app.SystemTray.New()
	tray.SetTooltip(productName)
	menu := app.NewMenu()
	menu.Add("Open " + productName).OnClick(func(*application.Context) { requestOpen() })
	menu.AddSeparator()
	menu.Add("Version " + version).SetEnabled(false)
	exe, err := os.Executable()
	if err == nil && updateFeed != "" && updatePublicKey != "" {
		dir := filepath.Dir(exe)
		if _, err := os.Stat(filepath.Join(dir, "installed.txt")); err == nil {
			s.updates(ctx, app, menu, dir, version, func() bool { return window == nil })
		}
	}
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { app.Quit() })
	tray.SetMenu(menu).OnClick(requestOpen).OnDoubleClick(requestOpen)
	return tray
}

// An idle sign-in session can restart in the tray. Once the editor has opened,
// defer installation until Quit, even if a user hides a work in progress.
func (s *desktopShell) updates(ctx context.Context, app *application.App, menu *application.Menu, dir, version string, idle func() bool) {
	source := update.Source{Feed: updateFeed, PublicKey: updatePublicKey, Current: version, Dir: dir}
	item := menu.Add("Check for updates…")
	checking := false
	check := func(manual bool) {
		if ctx.Err() != nil || checking || s.upgrade != nil {
			return
		}
		checking = true
		item.SetLabel("Checking for updates…").SetEnabled(false)
		menu.Update()
		s.workers.Go(func() {
			pkg, err := source.Check(ctx)
			application.InvokeAsync(func() {
				if ctx.Err() != nil {
					return
				}
				checking = false
				message := "You’re up to date."
				item.SetLabel("Check for updates…").SetEnabled(true)
				if err != nil {
					log.Print(err)
					message = "Couldn’t download or verify an update. Try again later."
				} else if pkg != nil {
					s.upgrade = pkg
					if !manual && idle() {
						s.resumeTray = true
						app.Quit()
						return
					}
					message = "Version " + pkg.Version + " is ready. Choose Quit in the tray to install it."
					item.SetLabel("Version " + pkg.Version + " installs on quit").SetEnabled(false)
				}
				menu.Update()
				if manual {
					app.Dialog.Info().SetTitle(productName).SetMessage(message).Show()
				}
			})
		})
	}
	item.OnClick(func(*application.Context) { application.InvokeAsync(func() { check(true) }) })
	if _, err := os.Stat(filepath.Join(dir, "automatic-updates.enabled")); err != nil {
		return
	}
	s.workers.Go(func() {
		update.Schedule(ctx, func() { application.InvokeAsync(func() { check(false) }) })
	})
}
