# Notecard Connectivity (note-c)

This section covers how to tune when and how the Notecard connects to Notehub, how to force a sync, and how to receive inbound data. The examples use note-c's C API (`#include <note.h>`).

## Choosing a Sync Mode

The `hub.set` request controls how the Notecard connects to Notehub. Set it once during initialisation. The `mode`, `outbound`, and `inbound` arguments are **persistent** — they are retained across restarts and across later `hub.set` requests that omit them.

- `periodic` — the Notecard connects on a schedule set by `outbound` and `inbound`. This is the factory default, and the correct choice for most battery-powered devices.
- `continuous` — the Notecard keeps a live session with Notehub. Lowest latency, highest power draw. Use for mains-powered devices or during development for easy debugging. Use `duration` (minutes, minimum `15`) to end the session and start a fresh one periodically, so session metadata such as signal strength and data usage is recorded in Notehub.
- `minimum` — the Notecard does not sync on a schedule, only when it receives an explicit `hub.sync` request. OTA DFU updates are not available in this mode.
- `off` — airplane mode. The Notecard keeps the modem powered off and ignores `hub.sync` requests, so it does not sync at all (and cannot receive OTA DFU updates) until the mode changes. This is the lowest-power mode.

`hub.set` also has the boolean arguments `uperiodic`, `umin`, and `uoff`, which keep the Notecard in `continuous` mode while it has USB/line power and fall back to `periodic`, `minimum`, or `off` when it does not. They must be sent in the same request as `mode`. Use `api_docs` for details.

## Configuring the Notecard at Startup

Each example below is a `notecard_configure()` function that returns whether the Notecard confirmed the configuration. Call it at startup until it succeeds, before sampling anything, for example:

```c
while (!notecard_configure()) {
    // Retry with a new request; a failed NoteRequest() already freed the old one.
    // Wait about a second between attempts with your platform's delay.
}
```

ALWAYS check the result of startup configuration. `NoteRequest()` already retries a request that fails with an ordinary I/O error, but the first request after boot also resets the Notecard interface, and if that reset fails, `NoteRequest()` returns `false` with an `{io}` error at once, without retrying. A device that ignores the result can run unconfigured. In firmware that sleeps between wakes, retry on the next wake instead (see the `power_management` document). `NoteRequestWithRetry(req, timeoutSeconds)` is an alternative for requests that must succeed: it keeps retrying I/O failures, including that one, until the timeout lapses.

Development configuration (pair it with `"sync": true` on each `note.add`, see below):

```c
bool notecard_configure(void) {
    J *req = NoteNewRequest("hub.set");
    if (req == NULL) {
        return false;
    }
    JAddStringToObject(req, "product", PRODUCT_UID);
    // Use continuous mode while developing. Change to "periodic", with
    // "voutbound" and "vinbound" intervals, for battery-powered production use.
    JAddStringToObject(req, "mode", "continuous");
    JAddNumberToObject(req, "duration", 15); // start a new session every 15 minutes
    return NoteRequest(req);
}
```

Battery-powered configuration (see [Voltage-Variable Sync Intervals](#voltage-variable-sync-intervals)):

```c
bool notecard_configure(void) {
    J *req = NoteNewRequest("hub.set");
    if (req == NULL) {
        return false;
    }
    JAddStringToObject(req, "product", PRODUCT_UID);
    JAddStringToObject(req, "mode", "periodic");
    // Sync intervals in minutes for each battery state; sync less often as
    // the battery drains, and stop scheduled syncs when it is dead.
    JAddStringToObject(req, "voutbound", "usb:10;high:60;normal:120;low:360;dead:0");
    JAddStringToObject(req, "vinbound", "usb:10;high:1440;normal:1440;low:1440;dead:0");
    if (!NoteRequest(req)) {
        return false;
    }

    // Tell the Notecard the battery type so it can map voltage to a battery state.
    req = NoteNewRequest("card.voltage");
    if (req == NULL) {
        return false;
    }
    JAddStringToObject(req, "mode", "lipo"); // see api_docs for other presets
    return NoteRequest(req);
}
```

Mains-powered `periodic` configuration (fixed intervals):

```c
bool notecard_configure(void) {
    J *req = NoteNewRequest("hub.set");
    if (req == NULL) {
        return false;
    }
    JAddStringToObject(req, "product", PRODUCT_UID);
    JAddStringToObject(req, "mode", "periodic");
    JAddNumberToObject(req, "outbound", 60);  // upload pending Notes at most every 60 minutes
    JAddNumberToObject(req, "inbound", 360);  // check for inbound data at most every 360 minutes
    return NoteRequest(req);
}
```

`PRODUCT_UID` stands for the project's ProductUID; each SDK document says where it comes from. Define it once and ask the user for the value. Never make one up.

ALWAYS:

- start development in `continuous` mode for easy debugging, and leave a comment telling the user to switch to `periodic` for their production power profile.
- for battery-powered devices, use `voutbound` and `vinbound` instead of fixed intervals, and set the battery type with `card.voltage`.
- otherwise, set BOTH `outbound` and `inbound` when using `periodic` mode (and in `continuous` mode if Notes are not added with `"sync": true`).
- check the result of `hub.set` at startup and retry it with a new request until it succeeds.

## Understanding `outbound` and `inbound`

- `outbound` is the maximum time (in minutes) the Notecard will hold pending outbound Notes before connecting to upload them.
- `inbound` is the maximum time (in minutes) the Notecard will wait before connecting to check for data queued for the device in Notehub, including inbound Notes and environment variable changes.

Both default to `0`, which DISABLES automatic syncing in that direction: data only moves when explicitly requested, for example with `hub.sync` or `"sync": true` on a `note.add`. A `periodic` device configured with only `outbound` uploads its Notes but never checks for commands or environment variable changes on its own. Set either to `-1` to restore its default. The `_sync_outbound_mins` and `_sync_inbound_mins` reserved environment variables override these values when defined.

Set these to the largest values your application can tolerate — larger intervals mean fewer connections and dramatically lower power and cellular data usage. Avoid very short intervals (< 5 minutes), which effectively force a continuous connection and can conflict with GPS/GNSS usage on the same Notecard.

## Voltage-Variable Sync Intervals

On battery-powered devices, PREFER `voutbound` and `vinbound` over fixed `outbound` and `inbound` values. They override `outbound` and `inbound` with a semicolon-delimited string giving an interval (in minutes) for each battery state: `usb`, `high`, `normal`, `low`, and `dead`. The Notecard then syncs less often as the battery drains, stretching the device's remaining runtime instead of letting it die early. A value of `0` disables the timer for that state, so `dead:0` stops scheduled syncs on a dead battery. A shorter form such as `"usb:30;60"` means "every 30 minutes on USB power, otherwise every 60".

For the battery state to be correct, tell the Notecard what powers it with `card.voltage` `mode`: a preset such as `"lipo"`, `"l91"`, or `"alkaline"`, or a custom string of descending `state:voltage` thresholds such as `"usb:4.6;high:4.2;normal:3.6;low:3.1;dead:0"`. Use `api_docs` for the full list of presets.

To return to fixed intervals, send `"-"` for `voutbound` or `vinbound`; a `hub.set` that sets `outbound` and `inbound` also clears them. Voltage-variable values are not supported on Notecard for LoRa or Notecard XP; use fixed `outbound`/`inbound` there.

## Forcing an Immediate Sync

Two mechanisms let you override the schedule when data must move now:

- Add `"sync": true` to a `note.add` request to have the Notecard connect and upload immediately after enqueuing that Note. Use sparingly on battery-powered devices — each sync costs power. Do not add it to every Note outside a demo.

```c
J *req = NoteNewRequest("note.add");
if (req != NULL) {
    JAddStringToObject(req, "file", "readings.qo");
    JAddBoolToObject(req, "sync", true); // upload this Note right away
    J *body = JAddObjectToObject(req, "body");
    if (body != NULL) {
        JAddNumberToObject(body, "temperature", temperature);
    }
    NoteRequest(req);
}
```

- Issue a `hub.sync` request to manually trigger a sync of pending outbound Notefiles and check for inbound data:

```c
NoteRequest(NoteNewRequest("hub.sync"));
```

  Optional `hub.sync` arguments:

  - `"out": true` syncs only pending outbound Notefiles.
  - `"in": true` checks Notehub for inbound Notefiles and environment variables. It is required in NTN (satellite) mode, where `hub.sync` otherwise only sends outbound data. Over cellular and Wi-Fi, `hub.sync` already checks for inbound data, so `in` has no additional effect.
  - `"allow": true` releases the Notecard from certain types of connectivity penalty boxes.

  `hub.sync` is ignored in `off` mode.

## Checking Connection and Sync Status

Use these read requests (never write configuration in a status check) to observe connectivity:

- `hub.sync.status` — reports the state of the current or most recent sync attempt, including whether a sync is in progress and any error.
- `hub.status` — reports the current connection state to Notehub.
- `card.wireless` — reports cellular signal strength and modem state, useful when diagnosing poor connectivity.

Send these with `NoteRequestResponse()`, check `NoteResponseError(rsp)` before reading fields, and always free the reply with `NoteDeleteResponse(rsp)`.

## Receiving Inbound Data

To act on data or commands sent from Notehub to the device, read an inbound (`.qi`) Notefile. Do this on a timer or when `ATTN` signals a change (see below), never in a tight loop.

Retrieve one Note at a time with `note.get`, deleting it as it is read:

```c
J *req = NoteNewRequest("note.get");
if (req != NULL) {
    JAddStringToObject(req, "file", "commands.qi");
    JAddBoolToObject(req, "delete", true); // remove the Note once retrieved
}

J *rsp = NoteRequestResponse(req);
if (NoteResponseError(rsp)) {
    // No notes available (returns a {note-noexist} error) or the request failed.
} else {
    J *body = JGetObject(rsp, "body");
    if (body != NULL) {
        const char *command = JGetString(body, "command");
        // ... act on the command ...
    }
}
NoteDeleteResponse(rsp);
```

To drain an inbound queue, repeat `note.get` with `delete: true` until it returns an error (`{note-noexist}`, or `{file-noexist}` if the Notefile has not been created yet). `note.changes` is a different tool: it incrementally retrieves the changes in a Notefile, using a named `tracker` to remember what has already been returned and `max` to limit how many Notes come back per request. It is not supported on Notecard for LoRa. Use `api_docs` for its arguments.

A common robust pattern is to send an acknowledgment Note back to a `.qo` Notefile after acting on a command, so the cloud application knows the action was applied.

In `periodic` or `minimum` mode, inbound Notes only arrive on the `inbound` schedule or after a `hub.sync`. If `inbound` is unset (`0`), they only arrive after a `hub.sync`. If your application needs prompt commands, either shorten `inbound`, call `hub.sync` when appropriate, or use inbound signals for low-latency delivery.

## Interrupt-Driven Inbound With the ATTN Pin

Polling wastes power and host cycles. When the host can spare a GPIO, let the Notecard interrupt the host only when an inbound Notefile actually changes: wire the Notecard's `ATTN` pin to an interrupt-capable host GPIO, configure a rising-edge interrupt on it (`ATTN` goes `HIGH` when the event fires), and arm a file watch with `card.attn`.

The interrupt handler must do nothing but signal a thread or the main loop (set a flag, give a semaphore). NEVER send Notecard requests from an interrupt handler: a request can block for seconds waiting for the Notecard's response. Each SDK document shows the GPIO interrupt code for its platform.

`mode` is a comma-separated list; `arm,files` clears any prior event, watches the Notefiles in `files`, and pulls `ATTN` low until one of them changes (or `seconds` elapses, if non-zero):

```c
#define INBOUND_QUEUE_NOTEFILE "my-inbound.qi"
#define ATTN_TIMEOUT_SECONDS 120 // also fire at least every 2 min; 0 = no timeout

static bool armAttn(void) {
    J *req = NoteNewRequest("card.attn");
    if (req == NULL) {
        return false;
    }
    JAddStringToObject(req, "mode", "arm,files");
    J *files = JAddArrayToObject(req, "files");
    JAddItemToArray(files, JCreateString(INBOUND_QUEUE_NOTEFILE));
    JAddNumberToObject(req, "seconds", ATTN_TIMEOUT_SECONDS);
    return NoteRequest(req);
}

// Re-arm after the first arm. Unlike "arm,files", "rearm" never pulses ATTN,
// and it keeps the files watch, but it drops "seconds", so restate it.
static bool rearmAttn(void) {
    J *req = NoteNewRequest("card.attn");
    if (req == NULL) {
        return false;
    }
    JAddStringToObject(req, "mode", "rearm");
    JAddNumberToObject(req, "seconds", ATTN_TIMEOUT_SECONDS);
    return NoteRequest(req);
}

// Read and delete every Note waiting in the inbound Notefile.
static void drainInbound(void) {
    while (true) {
        J *req = NoteNewRequest("note.get");
        if (req == NULL) {
            break;
        }
        JAddStringToObject(req, "file", INBOUND_QUEUE_NOTEFILE);
        JAddBoolToObject(req, "delete", true);
        J *rsp = NoteRequestResponse(req);
        // An error is expected (and ends the loop) once the queue is empty:
        // {note-noexist} or {file-noexist} just means "no more".
        if (NoteResponseError(rsp)) {
            NoteDeleteResponse(rsp);
            break;
        }
        J *body = JGetObject(rsp, "body");
        if (body != NULL) {
            // ... act on the command ...
        }
        NoteDeleteResponse(rsp);
    }
}

// Call from a thread or the main loop after the ATTN interrupt fires, and
// once after the first successful armAttn(). Returns false if re-arming
// failed: ATTN can't fire again until it is re-armed, so call it again soon.
static bool handleAttn(void) {
    bool rearmed = rearmAttn(); // re-arm before processing so no change is missed
    drainInbound();
    return rearmed;
}
```

These helpers are `static`, so put them in the same source file as the code that calls them (with the rest of the Notecard code).

At startup, retry `armAttn()` until it succeeds, then call `handleAttn()` once:

- A failed first arm leaves no `files` watch, so without the retry, inbound Notes never raise `ATTN`.
- Notes already waiting in the Notefile when the watch is armed don't raise `ATTN`; only a later change does. The first `handleAttn()` call reads them.

Notes:

- After the first arm, ALWAYS re-arm with `rearm`, NEVER `arm,files`. Sent while `ATTN` is still `LOW`, `arm,files` briefly pulses `ATTN` high. That rising edge triggers the interrupt again, so a handler that re-arms with `arm,files` wakes itself in a tight loop that floods the Notecard with requests. `ATTN` is still `LOW` whenever the handler runs without an event: after a host-side timeout, or after the host restarts while the Notecard is armed (the Notecard keeps its `card.attn` state across host resets). `rearm` keeps the `files` watch and never pulses, but it drops `seconds`, so restate it. (This was checked on Notecard firmware 10.3.1. The `card.attn` API reference says `rearm` keeps `seconds`, but it doesn't.)
- Because of that pulse, the first `armAttn()` after a host restart can trigger one extra, harmless pass through the handler.
- Notecard for LoRa doesn't support `rearm`. On LoRa, re-arm with `arm,files` only when the `ATTN` GPIO reads `HIGH` (the event fired), and skip re-arming when it reads `LOW`, because the watch is still armed.
- To clear all ATTN monitors, send `mode: "disarm,-all"`.
- `card.attn` requires a physical wire from the Notecard `ATTN` pin to the chosen host GPIO. `ATTN` can watch many other events too (motion, location fixes, environment-variable changes, USB power); use `docs_search` or the `api_docs` tool for the full `mode` list.

## Resilience When Offline

The Notecard's store-and-forward design means outbound Notes are queued locally and delivered when connectivity returns — the host does not need to manage retries for outbound data. For host-side robustness:

- do not block waiting for a connection; enqueue Notes and let the Notecard sync on its schedule.
- consider the reserved environment variables that let the Notecard recover a stalled system:
  - `_restart_host_no_activity_hours` restarts the host when it has sent no requests to the Notecard for this many hours.
  - `_restart_no_activity_hours` restarts the Notecard itself when it has been unable to connect to Notehub for this many hours.

## Further Reading

Queries about connectivity, sync behaviour, or Notehub specifics should be made to the `docs_search` tool. Use the `api_docs` tool for the full argument list of `hub.set`, `hub.sync`, `note.get`, and `note.changes`.
