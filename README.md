<h1 align="center"><img src="docs/images/banner.png" alt="Glorious Core Community" width="100%"></h1>

<p align="center">
  <strong>Design your lighting. Track wireless charge. See what the keyboard actually does.</strong><br>
  An independent Windows desktop app and command-line tool for the GMMK 3 PRO HE 75 Wireless ANSI.
</p>

<p align="center">
  <a href="desktop/version.txt"><img alt="Test build 0.1.7" src="docs/images/version.svg"></a>
  <a href="#quick-start"><img alt="Windows x64" src="docs/images/windows.svg"></a>
  <a href="desktop/go.mod"><img alt="Go 1.26 or newer" src="docs/images/go.svg"></a>
  <a href="desktop/package.json"><img alt="TypeScript and Three.js" src="docs/images/web.svg"></a>
  <a href="LICENSE"><img alt="Code license GPL version 3 only" src="docs/images/license.svg"></a>
</p>

<p align="center">
  <a href="#quick-start">Build &amp; preview</a> ·
  <a href="desktop/README.md">User guide</a> ·
  <a href="docs/architecture/architecture.md">Architecture</a> ·
  <a href="docs/architecture/firmware.md">Firmware lab</a> ·
  <a href="#contribute">Contribute</a>
</p>

[![The running editor in Top view with a rainbow across the keys and Left LED 4 selected. The two numbered rails show individual colours and their blended appearance.](docs/images/lighting.png)](docs/images/lighting.png)

<p align="center"><strong>80 keys &nbsp; · &nbsp; 20 visible side lights &nbsp; · &nbsp; 1 badge</strong><br>
<sub>Actual editor screenshots with simulated device data. Select an image to inspect the controls.</sub></p>

## What you can do

| [![Silver finish and Wave effect in the 3D editor](docs/images/wave.png)](docs/images/wave.png) | [![Sleep pane showing two-minute wireless idle timers and a restore option](docs/images/sleep.png)](docs/images/sleep.png) |
| :--- | :--- |
| **Make the keyboard yours** <br>Orbit the three-dimensional (3D) model, switch to Top view, then pick a key or a side position. Set a colour, leave it dark, or let it follow the zone. Undo the last change. [Lighting guide →](desktop/README.md#editing) | **Explore the cost of lighting** <br>Compare wireless discharge at different saved brightness levels. Track gaps, get low-charge reminders and inspect idle timers. Timer writes are experimental. [Power guide →](desktop/README.md#power-and-device) |
| [![Alternating red and blue lights blend into purple through the side diffuser](docs/images/diffusion.png)](docs/images/diffusion.png) | [![Device chooser listing a keyboard and a read-only mouse](docs/images/devices.png)](docs/images/devices.png) |
| **Check a single light** <br>Step through eight colours at six levels. Record what you actually see. The preview blends neighbouring lights while the keyboard receives each setting separately. [Diagnostics →](desktop/README.md#checking-leds) | **Keep devices separate** <br>Choose a keyboard, give it a name and keep its profiles and battery history on your computer. Mouse cards show information only. [Device guide →](desktop/README.md#choosing-a-device) |

## Why build it?

A dark keyboard can still be drawing power. A disconnected receiver can still report 94%. We want owners to see enough evidence to decide which settings actually help them.

- **Energy** · Compare like-for-like wireless sessions. The app keeps raw readings and leaves gaps where a charge estimate would be misleading. Longer battery life is a goal. We have no measured gain in hours yet.
- **Performance** · The tray can check charge without opening the 3D editor. During editing, a background worker groups rapid changes so a slow cable transfer needn't hold up the preview.
- **Control** · Personalise each profile, keep the data locally and inspect the reports behind a change. The app records battery readings and lighting tests without recording what you type.
- **Community** · Turn repeatable observations into better mappings, regression tests and clearer compatibility notes. A report of one misplaced light can correct an entire row.

## Quick start

Use 64-bit Windows, [Go](https://go.dev/dl/) 1.26 or newer, [Node.js and its package manager npm](https://nodejs.org/en/download), and the [Microsoft Edge WebView2 runtime](https://developer.microsoft.com/microsoft-edge/webview2/). The editor needs Web Graphics Library 2 (WebGL 2). Run these commands in PowerShell.

```powershell
git clone https://github.com/camilogo1200/glorious-core-community.git
Set-Location glorious-core-community
New-Item -ItemType Directory -Force bin | Out-Null
go -C design/icon run .
npm --prefix desktop ci
npm --prefix desktop run build
go -C desktop build -tags production -trimpath -ldflags "-w -s -H windowsgui" -o ..\bin\GloriousCoreCommunity.exe .
.\bin\GloriousCoreCommunity.exe --preview
```

**Try it without a keyboard.** In preview, click **A**, choose green and set brightness to **37%**. Switch the individual colour off to see A follow the surrounding effect. Turn it back on to recall your green. Preview uses a separate database and never opens the keyboard. [Follow this edit all the way to the bytes →](docs/architecture/hardware.md#one-green-key)

For live use, close the preview and quit Glorious CORE from its tray menu. Connect the keyboard by Universal Serial Bus (USB) cable in wired mode, then launch the executable without `--preview`. **Live edits send automatically** and can replace lighting set elsewhere. The app cannot read the complete lighting state back. A successful transfer only confirms that Windows accepted the reports.

> [!IMPORTANT]
> This is an unofficial, unsigned test build. Keep Glorious CORE for firmware updates, switch calibration and remapping. Use one controller at a time. The [optional installer](desktop/RELEASE.md#build-a-test-installer) can disable CORE's verified startup entry for **all Windows accounts** when startup is selected. Clear that option to leave CORE startup unchanged. No public update feed is configured.

### Command line

The command-line interface (CLI) builds separately with Go 1.22 or newer. Run from the repository root. The first two commands work offline. Quit the desktop app from its tray menu before the live reads.

```powershell
go build -o bin/gmmkctl.exe ./cmd/gmmkctl
.\bin\gmmkctl.exe effects
.\bin\gmmkctl.exe status
.\bin\gmmkctl.exe status --via dongle
```

[CLI examples and report formats](docs/architecture/hardware.md) · [Build and test the desktop app](desktop/README.md#build-and-test) · [Package a Windows installer](desktop/RELEASE.md)

## Status

The target is the [GMMK 3 PRO HE](https://www.gloriousgaming.com/products/gmmk-3-pro-he-prebuilt-keyboard) **75% Wireless ANSI**. GMMK stands for Glorious Modular Mechanical Keyboard. HE means Hall effect, the magnetic sensing technology. ANSI refers to the American National Standards Institute layout. Other sizes and hardware revisions may use different addresses.

| Path | Evidence and limits |
| :--- | :--- |
| **Cable** · `3794:B315` | Firmware, profile, battery bytes and timer reads worked on the test board. A cable reading alone cannot establish remaining charge. |
| **Lighting** · experimental | After a reset, an observer saw a red light moving during an 80-key sweep. Ten lights per side were identified. Complete optical verification across keys, colours and brightness levels is open. |
| **2.4 gigahertz receiver** · `3794:B316` | Link status and provisional charge estimates. Use a cable for configuration. There is no direct Bluetooth control. |
| **Sleep** · experimental | The desktop checks the current values and reads back writes. Physical timer behaviour and energy savings need measurement. CORE can reapply its own timers. |
| **Recovery** · experimental | Try **Reapply lighting** first. A factory reset can erase all onboard profiles. The software reset flow has only been tested with simulated hardware. [Recovery guide](desktop/README.md#keyboard-recovery) |

## What the firmware taught us

We compared the installed controller's outgoing reports with our encoder, checked two firmware archives carrying the same name, ran selected routines in an emulator and compared predictions with physical observations. The archives, vendor software and personal captures stay outside Git.

| Finding | What changed in Community |
| :--- | :--- |
| **A plausible charge can be stale.** In one 44-row log, 29 disconnected readings repeated 94% and three more were zero. | Only 12 readings qualified. The app checks the radio link before using a percentage for estimates or alerts. [Battery evidence](desktop/FIRMWARE.md#what-could-affect-battery-life) |
| **A stored number is not a clock.** In 31,360 emulated cases on the older reference, changing the two deep fields and the second idle field did not change the traced timeout decisions. | The optional two-minute experiment changes both wireless idle fields together and preserves the other values. [Timer study](research/SLEEP.md) |
| **The same filename covered two revisions.** The later reference matched the board's identifiers and three version readings. Its lighting controller paused scanning when saving individual colours in emulation. | The editor groups changes and previews motion locally. We use built-in effects for animation. The duration of any physical flicker remains unmeasured. [Firmware walkthrough](docs/architecture/firmware.md) |
| **Thirty addresses produced twenty visible lights.** Physical sweeps found ten on each bar. | The editor exposes the twenty mapped positions and models the diffuser separately. [Side-light map](research/SIDE_LIGHTS.md) |

## Inside the project

[![Key A maps to slot 9. Green at 37 percent becomes the three hexadecimal bytes 00 5E 00.](docs/images/key-a.png)](docs/architecture/architecture.md)

Start with the **[architecture guide](docs/architecture/architecture.md)** for the physical connections, deployment, logical boundaries and a complete interaction. Then follow one green key through the implementation.

| 01 · [Frontend](docs/architecture/frontend.md) | 02 · [Core](docs/architecture/core.md) | 03 · [Hardware](docs/architecture/hardware.md) | 04 · [Firmware](docs/architecture/firmware.md) |
| --- | --- | --- | --- |
| TypeScript, Three.js, input and rendering | Go, domain rules, queues and SQLite | Device discovery, commands and byte layouts | Evidence, emulation and open questions |

## Contribute

Start with a [reproducible issue](https://github.com/camilogo1200/glorious-core-community/issues) or a small pull request. Useful first projects include checking one key against the map, comparing idle windows at fixed brightness, or testing a missed connection in the simulator.

1. Record the layout, connection, firmware versions and steps. Separate what the app reported from what the keyboard did. Remove serial numbers, personal paths and raw logs.
2. Reproduce the behaviour offline where possible. Add a focused test in the feature or protocol package that owns it.
3. Run the checks below after the build. The browser suite uses Microsoft Edge, simulated hardware and an in-memory database. Leave firmware, generated bundles and binaries out of the change.

```powershell
go test ./...
go -C desktop test ./...
go -C desktop vet ./...
npm --prefix desktop test
```

**License** · The original code is licensed under the [GNU General Public License (GPL), version 3 only](LICENSE) (`GPL-3.0-only`). See [dependency notices](desktop/assets/NOTICES.txt) and [artwork provenance](design/splash/README.md). Third-party material and trademarks remain with their respective owners. This independent project is unaffiliated with Glorious.
