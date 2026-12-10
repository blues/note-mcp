# CircuitPython Notecard Power Management

Only start this after the application is confirmed working.

The shared section below covers the Notecard side: `card.attn` `sleep`, saving state while the host sleeps, and the Notecard's own configuration. This section covers the host side on CircuitPython.

## Power Gating

The Notecard can switch the board's power off and on when its `ATTN` pin drives the board's enable pin (`EN` on a Feather board such as the Swan). Then, while `ATTN` is low after a `card.attn` `sleep` request, the board is fully off. Ask the user how their carrier connects `ATTN`, and check the shared section's table before wiring it:

- **Notecarrier F:** set the `FEATHER_EN` switch on the back of the Notecarrier to `N_ATTN`. `ON` keeps the board powered.
- **Other carriers, or wiring by hand:** connect `ATTN` to the board's enable pin, as the shared section describes. The board must be on its own power rail, not the one the Notecard's I/O uses.

When `seconds` have passed (or another wake condition in `mode` occurs), the Notecard turns the board back on, and CircuitPython starts `code.py` from the top.

Add `sleep_with_state()` and `restore_state()` from the shared section below to `notecard_app.py`. This `code.py` takes one reading on each wake, then sleeps:

<!-- sample: circuitpython/power_gating code.py -->
```python
"""Doc example: code.py for a board whose power the Notecard switches with ATTN."""
import time

import board
import notecard
import supervisor

import notecard_app

SLEEP_SECONDS = 3600


def open_notecard():
    """Open the Notecard on the board's I2C bus, retrying until it responds."""
    while True:
        try:
            return notecard.OpenI2C(board.I2C(), 0, 0)
        except Exception as e:
            print("Notecard not responding, retrying:", e)
            time.sleep(5)


def main():
    nCard = open_notecard()
    state = notecard_app.restore_state(nCard)
    if state is None:
        state = {"cycles": 0, "configured": False}  # clean boot
    if not state["configured"]:
        state["configured"] = notecard_app.configure(nCard)
    state["cycles"] += 1
    print("Cycle", state["cycles"])

    temp = notecard_app.read_temperature(nCard)
    voltage = notecard_app.read_voltage(nCard)
    if not notecard_app.add_reading(nCard, temp, voltage):
        print("Reading not queued")

    while not notecard_app.sleep_with_state(nCard, SLEEP_SECONDS, state):
        print("Sleep not accepted, retrying")
        time.sleep(5)
    # The Notecard cuts the power here. The program only gets this far if
    # ATTN isn't switching the board's power (on a Notecarrier F, FEATHER_EN
    # at ON): then wait, and start again as if woken.
    time.sleep(SLEEP_SECONDS)
    supervisor.reload()


try:
    main()
except Exception as e:  # anything unexpected: start the program again
    print("Error, restarting:", e)
    time.sleep(10)
    supervisor.reload()
```

Notes:

- The program runs once per wake, from the top. A Swan is back on about 2 seconds after the Notecard restores its power, and queues its reading soon after.
- If `ATTN` isn't switching the board's power (on a Notecarrier F, `FEATHER_EN` at `ON`), the same program waits `SLEEP_SECONDS` itself and starts again. Develop and debug it that way, with the board on USB, before connecting `ATTN` to the enable pin.
- While the board is off, its USB disappears: the `CIRCUITPY` drive and the console are gone, so new code can't be copied to it. To update the board, disconnect `ATTN` from the enable pin first (on a Notecarrier F, set `FEATHER_EN` to `ON`), then reconnect it.
- Test power gating with the board's own USB unplugged, and the carrier powered from its battery or its own power input.
- With power gating, the board's own power draw while asleep is zero, so CircuitPython's sleep modes (the `alarm` module) aren't needed.
- Remove `"sync": True` from `add_reading()` and set `SLEEP_SECONDS` to the user's sample interval. Each wake with `"sync": True` makes the Notecard connect, which costs far more power than the board's few seconds awake.

## Deep Sleep Without Power Gating

On a Swan, `ATTN` can't wake the board from CircuitPython's deep sleep: only pin `PA00` can, and on the Swan that pin isn't on a header. Use power gating instead.

On other boards, check the board's CircuitPython documentation for which pins `alarm.pin.PinAlarm` can wake it from deep sleep, before wiring `ATTN` to one of them. While the board is connected to a computer over USB, CircuitPython only simulates deep sleep and stays powered, so measure power use on battery.

## Further Reading

Use `docs_search` for "Putting a Host to Sleep Between Sensor Readings" and "Low-Power Firmware Design".
