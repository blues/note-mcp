# Python (CPython) Notecard Debugging

note-python's request/response log, `request()`'s failure messages, and the program's own `print()` output all go to standard output. When the program runs in a terminal or SSH session, they appear there; when it runs as a systemd service, they go to the journal (`journalctl -u <service> -f`). Run Python with `-u`, or set `PYTHONUNBUFFERED=1`, so lines appear as they happen rather than in blocks. The shared section below describes the log itself.

## When the Notecard Doesn't Answer

If opening the Notecard fails with `Failed to reset Notecard.`, nothing that answers like a Notecard is on that port. Check, by connection:

**I2C (`/dev/i2c-1`):**

- `sudo i2cdetect -y 1` shows `17`. If `/dev/i2c-1` doesn't exist, I2C isn't enabled, or the Pi wasn't rebooted after enabling it (see `firmware_entrypoint`).
- The user can open `/dev/i2c-1`: a `Permission denied` error means the user isn't in the `i2c` group.
- If the Notecard answers but requests fail intermittently, run the I2C check below.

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

## Checking I2C on a Raspberry Pi

The Raspberry Pi 4 and earlier have an I2C hardware bug with clock stretching, which the Notecard can use, so I2C can fail intermittently even when `i2cdetect` finds the Notecard (see `firmware_entrypoint`). Run this check once the Notecard answers over I2C, on any Raspberry Pi model. Stop the main program first: two programs using the Notecard at once corrupt each other's transfers, which looks like a bus problem.

<!-- sample: python/i2c_check i2c_check.py -->
```python
"""Doc example: check that I2C to the Notecard is reliable on this host."""
import contextlib
import io
import time

from periphery import I2C
import notecard

REQUESTS = 200

nCard = notecard.OpenI2C(I2C("/dev/i2c-1"), 0, 0, debug=True)
problems = 0
start = time.monotonic()
for i in range(REQUESTS):
    log = io.StringIO()
    with contextlib.redirect_stdout(log):
        try:
            nCard.Transaction({"req": "card.version"})
        except Exception as e:
            print("Request failed:", e)
    # A clean request logs only the request and the reply. Anything else is
    # an I2C error, a corrupted reply, or a reset, which note-python retried.
    extra = [line for line in log.getvalue().splitlines()
             if not line.startswith(("{", "Using transaction timeout"))]
    if extra:
        problems += 1
        print(f"Request {i + 1}:", " | ".join(extra))
print(f"{REQUESTS} requests in {time.monotonic() - start:.0f} s, "
      f"{problems} with I2C problems")
```

On a Raspberry Pi 5 with a Notecarrier Pi, it takes about 25 seconds and ends with `200 requests in 25 s, 0 with I2C problems`. Any request with a problem means the bus is unreliable on this host: recommend switching to serial (see `firmware_entrypoint`), and say why. On a Raspberry Pi 5, suggest updating Raspberry Pi OS and running the check again first.

During normal running, these in the debug log show the same problem, when they appear between a request and its reply:

- `Resetting Notecard I2C communications.` after the first request. It always appears once, when the Notecard is opened.
- `[Errno 121] I2C transfer: Remote I/O error` or `[Errno 110] I2C transfer: Connection timed out`.
- `Serial-over-I2C error: reported data length (...) differs from actual data length (...)`.
- `CRC error on response from Notecard.` or `Sequence number mismatch`.
- From `request()`: `Failed to transact with Notecard.`, or a JSON error such as `Expecting value: line 1 column 1 (char 0)`.

Resets and errors just after the Notecard restarts, for example after a firmware update, are expected and don't count. Recurring ones while the Notecard is running normally do.

## When Requests Fail

`request()` prints `Notecard request <name> failed: <error>`. If the error is `Failed to transact with Notecard.` or `Failed to reset Notecard.`, the Notecard stopped answering mid-run; on I2C and a Pi's UART, the next request recovers on its own once it is back. If these, or JSON errors, recur on I2C while the Notecard is running normally, see [Checking I2C on a Raspberry Pi](#checking-i2c-on-a-raspberry-pi). Any other error came from the Notecard itself: see the table in the shared section below.

## Using a Debugger

The program is plain Python, so any Python debugger works, including `breakpoint()` and an IDE's debugger over SSH. Requests time out after 30 seconds, so pausing in the middle of a request can make it fail.
