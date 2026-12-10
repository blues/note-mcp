# Notecard Requests in Python (note-python)

This section applies to note-python on every platform: CPython (Linux, Raspberry Pi, macOS, Windows), CircuitPython, and MicroPython.

## Requests and Responses

A request is a `dict` with a `"req"` key, and the Notecard answers every one. `nCard.Transaction(req)` sends it and returns the reply as a `dict`.

A request can fail in three ways, and the application must handle all three:

- **The Notecard reports an error.** The reply has an `"err"` field, such as `{'err': 'no notes available {note-noexist}'}`. `Transaction()` does NOT raise an exception for these. Check `"err"` on every reply.
- **The request can't be sent, or no valid reply comes back.** `Transaction()` retries up to 5 times (resetting the connection after a failed transfer), and also retries replies whose error contains `{io}`. Then it raises `Exception("Failed to transact with Notecard.")`, or `Exception("Failed to reset Notecard.")` if it couldn't even reset the connection.
- **The Notecard can't be reached when the port is opened.** `notecard.OpenI2C()` and `notecard.OpenSerial()` reset the connection before they return, and raise `Exception("Failed to reset Notecard.")` after about 10 seconds if the Notecard doesn't answer. Retry opening until it succeeds; each SDK document shows how.

Send every request through one helper that handles the first two, and returns `None` when the request failed:

```python
def request(nCard, req, ignore=()):
    """Send a request. Return the reply, or None if the request failed.

    Failures are printed, except Notecard errors that contain one of the
    tags in `ignore`, such as "{note-noexist}".
    """
    try:
        rsp = nCard.Transaction(req)
    except Exception as e:  # the request couldn't be sent, or no reply came
        print("Notecard request", req["req"], "failed:", e)
        return None
    if "err" in rsp:
        if not any(tag in rsp["err"] for tag in ignore):
            print("Notecard request", req["req"], "failed:", rsp["err"])
        return None
    return rsp
```

Notes:

- Replies also contain a `crc` field, which note-python uses to check the reply. Ignore it.
- note-python adds a `body` describing the host (`"agent": "note-python"` and the platform) to every `hub.set` request. Notehub records it; leave it alone.
- A dict with a `"cmd"` key instead of `"req"` is a command: the Notecard sends no reply, so nothing reports whether it worked, and `Transaction()` returns `None`. Only use a command when no one needs the result, and NEVER for `hub.set`, `note.template`, or anything whose result is checked.
- note-python also has helper modules that build requests (`from notecard import hub`, then `hub.set(nCard, product=..., mode=...)`). Prefer plain dicts: they match the Notecard API reference and `api_docs` exactly, and `api_validate` can check them. If you do use the helpers, never name the Notecard object `card`, which hides the `card` module.

## The Notecard Module

Put every Notecard request in one module, `notecard_app.py`, whose functions take the Notecard object as their first argument, and keep the rest of the application free of Notecard requests. NEVER name the module `notecard.py`: it would hide the note-python library, and `import notecard` would import it instead.

This module configures the Notecard, defines the Notefile's template, reads the Notecard's temperature and voltage, and adds a Note. It runs unchanged on every platform; each SDK document shows how to open the Notecard and call it from the main program:

<!-- sample: python/basic notecard_app.py -->
<!-- sample: python/usb notecard_app.py -->
<!-- sample: circuitpython/basic notecard_app.py -->
```python
"""Notecard functions for this project.

Every Notecard request the application makes is in this module. Each function
takes the Notecard object from notecard.OpenI2C() or notecard.OpenSerial().
"""

PRODUCT_UID = ""  # ask the user for their Notehub project's ProductUID

READINGS_NOTEFILE = "readings.qo"


def request(nCard, req, ignore=()):
    """Send a request. Return the reply, or None if the request failed.

    Failures are printed, except Notecard errors that contain one of the
    tags in `ignore`, such as "{note-noexist}".
    """
    try:
        rsp = nCard.Transaction(req)
    except Exception as e:  # the request couldn't be sent, or no reply came
        print("Notecard request", req["req"], "failed:", e)
        return None
    if "err" in rsp:
        if not any(tag in rsp["err"] for tag in ignore):
            print("Notecard request", req["req"], "failed:", rsp["err"])
        return None
    return rsp


def configure(nCard):
    """Configure the Notecard. Return True if it accepted the configuration."""
    req = {"req": "hub.set"}
    req["product"] = PRODUCT_UID
    # Use continuous mode while developing. Change to "periodic", with
    # "voutbound" and "vinbound" intervals, for battery-powered production use.
    req["mode"] = "continuous"
    req["duration"] = 15  # start a new session every 15 minutes
    if request(nCard, req) is None:
        return False

    # Define the readings Notefile's template: a 4-byte float for each field.
    req = {"req": "note.template"}
    req["file"] = READINGS_NOTEFILE
    req["body"] = {"temp": 14.1, "voltage": 14.1}
    return request(nCard, req) is not None


def read_temperature(nCard):
    """Return the Notecard's temperature in degrees Celsius, or None."""
    rsp = request(nCard, {"req": "card.temp"})
    return None if rsp is None else rsp.get("value")


def read_voltage(nCard):
    """Return the Notecard's supply voltage, or None."""
    rsp = request(nCard, {"req": "card.voltage"})
    return None if rsp is None else rsp.get("value")


def add_reading(nCard, temp, voltage):
    """Queue a reading for Notehub. Return True if the Notecard accepted it.

    Pass None for a value that couldn't be read; it's left out of the Note.
    """
    body = {}
    if temp is not None:
        body["temp"] = temp
    if voltage is not None:
        body["voltage"] = voltage
    if not body:
        return False  # nothing was read
    req = {"req": "note.add"}
    req["file"] = READINGS_NOTEFILE
    req["body"] = body
    req["sync"] = True  # upload right away while developing; remove for production
    return request(nCard, req) is not None
```

Rules:

- Define `PRODUCT_UID` once, here, and ask the user for the value. NEVER make one up.
- The main program calls `configure()` at startup, and retries until it returns `True`, before sampling anything. A device that ignores a failed configuration can run unconfigured, and Notes added to a Notefile before its template is defined aren't stored in the template's compact format.
- Values must match the template's types. A Python `float` in an integer field is rejected, even if it is a whole number: `43.0` fails with `integer expected because of template {template-incompatible}`. Sensor libraries usually return floats, so convert integer fields with `int()` or `round()`. An `int` in a float field is fine.
- Check the result of every request, and log failures. In the main loop, a failed reading is logged and skipped; the next one is tried on schedule.
- Remove `"sync": True` once the application works. Each one makes the Notecard connect right away; in production, `hub.set` decides when to upload (see `connectivity`).
- Add a function here for each new request, rather than calling `Transaction()` elsewhere in the application.
