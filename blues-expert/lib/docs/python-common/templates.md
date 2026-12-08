# Note Templates

When building an application that is expected to operate over a long period of time, you'll want to ensure that bandwidth is preserved and monitored, wherever possible. The Notecard provides features that allow you to optimize the size of Notes at rest and in transit, as well as a set of usage monitoring APIs.

The examples send each request with the `request()` helper from `best_practices`, which returns `None` when the request failed.

## Working with Note Templates

By default, Notefiles are memory based and designed to hold no more than about 100 Notes each. Using the `note.template` request with any `.qo` or `.qos` Notefile, developers can provide the Notecard with a schema of sorts to apply to future Notes added to the Notefile. This template acts as a hint to the Notecard that allows it to internally store data as fixed-length records in flash rather than as flexible JSON objects, which tend to be much larger. This increases how much data the Notecard can stage between syncs and reduces the data sent to Notehub.

Note templates are REQUIRED for both inbound and outbound Notefiles when using Notecard for LoRa, or Starnote in NTN mode.

## Creating a Template

To create a template, use the `file` argument to specify the Notefile to which the template should be applied. Then, use the `body` argument to specify a template body, similar to the way you'd make a `note.add` request. That body must contain the name of each field expected in each `note.add` request, and a value that serves as the hint indicating the data type to the Notecard. Each field can be a boolean, integer, float, or string.

The `format` and `port` arguments of `note.template` are required for Notecard for LoRa and when working with Starnote: `format` must be `"compact"`, and `port` must be a unique integer in the range 1-100 (see [Creating Compact Templates](#creating-compact-templates)). Other Notecards ignore `port`. `port` is a `note.template` argument ONLY; never add it to `note.add`.

Create templates once at startup, in the Notecard module's `configure()` function, before adding Notes. `note.template` without a `body` CLEARS the template, so never build the `body` conditionally.

```python
req = {"req": "note.template"}
req["file"] = "readings.qo"
req["body"] = {
    "new_vals": True,     # boolean
    "temperature": 14.1,  # 4-byte float
    "humidity": 11,       # 1-byte signed integer
    "pump_state": "-",    # string
}
request(nCard, req)
```

The Notecard responds to `note.template` with a single `bytes` field, indicating the number of bytes that will be transmitted to Notehub, per note, before compression.

```json
{
  "bytes": 27
}
```

> Warning:
> A Notefile has only one active template at a time, and sending a `note.template` request with a different `body` replaces it. However, Notes already queued under the previous template stay in that format until they sync, and the Notecard stores them separately, each group with its own copy of the template. Changing a template frequently while Notes are waiting to sync can fill the Notecard's flash storage and use additional cellular data, which negates the advantage of templates.

To avoid these issues, use a separate Notefile for each distinct Note schema and change a template only when your data's shape changes. If your data varies from Note to Note, you can instead binary-encode it and send it via the `note.add` `payload` argument.

Sending a template that is identical to the one already set, for example from the host's startup code each time it boots or wakes, is safe. The Notecard detects that nothing changed and skips the update, so repeated identical requests do not wear flash or trigger a new template sync to Notehub.

## Understanding Template Data Types

The hints in each template Note body value come with a few expectations and requirements, as well as options for advanced usage.

- **Boolean** values must be specified in a template as `True`.
- **String** values must be specified as non-empty string values, e.g. `"-"`. Strings are variable length.
- **Integer** fields should use a specific value to indicate their type and length based on the following:
  - `11` - for a 1 byte signed integer (e.g. -128 to 127).
  - `12` - for a 2 byte signed integer (e.g. -32,768 to 32,767).
  - `13` - for a 3 byte signed integer (e.g. -8,388,608 to 8,388,607).
  - `14` - for a 4 byte signed integer (e.g. -2,147,483,648 to 2,147,483,647).
  - `18` - for a 8 byte signed integer (e.g. -9,223,372,036,854,775,808 to 9,223,372,036,854,775,807).
  - `21` - for a 1 byte unsigned integer (e.g. 0 to 255). Available as of v3.3.1.
  - `22` - for a 2 byte unsigned integer (e.g. 0 to 65535). Available as of v3.3.1.
  - `23` - for a 3 byte unsigned integer (e.g. 0 to 16777215). Available as of v3.3.1.
  - `24` - for a 4 byte unsigned integer (e.g. 0 to 4294967295). Available as of v3.3.1.
- **Float** fields should also use a specific value to indicate their type and length based on the following:
  - `12.1` - for an IEEE 754 2 byte float.
  - `14.1` - for an IEEE 754 4 byte float.
  - `18.1` - for an IEEE 754 8 byte float.

In Python, write integer hints without a decimal point (`11`, an `int`) and float hints with one (`14.1`, a `float`). The same applies to the values in each `note.add`: an integer field rejects a Python `float`, even a whole number such as `43.0`, so convert sensor readings for integer fields with `int()` or `round()`. A value outside an integer field's range is also rejected, for example `number out of range of 1-byte int {template-incompatible}`.

## Using Arrays in Templates

If you're working with more complex data structures, it's possible to use arrays of data types when creating a template. The same hints are used for the array's elements.

```python
req = {"req": "note.template"}
req["file"] = "readings.qo"
req["body"] = {
    "new_vals": True,
    "temperature": 14.1,
    "humidity": 11,
    "pump_state": "-",
    "array_vals": [True, 14.1, 11, "-"],
}
request(nCard, req)
```

Starting with Notecard Firmware v9.1.1, templated Notefiles support variable-length arrays. Define an array in your template using a single Integer or Float, and subsequent `note.add` requests can include any number of elements of that same type.

```python
req = {"req": "note.template"}
req["file"] = "readings.qo"
req["body"] = {
    "new_vals": True,
    "temperature": 14.1,
    "humidity": 11,
    "pump_state": "-",
    "array_vals": [14.1],  # any number of 4-byte floats
}
request(nCard, req)
```

## Using Nested Objects in Templates

A template body can contain nested objects, as long as every value inside them uses one of the [supported data types](#understanding-template-data-types). For example, this template groups related readings into a `sensor` object:

```python
req = {"req": "note.template"}
req["file"] = "readings.qo"
req["body"] = {
    "pump_state": "-",
    "sensor": {"temperature": 14.1, "humidity": 14.1},
}
request(nCard, req)
```

## Use of omitempty in Templates

When using templated Notefiles it's important to know that the Notecard and Notehub enforce the usage of the `omitempty` instruction when serializing JSON objects. `omitempty` indicates that a field should be eliminated from the serialized output of a JSON object if that field has an empty value - meaning a null, false, 0, or empty string ("").

> Note: You can bypass usage of `omitempty` in `note.add` requests that use templated Notefiles by using the `"full": True` argument.

This directly impacts templated Notefiles, especially in the `body` field as they appear in Notehub. For instance, while the following body would be present in Notehub when using a non-templated `note.add` request:

```json
"body": {
  "alert": true,
  "warning": false,
  "temp": 23.4,
  "count": 0,
  "status": "ok",
  "prevstatus": ""
}
```

...that same body will look like this in Notehub if using a templated Notefile:

```json
"body": {
  "alert": true,
  "temp": 23.4,
  "status": "ok"
}
```

## Verifying a Template

You can use the `verify` argument to return the current template for a Notefile.

```python
rsp = request(nCard, {"req": "note.template", "file": "readings.qo", "verify": True})
if rsp is not None and rsp.get("template"):
    print("Template:", rsp["body"])
```

If the file provided has an active template, it will be returned in a response body.

```json
{
  "body": {
    "new_vals": true,
    "temperature": 14.1,
    "humidity": 11,
    "pump_state": "-"
  },
  "template": true
}
```

## Creating Compact Templates

By default all Note templates automatically include metadata, including a timestamp for when the Note was created, various fields about a device's location, as well as a timestamp for when the device's location was determined.

By providing the `note.template` request a `"format"` of `"compact"`, you can tell the Notecard to omit this additional metadata to save on storage and bandwidth. The use of `"format": "compact"` (along with `port`) is required for Notecard for LoRa and a Notecard paired with Starnote.

```python
req = {"req": "note.template"}
req["file"] = "readings.qo"
req["port"] = 10
req["format"] = "compact"
req["body"] = {"temperature": 14.1}
request(nCard, req)
```

When using "compact" templates, you may include the following keywords in your template to restore selected fields to their original position in the Note (e.g. `best_lat`) that would otherwise be omitted:

- `_lat`: The device's latitude. For a value provide either `12.1` (2-byte float), `14.1` (4-byte float), or `18.1` (8-byte float) depending on your desired precision.
- `_lon`: The device's longitude. For a value provide either `12.1` (2-byte float), `14.1` (4-byte float), or `18.1` (8-byte float) depending on your desired precision.
- `_ltime`: A timestamp for when the device's location was determined. For a value provide `14` (4-byte integer).
- `_time`: A timestamp for when the Note was created. For a value provide `14` (4-byte integer).

Do NOT supply values for `_lat`, `_lon`, `_ltime`, or `_time` in `note.add` requests. The Notecard populates these fields automatically when the Note is added, using the current time and its last known GPS location. If GPS is disabled (`card.location.mode` is `"off"`), `_lat`, `_lon`, and `_ltime` are left empty.

For example the following template includes all additional fields.

```python
req = {"req": "note.template"}
req["file"] = "readings.qo"
req["port"] = 10
req["format"] = "compact"
req["body"] = {
    "temperature": 14.1,
    "_lat": 14.1,
    "_lon": 14.1,
    "_ltime": 14,
    "_time": 14,
}
request(nCard, req)
```

> Warning:
> When using the string data type in a compact template, each string value in a Note is limited to a maximum of 255 characters. Notecard will return the following error if a string > 255 characters is used:

```json
{
 "err": "error adding note: compact mode only supports strings up to 255 bytes {template-incompatible}"
}
```

## Using Templates with a Payload

The most efficient way to send base64-encoded binary data with Notecard is to use the `payload` argument in a `note.add` request. When using templates, you can arbitrarily add a `payload` to any `note.add` request, with or without `body` fields. Nothing needs to be declared in the template to use a payload; payloads are stored and sent as variable-length binary.

You can also define a payload-only template by sending `note.template` with an empty `body` (`{}`) and no `payload` argument. Subsequent `note.add` requests to the Notefile can then include a `payload` without any `body` fields:

```python
request(nCard, {"req": "note.template", "file": "readings.qo", "body": {}})
```

Templates also give you more room for payloads. Without a template, a Note's `payload` can't exceed 256 bytes, but templated outbound Notefiles (`.qo` and `.qos`) don't have that cap. In practice, keep each `note.add` request under about 8 KB (remember that the payload is Base64-encoded in the request), and switch to `card.binary` for anything bigger (use `docs_search` for "sending and receiving large binary objects").

Note, though, that Notehub discards large payloads after routing them. Once an event has been routed successfully, Notehub removes any payload over 256 bytes from its stored copy of the event. If the user needs that data later, make sure their route saves it.

Encode a payload with `binascii`, which CPython, CircuitPython, and MicroPython all provide:

```python
import binascii

payload = binascii.b2a_base64(data).decode().strip()  # data is a bytes object
```

One useful pattern is to pack several binary segments into a single `payload` and use a [variable-length array](#using-arrays-in-templates) in the template to carry the length of each segment. Declare the array with a 1-byte unsigned integer hint:

```python
request(nCard, {"req": "note.template", "file": "readings.qo", "body": {"payloadBytes": [21]}})
```

Then pack the segments into the `payload` and list their lengths in the `body`. For example, a 3-byte segment, a 7-byte segment, and a 4-byte segment packed into 14 bytes:

```python
segments = [b"abc", b"1234567", b"ABCD"]
req = {"req": "note.add"}
req["file"] = "readings.qo"
req["payload"] = binascii.b2a_base64(b"".join(segments)).decode().strip()
req["body"] = {"payloadBytes": [len(s) for s in segments]}
request(nCard, req)
```

The cloud service decodes the payload and slices it using the lengths in `payloadBytes`, recovering `abc`, `1234567`, and `ABCD`. Although the payload is represented as base64 in JSON, Notecard sends it over the air as binary, further compressed with Google's Snappy algorithm.

> Warning:
> When using a `payload` with compact templates in NTN mode (e.g. with Starnote for Skylo), the maximum packet size is 256 bytes.

## Adding Notes to a Template Notefile

After a template is created, use `note.add` requests to create Notes that conform to the template. `note.add` takes the same `file` and the actual values; it has no `port` argument.

```python
req = {"req": "note.add"}
req["file"] = "readings.qo"
req["body"] = {
    "new_vals": True,
    "temperature": 22.22,
    "humidity": 43,
    "pump_state": "off",
}
request(nCard, req)
```

When adding Notes to a Notefile with an active template, the Notecard confirms the template was applied, and `total` gives the number of Notes in the Notefile waiting to sync:

```json
{ "template": true, "total": 1 }
```

Notefiles with an active template validate each Note upon a `note.add` request. If any value in the Note body does not adhere to the template, an error is returned, and `request()` prints it and returns `None`. For instance, the following Note includes a float for the humidity, which was specified in the template as an integer:

```python
req = {"req": "note.add"}
req["file"] = "readings.qo"
req["body"] = {
    "new_vals": True,
    "temperature": 22.22,
    "humidity": 43.0,  # mistakenly a float instead of an integer: use int(humidity)
    "pump_state": "off",
}
request(nCard, req)
```

```json
{
 "err": "error adding note: integer expected because of template {template-incompatible}"
}
```

## Modifying a Template

If the needs of your application evolve, you can modify a template with another `note.template` request to the same Notefile. A new template can be set at any time and is non-destructive, meaning it has no impact on existing Notes in the Notefile. Keep in mind the warning in [Creating a Template](#creating-a-template): do this only when the data's shape changes, not per Note.

For instance, you may need to modify the template field data types and/or add/remove fields:

```python
req = {"req": "note.template"}
req["file"] = "readings.qo"
req["body"] = {
    "new_vals": True,
    "temperature": 14.1,
    "humidity": 11,
    "pump_state": "-",
    "pressure": 12.1,  # new field
}
request(nCard, req)
```

These template changes will be applied only to new Notes in the Notefile. Existing Notes remain unchanged.

## Clearing a Template

To clear a template from a Notefile, simply call `note.template` with the Notefile name and omit the `body` and `payload` arguments. After clearing the template, all Notes written to the Notefile are stored as arbitrary JSON structures. This request, if successful, will return an empty JSON body (`{}`).

```python
request(nCard, {"req": "note.template", "file": "readings.qo"})
```
