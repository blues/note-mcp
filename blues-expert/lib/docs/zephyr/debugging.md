# Zephyr Notecard Debugging

Getting visibility into what the Notecard and the application are doing is the fastest way to find problems. Start every new application with note-c's log enabled, confirm the behaviour is correct, and only then quiet it.

## Viewing note-c Logs

With Zephyr logging enabled, note-zephyr forwards note-c's log output to the Zephyr logging subsystem. By default that includes every request the application sends and every response the Notecard returns, which is the single most useful debugging tool for a Notecard project. Enable it in `prj.conf`:

```ini
CONFIG_LOG=y
CONFIG_BLUES_NOTECARD_LOGGING=y
```

The output appears on the board's Zephyr console from the `note_debug` log module, one line per request or response at info level. note-c's own warnings and errors appear at warning and error level. Lines longer than 512 characters are truncated and end in `...(truncated)`.

For production, quiet the request/response output by calling note-c's `NoteSetLogLevel(NOTE_C_LOG_LEVEL_WARN)` at startup, or turn note-c's output off with `CONFIG_BLUES_NOTECARD_LOGGING=n`.

Log the application's own messages with Zephyr logging (`LOG_MODULE_REGISTER()`, `LOG_INF()`, `LOG_WRN()`, `LOG_ERR()`), so they interleave with note-c's output on the same console.

## Troubleshooting the Connection to the Notecard

**Every request fails.** If every request returns an I/O error, note-zephyr isn't reaching the Notecard. Check that:

- The overlay was applied. Open `build/zephyr/zephyr.dts` and look for the `blues,notecard` node under the expected bus or UART.
- The node's `status` is `"okay"`, and so is the parent bus or UART.
- For I2C, `reg` matches the Notecard's I2C address (`0x17` by default).
- For serial, the UART's `current-speed` is `9600`, and TX and RX are crossed between the board and the Notecard.

If responses contain the error `a valid interface must be selected`, note-zephyr never set up the connection. Either no Notecard node was found at build time, or the I2C bus or UART wasn't ready at startup.

**An occasional request fails with `i2c: Unable to ...`.** That is an I2C bus error (a NACK), which note-c does not retry on note-zephyr. Rare ones are transient; check results and try again on the next pass. Frequent ones point to wiring, pull-ups, or another device misbehaving on the bus.

**Only the first request after boot fails.** The first request also resets the Notecard interface, and a failed reset is not retried. Retry startup configuration until it succeeds (see `best_practices`).

**Allocations fail.** If large requests return `NULL` from `NoteRequestResponse()` and the log shows `failed to serialize JSON request`, or (with `CONFIG_ASSERT=y`) an assertion fires in `note_heap_alloc()`, increase `CONFIG_BLUES_NOTECARD_HOOKS_HEAP_SIZE`.

**The Notecard responds but data doesn't reach Notehub.** The connection between the board and the Notecard is working, so the problem is between the Notecard and Notehub. Check that `CONFIG_BLUES_NOTEHUB_PRODUCT_UID` is set (the build warns `Product UID is not set` if it is empty) and sent in `hub.set`, then work through the Notecard checklist and trace mode below.

## Using a Debugger

note-zephyr doesn't change how you debug. Use `west debug` or `west attach` with the board's debug runner to set breakpoints and step through the application, including note-c's source.

## Common Debugging Checklist

1. Confirm `CONFIG_LOG=y` and `CONFIG_BLUES_NOTECARD_LOGGING=y`, and that the board's console is open.
2. Confirm the devicetree node is present in `build/zephyr/zephyr.dts`.
3. Check `NoteResponseError(rsp)` on every response and log failures.
4. Continue with the Notecard checklist below.
