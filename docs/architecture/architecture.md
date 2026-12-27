[Glorious Core Community](../../README.md) / **Architecture** · [Frontend](frontend.md) · [Core](core.md) · [Hardware](hardware.md) · [Firmware](firmware.md)

# System architecture

**How does a colour picked on Windows reach one key, and what can we know afterwards?** Start with the whole system, then follow an edit down to the wire. The distinction between a saved preference, a completed transfer and a visible result explains most of the design.

![Four software responsibilities illustrated as a keycap, switch, circuit board and base. Interface, domain, adapters and transport.](../images/layers.png)

*The cutaway illustrates software responsibilities. The connection diagram below shows the physical hardware.*

| Reading order | You will be able to explain |
| --- | --- |
| **Here · System** | What runs where, which parts depend on each other, and where a change can fail. |
| **01 · [Frontend](frontend.md)** | How a gesture becomes a typed request and a saved state becomes a lit key in the preview. |
| **02 · [Core](core.md)** | Who validates an edit, stores a profile, schedules work, and classifies a charge reading. |
| **03 · [Hardware](hardware.md)** | How the command-line tool and desktop share device access, encode reports and check replies. |
| **04 · [Firmware](firmware.md)** | How to tell a tested hardware observation from a result that applies to one emulated routine. |

<details>
<summary><strong>Terminology and abbreviations</strong></summary>

| Term | Meaning in this project |
| --- | --- |
| CLI / UI | Command-line interface and user interface. A terminal command and an editor gesture are two ways to request work. |
| MVVM / DTO | Model–View–ViewModel separates display logic from application rules. A data transfer object carries the values exchanged between components. |
| HTML / CSS / DOM | HyperText Markup Language describes the page, Cascading Style Sheets describe its appearance, and the Document Object Model is its live tree of elements. |
| 3D / WebGL | Three-dimensional rendering with the Web Graphics Library. A shader is a small program used to calculate the appearance of the model. |
| JSON / CSV | JavaScript Object Notation stores structured values. Comma-separated values represent rows in a text file. |
| SQL / WAL | Structured Query Language is used to query SQLite. Write-ahead logging is its journal mode here. |
| USB / HID | Universal Serial Bus carries Human Interface Device reports between Windows and the selected endpoint. |
| LED / RGB | A light-emitting diode produces light. Red, green and blue channel values describe a requested colour. |
| RF / RAM | Radio frequency identifies the wireless controller. Random-access memory holds working values before a save. |
| ms / GHz | A millisecond is one thousandth of a second. A gigahertz is one billion cycles per second. |
| x64 / amd64 | Names for the 64-bit x86 processor architecture targeted by the Windows installer and Go build. |

</details>

## 1. System context

The owner has two entry points. The **desktop app** presents the editor and can keep a battery monitor in the Windows notification area. The **command-line interface (CLI)**, `gmmkctl`, handles one command or a timed log. Both talk to Windows directly. Neither needs a running copy of the other, a cloud account or an application server.

The supported board is the Glorious Modular Mechanical Keyboard (GMMK) 3 PRO HE 75 Wireless ANSI. **HE** means Hall effect, the magnetic switch sensing technology. **ANSI** refers to the American National Standards Institute keyboard layout. The specific layout matters because key positions map to hardware addresses. [Compatibility and current evidence](../../README.md#status)

```mermaid
flowchart TB
    Owner([Keyboard owner]) --> App[Windows desktop]
    Owner --> CLI[gmmkctl]
    App --> DB[(Local SQLite)]
    CLI --> File[Zone settings and logs]
    App --> Access[Shared Go keyboard packages]
    CLI --> Access
    Access --> Windows[Windows device drivers]
    Windows --> Board[Keyboard or receiver]
    Owner -. maintenance only .-> Vendor[Glorious CORE]
    Vendor -. separate session .-> Windows
```

The two paths share **code**, while each executable has its own memory and saved state. An edit made with the CLI cannot update the editor's database. There is no known command to import the complete active lighting state. A second controller can therefore overwrite an edit the first one never saw.

## 2. Physical architecture

**USB** means Universal Serial Bus. Windows exposes a **Human Interface Device (HID)** collection, a group of related capabilities on a device. Community chooses the vendor's control collection for configuration. Ordinary typing follows the Windows keyboard path.

```mermaid
flowchart TB
    subgraph Host["Windows computer"]
        Win[HID driver]
    end
    Win <-->|"USB cable · 3794:B315"| Board[Keyboard control interface]
    Win <-->|"USB receiver · 3794:B316"| Radio[Wireless receiver]
    Radio <-.->|"2.4 GHz radio"| Board
    Board --> RF[Radio and settings controller]
    RF --> LED[Lighting controller]
    LED --> Caps[80 keys]
    LED --> Bars[Two bars of ten]
    LED --> Badge[Badge]
```

The number before the colon is the vendor identifier, and the second is the product identifier. The diagram combines the two ways to reach **one** keyboard. The receiver can also belong to another board. [Discovery](../../desktop/platform/discovery.go) groups candidates and the picker lets the user separate them. **GHz** means gigahertz, a billion cycles per second. The 2.4 GHz path supplies a link check and a provisional battery reading. Use the cable for configuration. Bluetooth idle settings can be sent via cable even though the app has no Bluetooth transport.

The lower half is a functional model based on the [firmware investigation](firmware.md), rather than a wiring schematic. **RF** means radio frequency and **LED** means light-emitting diode. The radio controller also processes wired lighting messages in the matching reference.

## 3. Deployment and lifetime

Community is a **modular monolith**. Its features live in distinct packages and ship together in one desktop executable. [Wails](https://wails.io/) hosts the Go application and connects it to [WebView2](https://developer.microsoft.com/microsoft-edge/webview2/), the Windows component that displays web content inside a native window. WebView2 can start its own processes. The application does not deploy a separate backend service.

```mermaid
flowchart TB
    subgraph Build["Developer machine"]
        UI[TypeScript and Three.js] -->|esbuild| Bundle[JavaScript bundle]
        Bundle --> Assets[Embedded web assets and model]
        Icon[Icon generator] --> Res[Windows resources]
        Go[Go packages] --> App[Desktop executable]
        Assets --> App
        Res --> App
        App --> Pack[Optional Inno Setup installer]
        Helper[Startup helper] --> Pack
    end
    subgraph Machine["User account on Windows"]
        Tray[Windows tray and Go services]
        View[WebView2 editor]
        Store[(Local profile database)]
        Driver[Windows HID]
        Tray <-->|Wails calls| View
        Tray --> Store
        Tray --> Driver
    end
    App -->|standalone| Tray
    Pack -->|installed| Tray
```

1. **Build.** The [icon module](../../design/icon/export.go) creates Windows resources. [TypeScript](https://www.typescriptlang.org/) checks the frontend, then [esbuild](https://esbuild.github.io/) bundles it. Go embeds [assets](../../desktop/assets) and [version.txt](../../desktop/version.txt) in the executable. Node.js and Blender are development tools.
2. **Launch.** [main.go](../../desktop/main.go) selects the mode. [shell_windows.go](../../desktop/shell_windows.go) owns the single-instance lock and tray. A sign-in launch with `--tray` defers the editor. A second normal launch asks the existing instance to show it.
3. **Select.** [Discovery](../../desktop/discovery.go) binds the selected target to a workspace. This is a set of Go services, one device adapter and a database for that keyboard. The feature controllers resolve the active workspace when a request arrives.
4. **Close or quit.** Closing hides the editor. **Quit** ends monitoring, lets the lighting service finish pending work and shuts down storage. A disconnected device can prevent restoration of a temporary diagnostic colour.
5. **Distribute.** [Inno Setup](https://jrsoftware.org/isinfo.php) optionally installs per user. The short-lived [startup helper](../../desktop/cmd/corehandoff) can change a verified machine-wide CORE startup entry if startup is selected. The [update client](../../desktop/internal/update/update.go) requires an explicitly configured feed and verification key. The test build has neither. [Installer and update lifecycle](../../desktop/RELEASE.md)

| Launch mode | Storage and side effects |
| --- | --- |
| Normal or `--tray` | Local per-keyboard SQLite databases, live discovery and guarded hardware operations. |
| `--preview` | Separate `preview.sqlite` with hardware disabled. Useful for learning the editor. |
| `--preview-wave` or `--preview-devices mixed` | In-memory state and simulated content. Changes disappear on exit. |
| `--verify` | Hidden, in-memory WebView2 integration check without a real device. |
| `--import-battery <file>` | Reads comma-separated values (CSV) into the default battery database and exits. |

### Build tools and languages

| Source or tool | Role and version authority |
| --- | --- |
| [Go](https://go.dev/) | [Root module](../../go.mod) for hardware and CLI, [desktop module](../../desktop/go.mod) for Wails v3 and SQLite, [icon module](../../design/icon/go.mod) for Windows resources. The desktop resolves `gmmkctl` through `replace gmmkctl => ..` so the modules build together from a checkout. |
| [Node.js](https://nodejs.org/), [npm](https://docs.npmjs.com/) and [TypeScript](https://www.typescriptlang.org/) | Node runs the build and test scripts. Its package manager npm installs the exact dependencies in [package-lock.json](../../desktop/package-lock.json). TypeScript checks component contracts before bundling. |
| [Three.js](https://threejs.org/) and [Blender](https://www.blender.org/) | Three.js renders the model in the editor. Blender and [Python](https://www.python.org/) generate and tag geometry for the [model export](../../desktop/export.py). |
| [PowerShell](https://learn.microsoft.com/powershell/) and [Inno Setup](https://jrsoftware.org/isinfo.php) | [build.ps1](../../desktop/installer/build.ps1) assembles a versioned Windows build. [windows.iss](../../desktop/installer/windows.iss) and [core.iss](../../desktop/installer/core.iss) define packaging and startup choices. |
| [Playwright](https://playwright.dev/), [Capstone](https://www.capstone-engine.org/) and [Unicorn](https://www.unicorn-engine.org/) | Playwright drives browser tests. The two Python libraries support optional offline firmware research. None is required on an end user's computer. |

## 4. Logical architecture

**Domain-centric** means features are organised around decisions users care about. Lighting decides whether a key inherits a preset. Battery decides whether a reading is trustworthy. Device decides whether a timer change can be restored. These rules survive a change to the renderer or database.

A **vertical slice** keeps one capability's presentation, rules and external integrations together. Inside each slice, **Clean Architecture** guides the direction of dependencies. The domain declares what it needs through interfaces called **ports**. A concrete **adapter** implements a port for a particular technology. At runtime the domain can call an adapter through a port without importing the adapter's package.

```mermaid
flowchart TB
    Root["Assembly · discovery.go"] --> L
    Root --> B
    Root --> D
    subgraph L["Lighting"]
        LU[Controller] --> LD[Editor]
        LA[Adapters] --> LD
    end
    subgraph B["Battery"]
        BU[Controller] --> BD[Monitor]
        BA[Adapters] --> BD
    end
    subgraph D["Device"]
        DU[Controller] --> DD[Manager]
        DA[Adapters] --> DD
    end
    LA --> P[Shared platform]
    BA --> P
    DA --> P
    P --> K[Keyboard access]
    K --> F[Protocol encoding]
    K --> H[Windows HID transport]
```

**Read these arrows as source dependencies.** For example, the lighting adapter imports lighting domain types. The next diagram shows calls in time order, which can travel in the opposite direction. The [architecture test](../../desktop/architecture_test.go) parses production Go imports in the three slice directories. It rejects cross-feature imports and direct infrastructure imports in the domain or user interface (UI) beyond the allowed local domain. TypeScript and runtime behaviour require separate tests.

| Layer | Question it answers | Where to look |
| --- | --- | --- |
| Composition root | Which implementations should this keyboard use? | [Go assembly](../../desktop/discovery.go) · [Frontend assembly](../../desktop/frontend/main.ts) |
| UI | What can the user request and what should be displayed? | [Lighting views, clients and controller](../../desktop/features/lighting/ui) |
| Domain | What is a valid change and what must remain true? | [Rules and use cases](../../desktop/features/lighting/domain) |
| Data | How does a valid change reach storage or a device? | [Records and adapters](../../desktop/features/lighting/data) |
| Shared platform | Who owns the connection, activity log and database setup? | [Platform](../../desktop/platform) |
| Shared Go libraries | Which bytes should Windows send? | [Keyboard](../../keyboard) · [Protocol](../../protocol) · [HID](../../hid) |

## 5. One edit, end to end

Suppose A already has a static green override. You move its brightness to **37%**. A **data transfer object (DTO)** is a plain value carrying fields between two components. The edit DTO holds the action, target and percentage. It gives the controller enough information to make a request without exposing database or hardware operations to the view.

```mermaid
sequenceDiagram
    participant VM as UI
    participant S as Lighting service
    participant DB as SQLite
    participant W as Worker
    participant K as Keyboard
    VM->>S: Edit KeyA, 37 via controller
    S->>S: Validate
    S->>DB: Save desired
    alt Save fails
        DB-->>S: Error
        S-->>VM: Reject edit and show error
    else Save succeeds with cable
        S-->>W: Merge changes
        S-->>VM: Project snapshot
        VM->>VM: Draw preview
        Note over W: Wait 135 ms
        W->>K: Check profile
        alt Transfer succeeds
            W->>K: 12 pages
            W->>DB: Save receipt
            VM->>S: Poll status
            S-->>VM: Sent if receipt saved
        else Mismatch or transport error
            W-->>S: Retain work
        end
    end
```

Here **ms** means milliseconds. The preview can be current while the hardware still shows an older profile. **Desired** means the settings were saved. **Sent** means the transfer and its local receipt succeeded. **Observed** is what a person saw during a test. These three states answer different questions.

## 6. Design principles and trade-offs

**SOLID** is a mnemonic for five principles. The links show where each principle helps and what a reviewer can check.

| Principle | Practical review question |
| --- | --- |
| **S · Single responsibility** | Can a wire-format change stay in [protocol](../../protocol/perkey.go) while a preview change stays in [preview.ts](../../desktop/features/lighting/ui/preview.ts)? |
| **O · Open/closed** | Can another output implement [Output](../../desktop/features/lighting/domain/ports.go) without changing the edit rules? A new capability may still need a new contract. |
| **L · Liskov substitution** | Can the [test driver](../../desktop/internal/uitest/main.go) supply a simulated dependency while preserving the caller's contract? Simulation proves software behaviour only. |
| **I · Interface segregation** | Does a consumer need all device operations? [ProfileSource](../../desktop/features/lighting/domain/ports.go) only requests the current profile. |
| **D · Dependency inversion** | Does [the service](../../desktop/features/lighting/domain/service.go) depend on its own repository contract while [the outer layer](../../desktop/features/lighting/data/sqlite.go) implements the database details? |

**Performance choices have observable costs.** Waiting for sliders reduces redundant work but delays a transfer. Checking radio presence less often reduces host requests but can delay detection. Keeping all 168 logical lighting positions in one update preserves known state but a full overlay takes about 2.4 seconds of intentional waits. [Measured behaviour and open questions](firmware.md)

## 7. Find the right test

| Change | First check from the repository root after [building](../../README.md#quick-start) |
| --- | --- |
| UI behaviour or drawing | `npm --prefix desktop test` runs [Playwright](https://playwright.dev/) in Edge against the Go test driver. |
| Dependency direction | `go -C desktop test . -run TestFeatureDependencies` checks the import rules. |
| Profile and device behaviour | `go -C desktop test ./...` covers feature rules, adapter compatibility, persistence and recovery. |
| CLI, reports and transport | `go test ./...` checks the root module. Nested Go modules have separate test commands. |
| Real Windows bridge | `.\bin\GloriousCoreCommunity.exe --verify` exercises the embedded build with hardware disabled. |

**Next → [Frontend · from input to preview](frontend.md)**
