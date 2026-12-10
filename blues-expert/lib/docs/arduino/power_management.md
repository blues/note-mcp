# Arduino Notecard Power Management

The Notecard can decide when the host sleeps and wakes. The host sends a `card.attn` request with `mode: "sleep"` and `seconds`; the Notecard pulls its `ATTN` pin `LOW`, then raises it again after `seconds` (or on another wake condition, such as `"sleep,motion"`, `"sleep,env"`, or `"sleep,files"` with a `files` array). What `ATTN` is wired to on the host side determines what "sleep" means, so ALWAYS ask the user which Notecarrier they use first (or, for other hardware, how `ATTN` is wired to the host), then pick the matching row:

| Mechanism | Wire `ATTN` to | While asleep | Use with |
| --------- | -------------- | ------------ | -------- |
| [Power gating](#power-gating-notecarrier-f) | The host's own enable pin (`EN` on a Feather) | The host and anything on its power rail are fully off. RAM is lost and the host cold-boots on wake. | Notecarrier F (via the `FEATHER_EN` switch), or any host with its own enable pin on its own power rail. |
| [Deep sleep with ATTN wake](#deep-sleep-with-attn-wake-notecarrier-cx) | An interrupt-capable GPIO on the host | The host enters its deepest interrupt-capable low-power mode (STOP2 on STM32, a few µA), keeps its RAM, and resumes in place on the `ATTN` rising edge. | Notecarrier CX, or any host that shares a power rail with the Notecard. |

NEVER connect `ATTN` to `EN` on a Notecarrier CX. There, `EN` enables the 3.3V `VIO` rail shared by the onboard STM32 host and the Notecard's I/O, so pulling it low drops the rail, `ATTN` is left undriven, the rail comes back, and the cycle repeats every few seconds. Use the deep-sleep pattern on the CX.

If the user only needs a fixed interval, the host's own RTC can wake it without the Notecard. Prefer `card.attn` when the Notecard should decide when the host wakes: its clock is network-synced, the interval can be tuned from Notehub with an environment variable, and the same wiring supports event-driven wakes.

ALWAYS:

- on battery power, use the voltage-variable `voutbound` and `vinbound` in the `hub.set` request (see the `connectivity` document), so syncs slow down as the battery drains. Where they are not supported (Notecard for LoRa), set both fixed `outbound` and `inbound` instead; they default to `0`, which disables automatic syncing in that direction.
- remove the `usbSerial` definition (and therefore `setDebugOutputStream()`) for production, as the debug serial output costs power.

For a battery-powered device, a typical low-power configuration uses `periodic` mode with voltage-variable intervals, and tells the Notecard the battery type with `card.voltage` so it can classify the voltage as `usb`, `high`, `normal`, `low`, or `dead`. Both examples below use this `configureNotecard()` function, which returns whether the Notecard confirmed the configuration:

<!-- sample: arduino/power_gating configure.ino -->
<!-- sample: arduino/deep_sleep configure.ino -->
```cpp
// Send the Notecard configuration, and return whether the Notecard confirmed it.
static bool configureNotecard()
{
    J *req = notecard.newRequest("hub.set");
    if (req == NULL)
    {
        return false;
    }
    if (myProductID[0])
    {
        JAddStringToObject(req, "product", myProductID);
    }
    JAddStringToObject(req, "mode", "periodic");
    JAddStringToObject(req, "voutbound", "usb:10;high:60;normal:120;low:360;dead:0");
    JAddStringToObject(req, "vinbound", "usb:10;high:1440;normal:1440;low:1440;dead:0");
    if (!notecard.sendRequest(req))
    {
        return false;
    }

    req = notecard.newRequest("card.voltage");
    if (req == NULL)
    {
        return false;
    }
    JAddStringToObject(req, "mode", "lipo"); // see api_docs for other battery types
    return notecard.sendRequest(req);
}
```

ALWAYS check the result. The first request after boot resets the Notecard interface, and if that reset fails, `sendRequest()` returns `false` with an `{io}` error without retrying. A sketch that skips configuration after a failed send runs unconfigured on every later wake.

## Power Gating (Notecarrier F)

The `NotePayloadSaveAndSleep()` pattern below uses `card.attn` `sleep` mode to cut power to the host. The Notecarrier F connects `ATTN` to the Feather MCU's `EN` pin, but ONLY when the switch on the back of the Notecarrier F (`FEATHER_EN`) is set to the `N_ATTN` position. ALWAYS tell the user to check this switch. If it is in the other position, the host never loses power, `NotePayloadSaveAndSleep()` returns, and the sketch falls through to the `delay()` at the end of `loop()`. The debug output then shows `[ERROR] DIDN'T SLEEP` after each `card.attn` request.

Cutting power loses the host's RAM, so the example saves state to the Notecard before sleeping and restores it on wake. Because the host cold-boots on every wake, `setup()` runs every time.

During development, the host cannot be flashed while `ATTN` is holding it off. Tell the user to set the `FEATHER_EN` switch to `ON` while flashing, then back to `N_ATTN` (or, with manual wiring, disconnect `ATTN` from `EN`).

If the host must keep its state in RAM instead, use the [deep sleep](#deep-sleep-with-attn-wake-notecarrier-cx) pattern, or the host's own low-power modes. On the Cygnet, call `Serial.end()` on USB serial before entering a low-power mode, or the device will hang.

<!-- sample: arduino/power_gating power_gating.ino -->
```cpp
// This tutorial requires a Notecarrier-F (or equivalently-wired carrier board)
// designed enable the Notecard's ATTN pin to control a host MCU's power supply.
// On the Notecarrier F, set the FEATHER_EN switch on the back to N_ATTN.

#include <Notecard.h>

// This is the unique Product Identifier for your device
#ifndef PRODUCT_UID
#define PRODUCT_UID "" // "com.my-company.my-name:my-project"
#pragma message "PRODUCT_UID is not defined in this example. Please ensure your Notecard has a product identifier set before running this example or define it in code here. More details at https://dev.blues.io/notehub/notehub-walkthrough/#finding-a-productuid"
#endif

// Parameters for this example
#define myProductID PRODUCT_UID
#define hostSleepSeconds 60

// Note that both of these definitions are optional; just prefix either line
// with `//` to remove it.
//
// - Remove `txRxPinsSerial` if you wired your Notecard using I2C SDA/SCL pins,
//   instead of serial RX/TX (I2C is the default on most Notecarrier boards).
// - Remove `usbSerial` if you don't want the Notecard library to output debug
//   information.

// #define txRxPinsSerial Serial1
#define usbSerial Serial

// Notecard I2C port definitions
Notecard notecard;

// When the Notecard puts the host MCU to sleep, it enables the host to save
// 'state' inside the Notecard while it's asleep, and to retrieve this state
// when it awakens.  These are several 'segments' of state that may individually
// be saved.
struct
{
    int cycles;
    bool configured; // true once configureNotecard() succeeds
} globalState;
const char globalSegmentID[] = "GLOB";

struct
{
    int measurements;
} tempSensorState;
const char tempSensorSegmentID[] = "TEMP";

struct
{
    int measurements;
} voltSensorState;
const char voltSensorSegmentID[] = "VOLT";

// ... configureNotecard(), as shown at the top of this document ...

// Runs on every wake, because the host cold-boots each time
void setup()
{
    // Set up for debug output (if available).
#ifdef usbSerial
    // If you open Arduino's serial terminal window, you'll be able to watch
    // JSON objects being transferred to and from the Notecard for each request.
    usbSerial.begin(115200);
    const size_t usb_timeout_ms = 3000;
    for (const size_t start_ms = millis(); !usbSerial && (millis() - start_ms) < usb_timeout_ms;)
        ;

    // For low-memory platforms, don't turn on internal Notecard logs.
#ifndef NOTE_C_LOW_MEM
    notecard.setDebugOutputStream(usbSerial);
#else
#pragma message("INFO: Notecard debug logs disabled. (non-fatal)")
#endif // !NOTE_C_LOW_MEM
#endif // usbSerial


    // Initialize the physical I2C I/O channel to the Notecard
    notecard.begin();

    // Determine whether or not this is a 'clean boot', or if we're
    // restarting after having been put to sleep by the Notecard.
    NotePayloadDesc payload;
    bool retrieved = NotePayloadRetrieveAfterSleep(&payload);

    // If the payload was successfully retrieved, attempt to restore state from
    // the payload
    if (retrieved)
    {
        // Restore the various state data structures
        retrieved &= NotePayloadGetSegment(&payload, globalSegmentID, &globalState, sizeof(globalState));
        retrieved &= NotePayloadGetSegment(&payload, tempSensorSegmentID, &tempSensorState, sizeof(tempSensorState));
        retrieved &= NotePayloadGetSegment(&payload, voltSensorSegmentID, &voltSensorState, sizeof(voltSensorState));

        // We're done with the payload, so we can free it
        NotePayloadFree(&payload);
    }

    // If this is our first time through, initialize the state
    if (!retrieved)
    {
        // Initialize operating state
        memset(&globalState, 0, sizeof(globalState));
        memset(&tempSensorState, 0, sizeof(tempSensorState));
        memset(&voltSensorState, 0, sizeof(voltSensorState));

        // Because many devs will be using oscilloscopes or joulescopes to
        // closely examine power consumption, it can be helpful during
        // development to provide a stable and repeatable power consumption
        // environment. In the Notecard's default configuration, the
        // accelerometer is 'on'.  As such, when debugging, devs may see tiny
        // little blips from time to time on the scope. These little blips are
        // caused by accelerometer interrupt processing, when developers
        // accidentally tap the notecard or carrier.  As such, to help during
        // development and measurement, this request disables the accelerometer.
        J *req = notecard.newRequest("card.motion.mode");
        JAddBoolToObject(req, "stop", true);
        notecard.sendRequest(req);
    }

    // Configure the Notecard until it confirms the configuration. The flag is
    // saved with the state, so a failed attempt is retried with a new request
    // on the next wake instead of being skipped.
    if (!globalState.configured)
    {
        globalState.configured = configureNotecard();
    }
}

void loop()
{
    // Bump the number of cycles
    if (++globalState.cycles > 25)
    {
#ifdef usbSerial
        usbSerial.println("[APP] Demo cycle complete. Program stopped. Press RESET to restart.");
#endif
        delay(10000); // 10 seconds
        return;
    }

    // Simulation of a device taking a measurement of a temperature sensor.
    // Because we don't have an actual external hardware sensor in this example,
    // we're just retrieving the internal surface temperature of the Notecard.
    double currentTemperature = 0.0;
    J *rsp = notecard.requestAndResponse(notecard.newRequest("card.temp"));
    bool haveTemperature = !notecard.responseError(rsp);
    if (haveTemperature)
    {
        currentTemperature = JGetNumber(rsp, "value");
        tempSensorState.measurements++;
    }
    notecard.deleteResponse(rsp);

    // Simulation of a device taking a measurement of a voltage sensor. Because
    // we don't have an actual external hardware sensor in this example, we're
    // just retrieving the battery voltage being supplied to the Notecard.
    double currentVoltage = 0.0;
    rsp = notecard.requestAndResponse(notecard.newRequest("card.voltage"));
    bool haveVoltage = !notecard.responseError(rsp);
    if (haveVoltage)
    {
        currentVoltage = JGetNumber(rsp, "value");
        voltSensorState.measurements++;
    }
    notecard.deleteResponse(rsp);

    // Add a note to the Notecard containing the sensor readings
    J *req = notecard.newRequest("note.add");
    if (req != NULL)
    {
        JAddStringToObject(req, "file", "example.qo");
        J *body = JAddObjectToObject(req, "body");
        if (body != NULL)
        {
            JAddNumberToObject(body, "cycles", globalState.cycles);
            // Leave a failed reading out of the Note rather than sending 0.
            if (haveTemperature)
            {
                JAddNumberToObject(body, "temperature", currentTemperature);
            }
            JAddNumberToObject(body, "temperature_measurements", tempSensorState.measurements);
            if (haveVoltage)
            {
                JAddNumberToObject(body, "voltage", currentVoltage);
            }
            JAddNumberToObject(body, "voltage_measurements", voltSensorState.measurements);
        }
        notecard.sendRequest(req);
    }

    // Put ourselves back to sleep for a fixed period of time
    NotePayloadDesc payload = {0, 0, 0};
    NotePayloadAddSegment(&payload, globalSegmentID, &globalState, sizeof(globalState));
    NotePayloadAddSegment(&payload, voltSensorSegmentID, &voltSensorState, sizeof(voltSensorState));
    NotePayloadAddSegment(&payload, tempSensorSegmentID, &tempSensorState, sizeof(tempSensorState));
    NotePayloadSaveAndSleep(&payload, hostSleepSeconds, NULL);

    // We should never return here, because the Notecard put us to sleep. If we
    // do get here, it's because the Notecarrier was configured to supply power
    // to this host MCU without being switched by the ATTN pin (on a Notecarrier
    // F, the FEATHER_EN switch is not set to N_ATTN).
    delay(15000);
}
```

## Deep Sleep With ATTN Wake (Notecarrier CX)

On the Notecarrier CX, the STM32 host is onboard and shares a power rail with the Notecard, so the Notecard cannot power it off. Instead, the firmware puts the host into STOP2 deep sleep and wakes it on the `ATTN` rising edge. The host keeps its RAM and resumes in place, so the sketch has the familiar Arduino shape: `setup()` runs once, and `loop()` takes a reading, adds a Note, and sleeps. No `NotePayload` state saving is needed.

Requirements:

- **Wiring:** jumper the Notecarrier CX's `ATTN` pin to a free interrupt-capable GPIO on the same 16-pin header. This example uses `D5`; change `ATTN_PIN` if `D5` is in use.
- **Library:** install **STM32duino Low Power** and its dependency **STM32duino RTC** from the Arduino Library Manager. `LowPower.deepSleep()` enters STOP2, and `LowPower.attachInterruptWakeup()` registers the wake pin.
- **Build setting:** set **Tools > USB support (if available)** to **None** (`,usb=none` in the FQBN) unless the sketch uses USB serial. The USB device stack isn't needed, and on some setups its wakeup interrupt pulls the host out of STOP2 within a millisecond. If `deepSleep()` returns at once with USB enabled, this is why. If USB serial is needed during bring-up, call `Serial.end()` before `LowPower.deepSleep()` and `Serial.begin()` after it, or log over the STLINK instead (see the `debugging` document).
- **UART logging:** if logging over a UART, flush it and wait about 10 ms before sleeping. Entering STOP2 with a pending TX interrupt makes `deepSleep()` return immediately.
- **Timekeeping:** `millis()` stops counting in STOP2, so it measures awake time only. For wall-clock time, ask the Notecard (`card.time`).
- **Uploading:** the default upload method can't connect while the host is in STOP2. Use `upload_method=swdMethod`, which connects under reset (see step 5 of the Recommended Workflow in the `firmware_entrypoint` document).

<!-- sample: arduino/deep_sleep deep_sleep.ino -->
```cpp
#include <Notecard.h>
#include <STM32LowPower.h>

// This is the unique Product Identifier for your device, used by
// configureNotecard().
#ifndef PRODUCT_UID
#define PRODUCT_UID "" // "com.my-company.my-name:my-project"
#endif
#define myProductID PRODUCT_UID

// Host pin the Notecard's ATTN line is jumpered to.
#define ATTN_PIN D5
#define SLEEP_SECONDS 1800 // 30 minutes

Notecard notecard;

// Nothing to do in the ISR: waking up is the side effect.
static void onAttnRising() {}

// Ask the Notecard to hold ATTN low for `seconds`, then sleep until it rises.
static void sleepUntilAttn(uint32_t seconds)
{
    J *req = notecard.newRequest("card.attn");
    if (req == NULL)
    {
        return;
    }
    JAddStringToObject(req, "mode", "sleep");
    JAddNumberToObject(req, "seconds", seconds);
    if (!notecard.sendRequest(req))
    {
        return; // Try again on the next loop.
    }

    // Don't sleep until ATTN has gone LOW. If it never does, ATTN isn't
    // reaching the host, and the host would sleep with nothing to wake it.
    unsigned long start = millis();
    while (digitalRead(ATTN_PIN) == HIGH && (millis() - start) < 5000)
    {
        delay(10);
    }
    if (digitalRead(ATTN_PIN) == HIGH)
    {
        return; // Check the ATTN -> D5 jumper.
    }

    digitalWrite(LED_BUILTIN, LOW);

    // STOP2 until the ATTN rising edge. Execution resumes on the next line.
    LowPower.deepSleep();

    digitalWrite(LED_BUILTIN, HIGH);
}

void setup()
{
    // LED on whenever the host is awake: a visual signal during development.
    pinMode(LED_BUILTIN, OUTPUT);
    digitalWrite(LED_BUILTIN, HIGH);

    // ATTN is driven push-pull by the Notecard, so no pull resistor is needed
    // (and one would leak current against it).
    pinMode(ATTN_PIN, INPUT);

    notecard.begin();

    // Configure the Notecard (configureNotecard(), as shown at the top of this
    // document) until it confirms the configuration.
    while (!configureNotecard())
    {
        delay(1000);
    }

    // ... initialise sensors ...

    // Wake from STOP2 on the ATTN rising edge.
    LowPower.begin();
    LowPower.attachInterruptWakeup(ATTN_PIN, onAttnRising, RISING, DEEP_SLEEP_MODE);
}

void loop()
{
    // ... take a sensor reading and add a Note with note.add ...

    sleepUntilAttn(SLEEP_SECONDS);
}
```

Because the host stays alive, this version sends `card.attn` as a request and checks the result. In the power-gating version the host loses power right away and cannot receive a response.

Every `card.attn` wake condition (timeout, inbound Notes, motion, environment variable changes) works the same way here as with power gating: add the keyword to `mode` alongside `sleep`.

### Inbound Notes on a Sleeping Device

Don't combine deep sleep with the interrupt-driven inbound pattern in the `connectivity` document (`armAttn()`, `rearmAttn()`, `attnISR()`). Both use the one `ATTN` pin, and `LowPower.attachInterruptWakeup()` replaces the `attachInterrupt()` handler on that pin, so the inbound flag is never set. In a sketch that sleeps, the sleep loop is the only `ATTN` user. Add the inbound Notefile to the sleep request in `sleepUntilAttn()`, so a new inbound Note ends the sleep early:

```cpp
JAddStringToObject(req, "mode", "sleep,files");
const char *files[] = { INBOUND_QUEUE_NOTEFILE };
JAddItemToObject(req, "files", JCreateStringArray(files, 1));
JAddNumberToObject(req, "seconds", seconds);
```

Notes already waiting when the host goes to sleep don't wake it; only a new one does. So after every wake, whatever woke it, read the inbound Notefile with the `note.get` drain loop from the `connectivity` document, then sleep again. Each sleep request sets up the watch again, so there's nothing to re-arm.

## Further Reading

Use `docs_search` for "Putting a Host to Sleep Between Sensor Readings", which has full sketches for both patterns, and for "Feather MCU Low Power Management" for the host's own low-power modes.
