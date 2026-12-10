# Zephyr Notecard Best Practices

## Project Structure

- One Zephyr application directory, containing `CMakeLists.txt`, `prj.conf`, a board overlay in `boards/<board>.overlay` (or `app.overlay`), and `src/`.
- ALL Notecard code goes in `src/notecard.c` with its declarations in `src/notecard.h`. `main.c` only orchestrates.
- A `README.md` in the application directory describing the project, the board, how the Notecard and any sensors are wired, and how to build and flash it.
- Do not assume a board or Notecarrier. Ask the user (see the requirements in the `firmware_entrypoint` document). Default to connecting the Notecard over I2C.

## Requirements

- Always use templates for Notes (retrieve `templates`).
- Always check the result of the startup configuration, and retry it until it succeeds (see below).

## Suggestions

- Do not introduce power management features until the user has confirmed that the application is working. Offer this as a follow-up change.
- Keep `CONFIG_BLUES_NOTECARD_LOGGING=y` while developing so note-c's request/response log shows on the console. Quiet it for production (see `debugging`).
- If the user asks for their data to be uploaded at a specific interval, set the `mode` to `periodic` in the `hub.set` request. On battery power, use the voltage-variable `voutbound`/`vinbound`, so syncs slow down as the battery drains. Otherwise set `outbound` to the upload interval AND `inbound` to how often the device should check for data from Notehub. `outbound` and `inbound` default to `0`, which disables automatic syncing in that direction. See `connectivity`.

## Example Application

This example configures the Notecard, defines a template, and adds a Note with two readings every 60 seconds. Only the overlay is board-specific. It uses the Notecard's own temperature sensor and supply voltage as stand-ins for real sensors.

`CMakeLists.txt`:

<!-- sample: zephyr/basic CMakeLists.txt -->
```cmake
cmake_minimum_required(VERSION 3.20.0)
find_package(Zephyr REQUIRED HINTS $ENV{ZEPHYR_BASE})
project(app)

target_sources(app PRIVATE src/main.c src/notecard.c)
```

`prj.conf`:

<!-- sample: zephyr/basic prj.conf -->
```ini
CONFIG_BLUES_NOTECARD=y
CONFIG_BLUES_NOTEHUB_PRODUCT_UID="" # Ask the user for their ProductUID

CONFIG_LOG=y
CONFIG_BLUES_NOTECARD_LOGGING=y
```

`boards/swan_r5.overlay`, for a Blues Swan with the Notecard on its Feather I2C bus. For another board, name the file `boards/<board>.overlay` and use that board's I2C node label (see `firmware_entrypoint`):

<!-- sample: zephyr/basic boards/swan_r5.overlay -->
```dts
&feather_i2c {
	status = "okay";

	notecard@17 {
		compatible = "blues,notecard";
		reg = <0x17>;
		status = "okay";
	};
};
```

`src/notecard.h`:

<!-- sample: zephyr/basic src/notecard.h -->
```c
/***************************************************************************
  notecard - Notecard functionality for <PROJECT_NAME>

  This file encapsulates all Notecard functionality for <PROJECT_NAME>.
  It is specific to this project and is NOT A GENERAL PURPOSE LIBRARY.

  THIS FILE SHOULD BE EDITED AFTER GENERATION.
  IT IS PROVIDED AS A STARTING POINT FOR THE USER TO EDIT AND EXTEND.
***************************************************************************/

#ifndef NOTECARD_H
#define NOTECARD_H

#include <stdbool.h>

// Configure the Notecard and define templates. Returns true once the
// Notecard has confirmed every request.
bool notecard_configure(void);

// Read a value from the Notecard. Returns false if the read failed.
bool notecard_read_temperature(double *celsius);
bool notecard_read_voltage(double *volts);

// Queue a reading. Pass NULL for a value that could not be read.
bool notecard_add_reading(const double *celsius, const double *volts);

#endif
```

`src/notecard.c`:

<!-- sample: zephyr/basic src/notecard.c -->
```c
/***************************************************************************
  notecard - Notecard functionality for <PROJECT_NAME>
  (same header comment as notecard.h)
***************************************************************************/

#include "notecard.h"

#include <zephyr/logging/log.h>
#include <note.h>

LOG_MODULE_REGISTER(notecard, LOG_LEVEL_INF);

#define READINGS_NOTEFILE "readings.qo"

static bool configure_hub(void)
{
    J *req = NoteNewRequest("hub.set");
    if (req == NULL) {
        return false;
    }
    if (CONFIG_BLUES_NOTEHUB_PRODUCT_UID[0] != '\0') {
        JAddStringToObject(req, "product", CONFIG_BLUES_NOTEHUB_PRODUCT_UID);
    }
    // Use continuous mode while developing. Change to "periodic", with
    // "voutbound"/"vinbound" (battery) or "outbound"/"inbound" intervals,
    // for production (see the connectivity document).
    JAddStringToObject(req, "mode", "continuous");
    JAddNumberToObject(req, "duration", 15); // start a new session every 15 minutes
    return NoteRequest(req);
}

static bool define_templates(void)
{
    J *req = NoteNewRequest("note.template");
    if (req == NULL) {
        return false;
    }
    JAddStringToObject(req, "file", READINGS_NOTEFILE);
    J *body = JAddObjectToObject(req, "body");
    if (body == NULL) {
        JDelete(req); // sending without a body would clear the template
        return false;
    }
    JAddNumberToObject(body, "temp", TFLOAT32);
    JAddNumberToObject(body, "voltage", TFLOAT32);
    return NoteRequest(req);
}

bool notecard_configure(void)
{
    // Sending an identical template again is safe; the Notecard skips it.
    return configure_hub() && define_templates();
}

static bool read_value(const char *request, double *value)
{
    J *rsp = NoteRequestResponse(NoteNewRequest(request));
    bool ok = !NoteResponseError(rsp); // also true for a NULL response
    if (ok) {
        *value = JGetNumber(rsp, "value");
    } else {
        LOG_WRN("%s failed: %s", request, rsp ? JGetString(rsp, "err") : "no response");
    }
    NoteDeleteResponse(rsp);
    return ok;
}

bool notecard_read_temperature(double *celsius)
{
    return read_value("card.temp", celsius);
}

bool notecard_read_voltage(double *volts)
{
    return read_value("card.voltage", volts);
}

bool notecard_add_reading(const double *celsius, const double *volts)
{
    J *req = NoteNewRequest("note.add");
    if (req == NULL) {
        return false;
    }
    JAddStringToObject(req, "file", READINGS_NOTEFILE);
    JAddBoolToObject(req, "sync", true); // development only: upload right away
    J *body = JAddObjectToObject(req, "body");
    if (body == NULL) {
        JDelete(req); // never sent, so free it here
        return false;
    }
    // Leave a failed reading out rather than sending 0.
    if (celsius != NULL) {
        JAddNumberToObject(body, "temp", *celsius);
    }
    if (volts != NULL) {
        JAddNumberToObject(body, "voltage", *volts);
    }

    // Read the response so a rejected Note (for example, a template
    // mismatch) is logged with the Notecard's reason.
    J *rsp = NoteRequestResponse(req);
    bool ok = !NoteResponseError(rsp);
    if (!ok) {
        LOG_ERR("note.add failed: %s", rsp ? JGetString(rsp, "err") : "no response");
    }
    NoteDeleteResponse(rsp);
    return ok;
}
```

`src/main.c`:

<!-- sample: zephyr/basic src/main.c -->
```c
#include <zephyr/kernel.h>
#include <zephyr/logging/log.h>

#include "notecard.h"

LOG_MODULE_REGISTER(app, LOG_LEVEL_INF);

#define SAMPLE_INTERVAL K_SECONDS(60)

int main(void)
{
    // Configure the Notecard before sampling anything. The first request
    // after boot can fail with an {io} error if the Notecard interface reset
    // fails, and NoteRequest() does not retry that, so until the Notecard
    // confirms the configuration, try again with a new request.
    while (!notecard_configure()) {
        LOG_WRN("Notecard not configured, retrying");
        k_sleep(K_SECONDS(1));
    }

    while (1) {
        double celsius, volts;
        bool have_temp = notecard_read_temperature(&celsius);
        bool have_volts = notecard_read_voltage(&volts);

        if (!notecard_add_reading(have_temp ? &celsius : NULL,
                                  have_volts ? &volts : NULL)) {
            LOG_ERR("note.add failed");
        }

        k_sleep(SAMPLE_INTERVAL);
    }

    return 0;
}
```

## Requests and Responses

- `NoteNewRequest("name")` builds a `req`; the Notecard always answers it. Send it with `NoteRequestResponse(req)` to read the reply, or `NoteRequest(req)` when success or failure is all you need.
- `NoteNewCommand("name")` builds a `cmd`; the Notecard sends no reply, so nothing reports whether it took effect, and `NoteRequest(cmd)` can return `true` even when sending failed. Use a `cmd` only when no one needs the result.
- Both send calls free the request, even on failure. Never use or free it afterwards.
- `NoteRequest()` returns `false` if the request could not be sent or the reply has an `err` field. Check a reply from `NoteRequestResponse()` with `NoteResponseError(rsp)`, which is also `true` for `NULL`, then free it with `NoteDeleteResponse(rsp)` on every path.
- `NoteNewRequest()`, `JCreateObject()`, and `JAddObjectToObject()` return `NULL` when note-c's heap is exhausted. Check before using the result. All the send calls accept `NULL`.
- `NoteRequest()` and `NoteRequestResponse()` already retry a request that fails with an `{io}` error, such as a timeout or a bad CRC. On note-zephyr's I2C transport, a bus error (`i2c: Unable to transmit data to the Notecard`, `i2c: Unable to initate read from the Notecard`) is NOT tagged `{io}`, so it fails the request without a retry; it is rare and transient. Check every result, and let the next pass of the loop try again, rather than treating one failure as fatal.
- The first request after boot is another exception. It also resets the Notecard interface, and if that reset fails, the call returns an `{io}` error at once. That is why `main()` retries `notecard_configure()` until it succeeds. `NoteRequestWithRetry(req, timeoutSeconds)` and `NoteRequestResponseWithRetry(req, timeoutSeconds)` are an alternative for requests that must succeed: they keep retrying `{io}` failures until the timeout lapses, so they don't cover the I2C bus errors above either.
- note-c's `NoteAdd(target, body, urgent)` is a shortcut for a simple `note.add`.

## Threads and Interrupts

- note-zephyr registers a Zephyr mutex with note-c, so only one thread at a time talks to the Notecard. Requests can be sent from any number of threads without extra locking.
- NEVER send a request from an interrupt handler (including GPIO callbacks). A request waits on that mutex and then for the Notecard's response, which can take seconds. Have the handler queue the event, for example with `k_msgq_put(&msgq, &event, K_NO_WAIT)` or `k_sem_give()`, and send the request from a thread (see note-zephyr's `message-queues` example).
- If a thread that sends Notecard requests overflows its stack (enable `CONFIG_STACK_SENTINEL` or `CONFIG_THREAD_ANALYZER` to find out), increase its stack size (`CONFIG_MAIN_STACK_SIZE` for `main()`).

## Sharing the I2C Bus

If other peripherals share the Notecard's I2C bus, wrap your own transfers on that bus with note-zephyr's I2C lock. note-c takes the same lock for each exchange with the Notecard, so the two never interleave:

```c
#include <zephyr/drivers/i2c.h>
#include "hooks/hooks.h"

note_platform_i2c_lock();
int err = i2c_write_dt(&my_sensor, buf, sizeof(buf));
note_platform_i2c_unlock(); // unlock before handling the error
if (err != 0) {
    LOG_ERR("sensor write failed: %d", err);
}
```

If the application already has its own bus mutex, set `CONFIG_BLUES_NOTECARD_I2C_MUTEX=n` and register it with note-c's `NoteSetFnI2CMutex()`. This is the only `NoteSetFn*()` call an application should make.

## Memory

note-c allocates request and response objects from a dedicated Zephyr heap, separate from the system heap, so it can't starve the rest of the application. The 16 KB default (`CONFIG_BLUES_NOTECARD_HOOKS_HEAP_SIZE`) suits most applications. Increase it for large Notes, large web responses, or binary data (`card.binary`). Symptoms of a heap that is too small are `NULL` from `NoteRequestResponse()` and a `failed to serialize JSON request` log message.

## General Embedded Firmware Best Practices

NEVER:

- busy-wait. Use `k_sleep()`, `k_sem_take()`, `k_msgq_get()`, or timers so the kernel can idle (and, with power management enabled, enter low-power states).
- do work in an interrupt handler beyond signalling a thread.
- spin on a sensor or peripheral "until ready" without a timeout.

ALWAYS:

- give every blocking wait a timeout (`K_MSEC()`/`K_SECONDS()` rather than `K_FOREVER`) unless waiting forever is genuinely correct.
- check the return value of every Zephyr driver call (`device_is_ready()`, `gpio_pin_configure_dt()`, `i2c_write_dt()`, ...) and log failures.
- use fixed-width integer types and name magic numbers (intervals, thresholds, buffer sizes) with `#define` or Kconfig options.
- keep `main.c` thin: it should orchestrate calls into `notecard.c` and the sensor code.

TRY TO:

- enable the hardware watchdog (`CONFIG_WATCHDOG`, `wdt_install_timeout()`) and feed it from the main loop, so a stalled application is reset. The Notecard can also restart a stalled host — see `connectivity`.
- keep the application's state in an explicit state machine once it grows beyond a couple of tasks.

## Further Reading

- Retrieve `templates`, `debugging`, `connectivity`, and `power_management` with the `firmware_best_practices` tool.
- Queries about note-zephyr or note-c specifics should be made to the `docs_search` tool.
