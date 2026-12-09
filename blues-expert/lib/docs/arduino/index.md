# Getting Started

The Arduino Library, note-arduino, is a library for interacting with the Notecard.
It is a wrapper around the note-c library and provides a native Arduino interface for interacting with the Notecard.

This library is recommended for Arduino-based devices, in particular those that use the Arduino IDE/CLI for project management, building, and flashing.

Use this document to orient yourself, then follow the [Recommended Workflow](#recommended-workflow) below, pulling in detailed guidance from the `firmware_best_practices` tool as each step calls for it.

## Installing the note-arduino library

If required, the user may wish to install the note-arduino library using the Arduino CLI.

### Arduino CLI

```bash
arduino-cli lib install "Blues Wireless Notecard"
```

## Before You Start — Gather Requirements

Collect the following from the user BEFORE writing any code. Do not guess these — ask if they are not already known.

- **REQUIRED: Product UID.** The `com.company.name:product` identifier that binds the device to a Notehub project. Without it, the firmware will build and run but data will never reach Notehub. If the user does not have one, guide them to claim one at [notehub.io](https://notehub.io) (see [Finding a ProductUID](https://dev.blues.io/notehub/notehub-walkthrough/#finding-a-productuid)) before proceeding.
- **Host MCU.** The board the sketch runs on, which sets the Arduino board package and FQBN. Do not assume one. Blues sells the Swan and the Cygnet, plus the Notecarrier CX, whose onboard STM32 host uses the Cygnet board definition. Any Arduino-compatible board can drive a Notecard, though. The Notecarrier only matters for power management, so ask about it at that step (step 7 below).
- **On a Notecarrier CX**, build for the Cygnet (FQBN `STMicroelectronics:stm32:Blues:pnum=CYGNET`, from the STM32 core). The Notecard is on the host's I2C bus, and I2C is the only option, because the Notecard's serial port isn't connected to the host. The CX's Qwiic connector and its header's `SCL`/`SDA` pins are on the same bus. `Serial` is the host's USB port and only works while the CX's USB-C switch is set to `HST`. With the switch at `NC` (Notecard), send debug output to an STLINK's virtual COM port instead (see Using the STLinkV3 Debugger in `best_practices`).
- **Connection interface.** Default to I2C for the Notecard unless the user needs serial. If serial, ask which UART/port.
- **Sensors and data.** What the user wants to measure, and the specific sensor parts. Prefer I2C sensors with an Adafruit Arduino library where possible.
- **Sync cadence.** How often data must reach Notehub. Also ask how quickly the device must act on commands or environment variable changes sent from Notehub. Also ask whether the device is battery-powered, and if so, the battery type. Together these determine the `hub.set` `mode` and sync intervals: `voutbound`/`vinbound` for battery-powered devices, otherwise `outbound`/`inbound`.

## Recommended Workflow

Work through these steps in order. Each step names the `document_type` to retrieve from the `firmware_best_practices` tool (pass `sdk: arduino`).

1. **Scaffold the project.** Create the sketch directory, a `README.md`, and a separate library file for all Notecard code, following the [Code Layout](#code-layout) rules below.
2. **Write the initial integration** — Notecard init (`hub.set`) plus a basic sensor-read-and-`note.add` loop. Start in `continuous` mode with a `duration` of 15 minutes, and add `"sync": true` to each `note.add`, for easy debugging. Retrieve `best_practices` for a complete working example, Notecard response-checking, and general embedded firmware guidance. **Read this first.**
3. **Use Note templates** for every Notefile to minimise bandwidth. Retrieve `templates`. ALWAYS use templates for Notes.
4. **Add sensors.** Retrieve `sensors` for wiring and reading common I2C parts.
5. **Upload, and confirm it works.** Don't stop at a successful compile. If `arduino-cli` and the board's core are installed and the board is connected, offer to upload the sketch yourself (`arduino-cli compile --fqbn <fqbn> <sketch>`, then `arduino-cli upload --fqbn <fqbn> -p <port> <sketch>`). Then read its serial output (`arduino-cli monitor -p <port> -c baudrate=115200`) and check the Notecard request/response log for errors. If the user would rather upload it themselves, or the tools aren't available, give them the exact commands. On a Swan, Cygnet, or Notecarrier CX with an STLINK:
   - If the upload fails with `init mode failed (unable to connect to the target)`, usually because the running sketch is in deep sleep, add `,upload_method=swdMethod` to the FQBN. That method connects under reset and needs STM32CubeProgrammer on the `PATH`.
   - After an STM32CubeProgrammer upload, the sketch starts. A later press of `RESET`, though, can start the chip's ROM bootloader instead, so the board looks dead. Unplugging power once fixes it.

   Retrieve `debugging` for serial output, logging, watching syncs, and Notecard trace mode. Confirm the device's events are arriving in Notehub before optimising anything, allowing for the time until the next sync. If the Notehub MCP server is connected, use it to look up the device's recent events in the project. If it isn't, ask the user to check the project's Events page on notehub.io, and mention that adding the Notehub MCP server (https://mcp.notehub.io/mcp) would let you check this yourself.
6. **Tune connectivity.** Retrieve `connectivity` to switch to `periodic` mode, set the sync intervals to match the user's cadence (voltage-variable `voutbound`/`vinbound` on battery power), force syncs when needed, and receive inbound data.
7. **Optimise for power — last.** Only after the sketch is confirmed working, ask the user if they want to reduce power consumption. If they do, ask which Notecarrier they use (the Notecarrier F and CX each have a specific pattern) or, for other hardware, how the Notecard's `ATTN` pin is wired to the host. Then retrieve `power_management`.

Throughout: validate every Notecard request with the `api_validate` tool, and use `docs_search` for anything not covered here.

## Code Layout

When either creating a new project or retrofitting existing projects to use the Notecard, ensure that the following structures are present:

- ALL Notecard code should be in a separate library file from the main sketch (VERY IMPORTANT).
- Limit modifications to the user's Arduino code; prefer to add new functions to the library file.
- A 'init' function that initializes the Notecard, along with `hub.set` commands to configure the Notecard.
  - Before optimising the code, set the `mode` to `continuous` with a `duration` of 15 minutes for easy debugging. Use a comment to indicate that the user should change this to `periodic`, with `voutbound`/`vinbound` (battery-powered) or `outbound`/`inbound` intervals, to fit their application (see the `connectivity` document).
- Use plain `sendRequest()` and `requestAndResponse()` by default. They already retry a request that fails with an I/O error. The exception is startup: the first request after boot resets the Notecard interface, and a failed reset returns an `{io}` error without retrying. So the 'init' function must return whether `hub.set` succeeded, and the caller must retry it with a new request until it does (see the `best_practices` example). `sendRequestWithRetry()`/`requestAndResponseWithRetry()` are an alternative for requests the application cannot proceed without.
- Once the initial pass has been made, optimise for power efficiency using the `power_management` document type (step 7 above).

## Design Patterns

Work through the following design patterns to ensure that target projects are easy to maintain and extend.

ALWAYS:

- use templates for notes and ensure that the data types are correct. ALWAYS use the `firmware_best_practices` tool with the `templates` document type for more information.
- use the I2C interface for Notecard communication, unless instructed otherwise by the user.
- use Blues Expert tools to check and validate Notecard requests and responses.
- generate a header comment in both the `.cpp` and the `.h` files that contains the following information:

```c
/***************************************************************************
  <LIBRARY_NAME> - Library for <DESCRIPTION>

  This library encapsulates all Notecard functionality for the <PROJECT_NAME>.
  This is specific to your project and is NOT A GENERAL PURPOSE LIBRARY.

  THIS FILE SHOULD BE EDITED AFTER GENERATION.
  IT IS PROVIDED AS A STARTING POINT FOR THE USER TO EDIT AND EXTEND.
***************************************************************************/
```

TRY TO:

- use the Serial interface for debugging, if possible. This should be easily disabled by the user, if not needed.

NEVER:

- layer note-c calls within the user's application code. If the Notecard is used, it should be handled by a function in the newly created library file.

## Further Reading

Queries about note-arduino specifics should be made to the `docs_search` tool.
Additionally, the following resources may be useful:

- [note-arduino GitHub Repository](https://github.com/blues/note-arduino)
- The note-arduino library ships its own `AGENTS.md` with the library's setup, common requests, and mistakes to avoid. Suggest the user add this line to their project's `AGENTS.md`, with `<path>` replaced by the folder where the Blues Wireless Notecard library is installed (for the Arduino IDE, the `Blues_Wireless_Notecard` folder in their Arduino libraries folder; for PlatformIO, `.pio/libdeps/<env>/Blues\ Wireless\ Notecard`): `Before writing code that uses Notecard, follow @<path>/AGENTS.md`. If the project also has a `CLAUDE.md`, it should contain the line `@AGENTS.md`.
