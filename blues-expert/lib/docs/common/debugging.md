# Debugging the Notecard (note-c)

Your SDK's debugging document covers the host side: how to see note-c's request/response log on your platform. This document covers what the Notecard itself can tell you.

## Checking Responses

Most problems show up first as a failed request. Check every reply from `NoteRequestResponse()` with `NoteResponseError(rsp)`, which is also `true` for a `NULL` reply, log the `err` string when it fails, and free the reply with `NoteDeleteResponse(rsp)`:

```c
J *rsp = NoteRequestResponse(NoteNewRequest("card.temp"));
if (NoteResponseError(rsp)) {
    // Log JGetString(rsp, "err") (empty if rsp is NULL) with your platform's logger.
} else {
    double celsius = JGetNumber(rsp, "value");
    // ... use the value ...
}
NoteDeleteResponse(rsp);
```

`NoteRequest()` returns `false` when the request could not be sent or the reply has an `err` field. Both `NoteRequest()` and `NoteRequestResponse()` free the request, even on failure: never use or free it afterwards.

## Watching Sync Activity

When debugging connectivity, it is useful to see what the Notecard is doing during a sync rather than polling `hub.sync.status` by hand. `NoteDebugSyncStatus(pollFrequencyMs, maxLevel)` reads the Notecard's sync log and prints new entries to note-c's debug output, prefixed with `[SYNC]`.

It does not block. Each call returns right away: it returns `false` if less than `pollFrequencyMs` has passed since it last found nothing to show, or if there is no new sync log entry, and `true` if it read an entry (printing it if its level is within `maxLevel`). Call it periodically from the main loop or a thread:

```c
// Check for new sync log entries at most every 1.5 s, and show every log
// level (-1 = all; 0 = major, 1 = minor, 2 = detailed, 3 = programmatic).
NoteDebugSyncStatus(1500, -1);
```

Do NOT loop on it (`while (NoteDebugSyncStatus(...)) {}`) to wait for a sync to finish. The loop exits the first time there is nothing new to report, which is usually immediately after the `hub.sync` request. To wait for a sync, poll `hub.sync.status` on a timer instead. Use `NoteDebugSyncStatus()` during development only.

## Notecard Trace Mode

For problems that the request/response traffic alone does not explain (connectivity, GPS acquisition, sync timing), use Notecard **trace mode**, which produces a detailed log of the Notecard's internal activity.

Trace output is emitted ONLY over the Notecard's USB serial port or its `AUX` `RX`/`TX` serial port. It is NOT sent over I2C, and it is NOT sent over the primary `N_RX`/`N_TX` serial pins a host normally uses. `card.trace` enables trace only on the port the request arrived on, and only when that port is USB or `AUX`. So do NOT send `card.trace` from the host firmware: it has no effect over I2C or the host's serial connection, and trace output never reaches the host's log.

Instead, tell the user to run trace mode themselves from a terminal connected to the Notecard:

1. Connect the Notecard over USB and open the [In-Browser Terminal](https://dev.blues.io/terminal), or any serial terminal app (USB: any baud rate, 8N1; `AUX` `RX`/`TX`: 115200 8N1).
2. Enable trace mode with `{"req":"card.trace","mode":"on"}`.
3. Reproduce the problem, for example by sending `{"req":"hub.sync"}`.
4. Disable trace mode with `{"req":"card.trace","mode":"off"}`. In the In-Browser Terminal, the **Save History** button downloads the log.

In either terminal, the plain-text `trace` command turns on trace mode and adds a category of output: `trace +req` (requests), `trace +gps` (GPS activity), `trace +gpsmax` (verbose GPS), `trace +star` (a paired Starnote's trace output), and `trace off` to stop. Trace output goes to the port the command arrived on.

For a deployed device with no local access, set the `_log` reserved environment variable in Notehub (for example `modem`, `gps`, or `on`) to save a less verbose diagnostic log to the `_log.qo` Notefile. This uses cellular data, so delete the variable once you are done.

Trace output is for debugging only; its format is not standardized and can change at any time.

## Monitoring the Notecard Directly

You do not always need the host to see what the Notecard is doing:

- **In-Browser Terminal** — connect the Notecard over USB and use the Blues In-Browser Terminal to issue requests and read responses directly. This is invaluable for isolating whether a problem is in the Notecard configuration or in the host firmware, and it is the easiest place to run trace mode.
- **AUX serial / FTDI debug cable** — the Notecard's `AUX` `RX`/`TX` pins provide a second, independent serial port for sending requests to the Notecard and for capturing trace output with an FTDI cable at 115200 baud. They do NOT mirror the host's request/response traffic. The port's default mode is `req` (set with `card.aux.serial`), and it is only active while `AUXEN` is pulled `HIGH` to `VIO`. The Notecard cannot reach its lowest-power modes while `AUXEN` is held high, so disconnect it when you are done.

## Notecard Checklist

When the host reaches the Notecard but the project still is not behaving as expected:

1. Check `NoteResponseError(rsp)` on every response and log failures.
2. Verify the `hub.set` `product`, `mode`, and sync interval (`outbound`/`inbound` or `voutbound`/`vinbound`) values with a `hub.get` request. `outbound` and `inbound` default to `0`, which disables automatic syncing in that direction.
3. Check connectivity and sync state with `hub.sync.status` and `card.wireless` (see the `connectivity` document).
4. If the issue is timing- or connection-related, ask the user to capture a trace mode log over USB or `AUX` (see [Notecard Trace Mode](#notecard-trace-mode)).

Queries about Notecard troubleshooting should be made to the `docs_search` tool.
