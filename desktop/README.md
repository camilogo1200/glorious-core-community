# Glorious Core Community for Windows

Glorious Core Community is an independent Windows app for the GMMK 3 PRO HE 75 Wireless ANSI. The Wails executable embeds the Three.js renderer, Blender mesh, controls and SQLite driver. The editor requires WebView2 and WebGL 2.

## Installation and system tray

Run the [Windows x64 test installer you built locally](RELEASE.md#build-a-test-installer). It installs for your Windows account. Leave **Start with Windows in the system tray** selected to launch at sign-in. At the end of setup, you can start the app in the tray immediately. You can also run the [standalone executable](#build-and-test) without registering it for startup.

- **Open** the app from Start or click the copper keycap beside the clock. Check the hidden-icons arrow if you cannot see it. A second launch brings back the same editor.
- **Close** hides the window. Battery checks continue. Stop an active LED test first so the original lighting can be restored.
- **Quit** from the icon’s right-click menu exits the app. Use this before an upgrade, uninstall, or a hardware test with the CLI or Glorious CORE.
- To disable sign-in startup later, open **Settings → Apps → Startup**. If you opted out during installation, rerun Setup to register it.

Sign-in skips the splash and 3D editor. With one supported keyboard connected, the tray checks battery status without applying lighting or sleep changes. With several keyboards, open the editor and choose one. A direct launch can still show your chosen splash.

This test build is unsigned and has no public update source. To upgrade, quit the app and run a newer installer. A future build with a configured feed can install signed updates automatically. Setup leaves local profiles, preferences and history in place on upgrade and uninstall.

### If Glorious CORE is installed

Finish any firmware update or calibration first. With **Start with Windows in the system tray** selected, Setup asks CORE to close, backs up its verified sign-in command and disables it. On a machine-wide installation this affects all accounts. Windows may ask for administrator approval for **CommunitySetupHelper.exe**. Community itself starts only for the installing account. Clearing the startup checkbox leaves CORE alone.

CORE stays installed. For firmware or switch calibration, finish any LED tests, quit Community from its tray menu and open CORE from Start. Quit CORE before returning to Community. Reopen the keyboard and review settings if the active profile changed.

Community pauses keyboard access and battery checks while CORE runs and resumes automatically when it exits. If Setup cannot close CORE, quit it from its tray icon. If Windows denied the startup change, rerun Setup with startup enabled or turn off **Glorious CORE** in **Settings → Apps → Startup**. See [how Setup handles startup](RELEASE.md#using-one-controller-at-a-time) and the [firmware and battery investigation](FIRMWARE.md).

## Choosing a device

The app opens a single supported keyboard automatically. With more devices connected, select a card to open it. Reopen the picker from the keyboard menu in the upper left with **All devices…**. Unplugging the selected keyboard returns to the picker once pending edits, tests and dry run have finished. With no keyboard, **Search again** checks the connections immediately. The picker also checks for changes every three seconds.

- USB opens **Lighting** for the selected GMMK 3 PRO HE 75 Wireless ANSI. The 2.4 GHz receiver opens **Power** when it reports a live radio link and a positive charge estimate. The picker checks the link on each scan. Switching off the wireless keyboard removes its card even if the receiver stays plugged in and remembers the last charge. Lighting and sleep changes require USB. A mouse card opens a read-only summary. A dash means the battery level is unavailable.
- One USB cable and one receiver can belong to the same keyboard. When a serial number is missing, the picker groups them by default. If they are two keyboards, open **Connection help**, enable **Receiver belongs to a second keyboard** and click **Done**. A sleeping wireless board may need a key press before a new search.
- The first keyboard keeps the original database. Additional keyboards get separate local databases. Windows can identify a device without a serial number by its USB port. Moving it to a different port can make it appear as a new device. Rename keyboards under **Device** to distinguish otherwise identical cards.
- Run `GloriousCoreCommunity.exe --preview-devices empty` to inspect the empty state without opening hardware. Replace `empty` with `mixed`, `pair`, `mouse` or `three` to inspect the sample cards. The examples use temporary data.

## Splash screen

Click **Glorious Core Community** in the upper left of the device chooser or open **Device → Appearance → Splash screen**. Pick one of the [six designs](../design/splash/README.md) and select **Preview** to see it at window size. Click the image or press Escape to return. **Save** remembers your choice on this computer. Turn off **Show at launch** to skip the splash without losing the selection.

The default is **Nocturne**. The splash closes after three seconds or immediately on a click or Escape. Device discovery continues in the meantime. All artwork is embedded in the app.

The [Windows icon](../design/icon/export.go) and the device chooser keep the Nocturne copper keycap when you change the splash screen. Go links the matching `icon_windows_*.syso` resource automatically. To regenerate the icon files after replacing the [source PNG](../design/icon/nocturne.png), run `go -C design/icon run .` from the repository root before rebuilding the app.

## Editing

- To explore without accessing a device, launch `GloriousCoreCommunity.exe --preview`. This uses a separate local database.
- For live editing, close Glorious CORE and select the keyboard connected by USB. Use **Top** or **3D**. Click a key or press its key while the application has focus. Reserved shortcuts, Fn and keys handled by Windows or the web view can be selected by clicking. No global keyboard hooks are registered.
- Pick a colour or use the custom colour control. Drag the brightness slider or use its arrow keys to select any integer percentage. The six shortcuts select 0, 20, 40, 60, 80 and 100%. Turn the individual switch off to follow the current **Keys** effect. Switch it on again to restore the saved colour. For a single dark key keep the individual switch on and choose 0%. **Use key backlight** or **Forget saved colour** removes the individual setting.
- Changing the effect under **Keys** clears every saved key override, including inactive ones. **Undo last change** restores the effect and overrides together. Selecting the same effect, changing brightness or speed, or editing the side lights, badge or an individual key keeps the other key settings.
- **Keys** controls the base key effect, **Side lights** controls both bars and **Badge** controls the badge strip. Keys and individual side LEDs support Static and Breathing. The seven zone effects use the firmware's built-in choices. Their timing and colours in the 3D preview are illustrative.
- To edit one side LED, click a spot on the keyboard or open **Side lights** and select **Left** or **Right** 1–10. Position 1 is at the top near the function keys. A ring around a colour dot marks an active individual setting. Use the palette, custom colour picker and brightness slider as you would for a key.
- The numbered dots show the individual colours. The narrow strip next to each column shows the combined light, even if the keyboard hides that bar in 3D. Click anywhere on the strip to select the corresponding LED. Alternating red and blue dots should give a mostly purple strip. Blending changes only the preview. The app saves and sends each colour separately.
- Turn the individual switch off to follow the bar while remembering the colour. **Use side lights** or **Forget saved colour** removes the setting. To keep just one LED dark, leave its individual switch on and set it to 0%. Turning the whole zone off or down to 0% temporarily darkens both bars.
- When **Caps Lock** is on, the preview shows the key in steady red and both bars blinking red, even with **All lights** off. It reads the Windows toggle and estimates blink timing locally. Your colour settings, switches and undo history stay intact.
- To light the physical key too, select the USB keyboard and enable **Device → Keyboard lighting → Caps Lock key**. This is optional for each profile. The app needs a matching saved USB snapshot to restore your lighting. If one is missing, review the settings before using **Reapply lighting**.
- Leave Community running with that keyboard selected. Hiding the window is fine. The app follows the Windows Caps Lock state, including changes from a mapped mouse button. The keyboard can store these writes and handles the blinking itself. Turn off Caps Lock before starting a dry run or LED test.
- With **All lights** off on the B315 keyboard with KBv104, Community prepares the red key and bars behind the Off preset when you select the keyboard or enable the option. Allow a few seconds for **Sent via USB**. Each toggle then needs only one lighting command. Very quick presses can still wait for the previous command to finish. With any lighting zone enabled or on other revisions, a toggle sends the full table and can take several seconds.
- Disabling the option or choosing **Quit** restores the saved table, even while the red key is hidden. Allow the transfer to finish before unplugging or switching controllers. If you change lighting with onboard shortcuts, the hidden red key may become visible.
- If USB disconnects during an update, the keyboard can retain the indicator. Reconnect and select the same profile to restore a matching snapshot. If you have unsent changes, review and reapply your lighting. A factory reset clears the opt-in.
- Select **Side lights** again to edit both bars. Changing its effect clears the individual side settings, including inactive ones. **Undo last change** brings them back. Changing the **Keys** effect preserves all side settings.
- To check **Side lights**, set the bar brightness above 0%, toggle off, wait for **Sent via USB**, then toggle on. Allow a few seconds for each transfer. Both switches preserve the saved effect. The app resends the entire table of individual lights, so it can replace changes made in other software.
- Controls send edits automatically. The preview updates when the domain validates the edit and saves it in SQLite. It stays responsive during the slower USB transfer. A single worker waits 135 ms for edits to settle and sends the most recent state. A failed USB transfer leaves the settings on disk. **Reconnect USB** checks the profile and retries pending changes during this session.
- Opening the app loads the local configuration for the current profile. The first view uses the local default. There is no known query for the active lighting, so changes made in CORE or with shortcuts cannot be imported from the keyboard. The CLI's `state.json` is separate. **Sent via USB** only confirms the transport.
- A one-time repair handles profiles saved by older builds that sent disabled custom colours as black LEDs. If the saved lighting matches the last unversioned USB snapshot and it contains disabled key colours, the app resends the per-key table on the matching USB profile. It preserves active custom colours and the badge and leaves both zone effects alone. The app records the encoding version after a successful transfer.

## Keyboard recovery

Connect the GMMK 3 PRO HE 75% directly by USB, switch to wired mode, and quit Glorious CORE from the tray. Open **Device → Keyboard recovery**. Finish LED tests and pending changes and leave dry run before using either action.

- **Reapply lighting** replaces the active profile’s key, side, badge and individual lighting with the settings shown in this app. Check that lighting is enabled and brightness is above zero first. This overwrites any lighting set outside Community. Key bindings and sleep timers stay intact.
- **Factory reset…** is a last resort. Back up any custom profiles first. Expect to lose all profiles and settings on the keyboard. Check the keyboard name, acknowledge the warning and choose **Reset via USB**. Keep the cable connected. Once the request is sent, choose **Back to devices** and select the keyboard again. Check typing and the LEDs. Local lighting and history are preserved. Use **Reapply lighting** if you want to put a local profile’s lighting back on the board.

If the keyboard cannot answer USB requests, the device picker’s **Connection help** includes the physical reset. Hold **Fn + Esc**, then also press **F1 + F3 + F5**. Keep all five keys held for about **10 seconds**. This also restores factory defaults. See the [Glorious GMMK 3 PRO HE guide](https://www.gloriousgaming.com/pages/guide-gmmk3-pro-he) and [GMMK 3 support FAQ](https://glorious.ladesk.com/266984-GMMK-3-All-Variants---FAQ).

### USB reset limits

The installed Glorious CORE 2.1.24 maps USB `3794:B315` to its GMMK3HE handler. Its `resetAllProperties` uses `PrepareReset` to send a 65-byte feature report with a zero report ID, opcode `0x02`, six zero parameters, checksum `0xFD` and zero padding. Community uses just this reset request and the five-second wait. CORE separately sets a polling rate and restores parts of other profiles from its own storage. Community leaves those steps out and never simulates keypresses.

The app checks the selected USB path and active profile again, then sends the request once. It does not retry the reset or replay old lighting automatically. USB success only confirms the transfer. The report and confirmation flow have been tested offline. The firmware’s response and equivalence to the physical shortcut still need hardware verification.

## Keyboard preview

Clay, Graphite and Silver share a polished aluminium knob and a gold badge with the Glorious emblem above its LED strip. The key labels switch between dark and light ink based on keycap brightness. **Device → Appearance → Change keyboard look** lets you customise the individual materials.

### Ripple and All lights

**All lights** enables the saved effects. With **Keys → Ripple** and the default multicolour **Glorious** side preset, the keys and both bars light up as you type and fade to dark between presses. A static badge or individual colours can stay lit. The side tile shows **Follows Keys**. Turn on **Cycle** under **Keys** for multicoloured ripples. For continuous light, choose **Static** or **Wave** under **Keys**. Changing the key effect clears individual key colours and can be undone.

The preview reacts to key presses handled by the focused Lighting editor. Clicking a key only selects it. The spread, fade and cycling colours are estimates. The [LEDv104 firmware check](../research/verify_b315.py) reproduces the idle state and both bars responding to a simulated A press without accessing USB.

### Wave timing

Select **Keys**, choose **Wave** and enable **Cycle**. Leave Esc under the main effect. In Top view, follow a single red band. On the tested LEDv104 unit it moves left to right. At Esc, red is followed by orange and yellow. When Esc is red, 6 and 7 look blue or purple and Delete looks orange.

- At **0% speed**, the default preview period is **4.725 s**. The preview retains previously saved timing preferences and estimates unmeasured speeds. Its starting position can differ from the keyboard because USB does not report the live animation position.
- With multicolour Wave on the keys and multicolour Glorious or Wave on the bars, each bar shows one colour along its length. At 0% speed the left bar reaches red about 0.30 seconds before Esc. The right reaches red about 0.075 seconds after Esc. Other speeds retain the earlier estimates. Bar power and brightness remain independent, and changing one key does not recolour a bar.
- `GloriousCoreCommunity.exe --preview-wave` opens a standalone Top view of the slowest Wave for comparison. It has no USB access and uses an in-memory database. Changes there are temporary.

### What the recording established

The first recording showed about 66.2 seconds over 14 cycles. The second 99-second recording showed the screen together with the keyboard. Matching colour changes around Delete over 13 cycles and on the left across 18 cycles gave 4.724–4.726 seconds per cycle. The recorded preview used 4.751 seconds, adding about 0.26 seconds of lag over ten turns. On the first pass Esc reached red around 3.69 seconds on the device and 4.5 seconds on screen. The red crossings at the top and bottom of each diffuser matched within a frame. Red passed the right bar at approximately 60.47, 65.20, 69.93 and 74.63 seconds, and the left at 88.43, 93.16 and 97.89. These are optical estimates. Camera exposure, colour response and the timing of the initial click affect the visible match.

The [preview model](features/lighting/ui/wave.ts) groups the 80 keycaps into 15 colour columns. For example, 1, Q, A and Z change together despite the staggered rows. The small phase gaps between 1 and 2, 6 and 7, and Minus and Equal repeat across the board. Separate hue curves model the cap legends and the diffusers on the bars. The [render tests](test.mjs) compare the lamp texture with recorded colour samples and check the timing, individual edits and brightness. These visual offsets do not change hardware addresses or send animation frames to the keyboard.

## Checking LEDs

Enable the relevant zone, select a key or side LED and choose **Test LED**. Side lights must be above 0%. The test cycles through red, green, blue, yellow, cyan, magenta, white and amber. Each colour uses six levels. Record the actual result before advancing. At zero brightness a dark LED is expected. For a different colour, set **Observed** before clicking **Other colour**. The check leaves the saved configuration unchanged. Stopping, completing the last step or closing normally attempts to resend the saved overlay. A disconnected keyboard cannot be restored until communication resumes.

Only the chosen key or side LED is edited. Each USB update replaces the complete per-key table, including previously saved overrides. Unrecorded customisations from other software can be lost. The existing battery logger and Glorious CORE should stay closed during live checks.

### What has been verified

| Check | Result |
| --- | --- |
| Key addresses | All 80 key codes and their unique hardware slots match the installed CORE 2.1.24 mapping. |
| Encoder | 80 keys × 8 colours × 6 levels cover 3,840 offline cases and 46,080 generated reports. Unit tests also cover all integer percentages and RGB triples split across pages. |
| Desktop | Native WebView2 verification checks rendering and the Wails state bridge in memory. Browser tests run the Go controllers with SQLite in memory and a simulated device. Go tests close and reopen a real SQLite file, verify independent profiles and exercise transport failures. |
| Physical device | KBv104, LEDv104, USB 3794:B315. The initial green ramp on A, a red A and single-zone blue and green controls produced no visible illumination. A separate paired test sent blue to both zones, red to A, restored the saved overlay and sent both zones off. USB returned success, but the user saw no light during the paired test either. Optical verification of the full matrix remains pending. |

### Test after a hardware reset

The user reported that RGB returned immediately after the hardware reset. A temporary static red override on A at 100% was sent via the same USB adapter used by the desktop app, then removed after 90 seconds. A subsequent test sent lights off, requested red at 100% on all keys for 12 seconds and used a black background for an individual sweep from Escape to ArrowRight. The sweep covered 80 distinct addresses in reading order. All 960 per-key feature writes completed without transport errors. The saved overlay was resent and both zone commands were set to off. The test did not overwrite the desktop app's saved profile.

During a second run with saved overrides excluded, the operator saw a single red key advancing across the physical keyboard. This confirms individual lighting on this unit after the reset. It does not establish that every physical key matches its address or that every colour and brightness level is correct.

### Physical check of disabled individual colours

On profile 1 with LEDv104, the 3D view showed V and Minus following Glorious while the physical keys stayed dark. The last USB snapshot predated the fix. Resending just the twelve per-key reports released both keys without resetting the keyboard or changing the base effect. The operator confirmed the following steps individually on the physical device.

| Operation | Observed result |
| --- | --- |
| Set V to magenta and Minus to red, both static at 100% | Both colours appeared while the other keys animated. |
| Disable the individual colour on V only | V rejoined Glorious and Minus stayed red. |
| Change the key effect to Breathing and clear all key overrides | All keys pulsed together, including V and Minus. |

The diagnostic then resent the saved Glorious configuration. The badge retained its own Breathing mode in all three transfers. The hardware diagnostic used the desktop USB adapter while the open view retained its saved settings. A separate simulated-device browser test covers the same edits and the status shown during repair.

### Static multicolour preview

On this keyboard, **Static** with **Gradient** enabled holds a fixed rainbow across the keys. The profile keeps the existing `cycle` field for compatibility. The [preview](features/lighting/ui/preview.ts) uses the same 15 staggered colour columns for Static and Wave. The following bands were observed on LEDv104.

| Static colour | Keys |
| --- | --- |
| Red | Esc |
| Orange | F3, 4, R, F, V |
| Green | F6, 7, U, J, M |
| Teal | F8, 9, O, L, period, right Alt |
| Blue | F10 |
| Blue-purple | Backspace, Enter, Delete, Page Up, Page Down, End, Right Arrow |

Unmeasured columns use interpolated hues. The transport cannot read live LED colours or animation timing, so moving presets run on the preview clock.

With the standard multicolour Glorious preset on the side lights, **Static** on the keys also holds the bars steady. The left bar is red and the right bar is blue-purple with **Gradient** enabled. The preview uses the base colour at each edge, so a per-key edit cannot change the whole bar. The side lights keep their own power and brightness. The app shows **Follows Keys** while this link is active and preserves the saved side preset. The badge keeps its own effect.

The [diffuser model](features/lighting/ui/diffuser.ts) mixes neighbouring LEDs in linear RGB after applying brightness and animation. It treats each bar separately and normalises the mixture at both ends to keep solid colours uniform. The 3D model, reflected light and narrow preview strips use the same mixture. The spread approximates the [three physical tests on LEDv104](../research/SIDE_LIGHTS.md#adjacent-colours-and-diffusion). It has not been calibrated against measured light levels.

The [preview tests](test.mjs) use the actual mesh slots to check all 80 key colours and 20 side positions over time. They also check independent side effects, the transition from Wave back to Static and the blended patterns on each bar.

### What Apply does in CORE 2.1.24

The installed lighting screen's `onSave` compares the edited preset and per-key table against the profile. It calls `setPresetLighting` for a changed preset and `setPerKeyLighting` for changed overrides, in that order. The property update handler calls the corresponding GMMK3HE device method. The [captured static blue preset](cmd/ledcheck/testdata/core-blue.txt) contained two 65-byte outgoing reports 559 ms apart. All 130 bytes matched the earlier blue test in ledcheck. The operator confirmed the board remained dark in CORE as well. No separate commit or profile change appeared in this lighting path. The capture is at the application's HID call boundary. It cannot confirm the bytes on the bus or their optical effect.

CORE's local profile still showed Glorious Mode after saving static blue. In 2.1.24 the lighting screen omits the preset's third argument. The renderer defaults `propertyChanged` to an empty string and forwards it to the HE handler as `updateCurrentProfile`, which skips its conditional local save. For an exact colour comparison use the captured bytes and explicit settings. The JSON profile may be stale.

| Part | USB sequence |
| --- | --- |
| CORE preset | 0x07 for keys, 550 ms, 0x08 for side bars, 550 ms. CORE uses the same effect for both. This app supports separate zones and sends only changed zones, keys first when both change. |
| Individual lighting | Wait 750 ms, then send nine 0x0C pages of 56 RGB bytes with 150 ms pauses, then three 0x51 pages of 56 modes with 100 ms pauses. The checksum covers the header. |
| Modes | 0 inherits the preset, 1 is static, 2 is breathing. A static RGB triple of zero requests an unlit key. |
| Brightness | Presets have 20 firmware steps. Per-key brightness is baked into each RGB channel using the nearest integer to channel × percentage / 100. A green channel of 255 at 37% becomes 94. |

CORE reserves entries 128–157 of its 168-entry lighting table for both bars and 158 for the badge. Community sends a zero-brightness side preset and static black in all 30 side entries when the bars are off or at 0%. Turning them on above 0% restores the preset and all active individual colours. Other entries inherit the preset.

The [physical sweep on LEDv104](../research/SIDE_LIGHTS.md) identified ten positions per bar. Entries 128–137 run down the left bar and 138–147 run down the right. Entries 148–157 produced no visible light. The desktop editor uses only the first 20 entries for individual colours. The separate [sidecheck utility](cmd/sidecheck/main.go) can test each address over USB.

The [3D view](features/lighting/ui/materials.ts) uses 102 light samples, with 80 under keys, 20 along the bars and two on the badge. An overlay takes about 2.4 seconds plus connection checks. Use firmware effects for motion. Rendering a moving wave on screen is independent from sending animation frames to the device.

### Comparing an Apply offline

The installed application's ordinary log files did not contain the HE handler's outgoing reports. [capture-core.mjs](cmd/ledcheck/capture-core.mjs) launches the existing installation with its output connected to a filter. Quit CORE from its tray menu first. Only one instance can run. Close other HID clients. From the desktop directory run `node cmd/ledcheck/capture-core.mjs`. Leave this process running until you quit CORE. The filter records outgoing lighting messages, the send result when available, and only the opcode and size for other commands. It does not store keyboard input or the general application console. The local log is written under `test-output`. These are the buffers logged by the application before it calls its HID library. They do not prove the firmware displayed the requested colours.

After one save, wait for CORE to finish writing its local profile. Use a log excerpt with the outgoing lighting reports from that save only. From the desktop directory run one of the following.

```powershell
..\bin\ledcheck.exe -compare cmd\ledcheck\testdata\core-blue.txt -part preset
..\bin\ledcheck.exe -compare lighting.txt -profile 1 -part preset
..\bin\ledcheck.exe -compare lighting.txt -profile 1 -part overlay
..\bin\ledcheck.exe -compare lighting.txt -profile 1 -part both
```

The profile option reads just the lighting fields from the installed application's saved profile 1, 2 or 3. Without that option, the reference is static blue at 100% brightness and 50% speed, with a red A at 100%. A preset change emits two reports, an override change emits twelve and a combined change emits fourteen. The comparison skips other opcodes, reports the first different byte and rejects incomplete input. It never opens a device or replays the log.

## Power and Device

Open **Battery** in the toolbar for a glance at the most recent charge estimate or the raw readings. **Power → Battery** shows today, the last seven days or the period since the latest recorded full charge. The amount reported by the receiver is provisional. Cable status alone cannot establish remaining charge. Receiver reports marked disconnected, even those with a cached percentage, stay in raw history and are excluded from estimates and alerts. Zero, failed and stale readings are also excluded. **Check now** requests another sample. Pausing history stops new database entries while keeping live checks and reminders available. Clearing history requires confirmation and preserves the profile and preferences.

Battery monitoring runs every five minutes unless CORE is running. While the wireless editor is visible, separate radio presence checks run at most once every 30 seconds. Physical unplug checks continue every three seconds. Selecting a keyboard also triggers a check. Local reminders cover the 20% and 5% thresholds and a return to 100%. Windows notification delivery depends on OS settings. The app also shows an in-app notice. A low estimate never switches off the keyboard. No typing activity is captured. USB duration counts consecutive cable observations. The remaining-time estimate needs a continuous wireless discharge of at least two percentage points over at least 30 minutes, with no long gaps. Runtime comparisons use the saved key backlight level and wireless discharge at that level over the last seven days. These are estimates, and the keyboard cannot report per-component consumption.

**Power → Sleep** reads the current settings over USB. **Set both to 2 min** changes the two wireless idle settings together. It preserves the deep and USB fields. Choose 2.4 GHz, Bluetooth or USB for individual edits. The [archived firmware](../research/SLEEP.md) uses the first idle field in the timeout paths tested and may ignore individual changes to the second field. The archived handler leaves USB fields untouched. USB edits can therefore fail verification. **CORE default (65535)** is the stored deep value. No timed effect was observed for it.

Each edit is an immediate, experimental settings write. Community checks the active profile and existing values, sends the full report and compares the readback. **Restore previous timers** reverses the last verified change during the same session while the values still match. Record the original values before disconnecting or closing the app. Glorious CORE can overwrite timers on launch. No timers are applied at sign-in.

**Device** shows firmware, connections and recent control traffic. The activity log holds up to 200 frames in memory and can be paused or cleared. **Dry run** uses the same lighting encoder, labels simulated frames, blocks timer writes and discards temporary lighting edits when switched off. Battery monitoring and device inspection can still read hardware. **Change keyboard look** sets the preview materials for the keycaps, top and bottom cases, knob and badge. The device label and custom palette are local app preferences. **Use profile finish** returns to the finish saved per profile. The keyboard menu also opens discovery. The editor controls the selected GMMK 3 PRO HE 75 Wireless ANSI.

See the [Windows release guide](RELEASE.md) for manual upgrades, signed update feeds and local tests.

## Architecture and storage

Start with the [system architecture](../docs/architecture/architecture.md) and [frontend walkthrough](../docs/architecture/frontend.md). The app includes the [keyboard model](assets/clay.glb). To rebuild it, use [keyboard_clay.py](../design/3d/keyboard_clay.py) with `--save-blend` and run [export.py](export.py) in Blender on the resulting scene. Normal builds use the checked-in model.

| Feature | UI and ViewModel | Domain and ports | Adapters |
| --- | --- | --- | --- |
| Lighting | [Controls and 3D view](features/lighting/ui) | [Editor, diagnostics and ports](features/lighting/domain) | [SQLite and USB](features/lighting/data) |
| Battery | [History and chart](features/battery/ui) | [Sampling, reliability and ports](features/battery/domain) | [SQLite, CSV and sensors](features/battery/data) |
| Device | [Settings, discovery and timers](features/device/ui) | [Preferences, schedule and ports](features/device/domain) | [SQLite, activity and hardware](features/device/data) |

Each feature is a vertical slice. The TypeScript view binds to an observable ViewModel. Each ViewModel uses a typed interface implemented by its own Wails client. Each Go controller maps transport objects to use cases on a domain interface. The domain owns its storage and device interfaces. Data adapters implement them. [main.go](main.go) connects the Go dependencies, and [frontend/main.ts](frontend/main.ts) assembles the views. The three feature controllers expose the workspace operations through Wails. The UI cannot send arbitrary USB reports or SQL.

### Following an edit

1. The [lighting ViewModel](features/lighting/ui/viewmodel.ts) captures the target key or zone at the moment of input. It serializes requests and only coalesces consecutive slider events on the same control and target.
2. The [lighting controller](features/lighting/ui/controller.go) passes a typed command through the [Editor interface](features/lighting/domain/ports.go). The [domain rules](features/lighting/domain/edit.go) compute the next profile, including which custom colours to retain.
3. The [service](features/lighting/domain/service.go) saves the desired profile before publishing its snapshot. It manages undo, retry and pending USB changes. [LED diagnostics](features/lighting/domain/diagnostic.go) keep temporary overrides separate and block edits until restoration succeeds.
4. [UI projection](features/lighting/ui/dto.go) and [USB encoding](features/lighting/data/device.go) both use the same domain decision for active keys. Inactive presets remain available to the editor. [Storage records](features/lighting/data/record.go) retain the existing JSON format independently of the UI.
5. The [battery domain](features/battery/domain/history.go) samples the two links, classifies readings and keeps each timestamp together when paging. Its [ViewModel](features/battery/ui/viewmodel.ts) derives the recent estimate and chart gaps.

[platform](platform) provides database initialization and serializes access to the device across features. The root Go module owns the HID transport and binary encoders. The [architecture test](architecture_test.go) checks for imports that bypass the domain or cross feature boundaries.

### Regression checks

The [USB compatibility test](features/lighting/data/compatibility_test.go) checks the sequence and contents of 47,712 offline reports. The original fingerprints cover 50 reports for the V, Minus, Breathing and Glorious sequence and 46,080 for the diagnostic matrix. The 1,582 zone reports include a 12-page release after leaving 0% brightness for each of the seven effects. The [saved profile test](profile_test.go) loads a pre-refactor snapshot, checks the repair marker and verifies a failed write leaves the profile intact.

The [browser test](test.mjs) connects to the [Go test driver](internal/uitest/main.go) over standard input and output. The driver uses in-memory SQLite with the production feature controllers and a simulated USB device. It is only built for testing. The desktop executable embeds the frontend and runs on its own.

The database is `%APPDATA%\gmmkctl\keyboard.sqlite`. The lighting table stores desired and last sent snapshots by onboard profile. Observations store the expected key, colour, percentage and the operator's recorded result. Battery readings are collected on selection and every five minutes for the selected keyboard. The dongle percentage is provisional. Zero estimates are preserved as uncertain. Cable readings retain the original bytes. The battery view leaves gaps for missing intervals. All records stay local.

## Build and test

For a full Windows installer, follow the [build and update instructions](RELEASE.md). The commands below build the standalone app and diagnostics.

From the repository root, use PowerShell, Go 1.26, Node.js and npm. The root CLI has its own Go module. Browser tests use installed Microsoft Edge.

```powershell
go test ./...
go -C design/icon run .
Set-Location desktop
npm ci
npm run build
go test ./...
go vet ./...
npm test
go build -tags production -trimpath -ldflags "-w -s -H windowsgui" -o ..\bin\GloriousCoreCommunity.exe .
go build -trimpath -ldflags "-w -s" -o ..\bin\ledcheck.exe ./cmd/ledcheck
..\bin\ledcheck.exe
```

The default LED check is offline. `ledcheck.exe -inspect` reads the USB profile and LED firmware only. `ledcheck.exe -usb -repair-overlay` runs the same one-time repair as the desktop app. It skips profiles already repaired. Other `-usb` checks require explicit key and colour selectors. The optional `-paired` diagnostic is for a previously dark keyboard and ends by turning off both zones. It is separate from normal edits.

To repeat the full red sweep from this directory, run the following command with the keyboard on USB. Omit `-usb` to check the 80 encodings without touching hardware.

```powershell
..\bin\ledcheck.exe -usb -contrast -isolated -key all -rgb FF0000 -level 100 -hold 300ms
```

The isolated sweep starts with all zones off and clears the device's previous per-key overrides. It requests red on all keys for 12 seconds, then lights one key at a time against a black preset in physical row order. The extra 300 ms hold follows each transfer. The full sweep takes about four and a half minutes. The tool checks that only one address has an active mode at every step. At the end it clears the temporary overlay and requests both zones off. Local profile data stays intact, so the desktop preview can still show previously saved colours. Avoid editing the keyboard while the sweep runs.

`GloriousCoreCommunity.exe --verify` runs a hidden WebView2 check with in-memory SQLite and disabled HID. `GloriousCoreCommunity.exe --import-battery <path.csv>` imports the CLI's five-column battery CSV, skipping duplicate time and link pairs.
