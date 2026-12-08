# Python (CPython) Notecard Power Management

Only start this after the application is confirmed working.

A computer running Linux, macOS, or Windows, such as a Raspberry Pi, stays on: it has no low-power mode that the Notecard can wake it from, and it must shut down before its power is cut. So the host-side patterns in the shared section below (power gating and deep sleep with `card.attn` `sleep`) don't apply. NEVER use `card.attn` `sleep` to cut a Raspberry Pi's power: a Pi that loses power without shutting down can corrupt its SD card.

What does apply is the Notecard's own power use:

- Switch from `continuous` to `periodic` mode, with sync intervals as long as the application allows (see `connectivity`), and remove `"sync": True` from `note.add`.
- On battery power, use the voltage-variable `voutbound`/`vinbound` and set the battery type with `card.voltage`.
- On a Notecarrier Pi, the `SERIAL TXRX` switch holds the Notecard's `AUX_EN` pin high, which keeps the Notecard out of its lowest-power modes. If the Notecard's power use matters, connect over I2C with the switch `OFF`.
- Remove `debug=True` from `OpenI2C()` or `OpenSerial()`.

If the whole device runs from a battery, the host computer usually uses far more power than the Notecard. Reducing that, for example with a microcontroller host instead (see the `circuitpython`, `c`, `arduino`, or `zephyr` SDKs), saves more than any Notecard setting.
