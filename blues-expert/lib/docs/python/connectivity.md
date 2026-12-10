# Python (CPython) Notecard Connectivity

The Notecard-side guidance and the Notecard module's functions are in the shared section below. This section covers watching the `ATTN` pin on Linux.

## ATTN With gpiod (Linux, Including the Raspberry Pi)

On Linux, watch the `ATTN` GPIO with the `gpiod` library, which reports each rising edge. Install it into the project's environment:

```bash
pip install gpiod
```

On a Notecarrier Pi, turn the `ATTN` switch `ON`, which connects `ATTN` to GPIO6. On a Raspberry Pi running Raspberry Pi OS Trixie or later, the header's GPIOs are lines on `/dev/gpiochip0`, so GPIO6 is line 6 there; `gpioinfo` lists the chips and lines on any board.

Add `arm_attn()`, `rearm_attn()`, `drain_inbound()`, and `handle_attn()` from the shared section below to `notecard_app.py`. Then the main loop waits for an `ATTN` edge between readings, rather than sleeping, so it needs no thread or interrupt handler. This `main.py` replaces the one in `best_practices`:

<!-- sample: python/attn main.py -->
```python
"""Doc example: main program with ATTN on a Raspberry Pi (Notecarrier Pi: GPIO6)."""
import time
from datetime import timedelta

import gpiod
from gpiod.line import Bias, Edge
from periphery import I2C
import notecard

import notecard_app

SAMPLE_INTERVAL_SECONDS = 300
ATTN_CHECK_INTERVAL_SECONDS = 600  # handle ATTN anyway every 10 minutes
ATTN_RETRY_SECONDS = 5
ATTN_CHIP = "/dev/gpiochip0"
ATTN_LINE = 6  # GPIO6, pin 31: the Notecarrier Pi's ATTN, with its ATTN switch ON


def open_notecard():
    """Open the Notecard on I2C bus 1, retrying until it responds."""
    while True:
        bus = I2C("/dev/i2c-1")
        try:
            return notecard.OpenI2C(bus, 0, 0, debug=True)
        except Exception as e:
            bus.close()
            print("Notecard not responding, retrying:", e)
            time.sleep(5)


def main():
    nCard = open_notecard()
    while not notecard_app.configure(nCard):
        print("Notecard not configured, retrying")
        time.sleep(1)

    # Report rising edges on ATTN. The Notecard drives ATTN, so no pull-up.
    attn = gpiod.request_lines(
        ATTN_CHIP,
        consumer="notecard-attn",
        config={ATTN_LINE: gpiod.LineSettings(edge_detection=Edge.RISING, bias=Bias.DISABLED)},
    )
    while not notecard_app.arm_attn(nCard):
        print("ATTN not armed, retrying")
        time.sleep(1)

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

        # Sleep until the next reading or check is due, or ATTN rises.
        timeout = max(0, min(next_sample, next_attn_check) - time.monotonic())
        if attn.wait_edge_events(timedelta(seconds=timeout)):
            attn.read_edge_events()
            print("ATTN fired")
            next_attn_check = time.monotonic()


if __name__ == "__main__":
    main()
```

Notes:

- The first pass through `handle_attn()` happens straight after the arm, and reads any Notes that were already waiting.
- If the program restarts while the Notecard is armed, the first `arm_attn()` pulses `ATTN`, which causes one extra, harmless pass.
- With `ATTN_TIMEOUT_SECONDS` in the shared helpers set to 120, `ATTN` also fires every 2 minutes without an inbound Note. Each pass costs two or three requests; set it to `0` to fire only on Notefile changes.
- A computer with the Notecard on USB has no `ATTN` connection. Call `drain_inbound()` on a timer instead.
