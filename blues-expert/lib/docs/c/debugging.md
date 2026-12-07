# C (note-c) Notecard Debugging

Getting visibility into what the Notecard and the application are doing is the fastest way to find problems. Start every new application with note-c's log enabled, confirm the behaviour is correct, and only then quiet it.

## Viewing note-c Logs

note-c writes its log through the debug output hook registered with `NoteSetFnDebugOutput()` (see `best_practices`). Without that hook, note-c logs nothing. At the default level, the log includes every request the application sends and every response the Notecard returns, which is the single most useful debugging tool for a Notecard project:

```
[INFO] {"req":"hub.set","product":"com.your-company.your-name:your_product","mode":"continuous","duration":15,"crc":"0000:A0CDB7E3"}
[INFO] {}
[INFO] {"req":"note.template","file":"readings.qo","body":{"temp":14.1,"voltage":14.1},"crc":"0001:B9881F07"}
[INFO] {"bytes":25}
```

note-c adds the level and the line ending. Its warnings and errors appear the same way, as `[WARN]` and `[ERROR]` lines.

- `NoteSetLogLevel()` sets the level at runtime: `NOTE_C_LOG_LEVEL_ERROR`, `NOTE_C_LOG_LEVEL_WARN`, `NOTE_C_LOG_LEVEL_INFO` (the default, with every request and response), or `NOTE_C_LOG_LEVEL_DEBUG`. For production, call `NoteSetLogLevel(NOTE_C_LOG_LEVEL_WARN)` after registering the hooks to keep only warnings and errors.
- `NOTE_C_LOG_LEVEL` (`0` to `3`) sets the default level at compile time.
- Building note-c with `NOTE_NODEBUG` (CMake option `-DNOTE_NODEBUG=ON`) removes its log code entirely, including `NoteDebugf()`.

Log the application's own messages with `NoteDebugf()` (printf-style), so they go to the same output and interleave with note-c's. Unlike note-c's log lines, `NoteDebugf()` adds no level or line ending, so end each message with `\r\n`. It formats into a 256-byte buffer, and ignores the log level.

With newlib-nano (`--specs=nano.specs`, the default in STM32CubeIDE and CubeMX projects), `%f` prints nothing: `NoteDebugf("%f", 21.5)` outputs an empty string. Either print scaled integers, or link with `-u _printf_float` (in STM32CubeIDE, enable "Use float with printf from newlib-nano" in the project's MCU settings), which adds about 10 KB of flash. note-c's own JSON output prints floating-point values without it.

## Troubleshooting the Connection to the Notecard

**No console output at all.** Check the console before the Notecard:

- On STM32L4 parts (the Cygnet and the Notecarrier CX's host), check that the application is running. After a download, the flash's PEMPTY flag can be left set, and every reset then starts the ROM bootloader. `STM32_Programmer_CLI -c port=SWD mode=HOTPLUG -coreReg` shows a `PC` of `0x1FFF....` when it has. Clear the flag and reset as in the flash commands in `firmware_entrypoint`.
- Check the debug UART's settings in CubeMX: 115200 baud and a word length of 8 bits. CubeMX defaults `LPUART1` to 7 bits, which turns all output into garbage.
- Check that the debug output hook is registered, and uses the UART that reaches the console. On a Notecarrier CX, that is `LPUART1`, through an STLINK connected to the CX's debug connector.

**Every request fails.** If the log shows a repeating pattern like this, note-c isn't reaching the Notecard:

```
[ERROR] i2c: transmit failed {io}
[ERROR] error encountered during I2C transmit hook execution
...
[ERROR] {"err":"failed to reset Notecard interface {io}","src":"note-c"}
```

Check that:

- `notecard_platform_init()` was given the I2C handle for the bus the Notecard is on, and is called after the generated `MX_I2Cx_Init()` call.
- The I2C pins in CubeMX are the ones wired to the Notecard. On a Notecarrier CX, that is I2C1 on `PB6` (`SCL`) and `PB7` (`SDA`).
- The address passed to `NoteSetFnI2C()` matches the Notecard's I2C address (`NOTE_I2C_ADDR_DEFAULT`, `0x17`, unless it was changed).
- The Notecard is powered, and the bus has pull-ups (Notecarriers provide them).
- For serial, the UART runs at 9600 baud, 8N1, and TX and RX are crossed between the host and the Notecard.

If responses contain the error `a valid interface must be selected`, no I2C or serial hooks were registered before the request.

**An occasional request fails without being retried.** note-c retries a request only when its error contains `{io}`. If the log shows a hook's error followed straight away by `{"err":"<hook error>","src":"note-c"}`, with no `retrying... transaction failure` warning, add `{io}` to the hook's error strings. A retried request logs `[WARN] retrying... transaction failure`, then the request again. A single `[WARN] unrecognized data from notecard` after a failed transfer is the Notecard's reply to the interrupted request being discarded, and is harmless.

**Only the first request after boot fails.** The first request also resets the Notecard interface, and if that reset fails, the request fails with `failed to reset Notecard interface {io}` and is not retried. Retry startup configuration until it succeeds (see `best_practices`).

**Allocations fail.** If `NoteNewRequest()` or `NoteRequestResponse()` returns `NULL`, or the log shows an error such as `failed to serialize JSON request` or `jsonbuf malloc failed`, the heap is exhausted (see Memory in `best_practices`). With newlib, `mallinfo()` (from `<malloc.h>`) reports the heap in use: its `arena` field is the total the heap has grown to. Under FreeRTOS, use `xPortGetMinimumEverFreeHeapSize()`.

**The Notecard responds but data doesn't reach Notehub.** The connection between the host and the Notecard is working, so the problem is between the Notecard and Notehub. Check that the ProductUID is set in `notecard.c` and sent in `hub.set` (the `hub.set` request in the log shows it), then work through the Notecard checklist and trace mode below.

## Using a Debugger

note-c is plain C source, so a debugger steps into it like the rest of the application. In STM32CubeIDE, use Debug As > STM32 C/C++ Application. From the command line, run `ST-LINK_gdbserver` (in STM32CubeCLT) and connect `arm-none-eabi-gdb` to it. A debugger also shows where a HardFault happened, a common result of using a request or response after it was freed.

## Common Debugging Checklist

1. Confirm the debug output hook is registered, the log level is `NOTE_C_LOG_LEVEL_INFO` or higher, and the console is open at the right baud rate.
2. Confirm the application is running (on STM32L4, not stuck in the ROM bootloader).
3. Check `NoteResponseError(rsp)` on every response and log failures.
4. Continue with the Notecard checklist below.
