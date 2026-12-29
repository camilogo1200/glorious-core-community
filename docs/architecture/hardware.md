[Project](../../README.md) / [Architecture](architecture.md) / [Frontend](frontend.md) / [Core](core.md) / **03 · Hardware** · [Firmware](firmware.md)

# Hardware · from a setting to 65 bytes

The desktop and command-line interface (CLI) both need a way to identify one keyboard, send a supported command and interpret a reply. The root [Go module](../../go.mod) supplies that layer without desktop dependencies. This chapter follows the wired path first, then explains the receiver exception.

## 1. Two callers, three shared packages

```mermaid
flowchart TB
    CLI[gmmkctl] --> K
    Desktop[Desktop data adapters] --> P[Platform device and lock]
    P --> K[Keyboard operations]
    K --> C[Protocol builders and parsers]
    C -->|Bytes or typed values| K
    K --> H[Windows HID adapter]
    H -->|Feature reports| Board[Selected endpoint]
    Board -->|Read responses| H
```

| Package | Responsibility | Deliberate limit |
| --- | --- | --- |
| [protocol](../../protocol) | Convert typed values into byte arrays and parse replies. | Pure calculations. It never opens a device or waits for a timer. |
| [keyboard](../../keyboard) | Find candidates, select the connection, pace reports, validate replies and restrict writes. | Callers use operations such as `SetOverlay` instead of arbitrary page sequences. |
| [hid](../../hid) | Wrap Windows Human Interface Device (HID) enumeration and feature-report calls. A feature report is a control message exchanged with a device. | The transport has no lighting or profile policy. The [non-Windows implementation](../../hid/hid_other.go) cannot control hardware. |

The desktop adds a [platform adapter](../../desktop/platform/device.go) that narrows the candidates to the selection and shares a lock across operations. The CLI has its own flags and saved settings. Its state file and the desktop database are independent.

## 2. Find the correct endpoint

A single physical keyboard exposes several functions to Windows. [Enumeration](../../hid/hid_windows.go) uses Windows device setup functions to discover interfaces and read their metadata. [Candidate selection](../../keyboard/keyboard.go) checks the vendor and product identifiers, usage page, usage and feature length. A **usage page** groups related device capabilities. A **usage** selects a function in that group.

| Property | Required or observed value |
| --- | --- |
| Vendor identifier | `0x3794` |
| Product identifier | `0xB315` for the Universal Serial Bus (USB) cable, `0xB316` for the 2.4 gigahertz receiver |
| Control collection | Vendor usage page `0xFFFF`, usage `0x02` |
| Report length | 65 bytes including the leading report identifier |

The prefix `0x` means a hexadecimal number, written in base 16. The [access guard](../../keyboard/access_windows.go) checks for Glorious CORE before opening a command connection. Metadata queries can share access. Command handles request exclusive access and close after use. Separate endpoints and existing handles limit what this can guarantee. [Controller coexistence](../../desktop/RELEASE.md#how-community-enforces-the-pause)

For a desktop lighting send, the [lighting adapter](../../desktop/features/lighting/data/device.go) holds the device lock, opens the selected cable and checks the active onboard profile. The same handle carries all reports in the operation. A mismatch stops the send. Internally profile numbers start at zero, while the editor displays them starting at one.

## 3. Read a report

A **byte** is eight bits and can represent 0 through 255. An **opcode** is the byte that selects an operation. A **payload** is the accompanying data. The leading zero is the report identifier. These offsets count from that zero, unlike firmware notes that start at the opcode.

```text
Full report     0       1         2 ... 7           8           9 ... 64
Standard       [00]   [opcode]   [six parameters]  [checksum]  [56 payload bytes]

Full report     0       1        2        3        4            5       6 7 8     9
Zone preset    [00]   [opcode] [effect] [speed] [brightness] [mode]  [R G B] [checksum]
```

For standard requests, sum report bytes 1 through 7, keep the low eight bits and subtract the result from 255. The zone preset includes byte 8 as well. A **checksum** here is a small arithmetic consistency field. The per-key payload is outside that sum. [Frame builders](../../protocol/frame.go) · [Preset encoder](../../protocol/lighting.go)

| Opcode | Purpose | Important distinction |
| --- | --- | --- |
| `0xF0`, `0xAE` | Read version and light-emitting diode (LED) controller version | The endpoint determines whose version is being read. |
| `0x85` | Read active profile and layer | Both are checked before relying on the reply. |
| `0x83` | Read cable battery bytes | The percentage interpretation on this revision remains uncertain. |
| `0xF7` | Request receiver battery | Special exchange with no request checksum or echoed opcode. |
| `0x92`, `0x12` | Read and write timers | Six fields in the host format. The older analysed radio handler processes four. |
| `0x07`, `0x08` | Set keys or side preset | The firmware runs the effect. |
| `0x0C`, `0x51` | Send individual colours and modes | Dedicated typed overlay operation on the supported cable. |
| `0x02` | Request factory reset | Separate [restricted operation](../../keyboard/reset.go). Can erase onboard profiles. |

For ordinary reads the keyboard layer sends the request, waits, retrieves the feature report and checks the echoed operation. A mismatched response can be retried up to three total attempts with 700 milliseconds between attempts. A transport error exits the read. The single-report write allowlist covers just the two presets and timer writes. The reset and overlay have dedicated guards.

## 4. Presets and the individual table

A **preset** is a firmware effect for a whole zone. Brightness is rounded up to a step from 0 to 20. Speed is inverted after conversion, so a higher speed in the editor becomes a smaller firmware value. Mode 8 cycles colours and mode 9 uses explicit red, green and blue (RGB) channels. Each preset write waits at least 550 milliseconds.

An **overlay** describes individual lights over those defaults. [PerKeyFrames](../../protocol/perkey.go) builds a full table even after one individual edit. Hardware slots are sparse, so the order on screen cannot serve as the address.

| Table region | Interpretation |
| --- | --- |
| 80 scattered slots in the [ANSI key map](../../protocol/perkey.go) | The American National Standards Institute layout is represented in reading order. Each key code maps to its own slot. |
| 128–137 and 138–147 | Ten left and ten right lights, from the function row downwards. |
| 148–157 | Ten further reserved side entries with no visible response in the recorded sweep. |
| 158 | Badge. One control can illuminate multiple points in the preview. |

### One green key

![An A key, its logical slot 9 and hexadecimal RGB bytes 00 5E 00](../images/key-a.png)

The numbered chip is an illustration of a **logical slot**. There is no separate processor for A.

1. Start with `KeyA` enabled, static, colour `#00FF00` and brightness 37%. The [domain's scaling function](../../desktop/features/lighting/domain/model.go) multiplies each channel by the percentage, adds 50 and performs integer division by 100. Green becomes `(255 × 37 + 50) ÷ 100` rounded down, or 94. Hexadecimal `5E` means `5 × 16 + 14 = 94`.
2. [ANSI75](../../protocol/perkey.go) maps `KeyA` to slot 9. Its three bytes begin at offset `9 × 3 = 27` in the colour array. Bytes 27–29 become `00 5E 00`. The first page starts at byte 9 of its report, so those colours occupy **report bytes 36–38**.
3. The mode array contains `01` at offset 9 for static. That is **byte 18 of the first mode report**. Mode `00` inherits the preset and `02` selects breathing. This explains why a black static key and an inherited key differ even with identical RGB bytes.
4. The encoder divides `168 × 3 = 504` colour bytes into nine 56-byte pages. It divides 168 mode bytes into three more. A colour triple may straddle a page boundary, so the complete arrays are built before slicing.

```mermaid
flowchart TB
    Override[One individual edit] --> Table[168 logical slots]
    Table --> RGB[504 colour bytes]
    Table --> Modes[168 mode bytes]
    RGB --> ColourPages[9 colour reports]
    Modes --> ModePages[3 mode reports]
    ColourPages -->|first| Transfer[One cable transaction]
    ModePages -->|second| Transfer
```

The [paced sender](../../keyboard/perkey.go) waits 750 milliseconds before the overlay, 150 after each colour page and 100 after each mode page. That totals `750 + 9 × 150 + 3 × 100 = 2,400` milliseconds, excluding opening, profile checks and transfer time. This explains why rapidly sending animation frames would be impractical. It does not measure the duration of a physical flash.

**Caps Lock with all zones off.** On the opted-in B315 revision 0104 the desktop sends the complete indicator table once under Off. The [firmware simulation](../../research/verify_b315.py) retained that table through four switches between black Static and Off. The first exposes the red key and the second hides it. Both leave the other keys dark. The receipt keeps the restore marker until the original table is back on the keyboard.

While enabled, the native monitor samples the Windows toggle every 25 ms. An isolated toggle waits 10 ms in the queue. On the selected USB handle the app checks KBv104 and the active profile with a 15 ms wait per read. Alternating the two requests helps detect a stale profile reply. A prepared toggle sends one key preset and keeps the usual 550 ms pause **after** the write. Another toggle during that pause waits behind it. These are host timings. Visible latency needs an optical measurement.

## 5. Two special cases

**Receiver charge.** The receiver shares a reply buffer and does not echo the requested opcode. [DongleBattery](../../keyboard/keyboard.go) first requests its version, then charge. The [parser](../../protocol/dongle.go) checks the minimum length, rejects version-like or unchanged replies, and bounds the level. After the report identifier, the first payload byte indicates the link and the second is the provisional level. A disconnected receiver can still hold a plausible percentage. The [battery domain](../../desktop/features/battery/domain/history.go) tests reliability separately.

**Sleep fields.** The [timer encoder](../../protocol/sleep.go) uses six unsigned 16-bit integers stored **little-endian**, meaning the lower byte comes first. Their wire order is Bluetooth idle, wireless idle, Bluetooth deep, wireless deep, USB idle and USB deep. For example, 420 seconds is `0x01A4` and appears as `A4 01`. A successful readback says what the firmware returned. Only a timed physical trial can show how the board behaves.

## 6. Command-line and diagnostic tools

Build from the root using `go build -o bin/gmmkctl.exe ./cmd/gmmkctl`. Quit other controllers before access. The [CLI entry point](../../cmd/gmmkctl/main.go) exposes presets, status and sleep settings. It remembers the last zone choices in [state.json](../../cmd/gmmkctl/state.go). A dry run suppresses the requested write, but device discovery or reads can still occur.

```powershell
.\bin\gmmkctl.exe devices
.\bin\gmmkctl.exe status --via cable
.\bin\gmmkctl.exe status --via dongle
.\bin\gmmkctl.exe side on --color ff8800 --brightness 30 --dry-run -v
.\bin\gmmkctl.exe keys --brightness 40 --dry-run
.\bin\gmmkctl.exe lights off --dry-run
.\bin\gmmkctl.exe sleep --idle 2m --dry-run
.\bin\gmmkctl.exe log --every 5m --for 4h --out battery.csv
```

The last command creates a local comma-separated values (CSV) file. Keep measurements private and share summaries. For offline checks, `go test ./...` exercises the [protocol tests](../../protocol/protocol_test.go), [per-key encoding](../../protocol/perkey_test.go) and [device guards](../../keyboard/perkey_test.go). The desktop module adds [ledcheck](../../desktop/cmd/ledcheck) for comparisons against a [curated preset fixture](../../desktop/cmd/ledcheck/testdata/core-blue.txt) and [sidecheck](../../desktop/cmd/sidecheck) for address experiments. Read the [diagnostic limits](../../desktop/README.md#checking-leds) before any live test.

**Next → [Firmware · tracing what happens after transfer](firmware.md)**
