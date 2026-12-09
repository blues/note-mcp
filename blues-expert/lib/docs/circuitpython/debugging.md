# CircuitPython Notecard Debugging

note-python's request/response log, `request()`'s failure messages, and the program's own `print()` output all go to the board's serial console: the USB serial port that CircuitPython creates next to the `CIRCUITPY` drive. On a Swan, that's the Swan's own USB port, not the Notecarrier's. Open it with any serial terminal, at any baud rate. The shared section below describes the log itself.

## Reading the Console

- `code.py output:` marks the start of each run.
- Saving any file to `CIRCUITPY` stops the program and runs `code.py` again: `Code stopped by auto-reload. Reloading soon.`. A request in progress is cut off; the new run's `OpenI2C()` resets the connection, so the Notecard needs nothing else.
- A traceback followed by `Code done running.` means `code.py` stopped on an uncaught exception, and the board will do nothing more until a file is saved or the board is reset. The `try`/`except` in `best_practices` prevents this in a running device; while developing, it shows where the program failed.
- `Error, restarting:` comes from that `try`/`except`. The line shows the exception, and the program starts again 10 seconds later.

## When the Notecard Doesn't Answer

If opening the Notecard fails with `Failed to reset Notecard.`, nothing at address `0x17` answered like a Notecard. Run this as `code.py` to list the addresses on the bus:

```python
"""Doc example: list the devices on the board's I2C bus."""
import board

i2c = board.I2C()
while not i2c.try_lock():
    pass
try:
    print("I2C devices:", [hex(address) for address in i2c.scan()])
finally:
    i2c.unlock()
```

On a Notecarrier F, the list includes `0x17`, the Notecard, along with any Qwiic sensors. If `0x17` is missing:

- Check that the Feather is seated fully in the Notecarrier's headers, and the Notecard in its M.2 slot.
- Check that the Notecarrier is powered, from its USB connector or a battery.
- If the Notecard's I2C address was changed with `card.io`, open it at that address: `notecard.OpenI2C(board.I2C(), address, 0)`.

Missing libraries show up as `ImportError`s:

- `No module named 'notecard'`: note-python's `notecard` folder isn't at `CIRCUITPY/lib/notecard` (see `firmware_entrypoint`).
- `No module named 'adafruit_bus_device'` (or another `adafruit_` module) when a sensor driver is imported: a library that the driver depends on is missing. `circup install` installs dependencies along with the driver.

## When the Board Doesn't Appear

If the `CIRCUITPY` drive and the console are both missing, the board is stuck, or isn't connected over USB. Press the board's `RESET` button. On a Notecarrier F with a LiPo battery connected, unplugging the board's USB cable doesn't restart it: the Notecarrier keeps it powered.

## When Requests Fail

`request()` prints `Notecard request <name> failed: <error>`. On CircuitPython, a request that got no reply fails about 40 seconds after it was sent, with `Failed to acquire I2C lock.`, and the next request works (see `best_practices`). If that happens repeatedly, check the bus with the scan above, and if the Notecard reads a device on the same bus, such as a BME280 or a Mojo, see Sharing the I2C Bus in `best_practices`. Any other error came from the Notecard itself: see the table in the shared section below.

## Trace Mode on a Notecarrier F

The Notecard's own USB port is the Notecarrier F's USB connector. Connect it to the computer, alongside the board's USB cable, to use the In-Browser Terminal or trace mode (see the shared section below). The application can keep running on I2C while you do.
