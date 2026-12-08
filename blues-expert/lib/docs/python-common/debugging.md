# Debugging the Notecard (note-python)

This section covers note-python's own log, which is the same on every platform, and what the Notecard itself can tell you. Each SDK document covers where the output appears on its platform.

## note-python's Request Log

Pass `debug=True` to `notecard.OpenI2C()` or `notecard.OpenSerial()` to print every request the application sends and every reply the Notecard returns. Start every new application with it on, confirm the behaviour is correct, and only then turn it off. A successful request looks like this:

```
Using transaction timeout of 30 seconds.
{"req":"note.template","file":"readings.qo","body":{"temp":14.1,"voltage":14.1},"crc":"0001:b9881f07"}
{'bytes': 25, 'crc': '0001:8A306D6F'}
```

- The request is printed as the JSON sent to the Notecard, with the `crc` field note-python adds. The reply is printed as a Python `dict`, so it uses single quotes and `True`.
- `Using transaction timeout of 30 seconds.` comes before every request, and `Resetting Notecard serial communications.` (or `I2C communications.`) whenever note-python resets the connection: when the port is opened, and after a failed transfer.
- note-python prints the underlying error of each failed attempt, such as `write failed: [Errno 6] Device not configured`, before it retries.
- `hub.set` requests include a `body` describing the host, which note-python adds.

Notecard errors appear in the reply, as an `err` field. The `request()` helper in `best_practices` also prints every failure as `Notecard request <name> failed: <error>`, whether or not `debug` is on, so failures still appear in production, with `debug` off.

## Checking Responses

Most problems show up first as a failed request. Send every request through `request()` (see `best_practices`), which prints the failure and returns `None`. Look for these errors:

| Error | Meaning |
| ----- | ------- |
| `Failed to reset Notecard.` when opening the port | Nothing that answers like a Notecard is on that port or I2C bus. Check the wiring, port name, and that the Notecard is powered. |
| `Failed to reset Notecard.` or `Failed to transact with Notecard.` from a request | The Notecard stopped answering, and note-python's retries ran out. On USB, the cable may have been unplugged; see the SDK document for reopening the port. |
| A JSON error from a request, such as `Expecting value: line 1 column 1 (char 0)` | The reply was corrupted between the Notecard and the host, and note-python raised instead of retrying. Once is harmless; repeatedly, on I2C, the bus is unreliable (see the SDK document). |
| `... {template-incompatible}` | A `note.add` body doesn't match the Notefile's template, for example a `float` in an integer field (see `templates`). |
| `no notes available {note-noexist}` | `note.get` found no Notes: the inbound queue is empty. |
| `unknown or unsupported request type ... {not-supported}` | The request name is wrong, or this Notecard's firmware doesn't support it. Check it with `api_docs`. |

## Watching Sync Activity

note-python has no sync log helper. To see whether syncs succeed, read `hub.sync.status`, which reports the current or most recent sync. While a requested sync is waiting or in progress, its reply has a `requested` field (the seconds since it was requested); after a sync completes, `completed` gives the seconds since it finished, and `status` describes the result. Read it on a timer of a few seconds at most during development; never in a tight loop.

For a full picture of a sync, use trace mode (below), or the device's events and sessions in Notehub.

## Notecard Trace Mode

For problems that the request/response traffic alone does not explain (connectivity, GPS acquisition, sync timing), use Notecard **trace mode**, which produces a detailed log of the Notecard's internal activity.

Trace output is emitted ONLY over the Notecard's USB serial port or its `AUX` `RX`/`TX` serial port. It is NOT sent over I2C, and it is NOT sent over the primary `N_RX`/`N_TX` serial pins a host normally uses. `card.trace` enables trace only on the port the request arrived on, and only when that port is USB or `AUX`. So do NOT send `card.trace` from the application: over I2C or the host's serial connection it has no effect, and over USB the trace output would be mixed into the replies note-python is reading.

Instead, tell the user to run trace mode themselves from a terminal connected to the Notecard. If the application talks to the Notecard over USB, stop the application first, so the two don't share the port.

1. Connect the Notecard over USB and open the [In-Browser Terminal](https://dev.blues.io/terminal), or any serial terminal app (USB: any baud rate, 8N1; `AUX` `RX`/`TX`: 115200 8N1).
2. Enable trace mode with `{"req":"card.trace","mode":"on"}`.
3. Reproduce the problem, for example by sending `{"req":"hub.sync"}`.
4. Disable trace mode with `{"req":"card.trace","mode":"off"}`. In the In-Browser Terminal, the **Save History** button downloads the log.

In either terminal, the plain-text `trace` command turns on trace mode and adds a category of output: `trace +req` (requests), `trace +gps` (GPS activity), `trace +gpsmax` (verbose GPS), `trace +star` (a paired Starnote's trace output), and `trace off` to stop. Trace output goes to the port the command arrived on.

For a deployed device with no local access, set the `_log` reserved environment variable in Notehub (for example `modem`, `gps`, or `on`) to save a less verbose diagnostic log to the `_log.qo` Notefile. This uses cellular data, so delete the variable once you are done.

Trace output is for debugging only; its format is not standardized and can change at any time.

## Monitoring the Notecard Directly

You do not always need the host to see what the Notecard is doing:

- **In-Browser Terminal** — connect the Notecard over USB and use the Blues In-Browser Terminal to issue requests and read responses directly. This is invaluable for isolating whether a problem is in the Notecard configuration or in the host program, and it is the easiest place to run trace mode.
- **AUX serial / FTDI debug cable** — the Notecard's `AUX` `RX`/`TX` pins provide a second, independent serial port for sending requests to the Notecard and for capturing trace output with an FTDI cable at 115200 baud. They do NOT mirror the host's request/response traffic. The port's default mode is `req` (set with `card.aux.serial`), and it is only active while `AUXEN` is pulled `HIGH` to `VIO`. The Notecard cannot reach its lowest-power modes while `AUXEN` is held high, so disconnect it when you are done.

## Notecard Checklist

When the host reaches the Notecard but the project still is not behaving as expected:

1. Check every reply with `request()`, and read the failures it prints.
2. Verify the `hub.set` `product`, `mode`, and sync interval (`outbound`/`inbound` or `voutbound`/`vinbound`) values with a `hub.get` request. `outbound` and `inbound` default to `0`, which disables automatic syncing in that direction.
3. Check connectivity and sync state with `hub.sync.status` and `card.wireless` (see `connectivity`).
4. If the issue is timing- or connection-related, ask the user to capture a trace mode log over USB or `AUX` (see [Notecard Trace Mode](#notecard-trace-mode)).

Queries about Notecard troubleshooting should be made to the `docs_search` tool.
