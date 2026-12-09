# CircuitPython Notecard Power Management

Only start this after the application is confirmed working.

The shared section below covers the Notecard side: `card.attn` `sleep`, saving state while the host sleeps, and the Notecard's own configuration. This section covers the host side on CircuitPython.

## Power Gating on a Notecarrier F

On a Notecarrier F, the Notecard can switch the Feather's power off and on. Set the `FEATHER_EN` switch on the back of the Notecarrier to `N_ATTN`: then the Notecard's `ATTN` pin drives the Feather's enable pin, and while `ATTN` is low after a `card.attn` `sleep` request, the board is fully off. When `seconds` have passed (or another wake condition in `mode` occurs), the Notecard turns the board back on, and CircuitPython starts `code.py` from the top.

Add `sleep_with_state()` and `restore_state()` from the shared section below to `notecard_app.py`. This `code.py` takes one reading on each wake, then sleeps:

```python
"""Doc example: code.py for a Swan whose power the Notecard switches (Notecarrier F, FEATHER_EN at N_ATTN)."""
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
    # FEATHER_EN isn't at N_ATTN: then wait, and start again as if woken.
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
- With `FEATHER_EN` at `ON`, the same program waits `SLEEP_SECONDS` itself and starts again, so it can be developed and debugged with the board on USB before switching to `N_ATTN`.
- While the board is off, its USB disappears: the `CIRCUITPY` drive and the console are gone, so new code can't be copied to it. Set `FEATHER_EN` to `ON` to update the board, then back to `N_ATTN`.
- Test power gating with the board's own USB unplugged, and the Notecarrier powered from its LiPo battery or its own USB connector.
- With power gating, the board's own power draw while asleep is zero, so CircuitPython's sleep modes (the `alarm` module) aren't needed.
- Remove `"sync": True` from `add_reading()` and set `SLEEP_SECONDS` to the user's sample interval. Each wake with `"sync": True` makes the Notecard connect, which costs far more power than the board's few seconds awake.

## Deep Sleep Without Power Gating

On a Swan, `ATTN` can't wake the board from CircuitPython's deep sleep: only pin `PA00` can, and on the Swan that pin isn't on a header. Use power gating on a Notecarrier F instead.

On other boards, check the board's CircuitPython documentation for which pins `alarm.pin.PinAlarm` can wake it from deep sleep, before wiring `ATTN` to one of them. While the board is connected to a computer over USB, CircuitPython only simulates deep sleep and stays powered, so measure power use on battery.

## Further Reading

Use `docs_search` for "Putting a Host to Sleep Between Sensor Readings" and "Low-Power Firmware Design".
