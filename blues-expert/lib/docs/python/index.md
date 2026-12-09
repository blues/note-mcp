# Getting Started

note-python is the official Python library for communicating with the Notecard over I2C, serial, or USB. This document covers note-python on CPython: Linux (including the Raspberry Pi), macOS, and Windows. For CircuitPython or MicroPython on a microcontroller, use `sdk: circuitpython` instead.

Use this document to orient yourself, then follow the [Recommended Workflow](#recommended-workflow) below, pulling in detailed guidance from the `firmware_best_practices` tool (pass `sdk: python`) as each step calls for it.

## Before You Start — Gather Requirements

Collect the following from the user BEFORE writing any code. Do not guess these — ask if they are not already known.

- **REQUIRED: ProductUID.** The `com.company.name:product` identifier that binds the device to a Notehub project. Without it, the program will run but data will never reach Notehub. If the user does not have one, guide them to claim one at [notehub.io](https://notehub.io) (see [Finding a ProductUID](https://dev.blues.io/notehub/notehub-walkthrough/#finding-a-productuid)) before proceeding. Never make one up.
- **Host and connection.** The computer the program runs on, and how the Notecard is connected to it:
  - **A Raspberry Pi with a Notecarrier Pi.** I2C works without changing any switches. Serial goes through the Notecard's `AUX` port (see [Raspberry Pi With a Notecarrier Pi](#raspberry-pi-with-a-notecarrier-pi)). Ask which Raspberry Pi model: it decides how reliable I2C is.
  - **USB.** A Notecarrier's USB port, connected to any computer. Ask for the port name: on Linux, usually `/dev/ttyACM0`; on macOS, `/dev/cu.usbmodem...` (the Notecard's port often ends in `NOTE1`); on Windows, `COMn`.
  - **Other wiring.** Which I2C bus (`/dev/i2c-N`) or UART device the Notecard is on.
- **Debug output.** Where the user reads the program's output, such as an SSH session or the systemd journal. note-python's request/response log goes to standard output.
- **Existing code.** Whether the user has a program or a virtual environment already. Add to it rather than starting a new one.
- **Sensors and data.** What the user wants to measure, and the specific sensor parts.
- **Sync cadence.** How often data must reach Notehub, and how quickly the device must act on commands or environment variable changes sent from Notehub. Also ask whether the device is battery-powered. Together these determine the `hub.set` `mode` and sync intervals: `voutbound`/`vinbound` for battery-powered devices, otherwise `outbound`/`inbound`.

## Installing note-python

Install note-python with the two packages it needs and doesn't install itself: `python-periphery` (needed by `import notecard` on Linux and macOS, even for serial) and `pyserial` (for serial and USB ports). Install them into the project's virtual environment; Raspberry Pi OS and other recent Linux distributions refuse `pip install` outside one.

```bash
pip install note-python python-periphery pyserial
pip freeze > requirements.txt   # pin the versions that were installed
```

To act on the Notecard's `ATTN` pin on Linux, also install `gpiod` (see `connectivity`).

## Raspberry Pi With a Notecarrier Pi

The Notecarrier Pi connects the Notecard to the Raspberry Pi's 40-pin header. Its three DIP switches select what else is connected:

- `SERIAL TXRX` connects the Notecard's `AUX` serial port to the Pi's UART (GPIO14 and GPIO15), and enables it. Leave it `OFF` for I2C.
- `ATTN` connects the Notecard's `ATTN` pin to GPIO6 (pin 31).
- `GPS ACTIVE` powers an active GPS antenna. It must be `OFF` with a passive antenna.

Enabling the Pi's I2C or UART needs `sudo`, which usually asks for a password. If you can't enter it, give the user the commands to run. To use **I2C**:

```bash
sudo raspi-config nonint do_i2c 0
sudo reboot
# After the reboot, the Notecard appears at address 17 on bus 1:
sudo i2cdetect -y 1
```

On a Raspberry Pi 5, `/dev/i2c-1` only appears after the reboot. Open the Notecard with `notecard.OpenI2C(I2C("/dev/i2c-1"), 0, 0)` (see `best_practices`). Other devices on the Notecarrier Pi's Qwiic connector, and on the header's `SDA`/`SCL` pins, share this bus.

To use **serial**, turn the `SERIAL TXRX` switch `ON`, then turn off the Linux console on the UART and turn the UART on:

```bash
sudo raspi-config nonint do_serial_cons 1
sudo raspi-config nonint do_serial_hw 0
sudo reboot
```

The Notecarrier Pi wires the Pi's UART to the Notecard's `AUX` port, not its main serial port, so it runs at **115200** baud, not the 9600 used elsewhere. On a Raspberry Pi 5, that UART is `/dev/ttyAMA0`: `/dev/serial0` is the Pi 5's separate debug UART connector, and the Notecard doesn't answer there. On earlier models, use `/dev/serial0`.

### I2C Reliability Depends on the Raspberry Pi Model

The Notecard can stretch the I2C clock, to signal that it needs more time. How reliable I2C is depends on how the Pi's I2C controller handles that:

- **Raspberry Pi 4 and earlier** (including the Zero and Zero 2 W): the I2C controller on GPIO 2 and 3, which the Notecarrier Pi uses, has a hardware bug with clock stretching. I2C can fail intermittently, with corrupted replies, I/O errors, and resets.
- **Raspberry Pi 5**: its I2C controller handles clock stretching correctly, and I2C with the Notecard is reliable on a current Raspberry Pi OS. Early Raspberry Pi 5 kernels had I2C timing bugs, so update Raspberry Pi OS if I2C fails.

Serial doesn't use clock stretching, and Blues recommends it for production on a Notecarrier Pi (see the [FAQ](https://dev.blues.io/support/frequently-asked-questions/#why-am-i-getting-i2c-errors-with-the-notecarrier-pi-on-a-raspberry-pi)). Use I2C by default anyway, because it needs no switch or UART changes, and do the following:

1. **Find the model.** Run `cat /proc/device-tree/model` on the Pi, or ask the user.
2. **On a Raspberry Pi 4 or earlier, tell the user before writing code** that I2C can be unreliable on this model, and that serial avoids the problem. Start with I2C unless the user chooses serial.
3. **Run the I2C check** in `debugging` once the Notecard answers, on any model. If any request shows a problem, recommend switching to serial and explain why. On a Raspberry Pi 5, suggest updating Raspberry Pi OS (`sudo apt update && sudo apt full-upgrade`, then a reboot) and rerunning the check first.
4. **Keep watching the log.** The same symptoms during normal running (listed in `debugging`) mean the same thing: recommend serial. Resets just after the Notecard itself restarts are expected and don't count.

The user needs to be in the `i2c` group for I2C, `dialout` for serial, and `gpio` for `ATTN`. The first user Raspberry Pi OS creates is in all three.

## Recommended Workflow

Work through these steps in order. Each step names the `document_type` to retrieve from the `firmware_best_practices` tool (pass `sdk: python`).

1. **Set up the connection.** Install note-python as above, and turn on the interface the Notecard uses. Confirm the Notecard is reachable (for I2C, `i2cdetect` shows `17`) before writing the application. For I2C on a Raspberry Pi, run the I2C check in `debugging` too (see [I2C Reliability Depends on the Raspberry Pi Model](#i2c-reliability-depends-on-the-raspberry-pi-model)). Add a `README.md` describing the project, the hardware, how to wire any sensors, and how to install and run it.
2. **Write the initial integration** in `notecard_app.py` (the Notecard requests) and `main.py` (opening the Notecard and the main loop). Start in `continuous` mode with a `duration` of 15 minutes, and add `"sync": True` to each `note.add`, for easy debugging. Retrieve `best_practices` for the complete example, how requests fail, and how to open the Notecard on each connection. **Read this first.**
3. **Use Note templates** for every Notefile to minimise bandwidth. Retrieve `templates`. ALWAYS use templates for Notes.
4. **Add sensors.** Prefer the sensor vendor's Python driver where one exists. Use `docs_search` for Notecard-specific sensor questions.
5. **Run it and confirm it works.** If you can run commands on the host, run the program yourself and read note-python's request/response log for errors; otherwise give the user the exact commands. Retrieve `debugging` for the log, troubleshooting a Notecard that doesn't answer, watching syncs, and Notecard trace mode. Confirm the device's events are arriving in Notehub before optimising anything, allowing for the time until the next sync. If the Notehub MCP server is connected, use it to look up the device's recent events in the project. If it isn't, ask the user to check the project's Events page on notehub.io, and mention that adding the Notehub MCP server (https://mcp.notehub.io/mcp) would let you check this yourself.
6. **Tune connectivity.** Retrieve `connectivity` to switch to `periodic` mode, set the sync intervals to match the user's cadence (voltage-variable `voutbound`/`vinbound` on battery power), force syncs when needed, and receive inbound data, including with the `ATTN` pin.
7. **Reduce power use — last.** Only after the application is confirmed working, ask the user if they want to reduce power consumption. Then retrieve `power_management`.

Throughout: validate every Notecard request with the `api_validate` tool, and use `docs_search` for anything not covered here.

## Code Layout

- Put every Notecard request in `notecard_app.py`, and keep the rest of the program free of them (see `best_practices`). NEVER name a file `notecard.py`: it hides the note-python library.
- Limit modifications to the user's existing code; prefer to add new functions to `notecard_app.py`.
- Open the Notecard once, at startup, and pass the Notecard object to each function.
- Define the ProductUID once, as `PRODUCT_UID` in `notecard_app.py`.

## Design Patterns

ALWAYS:

- use templates for Notes and ensure that the data types are correct (retrieve `templates`). An integer field rejects a Python `float`, even `43.0`.
- check every reply for an `err` field, and catch the exception `Transaction()` raises when the Notecard can't be reached (see `best_practices`).
- use Blues Expert tools to check and validate Notecard requests and responses.
- use the Notecard object from one thread at a time.

NEVER:

- invent requests, arguments, or response fields. If `api_docs` doesn't list a name, it doesn't exist.
- send `card.trace` from the program (see `debugging`).
- use `env.set`; it is deprecated. Set environment variables in Notehub, or use `env.default` for a default value.

## Further Reading

Queries about note-python specifics should be made to the `docs_search` tool. Additionally:

- [Python Library guide](https://dev.blues.io/tools-and-sdks/firmware-libraries/python-library/).
- [note-python GitHub Repository](https://github.com/blues/note-python), including example programs.
- note-python ships an `AGENTS.md` with agent guidance for the library. Suggest the user add this line to their project's `AGENTS.md`: `Before writing code that uses Notecard, follow https://github.com/blues/note-python/blob/main/AGENTS.md`. If the project also has a `CLAUDE.md`, it should contain the line `@AGENTS.md`.
