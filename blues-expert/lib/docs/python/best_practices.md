# Python (CPython) Notecard Best Practices

The shared section below covers sending requests and checking their replies, and the complete Notecard module, `notecard_app.py`. This section covers the main program on Linux, macOS, and Windows: opening the Notecard on each kind of connection, and the main loop.

## Project Structure

- `notecard_app.py` — every Notecard request (see the shared section below).
- `main.py` — opens the Notecard, configures it, and runs the main loop.
- `requirements.txt` — `note-python`, `python-periphery`, and `pyserial`, pinned with `pip freeze` (see `firmware_entrypoint`).
- `README.md` — the project, the hardware and wiring, and how to install and run it.

## Example Application

This `main.py` opens the Notecard on I2C bus 1 (a Notecarrier Pi, or other I2C wiring), configures it, then queues a reading every minute. It uses `notecard_app.py` from the shared section below.

<!-- sample: python/basic main.py -->
```python
"""Doc example: main program with the Notecard on I2C (Raspberry Pi)."""
import time

from periphery import I2C
import notecard

import notecard_app

SAMPLE_INTERVAL_SECONDS = 60


def open_notecard():
    """Open the Notecard on I2C bus 1, retrying until it responds."""
    while True:
        bus = I2C("/dev/i2c-1")
        try:
            return notecard.OpenI2C(bus, 0, 0, debug=True)
        except Exception as e:
            bus.close()
            print("Notecard not responding, retrying:", e)
            time.sleep(5)


def main():
    nCard = open_notecard()
    while not notecard_app.configure(nCard):
        print("Notecard not configured, retrying")
        time.sleep(1)

    while True:
        temp = notecard_app.read_temperature(nCard)
        voltage = notecard_app.read_voltage(nCard)
        if not notecard_app.add_reading(nCard, temp, voltage):
            print("Reading not queued")
        time.sleep(SAMPLE_INTERVAL_SECONDS)


if __name__ == "__main__":
    main()
```

`OpenI2C(bus, 0, 0)` uses the Notecard's default I2C address (`0x17`) and transfer size. `debug=True` prints every request and reply (see `debugging`). Retry opening the Notecard: if it doesn't answer, `OpenI2C()` raises after about 10 seconds.

After the Notecard restarts (for example after a firmware update or power loss), note-python's retries recover the connection on their own: the next request succeeds, after a delay. The main loop doesn't need to do anything.

## Serial on a Notecarrier Pi

With the Notecarrier Pi's `SERIAL TXRX` switch `ON` and the UART enabled (see `firmware_entrypoint`), open the Notecard at 115200 baud. On a Raspberry Pi 5 the port is `/dev/ttyAMA0`; on earlier models, `/dev/serial0`. Replace `open_notecard()` in the example with:

```python
import serial


def open_notecard():
    """Open the Notecard on the Pi's UART, retrying until it responds."""
    while True:
        port = serial.Serial("/dev/ttyAMA0", 115200)  # the Notecard's AUX port
        try:
            return notecard.OpenSerial(port, debug=True)
        except Exception as e:
            port.close()
            print("Notecard not responding, retrying:", e)
            time.sleep(5)
```

Over serial, the first request after a Notecard restart can take about 30 seconds: note-python waits out its timeout for the request the Notecard missed while restarting, then retries.

## USB

A Notecard connected over USB is a serial port at any baud rate. Unlike I2C and a Pi's UART, a USB port disappears when the cable is unplugged or the Notecard loses power, and the open port stays broken even after the Notecard comes back: every request fails until the program opens the port again. Reopen it when a reading fails:

<!-- sample: python/usb main.py -->
```python
"""Doc example: main loop with the Notecard on USB (Mac, PC, or Pi)."""
import time

import serial
import notecard

import notecard_app

NOTECARD_PORT = "/dev/ttyACM0"  # macOS: "/dev/cu.usbmodemNOTE1", Windows: "COM4"
SAMPLE_INTERVAL_SECONDS = 60


def open_notecard():
    """Open the Notecard's USB port, retrying until the Notecard responds."""
    while True:
        try:
            port = serial.Serial(NOTECARD_PORT, 9600)
        except serial.SerialException as e:
            print("Notecard port not available, retrying:", e)
            time.sleep(5)
            continue
        try:
            return notecard.OpenSerial(port, debug=True)
        except Exception as e:
            port.close()
            print("Notecard not responding, retrying:", e)
            time.sleep(5)


def main():
    nCard = open_notecard()
    while not notecard_app.configure(nCard):
        print("Notecard not configured, retrying")
        time.sleep(1)

    while True:
        temp = notecard_app.read_temperature(nCard)
        voltage = notecard_app.read_voltage(nCard)
        if not notecard_app.add_reading(nCard, temp, voltage):
            # If the USB cable was unplugged, the port stays broken even
            # after it's plugged back in, so open it again.
            print("Reading not queued; reopening the Notecard")
            nCard.uart.close()
            nCard = open_notecard()
        time.sleep(SAMPLE_INTERVAL_SECONDS)


if __name__ == "__main__":
    main()
```

The Notecard keeps its configuration and templates across a power loss, so the program doesn't need to configure it again after reopening.

## Sharing the I2C Bus

Sensors on the same I2C bus as the Notecard need no coordination with it. On Linux, the kernel carries out each I2C transfer as one operation, and each device has its own address, so a sensor driver can use the bus from another thread, or another program, while Notecard requests are in progress.

The Notecard object is different: use it from one thread only, or guard every call with a `threading.Lock`. note-python doesn't lock the I2C bus on Linux, so two threads sending requests at once would interleave their transfers to the Notecard.

## General Practices

- Keep `debug=True` while developing. For production, remove it; `request()` still prints every failure (see `debugging`).
- Check every request's result through `request()`, and keep the program running through failures: log them, and retry on the next pass.
- Don't block waiting for Notehub. The Notecard queues Notes and syncs them on its own schedule.
