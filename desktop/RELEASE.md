# Glorious Core Community for Windows

The [locally built 0.1.7 x64 test installer](#build-a-test-installer) installs the app for the current Windows account. It is unsigned. This build has no public feed or release key and makes no update requests. To move from this test build to an update-enabled release, run that release’s installer once.

## Using one controller at a time

**Keep Glorious CORE installed and let Community start at sign-in.** Finish any firmware updates and calibration first. Leave **Start with Windows in the system tray** selected. After copying Community, Setup asks CORE to close and disables the verified vendor sign-in entry. The registered entry on this PC is machine-wide. Approving the Windows prompt affects all users. Community starts in the installing account only. CORE remains available in the Start menu.

### What we found

The reference PC has Glorious CORE 2.1.24 in `C:\Program Files (x86)\Glorious CORE`. The 32-bit machine-wide Run entry starts `Glorious Core.exe --hide` at sign-in. Four processes with that executable name were running. That count does not establish how many handles were open. A targeted check found no matching Glorious services, scheduled tasks or installed drivers by name or path. Other versions and accessories can differ.

Community talks directly to the supported keyboard and receiver. Its current functions do not require CORE running in the background. The [GMMK 3 PRO HE guide](https://www.gloriousgaming.com/pages/guide-gmmk3-pro-he) explains which Hall Effect functions, switch calibration, remapping and firmware maintenance use CORE. Community does not replace those tools. Its mouse cards are read-only. Consider other [Glorious devices](https://www.gloriousgaming.com/pages/software) and Windows accounts that depend on CORE launching automatically.

| Situation | Expected behavior |
| --- | --- |
| CORE installed and closed | Community can use the keyboard. Merely having CORE on disk does not reserve a connection. |
| CORE runs at sign-in, even hidden | Community stays available in the tray and pauses keyboard commands, discovery and background battery samples when it detects CORE. Quit CORE from its tray icon. |
| You need CORE for maintenance | Finish any LED test and pending writes, then quit Community from its tray menu. Run CORE, complete the firmware or calibration operation and quit CORE. Reopen Community. |
| CORE starts during editing | The editor displays a pause without discarding the session. After CORE exits, the pause clears automatically. Review any failed transfer before retrying and reopen the keyboard if the active profile changed. |
| You want to leave CORE running at sign-in | Clear the Community startup checkbox before installing. This skips the handoff. Clearing it later does not restore a previously disabled vendor entry. |

### Why sharing the keyboard matters

Both applications can address the same vendor HID collection. A battery request can intervene between another client's request and reply. The [keyboard code](../keyboard/keyboard.go) retries mismatched replies. A multi-report lighting update can be interrupted, and the next full per-key table can replace changes made by another controller. CORE can also rewrite sleep timers when it launches. These are reasons to avoid concurrent control. No destructive collision test was performed.

The applications store their own settings. CORE uses data under `%APPDATA%\Glorious Core`, while Community stores the original keyboard database at `%APPDATA%\gmmkctl\keyboard.sqlite`. Community cannot import CORE profiles or read the complete active lighting configuration back from the keyboard. See the [installed file inventory and firmware analysis](FIRMWARE.md).

### How Community enforces the pause

- The [process check](../keyboard/access_windows.go) takes a [Windows process snapshot](https://learn.microsoft.com/en-us/windows/win32/toolhelp/taking-a-snapshot-and-viewing-processes) before opening a command connection. It recognizes `Glorious Core.exe` and `GloriousCore.exe` regardless of case. An unavailable process list also blocks new opens. This covers the desktop, rebuilt CLI and diagnostics. A CORE instance in another session or running only for a mouse also pauses access. A renamed executable can escape name detection.
- The [Windows HID layer](../hid/hid_windows.go) requests exclusive read/write access for the command handle and closes it after the operation. Metadata queries remain shareable. [Windows sharing rules](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-createfilew) can reject a conflicting open. An operation already underway can finish. The check and the open are separate, and a cable and receiver are distinct endpoints. This cannot guarantee a machine-wide lock against every driver or third-party program.
- The [tray monitor](main.go) checks the process list every ten seconds and resumes battery monitoring when the pause clears. The visible picker and editor normally recheck every three seconds. The [desktop instance lock](shell_windows.go) prevents a second Community window from starting another monitor in the same Windows session. Offline previews and verification remain available.

### How the installer switches startup

The [Setup script](installer/core.iss) runs a temporary [Windows helper](cmd/corehandoff/main_windows.go) only after a successful install with the startup task selected. Interactive reinstallations reapply it. Silent upgrades with an existing `installed.txt` skip it so opening CORE for maintenance stays possible. A silent first installation cannot display an elevation prompt. Set up the machine entry interactively or use an account already running with administrator rights for that step.

1. **Identify CORE.** Look for the expected Inno registration, publisher, product, installation folder and executable. Match the exact executable with optional quotes and the known `--hide` argument or no arguments. Ignore unrelated Run entries. Unknown vendor registration or command formats require manual review.
2. **Request an exit.** [The helper](cmd/corehandoff/close_windows.go) matches the current Windows session, process path, window class and owner. It includes hidden top-level windows. It sends [WM_CLOSE](https://learn.microsoft.com/en-us/windows/win32/winmsg/wm-close) and waits up to ten seconds. It does not kill processes or close other users' windows. Known Glorious updater processes suppress this request. There is no reliable check for a calibration already in progress.
3. **Disable verified sign-in entries.** Save the exact command under `Software\Glorious Core Community\DisabledStartup` in the same registry hive and view. Recheck the original before removing just that value from `Software\Microsoft\Windows\CurrentVersion\Run`. The separate elevated invocation handles only machine entries and accepts no external path or registry data. Community itself keeps its per-user registration.
4. **Handle exceptions.** If permission is denied or CORE remains open, Setup explains the unfinished step. Use [Windows Startup apps](https://support.microsoft.com/en-us/windows/experience/startup-boot/configure-startup-applications-in-windows) and quit CORE from the tray. The runtime guard stays active.
5. **Restore if needed.** To use CORE at sign-in again, disable Community startup and enable CORE's startup preference in CORE. The original machine-wide command can also be restored by an administrator from the saved value after verifying that the path still belongs to CORE. Community uninstall leaves the backup in place and does not silently re-enable another product. Vendor updates or a later settings change can recreate startup entries.

## How sign-in and the tray work

The earlier GMMK Lighting build opened the editor immediately and stopped monitoring on exit. Launching it as-is at sign-in could display a splash, load the 3D view and trigger the one-time USB lighting repair. The [new Windows entry point](main.go) separates the background launch from opening the editor.

| Action | Result |
| --- | --- |
| Install | [Inno Setup](installer/windows.iss) checks for WebView2, copies the application to `%LOCALAPPDATA%\Programs\Glorious Core Community`, creates a Start menu shortcut and registers an uninstaller. Community requires no service. Changing a machine-wide vendor entry can trigger a separate administrator prompt. |
| Enable **Start with Windows** | Setup writes the value `Glorious Core Community` under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`. The command quotes the full installed path to `GloriousCoreCommunity.exe` and adds `--tray`. The checkbox defaults to on. |
| Sign in | Windows starts the app in the user’s session. The [tray](shell_windows.go) uses the existing copper keycap icon. The editor, WebView2 and splash stay unloaded. [Discovery](discovery.go) checks battery status at startup and every five minutes when there is one supported keyboard. Multiple keyboards require explicit selection. |
| Click the icon, choose **Open**, or launch from Start | Show the existing editor or create it once. A session-local mutex prevents duplicate monitoring and a Windows event requests the window. A duplicate `--tray` launch leaves it alone. |
| Close the window | Hide it and continue monitoring. Finish any active LED test first. Normal minimize still uses the taskbar. |
| Choose **Quit** | Stop the monitor, attempt to restore any temporary LED overlay, finish queued lighting work, close the databases and release the instance lock. A verified pending update can then run. |
| Upgrade or uninstall | Quit from the tray first. A newer installer reuses the same app identity, folder and task choices. Setup rejects older versions. Uninstall removes the installed app, shortcut and sign-in value. It leaves the user’s data in place. |

Quit other HID clients before editing. The CLI remains `gmmkctl`. The original SQLite files stay under `%APPDATA%\gmmkctl`. The live editor retains the old WebView2 profile at `%APPDATA%\GMMK-Lighting.exe` for the theme and splash selection. Verification, previews and CSV import bypass the tray and updater.

### Windows behavior behind these choices

- Microsoft’s [Run key documentation](https://learn.microsoft.com/en-us/windows/win32/setupapi/run-and-runonce-registry-keys) specifies a per-user sign-in launch and a 260-character command limit. Windows may delay startup. Users can disable it in [Settings → Apps → Startup](https://support.microsoft.com/en-us/windows/experience/startup-boot/configure-startup-applications-in-windows).
- Windows controls [notification area placement](https://learn.microsoft.com/en-us/windows/win32/shell/notification-area). The icon may appear in the hidden-icons menu. The app cannot guarantee a permanent position beside the clock.
- The installer checks Microsoft’s [Evergreen WebView2 registry values](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/distribution#detect-if-a-webview2-runtime-is-already-installed) before copying files. If the runtime is missing, install [WebView2](https://developer.microsoft.com/microsoft-edge/webview2/) and rerun Setup.
- Inno Setup documents [per-user installation](https://jrsoftware.org/inno-setup/documentation/topic_setup_privilegesrequired.htm), [preserving task choices](https://jrsoftware.org/inno-setup/documentation/topic_setup_useprevioustasks.htm), [detecting a running app](https://jrsoftware.org/inno-setup/documentation/topic_setup_appmutex.htm) and [updating through Setup](https://jrsoftware.org/inno-setup/documentation/topic_technotes.htm). Reusing the same installer keeps the app, Windows version information, shortcut and uninstaller together.

## Build a test installer

Use Windows x64, Go 1.26 or later, Node.js, npm and [Inno Setup 7](https://jrsoftware.org/inno-setup/downloads). Run from the repository root.

```powershell
npm --prefix desktop ci
.\desktop\installer\build.ps1 -Versioned
```

The [build script](installer/build.ps1) accepts `-Compiler` with the path to `ISCC.exe`. It also checks `bin\build-tools\inno`, standard installation folders and PATH. It reads [version.txt](version.txt), regenerates the Windows resources, builds the frontend and executable, checks the product metadata, compiles Setup and prints its SHA-256 hash. Outputs go to `bin`. Use a new three-part version for each release. The optional `-Versioned` switch gives the standalone executable its own versioned filename and packages that file. Setup still installs it as `GloriousCoreCommunity.exe`.

## Enable automatic updates for a release

An installed build needs an HTTPS release directory and a pinned Ed25519 public key. With both configured, Setup offers **Download and install verified updates automatically**. Clear the checkbox to use only **Check for updates…** in the tray. Rerun Setup to change the choice. The standalone executable does not check for updates.

1. Generate a release key once in a protected directory outside the project. Back up the private seed securely. The [release tool](cmd/release/main.go) only prints the public key. Keep that public key for every subsequent build.

   ```powershell
   $PublicKey = go -C desktop run ./cmd/release -init -key $PrivateSeedPath
   ```

2. Set `$Feed` to the HTTPS directory that will serve both files. A public GitHub Releases directory ending in `/releases/latest/download` is one possible source. Build with the same public key and stable feed URL for each release.

   ```powershell
   .\desktop\installer\build.ps1 -Feed $Feed -PublicKey $PublicKey
   ```

3. For distribution, apply Windows code signing to the app before packaging and to Setup before generating the manifest. The local script does not apply Authenticode signatures. Generate the signed manifest from the final installer bytes.

   ```powershell
   go -C desktop run ./cmd/release -key $PrivateSeedPath
   ```

4. Check that the printed public key matches the key embedded in the previous release. Publish the matching `GloriousCoreCommunity-<version>-windows-x64-Setup.exe` and then `windows-x64.json` together at the feed. Keep the private seed off the server and out of build artifacts.

The [update client](internal/update/update.go) checks 30 seconds after startup and every 24 hours while running. It verifies an [Ed25519](https://pkg.go.dev/crypto/ed25519) signature binding the product, platform, version and installer digest. Only a higher stable version is eligible. Downloads use HTTPS, a three-minute timeout, a 128 MiB limit and SHA-256 verification. The app rechecks the staged file before launching Setup. A failed check leaves the installed app running.

An automatic update can restart a tray-only session silently. After the editor has opened, even if hidden again, installation waits for **Quit** to avoid interrupting a keyboard operation. A manual check also stages the update for **Quit**. If installation fails, run the latest verified installer manually. Automatic rollback after a failed launch is still pending.

## Verify locally

The following opt-in tests use a temporary WebView2 profile, a disposable installation, a loopback HTTPS feed and a one-time signing key. The test installer substitutes a private test registry key for the real Run key and suppresses shortcuts and post-install launches. It replaces a stand-in older payload with the built executable. It checks startup arguments, upgrade choices, downgrade rejection and removal. No real keyboard is needed.

```powershell
$env:COMMUNITY_TEST_TRAY = '1'
$env:COMMUNITY_TEST_ISCC = (Resolve-Path .\bin\build-tools\inno\ISCC.exe).Path
$version = (Get-Content desktop\version.txt -Raw).Trim()
$env:COMMUNITY_TEST_PAYLOAD = (Resolve-Path ".\bin\GloriousCoreCommunity-$version-windows-x64.exe").Path
go test -count=1 ./...
go vet ./...
go -C desktop test -count=1 ./...
go -C desktop vet ./...
npm --prefix desktop test
```

With the reference CORE 2.1.24 installation and its original startup entry still present, the following opt-in checks identify the current product, process and window without changing them.

```powershell
$env:COMMUNITY_TEST_RUNNING_CORE = '1'
$env:COMMUNITY_TEST_CORE_2124 = '1'
go test -count=1 -v ./keyboard ./hid
go -C desktop test -count=1 -v ./cmd/corehandoff ./internal/update
```

### Local verification for 0.1.7

The [side light preview](features/lighting/ui/diffuser.ts) estimates how the colours of ten individual LEDs mix on each bar. The keyboard model, case reflections, desk glow and clickable preview strips use this estimate. The numbered dots still show the individual colours. All 20 editable positions, saved settings and USB encoding remain unchanged.

The [three observed patterns](../research/SIDE_LIGHTS.md#adjacent-colours-and-diffusion) informed the spread. Regression tests cover red and blue mixing, shifted green highlights, uniform colours, a single lit position, a black override and isolation between bars. The packaged WebView2 check, native tray test and isolated installer upgrade passed. No live lighting changes were made during verification.

| Windows x64 build | SHA-256 |
| --- | --- |
| Installer `bin/GloriousCoreCommunity-0.1.7-windows-x64-Setup.exe` | `B4924533E581FE92206C5172760FD974DA2C955F5C4EABDC215EBAD7AD733575` |
| Standalone `bin/GloriousCoreCommunity-0.1.7-windows-x64.exe` | `06612DB2B0349636A5741F8035AA1653F9A005C2DB1910126A42114A0098957F` |

### Local verification for 0.1.6

The [20-position USB sweep](../research/SIDE_LIGHTS.md) established the side LED addresses on LEDv104. Go tests checked the RGB and mode bytes, zone power, key and badge isolation, profile upgrades and restoration. Edge tests clicked all 20 positions on the top-view model and queued 20 different colours. The production WebView2 check, isolated installer upgrade and native tray tests passed. These checks used simulated or offline lighting. The new editor has yet to be tested live on the keyboard.

The x64 installer SHA-256 is `F4E3787CE3E6AB1F1F17B5B0581FAEB00197D248106F119BFFEE5949878BA135`.

### Local verification for 0.1.5

The desktop app now explicitly darkens both side bars when switched off and releases all 30 side slots when switched back on above 0%. Go tests verified the generated reports with and without custom keys and a badge. Edge tests covered both switches, linked Static and Wave effects, and persistence after reload. The production WebView2 check and isolated installer test passed. The native tray test encountered a temporary WebView2 directory cleanup error, then passed three consecutive runs. No live lighting writes were made. The x64 installer SHA-256 is `E988BC7F3072DE712C8F9C4B9E0BFDBA17D4E1D12C41BD7CA18A8B657B1866A4`.

### Local verification for 0.1.4

The [RF timer analysis](../research/SLEEP.md) informed the optional two-minute edit in Power → Sleep. Go and headless Edge tests used simulated hardware to verify the two wireless idle settings, preserved deep and USB values, and single-step restore. The native tray, isolated installer and local update tests passed. The production app passed its offline WebView2 check. No physical timer write, firmware update or battery life test was performed. The x64 installer SHA-256 is `D4DED2B77640FE25B9857550D01B2F09401DFD227974241D833963243A365FA5`.

### Local verification for 0.1.3

The helper matched the installed vendor command and one hidden main window across four processes. A private registry tree and hidden test window exercised backup, disabling, repeat runs and the close message. Test installers replace the helper with a log marker. The tests confirmed handoff on fresh install, skipping it on a signed silent upgrade and opting out on initial setup. Native tray, automatic scheduling, downgrade rejection, Community removal, battery history, presence polling, browser and WebView2 checks passed. Actual CORE and its startup registration were unchanged.

## Before public distribution

- [ ] On a disposable machine, verify a real CORE exit, UAC approval and cancellation, sign-in and startup restoration for multiple users. Test a physical board and receiver.
- [ ] Configure the feed for [this repository](https://github.com/camilogo1200/glorious-core-community), link the project and protocol notes from Device, and publish tagged releases with release notes and checksums.
- [ ] Configure Authenticode signing and verify the publisher on clean systems. Test recovery and rollback if the new executable fails to open.
- [ ] Verify real sign-out and sign-in, tray overflow and Explorer restart on a clean Windows account.
- [ ] Upgrade between two published versions and confirm that profiles, Wave calibration, appearance, sleep settings, notification preferences and battery history survive.
