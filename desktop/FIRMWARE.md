# GMMK 3 PRO HE 75 Wireless ANSI firmware and battery investigation

> **B315 lighting follow-up.** A [second 1610 reference](../research/FIRMWARE_B315.md) matches the connected keyboard's USB descriptor and all three firmware versions. The original inventory and checksums below describe the earlier archive. Neither package was installed.

**The firmware images are available. Calibration is a sequence of device commands.** Keep Glorious CORE installed to run both procedures. Community 0.1.3 improved charge measurement and reduced repeated receiver requests. Version 0.1.4 adds an optional [two-minute wireless idle setting](../research/SLEEP.md). No update program, firmware write or calibration command was run during this investigation.

## What is installed on this PC

The inspected Windows installation is **Glorious CORE 2.1.24**, product identifier `GMMK3PROHE75WirelessANSI`. The Community project targets USB `3794:B315` and receiver `3794:B316`. CORE lists additional hardware revisions under the same product ID. It assigns different update IDs to the ISO layout. Identify the exact model and hardware revision before considering any firmware action.

| Location | What was observed |
| --- | --- |
| `%ProgramFiles(x86)%\Glorious CORE\Glorious Core.exe` | Electron host and several child processes. The app was running in the background. |
| `resources\app.asar` inside that directory | Main process, renderer, product mapping, HID handlers, calibration sequence and update URLs. No standalone keyboard image or calibration file was found among 2,953 archive entries. |
| `resources\app.asar.unpacked`, `DllSDK` and `resources\public` | Native modules, a mouse SDK and separate V3 executables for mouse, dock and dongle. The selected keyboard uses a separate downloaded updater. |
| `Driver\UAD_2024_1007` | Bundled Realtek USB audio installer, driver and service package. Files on disk do not establish which drivers were installed. Windows reported Microsoft USB, HID, keyboard and mouse drivers for the queried `VID_3794` interfaces. No matching Glorious service or scheduled task was found in the targeted inventory. |
| `%ProgramData%\Microsoft\Windows\Start Menu\Programs\Glorious CORE`, public Desktop | Vendor shortcuts remain available. |
| 32-bit `HKLM\Software\Microsoft\Windows\CurrentVersion\Run` | `Glorious Core` starts the installed executable with `--hide`. CORE's own saved startup flag was false. The separate machine entry explains why the app can still start. [Community's installer behavior](RELEASE.md#using-one-controller-at-a-time) |
| `%APPDATA%\Glorious Core\datastore` | `Devices.json` contains the model ID. `AppSettings.json` holds app preferences. Three observed standby entries in `DeviceProfiles.json` were enabled with a seven-minute delay. These are saved preferences, not a readback of the active board. The directory also contains `Macros.json`. |
| `%APPDATA%\Glorious Core\downloads`, `temp`, `userdata`, `logs` | Download staging, temporary data, user data and logs. No matching cached keyboard image or calibration file surfaced. CORE's startup code includes cleanup of the downloads folder. |
| `%APPDATA%\gmmkctl\keyboard.sqlite` | Separate Community settings and battery database. Only aggregate battery records were queried, in read-only mode. No stored samples were edited. |

This is a file and code-path inventory of an existing system. A complete before-and-after record of installation, update and calibration writes would require a separate instrumented install and a spare device. No profile or macro contents are included in this report.

## How CORE gets firmware

The installed package names [Glorious's production manifest](https://gloriouscore.nyc3.digitaloceanspaces.com/CORE2/versions-manifest.prod.json). Its keyboard entry pointed to a shared updater ZIP. In memory, the ZIP contained exactly `Glorious_upgrade_tool.exe` and `driver.proto`. The latter defines the interface between CORE and the updater. CORE stages them under its downloads folder and supplies separate device and receiver URLs. The updater is not part of the Community installer.

| Target | Official archive | Files and uncompressed bytes |
| --- | --- | --- |
| ANSI 75% wireless keyboard | [1610.zip](https://nyc3.digitaloceanspaces.com/gloriouscore/Glorious_Core/GMMK3_HE/1610.zip), 232,140 bytes | `usb.bin` 13,948, `rf.bin` 129,120, `nordic.bin` 54,392, `mled.bin` 34,292 |
| Matching receiver | [1733.zip](https://nyc3.digitaloceanspaces.com/gloriouscore/Glorious_Core/GMMK3_HE/1733.zip), 24,949 bytes | `usb.bin` 41,264 |

Both USB images contain the model string **GMMK 3 PRO HE Wireless (75%)**. The two files named `usb.bin` are different. The other filenames suggest radio and lighting components. Their processor assignments, flash layout and power behavior remain unverified. These are compiled images. No firmware source, build configuration or verified rollback method was identified.

**Do not treat these archives as an upgrade recommendation.** The manifest listed device `0103`, receiver `0001`, RF `200` and LED `103`. Its CORE application entry was `2.1.25`. Both firmware archives reported an October 21, 2024 modification date. Earlier [hardware notes](../README.md#status) recorded `KBv104` and `V106`. The version formats and hardware variants may differ. These values cannot establish upgrade direction. Let the official tool determine applicability.

Local copies of the two untouched archives are in `bin\firmware-reference\GMMK3PROHE75WirelessANSI`, outside the installer and source control. SHA-256 values below identify the exact bytes studied. They are not vendor signatures.

| Artifact | SHA-256 |
| --- | --- |
| Installed `app.asar` | `F3C249E786F8ED9375BD9D31F5202F7962EFBBD804B7AECB7E0D63560C276DB6` |
| Shared updater ZIP, inspected only in memory | `B599978EB14565396E604EB5E8315A2D1E508DD3936BD3EED24A3051C7E4C115` |
| Keyboard `1610.zip` | `D6E19B2E83A58DEEF55D7C03482A2178AAFC8F3039DE3A46D362460453798395` |
| Receiver `1733.zip` | `95E32932B546E7B80EAE22E6B8E6CBE175FD8785D82427A7ED5EC281CA693822` |

## Calibration

The [vendor guide](https://www.gloriousgaming.com/pages/guide-gmmk3-pro-he) describes the switch calibration tool and the need to calibrate after installing mechanical switches. CORE's renderer advances a guided sequence. Its main process maps the selected product to `GMMK3HEDeviceHandler`. The calibration handler pairs the first two operations with a 2.5-second timing argument, then accepts two subsequent stages. The UI also runs its own progress timer. A completed animation alone cannot prove success on the device.

The code path sends device reports. It does not expose a transferable per-key calibration file. Where the device persists its results, the confirmation required after each stage, and recovery after a disconnect remain unverified. Community should continue to defer calibration to CORE until those questions have been tested. No calibration or flashing operations were added to the Community protocol.

## What could affect battery life

Glorious [lists 24 hours over 2.4 GHz and 21 hours over Bluetooth for the 75% model](https://www.gloriousgaming.com/pages/guide-gmmk3-pro-he). These reference figures do not describe this particular battery or workload. [A community report on charge readings](https://www.reddit.com/r/glorious/comments/1hxs0xu/it_feels_like_gmmk_3_pro_he_is_a_scam/) and [a discussion about standby settings](https://www.reddit.com/r/glorious/comments/1nj3orc/new_gmmk_3_pro_he_no_sleep_settings_in_core/) describe symptoms. Neither isolates firmware current draw. The [official changelog](https://www.gloriousgaming.com/pages/development-changelog) also records earlier standby fixes and changes.

Three findings are worth separating.

1. **Measurement error is reproducible.** In the local 44-row CSV, 29 rows began with a disconnected status byte and repeated a cached 94%. Three more returned zero. Only 12 readings qualified. In the separate SQLite query, 57 of 72 receiver rows had the disconnected flag and three linked rows had zero. The two sources can overlap. Never sum them. The CSV had two short linked spans, 96% to 94% in 20 minutes and 93% to 90% in 30 minutes. There is too little evidence for a full-runtime estimate.
2. **Host activity is controllable.** The CORE 2.1.24 HE handler starts battery checks at ten-second intervals and normally moves to thirty seconds after about a minute. Community's tray samples every five minutes. The previous visible wireless editor also requested radio presence every three seconds. That request reads battery status. The [new presence code](discovery.go) limits those checks to once per 30 seconds while keeping physical unplug detection on the existing three-second UI tick. This cuts scheduled presence requests by about 90% in a continuously visible wireless editor. It can take about 30 seconds to report loss of the radio link. Manual refresh, the separate device picker and the tray monitor have their own schedules. No power saving has been measured.
3. **The first idle field drives the traced timer.** CORE reapplies the selected profile's idle time on initialization and writes `65535` into the deep-sleep fields for supported transports. The [RF firmware analysis and 31,360 emulated cases](../research/SLEEP.md) show that changing the deep fields has no observed effect on the tested counters or flags. The firmware also has a branch that sets both wireless idle fields to 120 or 1800. Lights turning off alone cannot establish low-power operation. Community does not change timers at install or sign-in.

[Community's charge filter](features/battery/domain/history.go) now excludes unlinked raw reports from charts, forecasts and notifications, including old and imported data. The raw view retains the evidence. The CLI also omits stale percentages from new CSV readings.

### Controlled follow-up

Use one board, receiver position, radio mode, firmware, starting charge, brightness and workload. Disconnect the charging cable. Record the beginning and ending linked readings using the same method for every run. Keep the keyboard away from the bottom of its charge range and stop if the link becomes unreliable.

| Comparison | Change only | Watch for |
| --- | --- | --- |
| Idle baseline | Both controllers closed versus Community in the tray, then CORE alone | Charge change over equal multi-hour windows, time until lights turn off and wake latency |
| Polling | Community tray versus visible wireless editor | Any difference beyond run-to-run variation |
| Lighting | Both light zones off versus fixed brightness with the same activity | Marginal cost of lighting |
| Standby | Current saved timeout versus a shorter supported idle timeout | Whether lighting turns off earlier and actual idle discharge changes |

Repeat each comparison in reverse order. Keep disconnected periods separate from active use. Record failed wakes and reconnects alongside percentage changes. Restore the original profile after testing. Only consider firmware changes after reproducing excessive drain with both controllers closed and establishing hardware compatibility and recovery on a spare unit.
