# Arduino Notecard Debugging

Getting visibility into what the Notecard and host are doing is the fastest way to find problems. Start every new Arduino project with debug output enabled, confirm the behaviour is correct, and only then disable it (see the `best_practices` document).

## Enabling Notecard Debug Output

`note-arduino` can print every JSON request and response it exchanges with the Notecard, plus the library's own log messages, to a serial stream. Wire this up in `setup()`:

```cpp
#include <Notecard.h>

#define usbSerial Serial

Notecard notecard;

void setup() {
    usbSerial.begin(115200);
    // Wait up to 3 seconds for the serial monitor to attach (non-blocking bound).
    const size_t usb_timeout_ms = 3000;
    for (const size_t start_ms = millis(); !usbSerial && (millis() - start_ms) < usb_timeout_ms;)
        ;

    // Route note-arduino debug output (and JSON traffic) to the serial monitor.
    // Guard low-memory hosts, where internal logs are compiled out.
#ifndef NOTE_C_LOW_MEM
    notecard.setDebugOutputStream(usbSerial);
#endif

    notecard.begin(); // I2C by default
}
```

With `setDebugOutputStream()` set, opening the Arduino serial monitor at 115200 baud shows the full request/response traffic between the host and the Notecard, which is the single most useful debugging tool for a Notecard project.

ALWAYS:

- make the debug stream easy for the user to disable (a single `#define` or a `#ifdef` guard), since it must be removed for low-power production firmware.
- guard `setDebugOutputStream()` with `#ifndef NOTE_C_LOW_MEM` so the sketch still builds on low-memory hosts.

## Logging From Your Own Code

Print your application's own log messages directly to the same debug stream you passed to `setDebugOutputStream()`, wrapped in the same `#ifdef` guard so they disappear when debug output is turned off:

```cpp
#ifdef usbSerial
    usbSerial.println("Sensor initialised");
    usbSerial.print("temperature=");
    usbSerial.print(temperature, 2);
    usbSerial.println(" C");
#endif
```

Arduino's `print()`/`println()` do NOT support printf-style format specifiers. Print each part separately, or format into a buffer with `snprintf()` and print the buffer. Some board cores also provide `Serial.printf()`, but it is not available everywhere.

To print a floating-point value, use `print(value, digits)`, as above, not `%f`. Many cores, including the STM32 core used by the Swan and Cygnet, link newlib-nano by default, where `snprintf()` leaves `%f` out of the output.

Do NOT use `notecard.logDebug()` or `notecard.logDebugf()`. They are deprecated since note-arduino v1.5.4.

## Watching Sync Activity

When debugging connectivity, it is useful to see what the Notecard is doing during a sync rather than polling `hub.sync.status` by hand. `notecard.debugSyncStatus(pollFrequencyMs, maxLevel)` reads the Notecard's sync log and prints new entries to the debug stream, prefixed with `[SYNC]`.

It does not block. Each call returns right away: it returns `false` if less than `pollFrequencyMs` has passed since it last found nothing to show, or if there is no new sync log entry, and `true` if it read an entry (printing it if its level is within `maxLevel`). Call it on every pass through `loop()`:

```cpp
void loop() {
    // Check for new sync log entries at most every 1.5 s, and show every log
    // level (-1 = all; 0 = major, 1 = minor, 2 = detailed, 3 = programmatic).
    notecard.debugSyncStatus(1500, -1);

    // ... the rest of the non-blocking loop ...
}
```

Do NOT wrap it in `while (notecard.debugSyncStatus(...)) {}` to wait for a sync to finish. The loop exits the first time there is nothing new to report, which is usually immediately after the `hub.sync` request. To wait for a sync, poll `hub.sync.status` on a non-blocking timer instead (see the `connectivity` document).

`debugSyncStatus()` requires a debug output stream to have been set with `setDebugOutputStream()`. Use it during development only, and remove it from production firmware.

## Notecard Trace Mode

For problems that the request/response traffic alone does not explain (connectivity, GPS acquisition, sync timing), use Notecard **trace mode**, which produces a detailed log of the Notecard's internal activity.

Trace output is emitted ONLY over the Notecard's USB serial port or its `AUX` `RX`/`TX` serial port. It is NOT sent over I2C, and it is NOT sent over the primary `N_RX`/`N_TX` serial pins a host normally uses. `card.trace` enables trace only on the port the request arrived on, and only when that port is USB or `AUX`. So do NOT send `card.trace` from the host firmware: it has no effect over I2C or the host's serial connection, and trace output never reaches the host's debug stream.

Instead, tell the user to run trace mode themselves from a terminal connected to the Notecard:

1. Connect the Notecard over USB and open the [In-Browser Terminal](https://dev.blues.io/terminal), or any serial terminal app (USB: any baud rate, 8N1; `AUX` `RX`/`TX`: 115200 8N1).
2. Enable trace mode with `{"req":"card.trace","mode":"on"}`.
3. Reproduce the problem, for example by sending `{"req":"hub.sync"}`.
4. Disable trace mode with `{"req":"card.trace","mode":"off"}`. In the In-Browser Terminal, the **Save History** button downloads the log.

In either terminal, the plain-text `trace` command turns on trace mode and adds a category of output: `trace +req` (requests), `trace +gps` (GPS activity), `trace +gpsmax` (verbose GPS), `trace +star` (a paired Starnote's trace output), and `trace off` to stop. Trace output goes to the port the command arrived on.

For a deployed device with no local access, set the `_log` reserved environment variable in Notehub (for example `modem`, `gps`, or `on`) to save a less verbose diagnostic log to the `_log.qo` Notefile. This uses cellular data, so delete the variable once you are done.

Trace output is for debugging only; its format is not standardized and can change at any time.

## Debugging Over the STLinkV3

On boards where the USB serial port is not available, you can connect an STLINK-V3MINI and route debug output over its virtual COM port. This works on the Blues Swan and Cygnet, and on the Notecarrier CX through its debug connector. On the CX, `Serial` is the host's USB port, which isn't connected while the CX's USB-C switch is set to `NC` (Notecard), so an STLINK is the way to see output in that position.

```cpp
Uart serialDebug(PIN_VCP_RX, PIN_VCP_TX); // `HardwareSerial` on 2.x STM32 cores

void setup() {
    serialDebug.begin(115200);
    const size_t timeout_ms = 5000;
    for (const size_t start_ms = millis(); !serialDebug && (millis() - start_ms) < timeout_ms;)
        ;

    notecard.setDebugOutputStream(serialDebug);
    notecard.begin();
}
```

## Monitoring the Notecard Directly

You do not always need the host to see what the Notecard is doing:

- **In-Browser Terminal** — connect the Notecard over USB and use the Blues In-Browser Terminal to issue requests and read responses directly. This is invaluable for isolating whether a problem is in the Notecard configuration or in the host firmware, and it is the easiest place to run trace mode.
- **AUX serial / FTDI debug cable** — the Notecard's `AUX` `RX`/`TX` pins provide a second, independent serial port for sending requests to the Notecard and for capturing trace output with an FTDI cable at 115200 baud. They do NOT mirror the host's request/response traffic. The port's default mode is `req` (set with `card.aux.serial`), and it is only active while `AUXEN` is pulled `HIGH` to `VIO`. The Notecard cannot reach its lowest-power modes while `AUXEN` is held high, so disconnect it when you are done.

## Common Debugging Checklist

When a Notecard project is not behaving as expected:

1. Confirm `setDebugOutputStream()` is set and the serial monitor is open at 115200 baud.
2. Check `notecard.responseError(rsp)` on every response and log failures (see the `best_practices` document).
3. Verify the `hub.set` `product`, `mode`, and sync interval (`outbound`/`inbound` or `voutbound`/`vinbound`) values with a `hub.get` request. `outbound` and `inbound` default to `0`, which disables automatic syncing in that direction.
4. Check connectivity and sync state with `hub.sync.status` and `card.wireless` (see the `connectivity` document).
5. If the issue is timing- or connection-related, ask the user to capture a trace mode log over USB or `AUX` (see [Notecard Trace Mode](#notecard-trace-mode)).

## Further Reading

Queries about `note-arduino` debugging specifics should be made to the `docs_search` tool.
