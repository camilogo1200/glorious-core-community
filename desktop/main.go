package main

import (
	"context"
	"embed"
	"fmt"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	batterydata "gmmkctl/desktop/features/battery/data"
	battery "gmmkctl/desktop/features/battery/domain"
	batteryui "gmmkctl/desktop/features/battery/ui"
	device "gmmkctl/desktop/features/device/domain"
	deviceui "gmmkctl/desktop/features/device/ui"
	"gmmkctl/desktop/features/lighting/data"
	"gmmkctl/desktop/features/lighting/domain"
	lightingui "gmmkctl/desktop/features/lighting/ui"
	"gmmkctl/desktop/platform"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed assets
var assets embed.FS

const productName = "Glorious Core Community"

//go:embed version.txt
var buildVersion string

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	tray := len(os.Args) == 2 && os.Args[1] == "--tray"
	verify := len(os.Args) == 2 && os.Args[1] == "--verify"
	wavePreview := len(os.Args) == 2 && os.Args[1] == "--preview-wave"
	previewDevices := len(os.Args) >= 2 && os.Args[1] == "--preview-devices"
	offline := verify || wavePreview || previewDevices || (len(os.Args) == 2 && os.Args[1] == "--preview")
	importing := len(os.Args) == 3 && os.Args[1] == "--import-battery"
	var shell *desktopShell
	if !offline && !importing {
		var err error
		shell, err = claimDesktop(instanceName, tray)
		if err != nil || shell == nil {
			return err
		}
		// Release the instance lock and hand off a verified upgrade only
		// after monitoring, HID workers and SQLite have all shut down.
		defer shell.close()
	}
	path, err := platform.DatabasePath()
	if err != nil {
		return err
	}
	if offline {
		path = filepath.Join(filepath.Dir(path), "preview.sqlite")
	}
	if verify || wavePreview || previewDevices {
		path = ":memory:"
	}
	db, err := platform.Open(path)
	if err != nil {
		return err
	}
	defer db.Close()
	history := batterydata.Store{DB: db}
	if importing {
		f, e := os.Open(os.Args[2])
		if e != nil {
			return e
		}
		defer f.Close()
		return history.Import(f)
	}
	store := data.Store{DB: db}
	// A separate in-memory preview can be compared with a physical wave
	// already running. It never opens the device or alters any saved profile.
	if wavePreview {
		st := domain.Default()
		st.Zones[0].FX = "Wave"
		st.Zones[0].Speed = 0
		if err := store.Save(0, st); err != nil {
			return err
		}
	}
	discovery, err := newDiscovery(db, path, offline)
	if err != nil {
		return err
	}
	defer discovery.close()
	lights := lightingui.NewBound(func() domain.Editor { return discovery.active.Load().engine }, data.Codes(), offline, capsLockOn)
	readings := batteryui.NewBound(func() battery.Monitoring { return discovery.active.Load().telemetry })
	settings := deviceui.NewBound(func() device.Manager { return discovery.active.Load().manager })
	ctx, cancel := context.WithCancel(context.Background())
	var notifier *notifications.NotificationService
	defer func() {
		if notifier != nil {
			_ = notifier.ServiceShutdown()
		}
	}()
	if !offline {
		discovery.notify = func(title, body string) error {
			if application.Get() == nil {
				return fmt.Errorf("app starting")
			}
			if notifier == nil {
				n := notifications.New()
				if e := n.ServiceStartup(ctx, application.ServiceOptions{}); e != nil {
					return e
				}
				notifier = n
			}
			return notifier.SendNotification(notifications.NotificationOptions{ID: "gmmk-battery", Title: title, Body: body})
		}
	}
	url := "/"
	if tray {
		url = "/?tray=1"
	}
	if offline {
		url = "/?preview=1"
	}
	if previewDevices {
		view := "empty"
		if len(os.Args) > 2 {
			switch os.Args[2] {
			case "empty", "mixed", "pair", "mouse", "three":
				view = os.Args[2]
			default:
				cancel()
				return fmt.Errorf("expected empty, mixed, pair, mouse or three")
			}
		}
		url = "/?demo=" + view
	}
	if wavePreview {
		url = "/?wave=1"
	}
	serve := application.BundledAssetFileServer(assets)
	checked := make(chan bool, 1)
	if verify {
		url = "/?verify=1"
		files := serve
		serve = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/verify" {
				fmt.Fprintln(os.Stdout, r.URL.Query().Get("error"))
				w.WriteHeader(http.StatusNoContent)
				select {
				case checked <- r.URL.Query().Get("ok") == "1":
				default:
				}
				return
			}
			files.ServeHTTP(w, r)
		})
	}
	opts := application.Options{
		Name: productName, Services: []application.Service{application.NewService(lights), application.NewService(readings), application.NewService(settings), application.NewService(discovery)},
		Assets: application.AssetOptions{Handler: serve},
	}
	if shell != nil {
		opts.Windows.DisableQuitOnLastWindowClosed = true
		// Wails otherwise ties localStorage (splash and theme) to the EXE name.
		opts.Windows.WebviewUserDataPath = filepath.Join(filepath.Dir(filepath.Dir(path)), "GMMK-Lighting.exe")
	}
	app := application.New(opts)
	defer cancel()
	if verify {
		go func() {
			select {
			case ok := <-checked:
				if !ok {
					os.Exit(2)
				}
				app.Quit()
			case <-time.After(22 * time.Second):
				os.Exit(3)
			}
		}()
	}
	window := application.WebviewWindowOptions{
		Title: productName,
		Width: 1340, Height: 850, MinWidth: 920, MinHeight: 620,
		BackgroundColour: application.NewRGB(18, 18, 20), URL: url, Hidden: verify,
	}
	if shell == nil {
		app.Window.NewWithOptions(window)
	} else {
		shell.trialActive = func() bool { return discovery.active.Load().engine.TrialActive() }
		icon := shell.attach(app, window, tray, strings.TrimSpace(buildVersion))
		shell.watchCapsLock(ctx, discovery)
		done := make(chan struct{})
		go func() {
			defer close(done)
			discovery.monitor(ctx, tray, func(paused bool) {
				application.InvokeAsync(func() {
					if app.Context().Err() != nil {
						return
					}
					label := productName
					if paused {
						label += " — Keyboard access paused"
					}
					icon.SetTooltip(label)
				})
			})
		}()
		defer func() { cancel(); <-done }()
	}
	return app.Run()
}

// Check for controller changes without polling the keyboard. Resume promptly
// when CORE quits, even if the editor was never opened.
func (d *Discovery) monitor(ctx context.Context, tray bool, status func(bool)) {
	now := time.Now()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	var next time.Time
	paused := false
	for {
		blocked := d.AccessIssue() != ""
		if blocked != paused {
			paused = blocked
			status(paused)
			next = time.Time{}
		}
		if !paused && !now.Before(next) {
			next = now.Add(5 * time.Minute)
			if tray && d.active.Load().bus.Offline {
				d.measureInTray()
			} else {
				d.measure()
			}
		}
		select {
		case <-ctx.Done():
			return
		case now = <-ticker.C:
		}
	}
}
