# Getting Started

note-zephyr is the official Zephyr library for communicating with the Notecard over I2C or serial. It is packaged as a west module and works with any Zephyr board that has an I2C bus or UART connected to a Notecard. It requires Zephyr 3.7 LTS or later, the Zephyr SDK, and west.

note-zephyr is built on note-c, the Blues C library, and adds no API of its own: application code calls note-c directly after `#include <note.h>` (`NoteNewRequest()`, `NoteRequest()`, `NoteRequestResponse()`, `JAdd...()` and so on). note-zephyr supplies everything note-c needs from the platform: it registers note-c's memory, timing, mutex, and logging hooks with Zephyr kernel services at boot, and provides a devicetree driver for the I2C or serial connection.

Use this document to orient yourself, then follow the [Recommended Workflow](#recommended-workflow) below, pulling in detailed guidance from the `firmware_best_practices` tool (pass `sdk: zephyr`) as each step calls for it.

## Before You Start — Gather Requirements

Collect the following from the user BEFORE writing any code. Do not guess these — ask if they are not already known.

- **REQUIRED: ProductUID.** The `com.company.name:product` identifier that binds the device to a Notehub project. Without it, the firmware will build and run but data will never reach Notehub. If the user does not have one, guide them to claim one at [notehub.io](https://notehub.io) (see [Finding a ProductUID](https://dev.blues.io/notehub/notehub-walkthrough/#finding-a-productuid)) before proceeding. It goes in `CONFIG_BLUES_NOTEHUB_PRODUCT_UID`; never make one up.
- **Board.** The Zephyr board the application runs on, which sets the board name for `west build -b` and the node labels in the overlay. Do not assume one. Blues sells the Swan (`swan_r5`) and the Cygnet (`cygnet`), plus the Notecarrier CX, whose onboard STM32 host is the Cygnet's MCU. Any Zephyr board with an I2C bus or UART wired to a Notecard works, though. The Notecarrier only matters for power management, so ask about it at that step (step 7 below).
- **On a Notecarrier CX**, build for `cygnet`; Zephyr has no CX board, and the CX's host is the Cygnet's STM32L433. The Notecard is on the host's I2C1 (`&feather_i2c`, also `&i2c1`), and I2C is the only option: the Notecard's serial port isn't connected to the host. The CX's Qwiic connector and its header's `SCL`/`SDA` pins are on the same I2C1 bus, so sensors there share the bus with the Notecard (see Sharing the I2C Bus in `best_practices`). The Zephyr console is on the host's LPUART1, which reaches the CX's debug connector, so it appears on the virtual COM port of an STLINK (such as an STLINK-V3MINI) connected there, at 115200.
- **Connection interface.** Default to I2C. If serial, ask which UART.
- **Workspace.** Whether the user already has a Zephyr workspace and SDK. Look for a `.west` folder in or above the project, or ask. Build there rather than creating a new workspace, which downloads several GB.
- **Sensors and data.** What the user wants to measure, and the specific sensor parts.
- **Sync cadence.** How often data must reach Notehub, and how quickly the device must act on commands or environment variable changes sent from Notehub. Also ask whether the device is battery-powered, and if so, the battery type. Together these determine the `hub.set` `mode` and sync intervals: `voutbound`/`vinbound` for battery-powered devices, otherwise `outbound`/`inbound`.

## Installing note-zephyr

List note-zephyr in the application's west manifest, pinned to a release tag rather than a branch. Find the tags of the latest releases of Zephyr and note-zephyr, as GitHub marks them (not pre-releases or drafts):

```bash
for repo in zephyrproject-rtos/zephyr blues/note-zephyr; do
  echo "$repo: $(curl -sI https://github.com/$repo/releases/latest | sed -n 's|^[Ll]ocation: .*/tag/||p' | tr -d '\r')"
done
```

To start a new workspace, save this as `west.yml` in the application's directory, with those tags as the two `revision` values, and run `west init -l <app-dir>`:

<!-- sample: zephyr/basic west.yml -->
```yaml
manifest:
  projects:
    - name: zephyr
      revision: <latest Zephyr tag>
      url: https://github.com/zephyrproject-rtos/zephyr
      import:
        name-allowlist:
          - cmsis_6
          - hal_stm32
    - name: note-zephyr
      path: modules/note-zephyr
      revision: <latest note-zephyr tag>
      submodules: true
      url: https://github.com/blues/note-zephyr
```

`name-allowlist` limits the modules `west update` fetches to the ones the board needs. `cmsis_6` and `hal_stm32` cover STM32 boards such as the Swan and Cygnet: about 1.5 GB of modules, where `import: true` fetches every vendor's HAL, about 8 GB. For another board, list its HAL module instead of `hal_stm32` (the names are in `zephyr/west.yml`, such as `hal_nordic` or `hal_espressif`). If the build fails because a module is missing, add it to the list and run `west update` again.

`submodules: true` is REQUIRED: note-zephyr pulls in note-c as a git submodule, and the build fails without it. In an existing workspace, add only the `note-zephyr` entry. Then fetch the module:

```bash
west update
```

west discovers note-zephyr automatically from its `zephyr/module.yml`, so nothing needs to be added to the application's `CMakeLists.txt`.

## Configuration

Two pieces of configuration are needed: Kconfig options in `prj.conf`, and a devicetree node that describes how the Notecard is connected.

```ini
CONFIG_BLUES_NOTECARD=y

# The Notehub project's ProductUID. Ask the user for the value.
CONFIG_BLUES_NOTEHUB_PRODUCT_UID=""

# Show log output, including note-c's request/response log
CONFIG_LOG=y
CONFIG_BLUES_NOTECARD_LOGGING=y
```

Do not add `CONFIG_NEWLIB_LIBC=y`, even though older examples include it. Current Zephyr SDKs ship picolibc only, so the option only produces a Kconfig warning, and note-c works with picolibc.

`CONFIG_BLUES_NOTEHUB_PRODUCT_UID` makes the ProductUID available to code as a string constant. note-zephyr does NOT send it to the Notecard; pass it in a `hub.set` request. If the build prints a `Product UID is not set` warning, it is empty.

Other options, with their defaults:

| Option | Default | Description |
| :--- | :--- | :--- |
| `CONFIG_BLUES_NOTECARD_HOOKS_HEAP_SIZE` | `16384` | Size, in bytes, of the dedicated heap note-c allocates from. Increase it for large Notes, large web responses, or binary data. |
| `CONFIG_BLUES_NOTECARD_HOOKS_HEAP_TIMEOUT` | `10` | How long, in milliseconds, an allocation waits for free memory. |
| `CONFIG_BLUES_NOTECARD_LOGGING` | `y` | Send note-c's log output to the Zephyr logging subsystem. |
| `CONFIG_BLUES_NOTECARD_I2C_MUTEX` | `y` | Provide a mutex for sharing the I2C bus with other peripherals. |

note-zephyr finds the Notecard through ONE devicetree node with `compatible = "blues,notecard"`, in a board overlay (`boards/<board>.overlay` or `app.overlay`). The transport is chosen by where the node sits; there is no separate option. Use one node, I2C or UART, not both.

For I2C, place the node on the I2C bus, with `reg` set to the Notecard's I2C address (`0x17` by default):

```dts
&i2c1 {
	status = "okay";

	notecard@17 {
		compatible = "blues,notecard";
		reg = <0x17>;
		status = "okay";
	};
};
```

For serial, place the node inside the UART and set the UART's speed to 9600 baud, the fixed rate of the Notecard's serial interface:

```dts
&uart1 {
	status = "okay";
	current-speed = <9600>;

	notecard {
		compatible = "blues,notecard";
		status = "okay";
	};
};
```

Replace `i2c1` and `uart1` with the board's node labels. Boards with a Feather header, such as the Blues Swan and Cygnet, also provide `feather_i2c` and `feather_serial`. If the Notecard's I2C address was changed, update both `reg` and the unit address after `@`.

## Recommended Workflow

Work through these steps in order. Each step names the `document_type` to retrieve from the `firmware_best_practices` tool (pass `sdk: zephyr`).

1. **Scaffold the project.** Create the application directory with `west.yml` (new workspace only), `CMakeLists.txt`, `prj.conf`, a board overlay, `src/main.c`, and a separate source file (with header) for all Notecard code, following the [Code Layout](#code-layout) rules below. Add a `README.md` describing the project and how to wire any sensors.
2. **Write the initial integration** — Notecard configuration (`hub.set`) plus a basic sensor-read-and-`note.add` loop. Start in `continuous` mode with a `duration` of 15 minutes, and add `"sync": true` to each `note.add`, for easy debugging. Retrieve `best_practices` for a complete working example, response checking, threading rules, and memory. **Read this first.**
3. **Use Note templates** for every Notefile to minimise bandwidth. Retrieve `templates`. ALWAYS use templates for Notes.
4. **Add sensors.** Prefer the Zephyr sensor API and in-tree drivers where they exist. Use `docs_search` for Notecard-specific sensor questions.
5. **Build, flash, and confirm it works.** Don't stop at a successful build. If `west` and a debug probe (such as an STLINK) are available, offer to flash the board yourself: run `west flash`, then read the board's console and check note-c's request/response log for errors. On Blues boards the console is the STLINK's virtual COM port at 115200 baud. If the user would rather flash it themselves, or the tools aren't available, give them the exact commands. Retrieve `debugging` for note-c's log, troubleshooting a connection that never reaches the Notecard, watching syncs, and Notecard trace mode. Confirm the device's events are arriving in Notehub before optimising anything, allowing for the time until the next sync. If the Notehub MCP server is connected, use it to look up the device's recent events in the project. If it isn't, ask the user to check the project's Events page on notehub.io, and mention that adding the Notehub MCP server (https://mcp.notehub.io/mcp) would let you check this yourself.
6. **Tune connectivity.** Retrieve `connectivity` to switch to `periodic` mode, set the sync intervals to match the user's cadence (voltage-variable `voutbound`/`vinbound` on battery power), force syncs when needed, and receive inbound data, including interrupt-driven inbound with `ATTN`.
7. **Optimise for power — last.** Only after the application is confirmed working, ask the user if they want to reduce power consumption. If they do, ask which Notecarrier they use (the Notecarrier F and CX each have a specific pattern) or, for other hardware, how the Notecard's `ATTN` pin is wired to the host. Then retrieve `power_management`.

Throughout: validate every Notecard request with the `api_validate` tool, and use `docs_search` for anything not covered here.

Build and flash like any other Zephyr application:

```bash
west build -b <board> path/to/app
west flash
```

An overlay can also be passed on the command line, which is handy when switching between I2C and serial wiring: `west build -b <board> path/to/app -- -DEXTRA_DTC_OVERLAY_FILE=$PWD/i2c.overlay`.

## Code Layout

- Put ALL Notecard code in its own source file and header (for example `src/notecard.c` and `src/notecard.h`), and add it to `target_sources()` in `CMakeLists.txt`. Keep `main.c` thin.
- Limit modifications to the user's existing code; prefer to add new functions to the Notecard source file.
- Provide an init function that configures the Notecard with `hub.set` and returns whether the Notecard confirmed it. The caller must retry it until it succeeds (see `best_practices`).
- There is NO initialisation call for the library itself. note-zephyr sets everything up before `main()` runs. NEVER call `NoteSetFn*()` (`NoteSetFnDefault()`, `NoteSetFnI2C()`, `NoteSetFnSerial()` and the rest): that replaces the hooks note-zephyr registered.
- Use `CONFIG_BLUES_NOTEHUB_PRODUCT_UID` for the ProductUID. Do not repeat the value in code.
- Use Zephyr logging (`LOG_MODULE_REGISTER()`, `LOG_INF()`, `LOG_ERR()`) for the application's own messages.

## Design Patterns

ALWAYS:

- use templates for Notes and ensure that the data types are correct (retrieve `templates`).
- use Blues Expert tools to check and validate Notecard requests and responses.
- send Notecard requests from `main()` or a thread, never from an interrupt handler or a work item that must not block.

NEVER:

- invent requests, arguments, or response fields. If `api_docs` doesn't list a name, it doesn't exist.
- call `NoteSuspendTransactionDebug()`, `NoteResumeTransactionDebug()`, or `NoteTurboIO()`. They are deprecated.
- use `env.set`; it is deprecated. Set environment variables in Notehub, or use `env.default` for a default value.

## Further Reading

Queries about note-zephyr specifics should be made to the `docs_search` tool. Additionally:

- [Zephyr Library guide](https://dev.blues.io/tools-and-sdks/firmware-libraries/zephyr-library/) and [C Library API reference](https://dev.blues.io/tools-and-sdks/firmware-libraries/c-library/#api-reference) (note-zephyr's API is note-c's).
- [note-zephyr GitHub Repository](https://github.com/blues/note-zephyr), including the `blinky`, `message-queues`, `binary`, and `shell` examples in `examples/`.
- note-zephyr ships an `AGENTS.md` with agent guidance for the module. Suggest the user add this line to their application's `AGENTS.md`: `Before writing code that uses Notecard, follow @../modules/note-zephyr/AGENTS.md` (this path fits the manifest above; `west list -f "{abspath}" note-zephyr` prints the module's folder otherwise). If the project also has a `CLAUDE.md`, it should contain the line `@AGENTS.md`.
