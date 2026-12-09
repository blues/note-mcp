# Getting Started

note-python is the official Python library for communicating with the Notecard. This document covers note-python on CircuitPython, on a microcontroller such as the Blues Swan. For Linux, macOS, or Windows, use `sdk: python` instead. For MicroPython, see [MicroPython](#micropython) below.

Use this document to orient yourself, then follow the [Recommended Workflow](#recommended-workflow) below, pulling in detailed guidance from the `firmware_best_practices` tool (pass `sdk: circuitpython`) as each step calls for it.

## Before You Start — Gather Requirements

Collect the following from the user BEFORE writing any code. Do not guess these — ask if they are not already known.

- **REQUIRED: ProductUID.** The `com.company.name:product` identifier that binds the device to a Notehub project. Without it, the program will run but data will never reach Notehub. If the user does not have one, guide them to claim one at [notehub.io](https://notehub.io) (see [Finding a ProductUID](https://dev.blues.io/notehub/notehub-walkthrough/#finding-a-productuid)) before proceeding. Never make one up.
- **Board and carrier.** Which CircuitPython board (for example, a Swan), and how the Notecard is connected to it: which Notecarrier or other carrier board, or wired by hand. A Notecarrier F is the most common choice for a Feather board such as the Swan, but don't assume it. What the carrier connects decides the pins in every example (see [Connecting the Notecard](#connecting-the-notecard)).
- **CircuitPython version.** Read the first line of `boot_out.txt` on the `CIRCUITPY` drive. Library bundles and `.mpy` files must match the major version.
- **`ATTN`.** Whether the Notecard's `ATTN` pin is wired to a board pin, and which one. Some carriers, such as the Notecarrier F, don't connect it to the board.
- **Existing code.** Whether the board already has a `code.py`. Add to it rather than replacing it.
- **Sensors and data.** What the user wants to measure, and the specific sensor parts.
- **Sync cadence.** How often data must reach Notehub, and how quickly the device must act on commands or environment variable changes sent from Notehub. Also ask whether the device is battery-powered. Together these determine the `hub.set` `mode` and sync intervals: `voutbound`/`vinbound` for battery-powered devices, otherwise `outbound`/`inbound`.

## Installing note-python

note-python isn't in the CircuitPython library bundles, so `circup` can't install it. Copy its `notecard` folder onto the board:

1. Download the source of the latest note-python release from [PyPI](https://pypi.org/project/note-python/#files) or [GitHub](https://github.com/blues/note-python/releases), and unpack it.
2. Copy its `notecard` folder to `CIRCUITPY/lib/notecard`.
3. Record the note-python version in the project's `README.md`; there is no `requirements.txt` on CircuitPython.

The `.py` files use about 30 KB of RAM once imported, which is fine on a Swan (over 500 KB free). On a board with little RAM, compile them to `.mpy` with the `mpy-cross` that matches the board's CircuitPython version.

Install sensor drivers from the [CircuitPython library bundle](https://circuitpython.org/libraries) for the board's CircuitPython version, with `circup install <library>` or by copying them into `lib`.

## Connecting the Notecard

These docs use I2C. Whatever the carrier, the Notecard's `SDA` and `SCL` must reach the board's I2C pins, with a shared ground and pull-up resistors on both lines; on most CircuitPython boards, those pins are `board.I2C()`. The Notecard answers at address `0x17`, and sensors on the same bus share it. Two other connections are optional:

- **`ATTN`**, to a free board pin, to receive inbound data without polling (see `connectivity`).
- **`ATTN` to the board's enable pin**, so the Notecard can switch the board's power off and on (see `power_management`).

For a carrier other than the Notecarrier F, use `docs_search` for its datasheet to find which of these it connects, and where. If the user wired the Notecard by hand, ask which board pins they used.

### On a Notecarrier F

The Notecarrier F connects the Notecard's I2C to the Feather's `SCL` and `SDA`, and its Qwiic connectors share the same bus. Nothing else is connected for requests:

- **`ATTN`** isn't wired to the Feather. To use it, wire the Notecard's `ATTN` header pin to a free board pin with a jumper, such as `D5` (see `connectivity`).
- **Serial.** The Notecard's main serial port is only on its header. On Notecarrier F v1.3, the `AUX` switch in the `DFU` position connects the Feather's `RX`/`TX` to the Notecard's `AUX` pins for Notecard Outboard Firmware Update. Use I2C.
- **`FEATHER_EN`** in the `N_ATTN` position connects `ATTN` to the Feather's enable pin, so the Notecard can switch the Feather's power off and on (see `power_management`). Leave it `ON` until the application works.

## The CircuitPython Environment

- The board runs `code.py` from the `CIRCUITPY` drive at power-on, and runs it again whenever a file on the drive is saved. Put the main program in `code.py`.
- `print()` output, including note-python's request/response log, goes to the board's USB serial console (see `debugging`).
- If `code.py` ends or raises an uncaught exception, the board stops and waits until it is reset or a file is saved. A device in the field must never let that happen (see `best_practices`).
- There are no threads. The main loop does everything, one step at a time.
- Floats are single precision, so `time.monotonic()` loses precision as uptime grows. That's fine for intervals of seconds or more.

## Recommended Workflow

Work through these steps in order. Each step names the `document_type` to retrieve from the `firmware_best_practices` tool (pass `sdk: circuitpython`).

1. **Set up the board.** Confirm CircuitPython is running and `CIRCUITPY` is mounted, and install note-python as above. Confirm the Notecard answers before writing the application: the I2C scan in `debugging` lists the devices on the bus, and the Notecard is `0x17`. Add a `README.md` describing the project, the hardware and wiring, the CircuitPython and note-python versions, and how to install it.
2. **Write the initial integration** in `notecard_app.py` (the Notecard requests) and `code.py` (opening the Notecard and the main loop). Start in `continuous` mode with a `duration` of 15 minutes, and add `"sync": True` to each `note.add`, for easy debugging. Retrieve `best_practices` for the complete example, how requests fail, and keeping the program running. **Read this first.**
3. **Use Note templates** for every Notefile to minimise bandwidth. Retrieve `templates`. ALWAYS use templates for Notes.
4. **Add sensors.** Prefer the Adafruit CircuitPython driver where one exists, opened on the same `board.I2C()` as the Notecard. Use `docs_search` for Notecard-specific sensor questions.
5. **Run it and confirm it works.** Copy the files to `CIRCUITPY` and read the serial console. If you can reach the drive and the console, do this yourself; otherwise tell the user exactly what to copy and how to open the console. Retrieve `debugging` for the log, troubleshooting a Notecard that doesn't answer, watching syncs, and Notecard trace mode. Confirm the device's events are arriving in Notehub before optimising anything, allowing for the time until the next sync. If the Notehub MCP server is connected, use it to look up the device's recent events in the project. If it isn't, ask the user to check the project's Events page on notehub.io, and mention that adding the Notehub MCP server (https://mcp.notehub.io/mcp) would let you check this yourself.
6. **Tune connectivity.** Retrieve `connectivity` to switch to `periodic` mode, set the sync intervals to match the user's cadence (voltage-variable `voutbound`/`vinbound` on battery power), force syncs when needed, and receive inbound data, including with the `ATTN` pin.
7. **Reduce power use — last.** Only after the application is confirmed working, ask the user if they want to reduce power consumption. Then retrieve `power_management`.

Throughout: validate every Notecard request with the `api_validate` tool, and use `docs_search` for anything not covered here.

## Code Layout

- `code.py`: opens the Notecard and runs the main loop.
- `notecard_app.py`: every Notecard request (see `best_practices`). NEVER name a file `notecard.py`: it hides the note-python library.
- `lib/`: note-python's `notecard` folder and any sensor drivers.
- Limit modifications to the user's existing code; prefer to add new functions to `notecard_app.py`.
- Open the Notecard once, at startup, and pass the Notecard object to each function.
- Define the ProductUID once, as `PRODUCT_UID` in `notecard_app.py`.

## Design Patterns

ALWAYS:

- use templates for Notes and ensure that the data types are correct (retrieve `templates`). An integer field rejects a Python `float`, even `43.0`.
- check every reply for an `err` field, and catch the exception `Transaction()` raises when the Notecard can't be reached (see `best_practices`).
- open the I2C bus once, with `board.I2C()`, and use that object for the Notecard and every sensor.
- use Blues Expert tools to check and validate Notecard requests and responses.

NEVER:

- invent requests, arguments, or response fields. If `api_docs` doesn't list a name, it doesn't exist.
- send `card.trace` from the program (see `debugging`).
- use `env.set`; it is deprecated. Set environment variables in Notehub, or use `env.default` for a default value.

## MicroPython

note-python also runs on MicroPython, and the shared guidance applies. The differences are in opening the Notecard: there is no `board` or `busio`, so use `machine.I2C` or `machine.UART`, for example `notecard.OpenI2C(machine.I2C(0), 0, 0)`. Pin and bus numbers depend on the board. See note-python's [`mpy_example.py`](https://github.com/blues/note-python/blob/main/examples/notecard-basics/mpy_example.py). This MicroPython guidance hasn't been tested on hardware.

## Further Reading

Queries about note-python specifics should be made to the `docs_search` tool. Additionally:

- [Python Library guide](https://dev.blues.io/tools-and-sdks/firmware-libraries/python-library/), including CircuitPython configuration.
- [Using CircuitPython with Swan](https://dev.blues.io/feather-mcus/swan/using-circuitpython-with-swan/).
- [note-python GitHub Repository](https://github.com/blues/note-python), including example programs.
- note-python ships an `AGENTS.md` with agent guidance for the library. Suggest the user add this line to their project's `AGENTS.md`: `Before writing code that uses Notecard, follow https://github.com/blues/note-python/blob/main/AGENTS.md`. If the project also has a `CLAUDE.md`, it should contain the line `@AGENTS.md`.
