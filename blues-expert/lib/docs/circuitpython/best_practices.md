# CircuitPython Notecard Best Practices

The shared section below covers sending requests and checking their replies, and the complete Notecard module, `notecard_app.py`. This section covers the main program on CircuitPython: opening the Notecard, the main loop, and keeping the program running.

## Project Structure

- `code.py`: opens the Notecard, configures it, and runs the main loop.
- `notecard_app.py`: every Notecard request (see the shared section below).
- `lib/notecard/`: note-python, copied from its release (see `firmware_entrypoint`).
- `lib/`: any sensor drivers, from the CircuitPython library bundle.
- `README.md`: the project, the hardware and wiring, the CircuitPython and note-python versions, and how to install it.

## Example Application

This `code.py` opens the Notecard on the board's I2C bus (`board.I2C()`: on a Notecarrier F, the Feather's `SCL` and `SDA`), configures it, then queues a reading every minute. It uses `notecard_app.py` from the shared section below.

<!-- sample: circuitpython/basic code.py -->
```python
"""Doc example: code.py with the Notecard on the board's I2C bus."""
import time

import board
import notecard
import supervisor

import notecard_app

SAMPLE_INTERVAL_SECONDS = 60


def open_notecard():
    """Open the Notecard on the board's I2C bus, retrying until it responds."""
    while True:
        try:
            return notecard.OpenI2C(board.I2C(), 0, 0, debug=True)
        except Exception as e:
            print("Notecard not responding, retrying:", e)
            time.sleep(5)


def main():
    nCard = open_notecard()
    while not notecard_app.configure(nCard):
        print("Notecard not configured, retrying")
        time.sleep(1)

    while True:
        temp = notecard_app.read_temperature(nCard)
        voltage = notecard_app.read_voltage(nCard)
        if not notecard_app.add_reading(nCard, temp, voltage):
            print("Reading not queued")
        time.sleep(SAMPLE_INTERVAL_SECONDS)


try:
    main()
except Exception as e:  # anything unexpected: start the program again
    print("Error, restarting:", e)
    time.sleep(10)
    supervisor.reload()
```

Notes:

- `board.I2C()` returns the board's I2C bus on its `SCL` and `SDA` pins, and the same object every time it is called. Use it for the Notecard and every sensor on the bus. Creating a second bus on the same pins, with `busio.I2C(board.SCL, board.SDA)`, fails with `SCL in use`.
- `OpenI2C(i2c, 0, 0)` uses the Notecard's default I2C address (`0x17`) and transfer size. `debug=True` prints every request and reply to the serial console (see `debugging`).
- Retry opening the Notecard: if it doesn't answer, `OpenI2C()` raises after about 10 seconds.
- The `try`/`except` around `main()` keeps the device running. Without it, an unexpected exception, such as a `MemoryError` or a bug in a sensor driver, stops `code.py`, and the board does nothing until it is reset. `supervisor.reload()` runs `code.py` again from the top. The 10-second pause stops a fault at startup from restarting the program many times a second, and gives time to read the error on the console. `KeyboardInterrupt` (Ctrl-C on the console) isn't an `Exception`, so it still stops the program.
- `main()` itself handles every failure it expects: failed requests return `None` from `request()`, and the loop carries on.

## When a Request Fails

Most failed requests are Notecard errors, which `request()` prints and returns `None` for (see the shared section below). On CircuitPython, also expect these:

- **`Failed to acquire I2C lock.`**, about 40 seconds after the request was sent. In note-python 2.5.1 and earlier, this replaces every transport error on CircuitPython: the request got no reply, note-python tried to reset the connection, and a bug in its I2C locking made the reset fail. The request isn't retried, but the next request works. Treat it like any other failed request: the main loop logs it and carries on.
- **After the Notecard restarts**, for example after a firmware update or `card.restart`, requests fail for about 30 seconds, then succeed again on their own.

The main loop doesn't need to do anything special for either: the next pass through the loop sends the requests again.

## Sharing the I2C Bus

Open each sensor's driver on the same `board.I2C()` object as the Notecard:

```python
import board
from adafruit_bme280 import basic as adafruit_bme280

bme280 = adafruit_bme280.Adafruit_BME280_I2C(board.I2C())
```

CircuitPython has no threads, so sensor reads and Notecard requests never overlap. note-python and the Adafruit drivers also lock the bus for each transfer.

The Notecard can also act as an I2C controller on the same bus, to read some devices itself: for example, a BME280 sensor for `card.temp`, or a Blues Mojo for `card.power`. While it does, it stops answering on the bus for a moment, so a request sent then can get no reply and fail (see [When a Request Fails](#when-a-request-fails)).

If requests fail now and then on a bus where the Notecard reads one of these devices, and the application doesn't need the Notecard's readings from it, stop the Notecard acting as a controller. Add this request to `configure()`; the setting persists:

```python
req = {"req": "card.io"}
req["mode"] = "i2c-master-disable"
if request(nCard, req) is None:
    return False
```

The Notecard then no longer reads any device on the bus, so readings that come from them, such as a Mojo's in `card.power`, stop updating. `{"req": "card.io", "mode": "i2c-master-enable"}` undoes it.

## Memory

note-python uses about 30 KB of RAM once imported. On a Swan, with over 500 KB free, that leaves plenty. On a board with little RAM, check what's left with `gc.mem_free()` after the imports, and compile the library to `.mpy` (see `firmware_entrypoint`).

## General Practices

- Keep `debug=True` while developing. For production, remove it; `request()` still prints every failure (see `debugging`).
- Check every request's result through `request()`, and keep the program running through failures: log them, and retry on the next pass.
- Don't block waiting for Notehub. The Notecard queues Notes and syncs them on its own schedule.
