[Project](../../README.md) / [Architecture](architecture.md) / [Frontend](frontend.md) / [Core](core.md) / [Hardware](hardware.md) / **04 · Firmware**

# Firmware · what happens after a transfer?

A user set a static blue effect. Windows accepted the reports. The keyboard stayed dark. The installed vendor application sent the same bytes and the board still stayed dark. That observation changed the question from “did we encode blue correctly?” to “what can each stage actually prove?”

**Firmware** is the embedded program a device runs. Community is host software on Windows. It sends supported settings and reads reports. The firmware studies used archived images as data and emulated selected instructions. They did not install firmware, run a vendor updater or perform switch calibration. Hardware lighting experiments are identified separately below.

## 1. Start with the evidence

```mermaid
flowchart TB
    Q[Question about a setting] --> A[Inspect application behaviour]
    Q --> B[Read model and firmware versions]
    A --> C[Compare encoded reports]
    B --> D[Match archive and record hashes]
    D --> E[Trace and emulate selected routines]
    C --> F[Prediction for this revision]
    E --> F
    F --> G[Compare with observed hardware]
    G --> H[Document confidence and open questions]
```

| Evidence | What it establishes | What remains open |
| --- | --- | --- |
| [Application capture](../../desktop/cmd/ledcheck/testdata/core-blue.txt) | Two outgoing blue preset reports matched all 130 bytes, 559 milliseconds apart at the application's logging boundary. | What traversed the physical bus and what the light emitted. |
| [Host compatibility tests](../../desktop/features/lighting/data/compatibility_test.go) | Fingerprints of 50 scenario reports, 46,080 diagnostic reports and 1,582 zone reports guard 47,712 generated reports against unintended changes. | Whether the chosen reference behaviour is correct on another revision. |
| [Offline emulation](../../research/verify_b315.py) | Selected instructions change memory, flags and scan controls under known inputs. | Real interrupt timing, storage duration, current consumption and visible brightness. |
| [Physical observations](../../desktop/README.md#test-after-a-hardware-reset) | After a hardware reset, an observer saw one red key advance across the board. | The cause of the earlier dark state and complete optical verification of every colour and address. |

**Static analysis** reads code and data without running them. **Emulation** executes a selected routine against simulated processor state and memory. A **physical observation** measures or records an effect on an actual device. Keeping these labels separate prevents a test of a timer counter from becoming a claim about hours of battery life.

## 2. Identify the revision before tracing it

The Glorious Modular Mechanical Keyboard (GMMK) 3 PRO HE 75 Wireless ANSI uses Hall effect (HE) sensing and the American National Standards Institute (ANSI) layout. The [inventory of Glorious CORE 2.1.24](../../desktop/FIRMWARE.md) connected the product name to keyboard package 1610 and receiver package 1733. Two distinct keyboard archives were both named `1610.zip`.

**USB** means Universal Serial Bus, **KB** is the keyboard version label, **RF** means radio frequency and **LED** means light-emitting diode. The identifiers below are hexadecimal. The pairing of a vendor identifier and product identifier helps distinguish boards with the same retail name.

| Signal | Connected board | Earlier reference | B315 reference |
| --- | --- | --- | --- |
| USB identity | `3794:B315` | `342D:E3D8` | Includes `3794:B315` and `3794:B304` |
| Keyboard | `KBv104` | `0103` | `0104` in the descriptor |
| RF controller | `RFv202` | Catalogued as `200` | Emulated response `202` |
| LED controller | `LEDv104` | Catalogued as `103` | Emulated response `104` |
| Side lights | Ten on each side | Earlier individual message ended at slot 125 | Side loop covers 128–147 |

The earlier package remains the basis for the sleep study. The later package better explains the observed lighting. It came from a staging path. Matching identifiers and versions do not establish that it is byte-for-byte identical to the installed device or suitable for installation.

The scripts pin a **SHA-256** digest, a 256-bit fingerprint produced by the Secure Hash Algorithm, for each reference. This identifies the exact file used in the study. It cannot establish that a vendor approved it for installation. [Original archive inventory](../../desktop/FIRMWARE.md#how-core-gets-firmware) · [B315 evidence and fingerprints, Spanish](../../research/FIRMWARE_B315.md)

## 3. Lighting · where a change can interrupt scanning

Start with [green A at 37%](hardware.md#one-green-key). Community saved a desired state in SQLite and built nine red, green and blue (RGB) pages plus three mode pages. The next diagram follows the **B315 reference under emulation**. The exact scheduling of the two controllers on a physical board remains unknown.

```mermaid
sequenceDiagram
    participant PC as Windows host
    participant RF as RF controller
    participant LED as LED controller
    participant Scan as Light scanning
    PC->>RF: Colour and mode pages
    Note over RF: Final page of each group flags work
    RF->>RF: Prepare storage request
    RF->>LED: Internal type 6 message
    LED->>LED: Copy tables to memory and flag save
    Note over LED: A later loop handles the pending save
    LED->>Scan: Disable scan timer
    LED->>LED: Prepare storage request
    LED->>Scan: Re-enable scan timer
```

1. The RF handler sees changes even on the wired route. Page 8 of the colour group or page 2 of the mode group can mark work pending. Numbering starts at zero. A separate final “commit” command was absent from this path.
2. An RF task prepares a 1,024-byte storage record and an internal 709-byte message. The message carries 512 bytes for colours and 192 for modes, including padding beyond the host table.
3. The LED controller copies the tables into random-access memory (RAM) and schedules another save. The scanning routine repeatedly drives the lights to display their current colours. The save routine pauses the same timer used for that scan.
4. A change to one side position can therefore affect refresh across the board. The emulation intercepted storage calls. It establishes a possible interruption mechanism, while a camera or light sensor is needed to establish what people see and for how long.

**Why a faster host loop is insufficient.** Moving writes off the window thread helps the editor respond. It cannot control the LED controller's internal save schedule. In the tested path, repeating identical data still requested storage. A partial colour transfer also changed 35 unrelated bytes in one controlled test. The current sender uses full individual tables, groups quick edits and leaves continuous motion to built-in effects.

### From slots to visible light

[![Individual red and blue side lights blend into a purple strip in the desktop preview](../images/diffusion.png)](../images/diffusion.png)

*This is the host model of the diffuser. The [physical sweep](../../research/SIDE_LIGHTS.md#checking-all-30-addresses) supplied the position evidence.*

The host reserves 30 side positions. The recorded board lit ten on the left at slots 128–137 and ten on the right at 138–147. Entries 148–157 had no visible effect in the sweep. The badge is slot 158. Alternating red and blue looked mostly purple through the diffuser. This led to a [preview-only mixing model](../../desktop/features/lighting/ui/diffuser.ts). Mixing the actual bytes would lose the owner's individual colours.

A separate experiment reproduced **80 expected animation states** for two synchronised bars under emulation. The host supplied every state. No verified custom sequence player or save-free path for those twenty individual lights emerged. [Earlier animation study, Spanish](../../research/ANIMACIONES_USB.md) · [Matching revision, Spanish](../../research/FIRMWARE_B315.md) · [Offline paired-bar test](../../research/synchronized_bars_test.go)

## 4. Sleep and battery

### Which timer matters?

The host stores six two-byte values. An observed reply contained two wireless idle values of 420, two deep values of 65,535 and a zero-filled USB tail. In the **older RF reference**, the traced handlers copied four values. They left the tail untouched. An untouched zero-filled buffer cannot establish the existence or behaviour of a USB timer.

| Field | What the traced path did |
| --- | --- |
| First idle field, labelled Bluetooth by CORE | Drove the comparison in the traced timeout routine. Zero behaved differently across internal states. |
| Second idle field, labelled 2.4 gigahertz | Stored and returned. An internal action changed both idle values together to 120 or 1,800. |
| Two deep fields | Stored and returned. Varying them did not change the selected counters or flags. |
| USB idle and deep | Neither field was copied by the traced handlers. |

The [verifier](../../research/verify_sleep.py) tested four first-idle values, eight combinations of the remaining wireless values, seven modes, ten states and fourteen counter seeds. Multiplying those counts gives **31,360 timer calls**. The result applies to the inspected routine and inputs. Emulated counter increments do not establish elapsed seconds or current draw.

The value `0xFFFF` is 65,535, the maximum unsigned 16-bit number. When used as the first idle value it behaved like a numeric threshold on a tested path. As a deep field it had no observed effect there. This is why the optional desktop experiment changes **both wireless idle fields to 120** and preserves the other fields. It is experimental, requires USB and is never applied at sign-in. [Full sleep analysis and test protocol](../../research/SLEEP.md)

### Why a battery chart can look better than the battery

The receiver can keep a cached percentage while the keyboard is disconnected. In one [44-row recording](../../desktop/FIRMWARE.md#what-could-affect-battery-life), 29 disconnected reports repeated 94%, three more were zero and only twelve qualified. The following chart describes that recording alone.

```mermaid
pie showData
    title Receiver observations in one recording
    "Disconnected with cached level" : 29
    "Zero level" : 3
    "Qualified for estimates" : 12
```

The [charge filter](../../desktop/features/battery/domain/history.go) checks link state even for old data. The visible wireless editor also moved scheduled radio presence checks from every three seconds to at most once every thirty seconds. That is roughly 90% fewer **scheduled presence requests** in that view. It can take longer to detect a lost link. The picker, physical unplug checks, manual refresh and five-minute tray measurements have their own schedules. No corresponding power reduction has been measured.

## 5. Reproduce a result offline

Start with `go test ./...` and `go -C desktop test ./features/lighting/data` for the source-only checks. The optional firmware verifiers need the exact reference archives. No archive, vendor updater or private capture is included in the repository. Keep any local copies in `bin/firmware-reference/GMMK3PROHE75WirelessANSI/`.

| Script | Required local files | Question |
| --- | --- | --- |
| [verify_sleep.py](../../research/verify_sleep.py) | Original `1610.zip` and `1733.zip` | Which values affect the earlier timer logic? |
| [verify_side_lights.py](../../research/verify_side_lights.py) and [verify_lighting_commit.py](../../research/verify_lighting_commit.py) | Original `1610.zip` | What does the earlier lighting path forward and store? |
| [verify_b315.py](../../research/verify_b315.py) | Matching reference renamed `1610-updater.zip`. Optional `updater-reference.zip` for static inspection. | Which version replies, page triggers and scan events occur on the matching reference? |

[Python](https://www.python.org/) runs the scripts. [Capstone](https://www.capstone-engine.org/) decodes machine instructions for inspection. [Unicorn](https://www.unicorn-engine.org/) executes selected instructions with simulated memory. Use Python with assertions enabled. The first command installs dependencies into the ignored working directory. The subsequent checks use local files.

```powershell
python -m pip install --target bin/firmware-analysis/lib capstone==5.0.9 unicorn==2.1.4
$env:PYTHONPATH = (Resolve-Path bin/firmware-analysis/lib).Path
python -B research/verify_sleep.py
python -B research/verify_b315.py
```

A different archive fingerprint invalidates offsets and assumptions. Stop and identify the revision. Do not reuse a trace across packages on the strength of a filename.

## 6. What would change our conclusions?

- **Power** · Compare equal unplugged windows at a similar starting charge, workload, brightness and receiver position. Record linked endpoints, wake latency and missed first keys. Reverse the order and repeat. Report percentage points lost per hour, including gaps and uncertainty.
- **Lighting** · Record a fixed key, the badge and both bars together while making one ordinary side edit. Compare it with a zone preset change. A simultaneous dip across unchanged lights would support a scan pause.
- **Compatibility** · Submit the model, layout, identifiers, versions, observation method and a small reproducible case. Leave out device serial numbers, raw personal logs and vendor binaries.

**Return to [Architecture](architecture.md) · [Contribution guide](../../README.md#contribute)**
