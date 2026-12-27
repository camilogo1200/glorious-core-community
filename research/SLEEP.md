# What 65535 means on the GMMK 3 PRO HE 75 Wireless ANSI

**Leave the two deep-sleep fields alone. Try reducing both wireless idle settings together.** The archived keyboard RF firmware stores and echoes `65535` in each deep field. The timeout code I found reads the first **idle** field. Its decisions were identical across 31,360 emulated cases when I varied the two deep fields and second idle field while holding the other inputs fixed. An internal firmware action independently sets both idle fields to 120 or 1800 and preserves the two deep fields.

There is no basis here for reporting "deep sleep disabled", "deep sleep after 18 hours" or "firmware causes excessive drain". The first two interpretations were tempting because `0xFFFF` is the largest unsigned 16-bit integer. Interpreted as seconds it would be 18 h 12 min 15 s. A running counter would need to use that value for the conversion to describe a real delay. That use was absent from the traced deep-field paths.

The analysis ran offline. No keyboard command, firmware upgrade, calibration, profile write or physical power measurement was performed. The [verifier](verify_sleep.py) uses only the two archived ZIP files. Its CPU, RAM and peripheral memory are simulated.

## Which files support this conclusion?

The [inventory and archive hashes](../desktop/FIRMWARE.md#how-core-gets-firmware) identify the original CORE 2.1.24 installation, manifest, model mapping and downloads. These archives are outside the installer.

| Source | Component | Bytes | Evidence |
| --- | --- | ---: | --- |
| [1610.zip](https://nyc3.digitaloceanspaces.com/gloriouscore/Glorious_Core/GMMK3_HE/1610.zip) | `rf.bin` | 129,120 | ARM Thumb code with matching timer dispatcher, stored settings, idle state machine and an internal timer toggle |
| Same keyboard archive | `usb.bin` | 13,948 | Keyboard model string. No matching four-word defaults |
| Same keyboard archive | `nordic.bin` | 54,392 | No matching four-word defaults |
| Same keyboard archive | `mled.bin` | 34,292 | No matching four-word defaults |
| [1733.zip](https://nyc3.digitaloceanspaces.com/gloriouscore/Glorious_Core/GMMK3_HE/1733.zip) | Receiver `usb.bin` | 41,264 | Separate image with keyboard model string. No matching four-word defaults |

The script checks both archive hashes, prints all five image hashes and searches all five for the same eight-byte pattern. The detailed instruction trace is for `rf.bin` only, SHA-256 `f029124ae9e6396595fe47c852fdf021b6b1f572e8d0240b72b754c88e424ce4`. A different encoding or another processor could implement additional timeouts. The [official manifest](https://gloriouscore.nyc3.digitaloceanspaces.com/CORE2/versions-manifest.prod.json) inspected earlier listed device `0103`, RF `200`, LED `103` and receiver `0001`. Prior device readings include `KBv104` and receiver `V106`. Matching a protocol reply cannot identify the running binary or determine upgrade direction.

## From the Windows setting to RF memory

In the installed CORE 2.1.24 `resources/app.asar`, see `out/main/index.js` around lines 5351–5431 for `SleepTimeSettings` and its offset tables. CORE converts enabled standby minutes into seconds, uses zero when disabled and fills each supported deep field with `0xFFFF`. On read, it uses the active link's **idle** word and treats either 0 or 65535 there as disabled. Its UI logic does not decode a distinct deep timeout. CORE can reapply the profile on initialization. The three saved profiles inspected here specified seven minutes.

The [Community encoder](../protocol/sleep.go) reserves all six words. Each is a little-endian unsigned 16-bit value. Offsets below start at the opcode, excluding the leading zero HID report ID. The labels come from CORE. They do not prove which radio consumes each field.

| CORE label | Write `0x12` | Reply `0x92` | RF RAM | Observed use in this image |
| --- | ---: | ---: | --- | --- |
| Bluetooth idle | +8 | +1 | `0x23694` | Timeout threshold, internal toggle, readback |
| 2.4 GHz idle | +10 | +3 | `0x23698` | Internal toggle and readback |
| Bluetooth deep | +12 | +5 | `0x23696` | Storage and readback |
| 2.4 GHz deep | +14 | +7 | `0x2369A` | Storage and readback |
| USB idle | +16 | +9 | — | Neither copied nor returned by these handlers |
| USB deep | +18 | +11 | — | Neither copied nor returned by these handlers |

The [earlier captured USB reply](../protocol/protocol_test.go) begins with `00 92 A4 01 A4 01 FF FF FF FF 00 00 00 00`. It decodes to two idle values of 420 and two deep values of 65535. The emulated dispatcher reproduced these bytes. A separate probe supplied distinct USB values 777 and 888 and prefilled reply bytes +9 through +12 with `A5`. Those bytes remained `A5`. A zero-filled buffer would therefore give zeros even without USB timer support. **A zero in that tail cannot establish that USB standby is disabled.**

### Instruction trace

All code locations below are file offsets in the pinned RF image. Data addresses are absolute. A reset stub at `0x200` and the Thumb entry word `0x010104AD` at `0x20C` support the mapping at `0x01010200`. The verifier executes the original instructions at that mapping.

1. The dispatcher at `0x9904` sends `0x12` through its jump table to `0x9B52` and setter `0x94E4`. It reads eight payload bytes from the command buffer at `0x23AAC`, stores them in per-link idle/deep order and sets a flag at `0x200DC`. Whether and when a device commits that change to nonvolatile memory needs hardware verification.
2. The `0x92` branch goes through `0x9A94` and `0x9C6A` to getter `0x8F14`. It reconstructs the four wireless words in report order. A scan following literal-derived pointers found direct loads of the deep words here only.
3. The sequence `A4 01 90 06 A4 01 90 06` occurs at `0x107DC` and `0x17E28`. In RAM order this looks like 420 idle, 1680 deep, repeated once per link. The bytes suggest a 7/28-minute configuration design. They provide no evidence that a 28-minute timer runs.
4. Internal action handler `0x6A82`, case 16, reaches `0x6D28`. In two emulated calls the code flipped a flag and wrote 1800 then 120 to **both idle words**. The distinct test deep values 65535 and 1680 survived unchanged. This supports the two-minute choice. The test did not establish a physical key combination.

## Which value drives the timer?

The main loop calls `0x095E` from `0x0398`. The only timer reads observed there are `0x096A` and `0x096C`, which combine the high and low bytes of **the first idle word**. A gate at `0x20168`, incremented by code at `0x0412`, has to reach ten before the counter advances. CORE supplies seconds. The tests advance firmware counters and cannot establish their real clock rate.

| Raw mode at `0x201BF` | Raw state at `0x20001` | Result with the other emulated inputs clear |
| --- | --- | --- |
| 0–5 | 0–3 | Increment `0x20004`, compare unsigned against first idle at `0x09F4`, reset counter and set `0x2019F` on reaching it. Zero triggers immediately |
| 0–5 | 4 | At `0x0A0E`, require a nonzero threshold. Reaching it resets the counter and sets `0x201BA`. Zero clears the counter |
| 0–5 | 5, 6, 9 | No timeout flag in this routine under these conditions |
| 0–5 | 7, 8 | Fixed thresholds of 10 and 15 respectively |
| 6 | 0–9 | The branch for modes above 5 uses `0x201EC` with extra guards. A nonzero first idle threshold can set `0x201E8`, which gates later work at `0xE770` |

These are raw firmware states. Assigning them radio names or sleep depths would require further evidence. In particular, **zero is state-dependent**. Avoid using it as a battery optimization.

The [offline experiment](verify_sleep.py) executes the dispatcher and timer instructions with [Unicorn](https://www.unicorn-engine.org/docs/tutorial.html). [Capstone](https://www.capstone-engine.org/lang_python.html) assists a separate limited scan of direct memory accesses. The unsigned branches follow [Arm's condition codes](https://developer.arm.com/community/arm-community-blogs/b/architectures-and-processors-blog/posts/condition-codes-1-condition-flags-and-codes).

### Boundary results

With mode 5 and state 4, each column shows whether the flag was set at the indicated eligible count. Each cell starts one increment below the column header. It is an independent test, so a later column can fire even when an earlier column fired.

| First idle | 120 | 420 | 1680 | 65535 |
| ---: | :---: | :---: | :---: | :---: |
| 0 | No | No | No | No |
| 120 | Yes | Yes | Yes | Yes |
| 420 | No | Yes | Yes | Yes |
| 65535 | No | No | No | Yes |

This is the important distinction. **As first idle**, 65535 behaves as an ordinary numeric threshold on this path even though CORE displays it as disabled. **As either deep value**, 65535 had no observable influence on the tested counter or flags.

- The matrix covers four first-idle inputs, eight combinations of the remaining three wireless fields, seven modes, ten states and fourteen counter seeds. That gives **31,360 independent timer calls**. Every call checked the timer memory reads. Changes to the other three words left the selected counter and all three flags unchanged for the same first-idle input, mode, state and count. The verifier also checks a below-gate case.
- A separate follow-up set first idle to 420 and second idle to 120. At count 419, state 4 had no pending timeout. At count 420, `0x201BA` was set. The consumer at `0xE9CA` took its `0xEA66` branch, moved to state 5 and built the same internal packet `44 02 45 47` at `0x255C0` with deep set to 0, 120, 1680 or 65535. The next handler at `0x0A76` accepted the pending state. The test stopped before its hardware calls at `0x0AAC`. No packet left the emulator.
- The scan follows nearby literal-derived pointers in the code region. It can miss indirect calls, computed addresses, spilled pointers and copied configuration blocks. The emulator isolates selected routines, with no physical radio, LEDs, host traffic or interrupts. These results cannot exclude another sleep mechanism elsewhere or prove that state 5 reduces current.

## A battery experiment without flashing

Glorious Core Community 0.1.4 adds **Power → Sleep → Set both to 2 min**. This is optional. Opening Community, installing it or signing in does not apply this setting. Pressing the button sends a normal settings report over USB. The app checks the active profile and existing values, changes only the two idle fields to 120 in that report and checks the returned values. It leaves both deep fields and the USB bytes as read. Treat timer writes as experimental until verified on the physical board. A write may persist across power cycles.

1. **Record the baseline.** Close CORE, record both original idle values and deep values over USB, and use the same profile throughout. For the observed seven-minute settings, measure the time from the last keystroke to lights-out and the time to wake on a key press. Check whether the first key reaches the computer. Test one wireless mode at a time.
2. **Measure an idle window.** Disconnect USB so the keyboard cannot charge. Start and end with fresh, linked readings, using the same method each time. Keep brightness, side lights, badge, receiver position, starting charge, workload and Community's tray state as similar as possible. Use equal multi-hour windows. A disconnected receiver can retain a stale percentage. Mark missing samples as unknown. Community's receiver measurements apply to 2.4 GHz. Bluetooth requires a separate reliable measurement.
3. **Change only idle.** Over USB, apply the two-minute option once, confirm both readbacks, disconnect and repeat. A gap of seven minutes or longer could remove up to five minutes of lighting if the firmware follows the requested time. A one-minute gap saves nothing. Measure actual lights-out and wake behavior first. Five minutes of reduced lighting is no estimate of battery percentage saved.
4. **Compare charge loss.** Use (starting percentage − ending percentage) / elapsed hours, in percentage points per hour. Repeat in reverse order. If differences are smaller than one reporting step or normal variation, extend the observation window. If the lights go dark sooner with no repeatable change in drain, investigate radio and background activity separately.
5. **Restore and isolate other effects.** **Restore previous timers** reverses the last verified edit while the same session still has matching values. Keep the original readings in case reconnecting or switching devices clears that history. Verify them again over USB. Opening CORE may reapply its own settings. Compare normal lighting against lower brightness with side lights and badge off in a separate test. Then compare Community in the tray with both controllers closed. Keep the picker and editor closed during idle measurements.

The [earlier battery study](../desktop/FIRMWARE.md#what-could-affect-battery-life) explains why unlinked percentages and very short spans cannot settle the drain question. No benefit in hours or battery percentage has been measured yet.

## Reproduce offline

Use the original `1610.zip` and `1733.zip` under `bin/firmware-reference/GMMK3PROHE75WirelessANSI`. The script rejects a changed archive before disassembly. The first command installs dependencies into the workspace and can be skipped on this PC. The remaining steps run offline from the repository root.

```powershell
python -m pip install --target bin/firmware-analysis/lib capstone==5.0.9 unicorn==2.1.4
$env:PYTHONPATH = (Resolve-Path bin/firmware-analysis/lib).Path
python -B research/verify_sleep.py
```

Use Python with assertions enabled. The expected result includes the internal toggle, state transition, boundary table and `31,360 timer executions matched`. No administrator rights, device driver, firmware updater or attached keyboard are required.
