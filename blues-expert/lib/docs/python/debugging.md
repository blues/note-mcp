# Python (CPython) Notecard Debugging

note-python's request/response log, `request()`'s failure messages, and the program's own `print()` output all go to standard output. When the program runs in a terminal or SSH session, they appear there; when it runs as a systemd service, they go to the journal (`journalctl -u <service> -f`). Run Python with `-u`, or set `PYTHONUNBUFFERED=1`, so lines appear as they happen rather than in blocks. The shared section below describes the log itself.

## When the Notecard Doesn't Answer

If opening the Notecard fails with `Failed to reset Notecard.`, nothing that answers like a Notecard is on that port. Check, by connection:

**I2C (`/dev/i2c-1`):**

- `sudo i2cdetect -y 1` shows `17`. If `/dev/i2c-1` doesn't exist, I2C isn't enabled, or the Pi wasn't rebooted after enabling it (see `firmware_entrypoint`).
- The user can open `/dev/i2c-1`: a `Permission denied` error means the user isn't in the `i2c` group.
- If requests fail intermittently on a Raspberry Pi, switch to serial (see `firmware_entrypoint`); Raspberry Pi I2C controllers have a history of clock-stretching problems.

**Serial on a Notecarrier Pi:**

- The `SERIAL TXRX` switch is `ON`.
- The baud rate is 115200: the Notecarrier Pi connects the Pi's UART to the Notecard's `AUX` port.
- On a Raspberry Pi 5, the port is `/dev/ttyAMA0`. `/dev/serial0` is the Pi 5's debug UART connector, and opening it fails with `Failed to reset Notecard.`.
- The serial console is off and the UART is on (`raspi-config nonint do_serial_cons 1` and `do_serial_hw 0`, then a reboot). A `Permission denied` error means the user isn't in the `dialout` group.

**USB:**

- The port name is right: `ls /dev/ttyACM*` on Linux, `ls /dev/cu.usbmodem*` on macOS, or Device Manager on Windows. `could not open port ... No such file or directory` means the port doesn't exist: the Notecard is unplugged, or the name is wrong.
- No other program, such as a serial terminal, has the port open.
- After the cable is unplugged, every request fails until the program opens the port again (see USB in `best_practices`).

If `import notecard` fails with `No module named 'periphery'`, install `python-periphery` in the same environment as note-python (see `firmware_entrypoint`).

## When Requests Fail

`request()` prints `Notecard request <name> failed: <error>`. If the error is `Failed to transact with Notecard.` or `Failed to reset Notecard.`, the Notecard stopped answering mid-run; on I2C and a Pi's UART, the next request recovers on its own once it is back. Any other error came from the Notecard itself: see the table in the shared section below.

## Using a Debugger

The program is plain Python, so any Python debugger works, including `breakpoint()` and an IDE's debugger over SSH. Requests time out after 30 seconds, so pausing in the middle of a request can make it fail.
