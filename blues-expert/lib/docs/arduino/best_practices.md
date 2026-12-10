# Arduino Note Best Practices

When creating a new Arduino project, there are a few best practices to follow to ensure that the project is easy to maintain and extend.

## Project Structure

- The project or sketch should be in a directory of the same name as the project, e.g. 'app/app.ino' (this is required for the Arduino CLI to work correctly)
- Create a 'README.md' in the same directory as the sketch, e.g. 'app/README.md'. This should contain a description of the project, along with instruction for how to connect any sensors to the Notecard.
- Do not assume a host board or Notecarrier. Ask the user (see the requirements in the `firmware_entrypoint` document). Where sensors are concerned, always default to using the I2C interface, if possible.

## Requirements

- Always use templates for notes.

## Suggestions

- Do not introduce power management features until the user has confirmed that the sketch is working. Offer this as a follow up change.
- Start with USB Serial debugging to demonstrate that the sketch is working. After the user has confirmed that the sketch is working, this can be switched off.
- If the user asks for their data to be uploaded at a specific interval, set the `mode` to `periodic` in the `hub.set` request, `outbound` to their desired upload interval, AND `inbound` to how often the device should check for data from Notehub. On battery-powered devices, use the voltage-variable `voutbound`/`vinbound` instead, so syncs slow down as the battery drains. `outbound` and `inbound` default to `0`, which disables automatic syncing in that direction, so a `periodic` device with no `inbound` never picks up commands or environment variable changes on its own. See the `connectivity` document.

## Example Basic Project

Use this example to get started with building an Arduino project that uses the Notecard.

You will need to know the following before starting:

- REQUIRED: The Product Unique Identifier for your application. This is a unique identifier for your application that is used to identify your Notehub project in the Notecard.
- REQUIRED (if not using I2C): The Notecard's serial port. This is the serial port that the Notecard is connected to.
- OPTIONAL: The Notecard's debug port. This is the serial port that the Arduino Debug Monitor is connected to.
- REQUIRED (if not using serial): The Notecard's I2C pins. This is the I2C pins that the Notecard is connected to.

<!-- sample: arduino/basic basic.ino -->
```cpp
// This example does the same function as the "basic" example, but demonstrates
// how easy it is to use the Notecard libraries to construct JSON commands and
// also to extract responses.
//
// Using the Notecard library, you can also easily set up your Arduino
// environment to "watch" JSON request and response traffic going to/from the
// Notecard on your Arduino debug port.
//
// Note that by using the Notecard library, it is also quite easy to connect the
// Notecard to a Microcontroller's I2C ports (SDA and SCL) rather than using
// Serial, in case there is no unused serial port available to use for the
// Notecard.

// Include the Arduino library for the Notecard
#include <Notecard.h>

// If the Notecard is connected to a serial port, define it here.  For example,
// if you are using the Adafruit Feather NRF52840 Express, the RX/TX pins (and
// thus the Notecard) are on Serial1. However, if you are using an M5Stack Basic
// Core IoT Development Kit, you would connect the R2 pin to the Notecard's TX
// pin, and the M5Stack's T2 pin to the Notecard's RX pin, and then would use
// Serial2.
//
// Also, you may define a debug output port where you can watch transaction as
// they are sent to and from the Notecard.  When using the Arduino IDE this is
// typically "Serial", but you can use any available port.
//
// Note that both of these definitions are optional; just prefix either line
// with `//` to remove it.
//
// - Remove `txRxPinsSerial` if you wired your Notecard using I2C SDA/SCL pins,
//   instead of serial RX/TX.
// - Remove `usbSerial` if you don't want the Notecard library to output debug
//   information.

// #define txRxPinsSerial Serial1
#define usbSerial Serial

// This is the Product Unique Identifier for your device.  This Product UID tells
// the Notecard what type of device has embedded the Notecard, and by extension
// which vendor or customer is in charge of "managing" it.  In order to set this
// value, you must first register with notehub.io and "claim" a unique product
// ID for your device. This may have already been completed by the User.
// It could be something as simple as as your email address
// in reverse, such as "com.gmail.smith.lisa:test-device" or
// "com.outlook.gates.bill.demo"

// This is the Product Unique Identifier for your device. Only define this if you have already claimed a product identifier in the Notecard.
#define myProductID PRODUCT_UID // "com.my-company.my-name:my-project"

// This is a check to ensure that there is a product identifier defined. If not, ask the user if they already have a product identifier of if they would like to create one.
#ifndef PRODUCT_UID
#define PRODUCT_UID ""
#pragma message "PRODUCT_UID is not defined in this example. Please ensure your Notecard has a product identifier set before running this example or define it in code here. More details at https://dev.blues.io/notehub/notehub-walkthrough/#finding-a-productuid"
#endif

Notecard notecard;

// Send hub.set, and return whether the Notecard confirmed it.
static bool configureNotecard()
{
    // "newRequest()" uses the bundled "J" json package to allocate a "req",
    // which is a JSON object for the request to which we will then add Request
    // arguments.  The function allocates a "req" request structure using
    // malloc() and initializes its "req" field with the type of request.
    J *req = notecard.newRequest("hub.set");
    if (req == NULL)
    {
        return false;
    }

    // This command (required) causes the data to be delivered to the Project
    // on notehub.io that has claimed this ProductUID (see above).
    if (myProductID[0])
    {
        JAddStringToObject(req, "product", myProductID);
    }

    // This command determines how often the Notecard connects to the service.
    // If "continuous", the Notecard immediately establishes a session with the
    // service at notehub.io, and keeps it active continuously. Due to the
    // power requirements of a continuous connection, a battery powered device
    // would instead only sample its sensors occasionally, and would only
    // upload to the service on a "periodic" basis, with "voutbound" and
    // "vinbound" intervals set (see the `connectivity` document).
    JAddStringToObject(req, "mode", "continuous");

    // In continuous mode, end the session and start a fresh one every 15
    // minutes (the minimum). Each session records useful metadata in Notehub,
    // such as signal strength, data usage, and location.
    JAddNumberToObject(req, "duration", 15);

    // Issue the request, telling the Notecard how and how often to access the
    // service.
    // This results in a JSON message to Notecard formatted like:
    //     {
    //       "req"      : "hub.set",
    //       "product"  : myProductID,
    //       "mode"     : "continuous",
    //       "duration" : 15
    //     }
    // `sendRequest()` always frees the request data structure, and returns
    // "true" if the Notecard confirmed the request or "false" on any failure.
    return notecard.sendRequest(req);
}

// One-time Arduino initialization
void setup()
{
    // Set up for debug output (if available/defined).
#ifdef usbSerial
    // If you open Arduino's serial terminal window, you'll be able to watch
    // JSON objects being transferred to and from the Notecard for each request.
    usbSerial.begin(115200);
    const size_t usb_timeout_ms = 3000;
    for (const size_t start_ms = millis(); !usbSerial && (millis() - start_ms) < usb_timeout_ms;)
        ;

    // Arduino's print()/println() do NOT support printf-style format specifiers.
    // Print each part separately (or use snprintf() into a buffer, then println()).
    usbSerial.print("Starting Arduino application for ");
    usbSerial.println(myProductID);

    // For low-memory platforms, don't turn on internal Notecard logs.
#ifndef NOTE_C_LOW_MEM
    notecard.setDebugOutputStream(usbSerial);
#else
#pragma message("INFO: Notecard debug logs disabled. (non-fatal)")
#endif // !NOTE_C_LOW_MEM
#endif // usbSerial

    // Initialize the physical I/O channel to the Notecard
#ifdef txRxPinsSerial
    notecard.begin(txRxPinsSerial, 9600);
#else
    notecard.begin();
#endif

    // Configure the Notecard before sampling anything. The first request after
    // boot can fail with an {io} error if the Notecard interface reset fails,
    // and sendRequest() does not retry that, so until the Notecard confirms
    // the configuration, try again with a new request.
    while (!configureNotecard())
    {
        delay(1000);
    }
}

// In the Arduino main loop which is called repeatedly, add outbound data every
// 15 seconds
void loop()
{

    // Count the simulated measurements that we send to the cloud, and stop the
    // demo before long.
    static unsigned eventCounter = 0;
    if (++eventCounter > 25)
    {
#ifdef usbSerial
        usbSerial.println("[APP] Demo cycle complete. Program stopped. Press RESET to restart.");
#endif
        delay(10000); // 10 seconds
        return;
    }

    // Rather than simulating a temperature reading, use a Notecard request to
    // read the temp from the Notecard's built-in temperature sensor. We use
    // `requestAndResponse()` to indicate that we would like to examine the
    // response of the transaction.  This method takes a JSON data structure,
    // "request" as input, then processes it and returns a JSON data structure,
    // "response", with the response. `responseError()` returns true if the
    // response is NULL (for example, because malloc() failed on the
    // microcontroller) or if the Notecard reported an "err" field, so check it
    // before reading any value, and leave a failed reading out of the Note
    // rather than sending 0. `deleteResponse()` is safe to call on NULL.
    double temperature = 0;
    J *rsp = notecard.requestAndResponse(notecard.newRequest("card.temp"));
    bool haveTemperature = !notecard.responseError(rsp);
    if (haveTemperature)
    {
        temperature = JGetNumber(rsp, "value");
    }
    notecard.deleteResponse(rsp);

    // Do the same to retrieve the voltage that is detected by the Notecard on
    // its `V+` pin.
    double voltage = 0;
    rsp = notecard.requestAndResponse(notecard.newRequest("card.voltage"));
    bool haveVoltage = !notecard.responseError(rsp);
    if (haveVoltage)
    {
        voltage = JGetNumber(rsp, "value");
    }
    notecard.deleteResponse(rsp);

    // Enqueue the measurement to the Notecard for transmission to the Notehub,
    // adding the "sync" flag for demonstration purposes to upload the data
    // instantaneously. If you are looking at this on notehub.io you will see
    // the data appearing 'live'.
    J *req = notecard.newRequest("note.add");
    if (req != NULL)
    {
        JAddBoolToObject(req, "sync", true);
        J *body = JAddObjectToObject(req, "body");
        if (body == NULL)
        {
            JDelete(req); // never sent, so free it here
        }
        else
        {
            if (haveTemperature)
            {
                JAddNumberToObject(body, "temp", temperature);
            }
            if (haveVoltage)
            {
                JAddNumberToObject(body, "voltage", voltage);
            }
            JAddNumberToObject(body, "count", eventCounter);

            // Read the response so a rejected Note (for example, a template
            // mismatch) is reported with the Notecard's reason.
            J *rsp = notecard.requestAndResponse(req);
            if (notecard.responseError(rsp))
            {
#ifdef usbSerial
                usbSerial.print("note.add failed: ");
                usbSerial.println(rsp ? JGetString(rsp, "err") : "no response");
#endif
            }
            notecard.deleteResponse(rsp);
        }
    }

    // Delay between samples
    delay(15 * 1000); // 15 seconds
}
```

This basic example demonstrates how to use the Notecard library to send and receive JSON commands and responses.
It does not make use of the Notecard's templated note feature, see below for more information.

## Use Templates

Use the `firmware_best_practices` tool with the `templates` document type to get the best practices for formatting Notes using templates for an Arduino project.

## Using the STLinkV3 Debugger

If you want to use serial via the STLinkV3 debugger's virtual COM port (for example on a Blues Swan or Cygnet), declare a serial interface on the VCP pins and initialise it in `setup()`:

```cpp
Uart serialDebug(PIN_VCP_RX, PIN_VCP_TX); // `HardwareSerial` on 2.x STM32 cores

void setup() {
    serialDebug.begin(115200);
    notecard.setDebugOutputStream(serialDebug);
    notecard.begin();
}
```

To send the example's debug output there, declare `serialDebug` as above and change `#define usbSerial Serial` to `#define usbSerial serialDebug`.

On a Notecarrier CX, `Serial` is the host's own USB port, which reaches the CX's USB-C connector only while the USB-C switch is set to `HST`. With the switch at `NC` (Notecard), output sent to `Serial` never appears. Then use an STLINK (such as an STLINK-V3MINI) connected to the CX's debug connector, and send output to its virtual COM port as shown here.

See the `debugging` document for more detail.

## Checking Notecard Responses

The Notecard always returns a response to a `req`-style request. Firmware MUST check that response before trusting any value read from it. In `note-arduino` the pattern is:

```cpp
J *rsp = notecard.requestAndResponse(notecard.newRequest("card.temp"));
if (notecard.responseError(rsp)) {
    // The request failed, or the Notecard reported an "err" field.
    usbSerial.println("card.temp request failed");
} else {
    double temperature = JGetNumber(rsp, "value");
    // ... use the value ...
}
notecard.deleteResponse(rsp); // ALWAYS free the response, even on error.
```

ALWAYS:

- check `notecard.responseError(rsp)` before reading fields from a response. It returns `true` if the transaction failed (including a `NULL` response) OR the Notecard returned an `err` field.
- call `notecard.deleteResponse(rsp)` for every response obtained via `requestAndResponse()`, on both the success and error paths. Skipping this leaks memory on the host.
- guard against `NULL` before dereferencing any `J *` returned by `newRequest()`, `requestAndResponse()`, or `JAddObjectToObject()`. `note-arduino` allocates with `malloc()`, which can fail on low-memory hosts.

`sendRequest()` and `requestAndResponse()` already retry a request that fails with an I/O error a few times, so the plain calls are the right default. There is one exception at startup: the first transaction after boot resets the Notecard interface, and if that reset fails, the call returns an `{io}` error at once without retrying. So ALWAYS check the return value of `sendRequest()` (or `responseError()`) for startup configuration the application cannot run without, such as `hub.set`, and retry it with a new request (the failed call already freed the old one), as the example's `configureNotecard()` loop does. `sendRequestWithRetry(req, timeoutSeconds)` and `requestAndResponseWithRetry(req, timeoutSeconds)` are an alternative for requests that must succeed: they keep retrying until the request gets through or the timeout lapses, and delete the request object for you.

Use the `firmware_best_practices` tool with the `debugging` document type for guidance on capturing the request/response traffic when a response check fails.

## General Embedded Firmware Best Practices

These practices apply to any Arduino/embedded firmware, not just the Notecard integration. Apply them alongside the Notecard-specific guidance above.

NEVER:

- block the `loop()` with long `delay()` calls in production firmware. `delay()` stalls the entire host and prevents it from servicing other work. Use non-blocking timing based on `millis()` instead (see below). Short `delay()` calls are acceptable in the initial "make it work" pass and in examples, but flag them for removal during optimisation.
- perform work inside an interrupt service routine (ISR) beyond setting a `volatile` flag or reading a register. Do the real work back in `loop()`.
- rely on dynamic allocation (`new`/`malloc`) in hot paths on memory-constrained hosts; repeated allocation/free cycles fragment the heap. Prefer statically-sized buffers.

ALWAYS:

- use non-blocking timing for periodic work so the host stays responsive:

```cpp
static uint32_t lastSampleMs = 0;
const uint32_t sampleIntervalMs = 15000;

void loop() {
    uint32_t now = millis();
    if (now - lastSampleMs >= sampleIntervalMs) {
        lastSampleMs = now;
        // take a reading, add a Note, etc.
    }
    // other non-blocking work can run here
}
```

  Note that `millis()` overflows (wraps to 0) after ~49 days. The subtraction form above (`now - lastSampleMs`) is overflow-safe; comparing absolute timestamps (`now >= lastSampleMs + interval`) is NOT.

- mark any variable shared between an ISR and `loop()` as `volatile`, and read/clear it with interrupts briefly disabled if it is larger than a single word.
- give every blocking wait a timeout. Never spin on a sensor or peripheral "until ready" without a bound — a disconnected sensor will otherwise hang the device forever. The Notecard example uses a bounded wait for `Serial`:

```cpp
const size_t usb_timeout_ms = 3000;
for (const size_t start_ms = millis(); !usbSerial && (millis() - start_ms) < usb_timeout_ms;)
    ;
```

- initialise all variables, and prefer fixed-width integer types (`uint8_t`, `int32_t`, `uint32_t`) over `int`/`long` so behaviour is identical across host MCUs.
- name magic numbers with `const`/`#define` (intervals, thresholds, buffer sizes, I2C addresses) rather than scattering literals through the code.
- keep `setup()` and `loop()` thin: they should orchestrate calls into the project's library file, not contain sensor or Notecard logic directly (see the [Code Layout](#code-layout) guidance in the `index` document).

TRY TO:

- feed the hardware watchdog (if the host enables one) from the main loop, and let it reset the device if the loop ever stalls. Do not feed it from a timer/ISR, or a hung `loop()` will never be caught.
- fail safe: on a repeated, unrecoverable error prefer a controlled restart over silently spinning. The Notecard can also restart a stalled host — see the `connectivity` document.
- keep the state of the application in an explicit state machine (`enum State { ... }`) rather than deep nested conditionals once the sketch grows beyond a couple of tasks.
- avoid floating-point math on hosts without an FPU where an integer/fixed-point representation will do; it is slower and larger.

## Further Reading

- Use the `firmware_best_practices` tool with the `debugging` document type for logging, trace mode, and serial monitoring.
- Use the `firmware_best_practices` tool with the `connectivity` document type for tuning sync behaviour and receiving inbound data.
- Use the `firmware_best_practices` tool with the `power_management` document type once the sketch is confirmed working.
- Queries about `note-arduino` specifics should be made to the `docs_search` tool.
