# Notecard Power Management (note-python)

Your SDK's power management document covers the host side. This document covers what the Notecard does, which is the same on every platform. The examples are functions for the Notecard module, `notecard_app.py`, and send each request with its `request()` helper (see `best_practices`).

## Letting the Notecard Decide When the Host Sleeps

The Notecard can decide when the host sleeps and wakes. The host sends a `card.attn` request with `mode: "sleep"` and `seconds`; the Notecard pulls its `ATTN` pin `LOW`, then raises it again after `seconds` (or on another wake condition, such as `"sleep,motion"`, `"sleep,env"`, or `"sleep,files"` with a `files` array). What `ATTN` is wired to on the host side determines what "sleep" means, so ALWAYS ask the user which Notecarrier they use first (or, for other hardware, how `ATTN` is wired to the host), then pick the matching row:

| Mechanism | Wire `ATTN` to | While asleep | Use with |
| --------- | -------------- | ------------ | -------- |
| Power gating | The host's own enable pin (`EN` on a Feather) | The host and anything on its power rail are fully off. RAM is lost and the host cold-boots on wake. | Notecarrier F (via the `FEATHER_EN` switch), or any host with its own enable pin on its own power rail. |
| Deep sleep with ATTN wake | A GPIO on the host that can wake it | The host enters its own low-power mode, and wakes on the `ATTN` rising edge. | Any host that shares a power rail with the Notecard. |

NEVER connect `ATTN` to `EN` on a Notecarrier CX. There, `EN` enables the 3.3V `VIO` rail shared by the onboard STM32 host and the Notecard's I/O, so pulling it low drops the rail, `ATTN` is left undriven, the rail comes back, and the cycle repeats every few seconds.

If the user only needs a fixed interval, the host's own timer can wake it without the Notecard. Prefer `card.attn` when the Notecard should decide when the host wakes: its clock is network-synced, the interval can be tuned from Notehub with an environment variable, and the same wiring supports event-driven wakes.

## Configuration

ALWAYS:

- on battery power, use the voltage-variable `voutbound` and `vinbound` in the `hub.set` request (see `connectivity`), so syncs slow down as the battery drains, and set the battery type with `card.voltage`. Where they are not supported (Notecard for LoRa, Notecard XP), set both fixed `outbound` and `inbound` instead; they default to `0`, which disables automatic syncing in that direction.
- check the result of the startup `configure()` and retry until it succeeds. With power gating, the host cold-boots on every wake, so save a `configured` flag with the sleep state and retry on the next wake if it failed.
- remove `"sync": True` from `note.add`, and open the Notecard without `debug=True`, for production: each sync and every line of output costs power.

## Power Gating

With power gating, the host loses power and its RAM while asleep, so the program starts from the top on every wake. The Notecard can hold a small `payload` for the host while it sleeps, and return it once when the host asks after waking. These functions save any JSON-serializable state, such as a `dict`, in that payload:

```python
import binascii
import json


def sleep_with_state(nCard, seconds, state):
    """Ask the Notecard to sleep the host, keeping `state` until it wakes.

    `state` is any JSON-serializable value, such as a dict. Return False if
    the Notecard didn't accept the request.
    """
    req = {"req": "card.attn"}
    req["mode"] = "sleep"
    req["seconds"] = seconds
    req["payload"] = binascii.b2a_base64(json.dumps(state).encode()).decode().strip()
    return request(nCard, req) is not None


def restore_state(nCard):
    """Return the state saved by sleep_with_state(), or None.

    None means a clean boot, or that the state couldn't be read. The Notecard
    returns the state only once: call this once, at startup.
    """
    rsp = request(nCard, {"req": "card.attn", "start": True})
    if rsp is None or "payload" not in rsp:
        return None
    return json.loads(binascii.a2b_base64(rsp["payload"]))
```

Use them in the main program like this:

```python
state = notecard_app.restore_state(nCard)
if state is None:
    state = {"cycles": 0, "configured": False}  # clean boot
if not state["configured"]:
    state["configured"] = notecard_app.configure(nCard)
state["cycles"] += 1

# ... take readings and add Notes ...

notecard_app.sleep_with_state(nCard, 3600, state)
# Execution only continues here if ATTN is not switching the host's power,
# for example on a Notecarrier F whose FEATHER_EN switch is not set to N_ATTN.
```

Keep the state small: a few counters and flags, not readings. Readings belong in Notes.

On a Notecarrier F, `ATTN` switches the Feather's power ONLY when the switch on the back (`FEATHER_EN`) is set to `N_ATTN`. ALWAYS tell the user to check this switch. During development, the host can't be updated while `ATTN` is holding it off: set the switch to `ON` while copying new code to it, then back to `N_ATTN`.

## Deep Sleep With ATTN Wake

With deep sleep, the host stays powered. Send `card.attn` `sleep` as a request (not a command), check the result, and confirm `ATTN` went `LOW` before entering the host's low-power mode. If it never does, `ATTN` is not reaching the host, and the host would sleep with nothing to wake it:

```python
def request_sleep(nCard, seconds):
    """Ask the Notecard to raise ATTN after `seconds`. Return False if it
    didn't accept the request."""
    req = {"req": "card.attn"}
    req["mode"] = "sleep"
    req["seconds"] = seconds
    return request(nCard, req) is not None
# Then: wait up to ~5 s for the ATTN GPIO to read LOW, and only then enter the
# host's low-power mode with a rising-edge wake on that GPIO.
```

Every `card.attn` wake condition (timeout, inbound Notes, motion, environment variable changes) works the same way here as with power gating: add the keyword to `mode` alongside `sleep`.

### Inbound Notes on a Sleeping Device

Don't combine sleep with the separate interrupt-driven inbound pattern in `connectivity` (`arm_attn()`, `rearm_attn()`, `handle_attn()`). Both use the one `ATTN` line, so each takes the other's events. In a device that sleeps, the sleep request is the only `ATTN` user. Add the inbound Notefile to the sleep request, so a new inbound Note ends the sleep early:

```python
req = {"req": "card.attn"}
req["mode"] = "sleep,files"
req["files"] = [INBOUND_NOTEFILE]
req["seconds"] = seconds
```

Notes already waiting when the host goes to sleep don't wake it; only a new one does. So after every wake, whatever woke it, read the inbound Notefile with `drain_inbound()` from `connectivity`, then sleep again. Each sleep request sets up the watch again, so there's nothing to re-arm.

## Further Reading

Use `docs_search` for "Putting a Host to Sleep Between Sensor Readings", which shows both patterns end to end, and for "Low-Power Firmware Design".
