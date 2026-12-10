# CircuitPython Notecard Connectivity

The Notecard-side guidance and the Notecard module's functions are in the shared section below. This section covers watching the `ATTN` pin on CircuitPython.

## Wiring ATTN

ALWAYS ask the user whether the Notecard's `ATTN` pin reaches a board pin, and which one; the examples use `D5`. Some carriers don't connect it: on a Notecarrier F, wire the Notecarrier's `ATTN` header pin to a free board pin with a jumper. Use any pin CircuitPython can read as a digital input.

## ATTN by Polling the Pin

CircuitPython has no interrupt handlers, so the main loop reads the `ATTN` pin itself, once a second, and acts when it goes from low to high. `ATTN` stays high once it fires, until it's re-armed, so a second-long poll never misses an event.

Add `arm_attn()`, `rearm_attn()`, `drain_inbound()`, and `handle_attn()` from the shared section below to `notecard_app.py`. This `code.py` replaces the one in `best_practices`:

<!-- sample: circuitpython/attn code.py -->
```python
"""Doc example: code.py with the Notecard's ATTN pin wired to D5."""
import time

import board
import digitalio
import notecard
import supervisor

import notecard_app

SAMPLE_INTERVAL_SECONDS = 60
ATTN_CHECK_INTERVAL_SECONDS = 600  # handle ATTN anyway every 10 minutes
ATTN_RETRY_SECONDS = 5
ATTN_PIN = board.D5  # wired to the Notecard's ATTN pin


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
    while not notecard_app.arm_attn(nCard):
        print("ATTN not armed, retrying")
        time.sleep(1)

    attn = digitalio.DigitalInOut(ATTN_PIN)  # an input; the Notecard drives it
    attn_was_high = attn.value
    next_sample = time.monotonic()
    next_attn_check = time.monotonic()  # read Notes that arrived before the arm
    while True:
        now = time.monotonic()
        if now >= next_sample:
            next_sample = now + SAMPLE_INTERVAL_SECONDS
            temp = notecard_app.read_temperature(nCard)
            voltage = notecard_app.read_voltage(nCard)
            if not notecard_app.add_reading(nCard, temp, voltage):
                print("Reading not queued")

        if now >= next_attn_check:
            wait = ATTN_CHECK_INTERVAL_SECONDS
            if not notecard_app.handle_attn(nCard):
                print("ATTN not re-armed, retrying")
                wait = ATTN_RETRY_SECONDS
            next_attn_check = time.monotonic() + wait

        # ATTN stays high once it fires, until handle_attn() re-arms it. Act
        # when it goes from low to high, so a failed re-arm is retried on the
        # timer above rather than on every pass.
        time.sleep(1)
        attn_is_high = attn.value
        if attn_is_high and not attn_was_high:
            print("ATTN fired")
            next_attn_check = time.monotonic()
        attn_was_high = attn_is_high


try:
    main()
except Exception as e:  # anything unexpected: start the program again
    print("Error, restarting:", e)
    time.sleep(10)
    supervisor.reload()
```

Notes:

- The first pass through `handle_attn()` happens straight after the arm, and reads any Notes that were already waiting.
- If the program restarts while the Notecard is armed, the first `arm_attn()` pulses `ATTN`, which causes one extra, harmless pass.
- With `ATTN_TIMEOUT_SECONDS` in the shared helpers set to 120, `ATTN` also fires every 2 minutes without an inbound Note. Each pass costs two or three requests; set it to `0` to fire only on Notefile changes.
- `time.sleep()` already puts the processor to sleep between passes, as far as the board allows. On a Swan, `alarm.light_sleep_until_alarms()` with a `PinAlarm` on `ATTN` uses no less power than this loop, and can't be used while the pin is open as a `DigitalInOut`. Use the loop.
- Without an `ATTN` wire, call `drain_inbound()` on a timer instead.
