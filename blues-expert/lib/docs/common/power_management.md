# Notecard Power Management (note-c)

Your SDK's power management document covers the host side. This document covers what the Notecard does, which is the same on every platform.

## Letting the Notecard Decide When the Host Sleeps

The Notecard can decide when the host sleeps and wakes. The host sends a `card.attn` request with `mode: "sleep"` and `seconds`; the Notecard pulls its `ATTN` pin `LOW`, then raises it again after `seconds` (or on another wake condition, such as `"sleep,motion"`, `"sleep,env"`, or `"sleep,files"` with a `files` array). What `ATTN` is wired to on the host side determines what "sleep" means, so ALWAYS ask the user which Notecarrier they use first (or, for other hardware, how `ATTN` is wired to the host), then pick the matching row:

| Mechanism | Wire `ATTN` to | While asleep | Use with |
| --------- | -------------- | ------------ | -------- |
| Power gating | The host's own enable pin (`EN` on a Feather) | The host and anything on its power rail are fully off. RAM is lost and the host cold-boots on wake. | Notecarrier F (via the `FEATHER_EN` switch), or any host with its own enable pin on its own power rail. |
| Deep sleep with ATTN wake | An interrupt-capable GPIO on the host | The host enters its own low-power mode, keeps its RAM, and resumes in place on the `ATTN` rising edge. | Notecarrier CX, or any host that shares a power rail with the Notecard. |

NEVER connect `ATTN` to `EN` on a Notecarrier CX. There, `EN` enables the 3.3V `VIO` rail shared by the onboard STM32 host and the Notecard's I/O, so pulling it low drops the rail, `ATTN` is left undriven, the rail comes back, and the cycle repeats every few seconds. Use the deep-sleep pattern on the CX.

If the user only needs a fixed interval, the host's own RTC can wake it without the Notecard. Prefer `card.attn` when the Notecard should decide when the host wakes: its clock is network-synced, the interval can be tuned from Notehub with an environment variable, and the same wiring supports event-driven wakes.

## Configuration

ALWAYS:

- on battery power, use the voltage-variable `voutbound` and `vinbound` in the `hub.set` request (see the `connectivity` document), so syncs slow down as the battery drains, and set the battery type with `card.voltage`. Where they are not supported (Notecard for LoRa, Notecard XP), set both fixed `outbound` and `inbound` instead; they default to `0`, which disables automatic syncing in that direction.
- check the result of the startup `hub.set` and retry until it succeeds. With power gating, the host cold-boots on every wake, so save a "configured" flag with the sleep state and retry on the next wake if the send failed.
- turn off note-c's request/response logging for production, as the debug output costs power.

## Power Gating

With power gating, the host loses power and its RAM while asleep. note-c's `NotePayload` helpers save state to the Notecard before sleeping and restore it on wake:

- `NotePayloadRetrieveAfterSleep(&payload)` at startup returns `true` if the host is waking from a Notecard-controlled sleep and a payload was saved; then read each saved segment with `NotePayloadGetSegment(&payload, "TYPE", &state, sizeof(state))` and release it with `NotePayloadFree(&payload)`. If it returns `false`, this is a clean boot: initialise the state.
- Before sleeping, add each segment with `NotePayloadAddSegment(&payload, "TYPE", &state, sizeof(state))`, then call `NotePayloadSaveAndSleep(&payload, seconds, NULL)`. Segment types are four-character IDs, such as `"GLOB"`.

```c
struct {
    int cycles;
    bool configured; // true once notecard_configure() succeeds
} globalState;

// At startup (runs on every wake, because the host cold-boots each time):
NotePayloadDesc payload;
bool retrieved = NotePayloadRetrieveAfterSleep(&payload);
if (retrieved) {
    retrieved = NotePayloadGetSegment(&payload, "GLOB", &globalState, sizeof(globalState));
    NotePayloadFree(&payload);
}
if (!retrieved) {
    memset(&globalState, 0, sizeof(globalState)); // clean boot
}
if (!globalState.configured) {
    globalState.configured = notecard_configure(); // see the connectivity document
}

// ... take readings and add Notes ...

// Then sleep:
NotePayloadDesc sleepPayload = {0, 0, 0};
NotePayloadAddSegment(&sleepPayload, "GLOB", &globalState, sizeof(globalState));
NotePayloadSaveAndSleep(&sleepPayload, 3600, NULL);
// Execution only continues here if ATTN is not switching the host's power,
// for example on a Notecarrier F whose FEATHER_EN switch is not set to N_ATTN.
```

On a Notecarrier F, `ATTN` switches the Feather's power ONLY when the switch on the back (`FEATHER_EN`) is set to `N_ATTN`. ALWAYS tell the user to check this switch. During development, the host cannot be flashed while `ATTN` is holding it off: set the switch to `ON` while flashing, then back to `N_ATTN`.

## Deep Sleep With ATTN Wake

With deep sleep, the host stays powered and keeps its RAM. Send `card.attn` `sleep` as a request (not a command), check the result, and confirm `ATTN` went `LOW` before entering the host's low-power mode. If it never does, `ATTN` is not reaching the host, and the host would sleep with nothing to wake it:

```c
static bool requestSleep(uint32_t seconds) {
    J *req = NoteNewRequest("card.attn");
    if (req == NULL) {
        return false;
    }
    JAddStringToObject(req, "mode", "sleep");
    JAddNumberToObject(req, "seconds", seconds);
    return NoteRequest(req);
}
// Then: wait up to ~5 s for the ATTN GPIO to read LOW, and only then enter the
// host's low-power mode with a rising-edge wake on that GPIO.
```

Every `card.attn` wake condition (timeout, inbound Notes, motion, environment variable changes) works the same way here as with power gating: add the keyword to `mode` alongside `sleep`.

### Inbound Notes on a Sleeping Device

Don't combine deep sleep with the separate interrupt-driven inbound pattern in the `connectivity` document (`armAttn()`, `rearmAttn()`, `handleAttn()`). Both use the one `ATTN` line, so their handlers take each other's wakes. In a device that sleeps, the sleep loop is the only `ATTN` user. Add the inbound Notefile to the sleep request, so a new inbound Note ends the sleep early:

```c
JAddStringToObject(req, "mode", "sleep,files");
J *files = JAddArrayToObject(req, "files");
JAddItemToArray(files, JCreateString(INBOUND_QUEUE_NOTEFILE));
JAddNumberToObject(req, "seconds", seconds);
```

Notes already waiting when the host goes to sleep don't wake it; only a new one does. So after every wake, whatever woke it, read the inbound Notefile with `drainInbound()` from the `connectivity` document, then sleep again. Each sleep request sets up the watch again, so there's nothing to re-arm.

## Further Reading

Use `docs_search` for "Putting a Host to Sleep Between Sensor Readings", which shows both patterns end to end, and for "Low-Power Firmware Design".
