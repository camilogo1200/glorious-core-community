[Project](../../README.md) / [Architecture](architecture.md) / [Frontend](frontend.md) / **02 · Core** · [Hardware](hardware.md) · [Firmware](firmware.md)

# Core · decisions, state and device work

The core answers questions the screen cannot answer alone. Is the selected profile still active? Should turning off an individual colour make the key dark or let it inherit an effect? Is a charge estimate fresh enough to trigger a warning?

This chapter covers the application's Go services. **Glorious CORE** is the separate vendor program. The lower-level Go packages shared with the command-line tool are covered in [Hardware](hardware.md).

## 1. From process to workspace

[main.go](../../desktop/main.go) opens storage, creates discovery and registers four Wails services. Three are feature controllers. The fourth is `Discovery`, which owns selection and cross-feature operations. Each feature controller receives a function that resolves the currently active workspace. This lets a running window select a different keyboard.

[`newWorkspace`](../../desktop/discovery.go) performs **dependency injection**, meaning it constructs the collaborators and hands them to the code that needs them. It looks up the active profile when a cable is available. Otherwise it can load the most recently saved profile offline. The first keyboard keeps the original database, and additional identified boards get separate files. A device without a serial number can acquire a new identity after moving ports.

```mermaid
flowchart TB
    D[Discovery and selected target] --> W[Workspace]
    W --> L[Lighting]
    W --> B[Battery]
    W --> M[Device]
    L --> LR[Profiles]
    B --> BR[History]
    M --> MR[Settings]
    LR --> DB[(SQLite for this board)]
    BR --> DB
    MR --> DB
    L --> O[Output]
    B --> S[Sensor]
    M --> H[Timers]
    O --> Bus[Shared device lock]
    S --> Bus
    H --> Bus
    Bus --> K[Go keyboard library]
```

The three features share resources through explicit wiring. For example, discovery provides the battery monitor with a function that reads the saved key brightness when the lighting phase allows it. The battery domain never imports the lighting package. The device adapter gets a function for checking dry-run state in the same way.

## 2. Ports and boundaries

A **use case** is an operation such as editing a light or restoring timers. An **inbound port** states which use cases a caller can request. An **outbound port** describes a dependency the feature needs. A **repository** is a storage port expressed in domain terms. Its implementation knows the file and query details.

| Feature | Inbound interface and decisions | Outbound interfaces and implementations |
| --- | --- | --- |
| Lighting | [Editor](../../desktop/features/lighting/domain/ports.go) accepts commands, undo, trials, reconnect and reapply. | `Repository` and `Log` use the [lighting store](../../desktop/features/lighting/data). `Output` uses the [device adapter](../../desktop/features/lighting/data/device.go). `ProfileSource` reads through the shared platform. |
| Battery | [Monitoring](../../desktop/features/battery/domain/monitor.go) exposes current readings, history, preferences, refresh and clearing. | [Source and Repository](../../desktop/features/battery/domain/history.go) separate sampling from history. [Store and Sensor](../../desktop/features/battery/data/history.go) also provide interval storage and preference operations. |
| Device | [Manager](../../desktop/features/device/domain/service.go) handles inspection, configuration, timers and the activity log. | [Hardware, Store and Log](../../desktop/features/device/data/device.go) implement device operations, preferences and access to recent reports. |

### Why the same light has several representations

A **data transfer object (DTO)** carries values across a boundary. A **domain object** also expresses rules and behaviour. A **storage record** preserves the disk format across changes to either. Each has a different reason to change.

| Boundary | Example for green A at 37% |
| --- | --- |
| [Incoming request](../../desktop/features/lighting/ui/dto.go) | `Edit{Action: "brightness", Code: "KeyA", Value: 37}` requests one change. The zero-value zone targets keys. |
| [Domain command](../../desktop/features/lighting/domain/edit.go) | `State.Apply` validates the action and returns a candidate state. A colour and an intensity remain separate values. |
| [Persisted record](../../desktop/features/lighting/data/record.go) | `profileRecord` keeps the saved light, including disabled presets, in JavaScript Object Notation (JSON). |
| [Outgoing snapshot](../../desktop/features/lighting/ui/dto.go) | `project` supplies saved values and filtered active maps to the user interface (UI). |
| [Hardware model](../../desktop/features/lighting/data/device.go) | `protocol.Pixel` carries an enabled flag, breathing mode and scaled red, green and blue (RGB) bytes. |

The lighting controller has an explicit projection. The battery controller maps samples to `Reading` and computes `Reliable` through the domain. The smaller [device controller](../../desktop/features/device/ui/controller.go) returns several domain values directly. A change to those exported fields can change the frontend contract. Check both languages before renaming them.

## 3. Lighting · save, publish, send

A **preset** selects the default effect for a zone. An **override** gives one key or side position its own colour. The **overlay** is the complete table of individual settings sent to the board. It includes the badge. Sending the table can replace settings made outside Community.

The [lighting model](../../desktop/features/lighting/domain/model.go) and [edit rules](../../desktop/features/lighting/domain/edit.go) preserve distinctions that matter on the keyboard.

| Owner action | Saved state | Effective result |
| --- | --- | --- |
| Disable A's individual setting | Its colour remains in `Keys` with `On=false`. | A inherits the key preset. |
| Set enabled static A to 0% | The override stays enabled. | An explicit black entry keeps A dark. |
| Forget A | The entry is removed. | A follows the zone and the old colour is gone. |
| Change the Keys effect | Individual key settings are cleared, including inactive ones. | Side settings survive. Undo restores the previous state. |
| Turn off the side zone or set it to 0% | The individual side choices remain saved. | A dark mask covers all 30 reserved side slots until the zone is enabled above zero. |

### What happens inside `Service.Edit`

1. The [service](../../desktop/features/lighting/domain/service.go) acquires a mutual exclusion lock, or **mutex**. Only one operation can modify this part of the state at a time. A diagnostic trial blocks ordinary edits.
2. The service builds the next state through `Apply` or the one-step undo snapshot. A normal edit calls `Save` before changing the visible state, undo history or pending hardware work. A failed save leaves all three intact.
3. `Between` compares old and new states. Its three flags indicate changed keys, side preset and overlay. A purely visual change may require no device operation. Hardware changes increment a revision counter and merge into the pending flags.
4. The service returns a snapshot. A **goroutine**, a lightweight concurrent task managed by Go, waits for a 135 millisecond quiet period and flushes pending work. Another edit during the wait restarts the timer. This is called **debouncing**.
5. `flush` takes the pending state under the mutex, then releases it during the slow transfer. A separate [device mutex](../../desktop/platform/device.go) keeps other features from interleaving operations on the same workspace. The adapter checks the selected cable and active profile before writing.
6. A successful send calls `MarkSent`. If new work arrived mid-transfer, the worker goes back to pending. A send or receipt failure merges the original change flags back and requires reconnection. The board may already have received some or all of the reports.

```mermaid
stateDiagram-v2
    [*] --> loaded: connected profile
    [*] --> offline: no cable
    loaded --> pending: edit or eligible repair
    sent --> pending: edit or reapply
    pending --> sending: quiet period ends
    sending --> sent: transfer and receipt succeed
    sending --> pending: newer work waiting
    sending --> failed: transfer or receipt error
    offline --> loaded: connect and match profile
    failed --> pending: reconnect and match profile
```

This diagram follows ordinary live transfers. **Reconnect** retries pending work in the same session after a profile check. **Reapply** explicitly requests both presets and the whole overlay. A fresh launch normally loads local state. A narrow [migration](../../desktop/repair_test.go) can resend a matching legacy overlay whose disabled colours were previously encoded as black. Missing or unreadable receipts cannot justify that repair.

### Temporary operations

| Operation | Isolation and recovery |
| --- | --- |
| **Preview** | Launch mode with hardware disabled. The ordinary preview uses its own file. |
| **Dry run** | Inside a session, preserve the live snapshot and undo state. Use the same encoder with simulated writes, then discard temporary changes. Device inspection and charge reads can continue. Timer writes are blocked. |
| **Test LED** | A light-emitting diode (LED) [trial](../../desktop/features/lighting/domain/diagnostic.go) sends a temporary copy. The operator records a match, another colour, darkness or a neighbouring light. A failed restoration leaves the guard active because a partially written table still needs attention. |
| **Factory reset** | [Discovery](../../desktop/discovery.go) checks the target and confirmation. The service excludes concurrent edits. The [platform](../../desktop/platform/device.go) invalidates local send receipts before the single request. A completed reset takes the session offline and clears queued work. Onboard profiles may be lost. |

## 4. Battery · how a reading earns trust

A cable and a receiver can both produce data for one sampling interval. The [sensor](../../desktop/features/battery/data/history.go) collects the evidence. The [domain](../../desktop/features/battery/domain/history.go) decides whether it can support a charge estimate. The [monitor](../../desktop/features/battery/domain/monitor.go) uses the result for alerts and optional history. The [frontend](frontend.md#5-reading-the-power-screen) decides whether the interval supports a forecast.

```mermaid
flowchart TB
    Read[Collect available links] --> Raw[Current readings]
    Raw --> Keep{Keep history?}
    Keep -->|yes| Store[(Rows and brightness)]
    Raw --> Check{Reliable receiver sample?}
    Check -->|yes| Alert[Evaluate reminder thresholds]
    Check -->|no| Skip[Exclude from charge estimates]
    Store --> Page[Page by timestamp]
    Page --> Filter[Recheck reliability for charts]
```

- `Sample.Reliable` requires a receiver reading from 1 to 100 without an error. When raw bytes are present, the first must indicate a live link. Discovery can supply a previously checked level without raw bytes. Imported rows also go through this rule.
- The monitor remembers the previous reliable level for 20% and 5% warnings and a return to 100%. Turning off history stops persistence while keeping current checks and reminders available.
- The [history query](../../desktop/features/battery/data/history.go) and domain page keep both links together. A page contains up to 240 distinct timestamps. Splitting a pair would make one period look like separate wireless and wired sessions.
- The saved brightness is context for later comparisons. It does not measure current draw or prove what the hardware displayed.

## 5. Device · cautious changes to timers

The [device service](../../desktop/features/device/domain/service.go) holds the inspected values, preferences and one previous schedule. A **schedule** contains idle and deep values for 2.4 gigahertz radio, Bluetooth and Universal Serial Bus (USB), in that domain order. The [adapter](../../desktop/features/device/data/device.go) converts these values to the wire format.

```mermaid
sequenceDiagram
    participant S as Device service
    participant A as Hardware adapter
    participant K as Cabled keyboard
    S->>A: Change before and after schedules
    A->>K: Check profile and read current timers
    alt State differs or profile changed
        A-->>S: Stop and request refresh
    else Expected values match
        A->>K: Write complete schedule
        A->>K: Read timers back
        K-->>A: Returned schedule
        A-->>S: Success only on exact match
        Note over S: Save restore point on success
    end
```

An identical schedule is a no-op. `SetWirelessIdle` changes the two wireless idle values to 120 together and validates them against the deep fields. **Restore** passes through the same checks. The previous schedule is session-local. Failed verification leaves the physical outcome uncertain, so refresh before retrying. The [timer investigation](firmware.md#4-sleep-and-battery) explains the choice of fields.

## 6. Local data model

[SQLite](https://sqlite.org/) embeds a database engine in the app. [platform.Open](../../desktop/platform/database.go) uses the [Go SQLite driver](https://pkg.go.dev/modernc.org/sqlite), limits the pool to one open connection, sets a four-second busy timeout and requests write-ahead logging (WAL). WAL records changes in a separate journal before they are incorporated into the main database.

| Table | Identity | What it preserves |
| --- | --- | --- |
| `lighting` | Onboard profile | Desired and last-sent JSON, time of change and time of transfer. The receipt includes an encoding version. |
| `wave_timing` | Profile and speed step | Calibrated preview period in milliseconds. |
| `battery` | Timestamp and link | Nullable percentage, raw report and error. A missing percentage differs from a reported zero. |
| `battery_lighting` | Timestamp | Saved key brightness for that sampling interval. |
| `observations` | One row per recorded trial | Profile, target, requested colour and level, result and observed colour. |
| `preferences` | Name | Settings stored by the feature adapters. |

The first database lives at `%APPDATA%\gmmkctl\keyboard.sqlite` in the Windows roaming application-data directory. Additional boards use `keyboard-<id>.sqlite`. Recent activity is a [200-frame memory log](../../desktop/platform/frames.go). The command-line tool separately remembers zone settings in `state.json`.

## 7. Test the boundary you changed

Start with [edit rules](../../desktop/features/lighting/domain/edit_test.go) or [reliability tests](../../desktop/features/battery/domain/history_test.go). For persistence, exercise [profile reopen and failures](../../desktop/profile_test.go). For a new adapter, check [report compatibility](../../desktop/features/lighting/data/compatibility_test.go). For a timer or recovery change, run the [power](../../desktop/power_device_test.go) and [recovery](../../desktop/recovery_test.go) suites. All run under `go -C desktop test ./...`.

**Next → [Hardware · from Go values to control reports](hardware.md)**
