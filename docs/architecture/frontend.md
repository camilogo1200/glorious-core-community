[Project](../../README.md) / [Architecture](architecture.md) / **01 · Frontend** · [Core](core.md) · [Hardware](hardware.md) · [Firmware](firmware.md)

# Frontend · from input to preview

The frontend has two jobs. It captures **what the owner meant to change**, even if they pick another key a moment later. It also shows **what the application knows** while the hardware is catching up. The editor can run entirely in preview mode, which makes this a good first place to contribute.

[![The running interface with the silver keyboard in three dimensions and the Wave effect selected](../images/wave.png)](../images/wave.png)

*Browser test capture with a simulated device. The lighting is rendered locally.*

## 1. What lives in the window?

[Wails](https://wails.io/) hosts the application in [WebView2](https://developer.microsoft.com/microsoft-edge/webview2/). The browser engine draws the user interface (UI) from local files. It uses HyperText Markup Language (HTML) for structure, Cascading Style Sheets (CSS) for layout and themes, and [TypeScript](https://www.typescriptlang.org/) compiled to JavaScript for behaviour.

[main.ts](../../desktop/frontend/main.ts) is the **composition root** of the frontend, the place where objects are created and connected. It starts the splash, waits for device selection and asks lighting for its startup snapshot. Then it connects feature-specific clients, view models and views. The [entry page](../../desktop/assets/index.html) loads the generated bundle. See [package.json](../../desktop/package.json) for the build and [tsconfig.json](../../desktop/tsconfig.json) for strict type checking.

```mermaid
flowchart TB
    Shell[Launch and device picker] --> Main[Selected workspace]
    Main --> Lights[Lighting editor]
    Main --> Charge[Battery and chart]
    Main --> Settings[Device and sleep controls]
    Lights --> LV[LightingViewModel]
    Charge --> BV[BatteryViewModel]
    Settings --> DV[DeviceViewModel]
    LV --> Render[Three.js preview]
    LV --> LC[WailsLighting]
    BV --> BC[WailsBattery]
    DV --> DC[WailsDevice]
    LC --> Bridge[Wails bridge to Go]
    BC --> Bridge
    DC --> Bridge
```

The visible tabs and the software boundaries differ. **Power** combines history from the battery feature with timers from the device feature. Moving a control between tabs need not move its business rules.

## 2. How a feature is structured

The code uses **Model–View–ViewModel (MVVM)**. The **model** represents the application state and rules, owned primarily by Go. The **view** draws controls and handles browser events. The **ViewModel** prepares state for the view, tracks pending requests and notifies subscribed views when it changes. A **port** is a typed list of operations the ViewModel can request. The Wails client implements that port by calling Go methods.

| Responsibility | Lighting | Battery | Device |
| --- | --- | --- | --- |
| Listen to input and update the Document Object Model (DOM), the browser's tree of page elements | [view.ts](../../desktop/features/lighting/ui/view.ts) | [view.ts](../../desktop/features/battery/ui/view.ts) | [view.ts](../../desktop/features/device/ui/view.ts) |
| Turn feature data into presentation state | [viewmodel.ts](../../desktop/features/lighting/ui/viewmodel.ts) | [viewmodel.ts](../../desktop/features/battery/ui/viewmodel.ts) | [viewmodel.ts](../../desktop/features/device/ui/viewmodel.ts) |
| Cross the native bridge | [wails.ts](../../desktop/features/lighting/ui/wails.ts) | [wails.ts](../../desktop/features/battery/ui/wails.ts) | [wails.ts](../../desktop/features/device/ui/wails.ts) |
| Receive the request in Go | [controller.go](../../desktop/features/lighting/ui/controller.go) | [controller.go](../../desktop/features/battery/ui/controller.go) | [controller.go](../../desktop/features/device/ui/controller.go) |

Lighting defines its contract in [port.ts](../../desktop/features/lighting/ui/port.ts). The other two ports live alongside their ViewModels. The chooser has its own [discovery client](../../desktop/frontend/discovery.ts) because choosing a board precedes all three features. Factory reset also goes through Discovery so the call carries the selected device identifier and explicit confirmation.

## 3. One gesture becomes a command

Open `--preview`, select **A** and choose a static green colour. Move its brightness slider to 37%. The meaningful fields in one request are shown below in JavaScript Object Notation (JSON). This is a **data transfer object (DTO)**, a value used to move information across the bridge.

```json
{
  "Action": "brightness",
  "Zone": 0,
  "Code": "KeyA",
  "Value": 37,
  "Continue": false
}
```

1. **Identify the target.** The view converts a click or focused key press into a selection. Zone `0` is keys, `1` is the side lights and `2` is the badge. The display slot indexes an ordered list. `KeyA` is the stable code used by the domain.
2. **Capture early.** `LightingViewModel.change` copies the code and zone into the request. Selecting B while A is saving cannot redirect that request.
3. **Queue in order.** `enqueue` can replace a queued slider value only for a continuation with the same action, code and zone. An intervening key or effect change keeps its place. `Continue` also lets the core treat a drag as a single undo step.
4. **Cross the bridge.** `WailsLighting.edit` uses `Call.ByName` to invoke `gmmkctl/desktop/features/lighting/ui.Controller.Edit`. The [Go DTO](../../desktop/features/lighting/ui/dto.go) is converted into a domain command. A successful call returns a snapshot. An error leaves the previous snapshot visible.
5. **Render and follow up.** `publish` updates the model and `notify` calls subscribers. While busy, the ViewModel polls status at 225 millisecond intervals. It ignores older revisions and avoids replacing status while a save is underway.

### The shape of a response

| Field | Meaning for the view |
| --- | --- |
| `Startup.Codes`, `SideCodes`, `Palette`, `Levels` | Ordered layout and choices supplied by Go. `Startup` also carries the initial snapshot, preview flag and timing preferences. |
| `State.keys` and `State.sides` | Saved colours, including disabled ones the owner may bring back. Nested light fields use lower-case JSON names such as `level`. |
| `ActiveKeys` and `ActiveSides` | Domain-selected overrides for drawing. An absent entry follows the preset. A static entry at zero brightness stays dark. |
| `DefaultKey` and `DefaultSide` | Initial controls for an individual position with no saved colour. |
| `Status.Phase`, `Revision`, `Error` and `CanUndo` | Transfer progress and available actions. A new local snapshot can precede a completed hardware transfer. |

The most useful debugging question is whether the colour exists in the **saved** map, the **active** map, or both. During an individual test, `display` overlays a temporary trial on the active map. The owner's profile remains available for restoration.

## 4. Turning values into light

[Three.js](https://threejs.org/) draws the three-dimensional (3D) view using Web Graphics Library 2 (WebGL 2). The [Blender](https://www.blender.org/) exporter tags keycaps, legends, lights and case parts. The checked-in [clay.glb](../../desktop/assets/clay.glb) is the binary form of the [Graphics Library Transmission Format](https://www.khronos.org/gltf/), commonly called glTF. The same model supports several finishes.

```mermaid
flowchart TB
    S[Active snapshot] --> E[Zone effects and overrides]
    W[Wave clock] --> E
    E --> P[102 light samples]
    P --> M[Key and badge materials]
    P --> D[Two diffuser rows]
    D --> F[Side glow in scene]
    D --> R[Preview strips]
    M --> Canvas[Keyboard canvas]
    F --> Canvas
```

| Module | What it computes |
| --- | --- |
| [keyboard.ts](../../desktop/features/lighting/ui/keyboard.ts) | Loads the mesh, positions the camera, distinguishes a drag from a click, and maps pointer hits to a zone and slot. |
| [preview.ts](../../desktop/features/lighting/ui/preview.ts) and [wave.ts](../../desktop/features/lighting/ui/wave.ts) | Map staggered keys to 15 colour columns. The slow Wave defaults to 4.725 seconds per circuit from [optical observations](../../desktop/README.md#what-the-recording-established). Its live starting position is unknown. |
| [materials.ts](../../desktop/features/lighting/ui/materials.ts) | Packs 80 key samples, 20 side samples and two badge samples into a shared texture, a small array read by graphics programs called shaders. The two badge samples represent one controllable badge. |
| [diffuser.ts](../../desktop/features/lighting/ui/diffuser.ts) | Mixes nearby red, green and blue (RGB) intensities in linear light. Each bar has 81 display samples. Weights sum to one even at the ends, keeping solid colours uniform. |

[![Alternating blue and red dots on the left mix into a purple physical-looking bar in the preview](../images/diffusion.png)](../images/diffusion.png)

*The dots show the requested colours. The strip estimates their combined appearance. Blending only changes the preview.*

The graphics code groups geometry, limits the pixel ratio to 1.6, requests a low-power rendering context and cancels animation work when the page is hidden. Native verification checks for 12 draw calls in the tested scene. These are workload controls, not a measured battery-life improvement. The preview clock never streams its animation frames to the board.

## 5. Reading the Power screen

The [battery ViewModel](../../desktop/features/battery/ui/viewmodel.ts) receives readings with a reliability flag from Go. Missing values stay missing. The [chart](../../desktop/features/battery/ui/chart.ts) distinguishes gaps from actual discharge. A reading must be less than ten minutes old to qualify as fresh, and intervals longer than 650 seconds break continuity.

A remaining-time estimate needs a current, uninterrupted wireless session of at least 30 minutes and a drop of at least two percentage points. A cable connection, an increase in charge or a gap interrupts the session. With history enabled, a fall from 80% to 77% over one hour implies three percentage points per hour. Dividing 77 by 3 gives roughly 26 hours **if the rate holds**. This example illustrates the calculation only.

The [device ViewModel](../../desktop/features/device/ui/viewmodel.ts) shows current timers and restoration state. A timer request can fail if the profile or timer values changed externally. Refresh before proposing another edit.

## 6. Change and verify

For a new control, start with its valid domain operation. Update the Go controller and DTO, the TypeScript port and the bridge client together. Then bind the control, check keyboard navigation and test a rapid target change. A successful type check cannot detect every misspelt `Call.ByName` string.

```powershell
npm --prefix desktop run build
npm --prefix desktop test
```

[Browser tests](../../desktop/test.mjs) run the real controllers via a [test-only Go process](../../desktop/internal/uitest/main.go). Rebuild the executable before `--verify` to check the native bridge and embedded assets. Exceptions while loading the model are surfaced in the editor. A clean checkout should never require regenerating the model.

**Next → [Core · domain rules, state and concurrency](core.md)**
