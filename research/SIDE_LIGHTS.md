# Can we set a different colour on each side LED?

> **Follow-up for B315.** The [matching revision analysis](FIRMWARE_B315.md) confirms the physical map below in a second 1610 package matching KBv104, RFv202 and LEDv104. The older archive discussed here uses a shorter internal message.

**The USB sweep on LEDv104 identified 20 individually addressable light positions, ten per bar.** The last ten of the 30 candidate entries produced no visible response on either bar. In a separate colour test the top-left spot was green while the rest of both bars were red.

| Host slots | Sweep marker | Observed location |
| --- | --- | --- |
| 128–137 | F1 | Left bar, top to bottom |
| 138–147 | F2 | Right bar, top to bottom |
| 148–157 | F3 | Both bars stayed dark |

Count positions from 1 at the top to 10 at the bottom. For position `n`, use slot `127 + n` on the left and `137 + n` on the right. Keep the last ten slots separate from both visible bars and the badge at 158. This map describes visible positions on the tested unit. It cannot tell how many physical emitters sit behind each position.

The user confirmed that both bars respond to the **Side lights** switch in Community 0.1.5. The keyboard was previously identified as KBv104 / LEDv104. The [archived model package](../desktop/FIRMWARE.md#how-core-gets-firmware) is associated with LED 103. The emulation results apply to that archive. A separate physical check used LEDv104.

## Following a colour from the PC

1. **CORE 2.1.24** uses one `Sidelight` colour and one breathing setting. In the installed `out/main/index.js`, `prepareSideLightsData` near line 5626 copies them into ten consecutive groups of three slots starting at 128. Each slot already has a full RGB triple and a mode. [Community's encoder](../protocol/perkey.go) uses a shared value by default and lets the diagnostic override each entry separately. Both reserve 158 for the badge. [Glorious lists side lights as one zone](https://www.gloriousgaming.com/products/gmmk-3-pro-he-prebuilt-wireless-keyboard).
2. **Archived RF firmware** receives nine RGB pages and three mode pages from the simulated host. The report dispatcher at file offset `0x9904` routes these to `0x9624` and `0x95d8`. The RGB handler copies 384 bytes on page 6, before pages 7 and 8 arrive. Side RGB data would begin at byte 384. The type-6 message builder at `0xe38a` and sender at `0xdfb0` use only 21 × 6 RGB triples and 126 modes. The last index transmitted is 125.
3. **Archived LED firmware** receives the resulting 509-byte packet. The receiver at `0x0abc` validates it and the handler at `0x0830` loads 378 RGB bytes and 126 mode bytes. The overlay routine at `0x6bd4` looks up output positions in a 6 × 21 table at `0x7f0c`. No entry points to either edge. The Static effect uses a different table at `0x78ec`. Its first and last columns match the two sets of six coordinates at `0x8308`.

## Results

The [verifier](verify_side_lights.py) runs selected ARM routines with synthetic RAM. It requests the type-6 transfer explicitly, intercepts the outgoing bytes in place of a serial peripheral and passes them to the simulated LED receiver. It samples the internal colour matrix after the base effect and per-key override. It does not simulate the full scheduler, electrical outputs, optics or other possible commands.

| Offline check | Result |
| --- | --- |
| Red on one entry at a time against blue, all 168 entries in Static and Breathing modes | 336 trials. In each mode 82 entries changed 81 distinct positions. Esc, A and Right Arrow worked as controls. No entry changed an edge position. |
| All 30 host side entries set to static black versus all entries inheriting | Identical internal packets, including the checksum. |
| Built-in Static gradient without overrides | Six coordinates at one edge shared RGB `3f0000`. Six at the other shared `7e0081`. These are internal values before physical output. |
| Old and new Off presets for Glorious at 100% brightness | Both stored effect 0. The old preset retained brightness 20/20 and cycling. The new preset stored 0/20, custom colour mode and black. |

The archive's per-key transfer cannot explain the observed slot control on LEDv104. Version 0.1.5 changed the `0x08` side preset and the 30 black entries together. The physical sweep shows that the overlay can affect this unit. The successful switch alone cannot isolate which change fixed Off.

## Physical check on LEDv104

The initial seven-step sequence in the [sidecheck diagnostic](../desktop/cmd/sidecheck/main.go) ran twice on USB profile 1. Both runs completed all seven steps and sent the saved lighting back without a transfer error. The first run established that Wave returned and the bars switched off. The replay used the same timing while the operator watched. The keyboard still reported profile 1 and LEDv104 afterwards.

Both presets stayed on static blue at 50% during the test. Esc changed to indicate a new table. All other saved key colours and the badge setting stayed in the table. The assignments below describe the requests. The two halves are ranges of slots, with no assumed physical order.

On the replay, the operator reported both bars changing together in the initial solid-colour steps. During split colours, the left bar matched the top colour on the right. The sweep explains why. The first 15 entries span the entire left bar and the top five positions on the right. The remaining 15 cover the bottom five on the right and ten entries with no visible response. During the two white tests, only a spot at the top of the left bar was visible. Both steps used a white Esc marker, so the numbered test below separated them.

| Esc | Requested side entries |
| --- | --- |
| White | Inherit the blue preset |
| Red | All 30 red |
| Green | 128–142 red and 143–157 green |
| Magenta | 128–142 green and 143–157 red |
| Cyan | 30 different colours across the spectrum |
| White | Only 128 white, all others black |
| White | Only 157 white, all others black |

To review the sequence offline, run `bin\sidecheck.exe` without flags. Use `bin\sidecheck.exe -usb -profile 1` for a live repeat on the original keyboard with profile 1 active. Keep USB connected and avoid editing or switching profiles during the 75-second sequence. The utility opens Community's original database read-only, checks for matching saved and last-sent lighting and attempts to restore it on the same profile. Lighting changes made outside Community cannot be read back and can be overwritten.

### Distinguishing single positions

The optional `-locate` sequence uses a white number key as the step marker. Preview with `bin\sidecheck.exe -locate`. For the same board on profile 1, the explicit hardware command is `bin\sidecheck.exe -usb -profile 1 -locate`. Each step is held for seven seconds after sending the complete table. The same profile checks and restoration apply.

All unlisted side slots were set to static black. These are the operator's observations during the numbered run. A missing observation cannot establish that a slot is inactive.

| White key | Requested side entries | Visible result |
| --- | --- | --- |
| 1 | 128 white | White spot at the top left. |
| 2 | 157 white | No separate report. |
| 3 | 128 red, 129 green | Green at the top left. |
| 4 | 128 green, 129 red | Lime green at the top left. |
| 5 | 128 red, 131 green | No separate report. |
| 6 | 128 green, 131 red | Green at the top and red lower down on the left. |
| 7 | 128 red, all others green | Both bars appeared green. |
| 8 | 128 green, all others red | Green spot at the top left, the rest of the left bar red and the entire right bar red. |

Steps 1 and 8 place 128 at the top left against two different backgrounds. Step 6 points to 131 lower on the left. The neighbouring pair at 128 and 129 was hard to distinguish. Light from adjacent emitters may blend under the diffuser. The opposite arrangement in step 7 produced no obvious isolated red dot, so the swap was only clear in one direction.

The diagnostic sent the saved lighting again after step 8. A separate read confirmed profile 1 and LEDv104. Community's saved Wave preset, disabled side bars, enabled badge and three key overrides still matched the last saved transfer. The USB status cannot confirm the colour of a physical light.

### Checking all 30 addresses

The sweep completed all 30 transfers on LEDv104, taking 143 seconds from the first marker to the end of the restore. The operator saw the white spot move down the left bar during F1, down the right bar during F2 and disappear throughout F3. The operator confirmed that Wave returned with both bars off and the two active key overrides visible again. The keyboard still reported profile 1. The saved lighting and timestamps in Community were unchanged.

The diagnostic requests one white side entry at a time with the other 29 set to black. The keys go dark except for two markers. Amber F1 indicates 128–137, F2 indicates 138–147 and F3 indicates 148–157. Each group uses white keys 1 through 9 followed by 0. The interval between markers was about 4.7 seconds including USB transfers.

To repeat, preview with `bin\sidecheck.exe -sweep`. On the original keyboard use `bin\sidecheck.exe -usb -profile 1 -sweep` for a roughly 2½-minute pass. Record any repeated positions, gaps and changes of side. The same restore procedure applies.

### Testing 20 colours with the 0.1.6 lighting code

Preview the order with `bin\sidecheck.exe -colours`. Use `bin\sidecheck.exe -usb -profile 1 -colours` on the original keyboard for the temporary test. Keep the keyboard plugged in and avoid changing profiles or editing lighting while it runs.

The diagnostic works on a copy of the last confirmed profile. It enables the side preset at 100% and uses the editor's colour command to set the 20 mapped positions to static black. It then adds a different colour at each step, moving from top to bottom on the left and then on the right. Each table includes the saved key and badge settings. The key preset stays unchanged. The final table stays on for 25 seconds before the diagnostic resends the saved side preset and overlay. The application preview and database retain the saved settings throughout.

With Community 0.1.6 open, the separate diagnostic completed all 20 steps on USB profile 1, LEDv104. The first colour was sent at 00:34:17, the twentieth at 00:35:27 and the saved settings at 00:35:56. The active profile, saved lighting and database timestamps were unchanged after the test. The operator watched a second run and the three alternating patterns below.

| Position from top | Left | Right |
| --- | --- | --- |
| 1 | `#FF0000` | `#99FF00` |
| 2 | `#0080FF` | `#FF00FF` |
| 3 | `#FFFF00` | `#00FF99` |
| 4 | `#9900FF` | `#FF4040` |
| 5 | `#00FF00` | `#5000FF` |
| 6 | `#FF0080` | `#FFBB00` |
| 7 | `#00FFFF` | `#00BBFF` |
| 8 | `#FF7000` | `#FF0040` |
| 9 | `#0000FF` | `#66FFBB` |
| 10 | `#FFFFFF` | `#C080FF` |

### Adjacent colours and diffusion

The operator reported some blending during the 20-colour replay. A follow-up on LEDv104 sent three static tables to both bars. Positions are numbered from 1 at the top. Each table was held for 18 seconds after the transfer.

| Pattern | Odd positions | Even positions | Observation |
| --- | --- | --- | --- |
| 1 | Red | Blue | Mostly uniform purple |
| 2 | Green | Black | Green spots blended together |
| 3 | Black | Green | Green visibly moved, with blending still apparent |

The shift between the two green patterns supports separate control of neighbouring positions. The results are consistent with light spreading through the diffuser. This test cannot separate optical mixing from any additional smoothing in the firmware. For clearer colour regions, try adjacent groups of two or three LEDs with the same colour.

All three transfers and the restore completed without a USB error. The active profile remained 1. Preview with `bin\sidecheck.exe -alternate` or repeat on the original keyboard with `bin\sidecheck.exe -usb -profile 1 -alternate`.

### How the preview uses these observations

Community 0.1.7 [estimates the light through the diffuser](../desktop/features/lighting/ui/diffuser.ts) with a Gaussian spread on each bar. The standard deviation is 0.74 times the distance between neighbouring LEDs. This is a visual estimate based on the three observations. It does not establish the optical properties of the hardware.

For alternating red and blue, a typical interior position receives about 57% of one primary and 43% of the other in linear light. Swapping green and black reverses the peaks of the same profile. The renderer samples the profile along the bar and spreads the reflected light farther across the desk. The numbered dots and USB data keep the original colours.

## Can a highlight travel down one bar and then the other?

The physical sweep already showed the path. Use Left 1–10, then Right 1–10, then repeat. With a zone effect such as Glorious underneath, each previous position can go back to inheriting that effect as the next one turns white. The diffuser will spread the light along the active bar. The app has no known onboard preset that programs this exact sequence.

The [current USB sender](../keyboard/perkey.go) waits 750 ms up front, 150 ms for each of nine RGB reports and 100 ms for each of three mode reports. That adds up to 2.4 seconds per position and at least 48 seconds per loop, before device and profile checks. These delays match the wired pacing in CORE 2.1.24. A four-second loop would need a new position every 200 ms. Interpolating smoothly between positions would require even more frequent updates.

An [offline test](side_chase_test.go) compared all 20 transitions, including Right 10 back to Left 1. It assumed the controller retained white for all 20 positions even while they followed the base effect. Under that assumption, only two mode bytes need to change together, both on the last mode page. One restores the previous position to the preset and the other enables the new white position. The same approach would not restore independently assigned base colours without additional RGB updates.

Run `go test -v ./research -run TestSideChaseWithRetainedRGB` from the repository root. The test only compares encoded bytes. The normal encoder zeroes inactive RGB entries and the USB sender still sends full tables. A hardware experiment would need to establish whether LEDv104 retains inactive colours, applies an isolated mode page immediately, and supports frequent changes without repeatedly writing persistent settings. None of those behaviours have been verified.

## Reproduce offline

Use the original `1610.zip` at the path in the verifier and the existing Unicorn dependency from the [sleep investigation](SLEEP.md#reproduce-offline). The script checks the archive hash before running.

```powershell
$env:PYTHONPATH = (Resolve-Path bin/firmware-analysis/lib).Path
python -B research/verify_side_lights.py
```
