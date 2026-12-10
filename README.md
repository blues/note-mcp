# Blues Expert

Blues Expert is a Model Context Protocol (MCP) server that helps you build products with the [Blues Notecard](https://blues.com/products/notecard/).

When used with an LLM, Blues Expert provides best practices for firmware development, helps developers take advantage of Notecard capabilities, and supplies accurate information about Blues products to reduce hallucinations and errors.

Blues hosts the server at `https://mcp.blues.io/expert/mcp`. It's public and needs no authentication. Setup instructions for each client are on the [Blues Expert docs page](https://dev.blues.io/tools-and-sdks/generative-ai-tools/blues-expert-mcp/).

## Using it with Notehub MCP

Blues Expert covers the device side: Notecard firmware, Notecard API requests and the Blues documentation. [Notehub MCP](https://dev.blues.io/tools-and-sdks/generative-ai-tools/notehub-mcp/) (`https://mcp.notehub.io/mcp`) covers the cloud side: your Notehub projects, devices and events. Blues Expert works on its own, but with both installed, an agent can write firmware with Blues Expert, then use Notehub MCP to confirm the device's Notes reach Notehub.

The server instructions and each SDK's getting-started guide recommend this check once the firmware is sending Notes. When Notehub MCP isn't connected, they have the agent ask the user to check Notehub and suggest adding Notehub MCP.

## Tools

| Tool | What it does |
| --- | --- |
| `firmware_entrypoint` | Returns the getting-started guide for writing Notecard firmware with one SDK: Arduino, C, Zephyr, Python or CircuitPython. |
| `firmware_best_practices` | Returns firmware guidance on one topic for one SDK, such as power management, Note templates or connectivity. |
| `api_validate` | Checks a Notecard JSON request against the [Notecard API schema](https://github.com/blues/notecard-schema). |
| `api_docs` | Returns the Notecard API reference for one request, or lists every request. |
| `docs_search` | Searches the Blues documentation at dev.blues.io. |

Each tool's description, input schema and annotations are in `blues-expert/tools.go`; its handler is in `blues-expert/lib/`.

## Install

### Claude Code

```bash
claude mcp add --transport http blues-expert https://mcp.blues.io/expert/mcp
```

### Cursor

[![Install MCP Server](https://cursor.com/deeplink/mcp-install-dark.svg)](https://cursor.com/en/install-mcp?name=blues%20expert&config=eyJ1cmwiOiJodHRwczovL21jcC5ibHVlcy5pby9leHBlcnQvbWNwIn0%3D)

### Other clients

Most clients accept an `mcpServers` entry like this one:

```json
{
  "mcpServers": {
    "blues-expert": {
      "type": "http",
      "url": "https://mcp.blues.io/expert/mcp"
    }
  }
}
```

## Development

Requirements:

- Go (at least v1.27)
- Make
- Node.js (v22.23.4 or later), for the MCP Inspector
- [Docker](https://www.docker.com/products/docker-desktop/), only to build the container image

### Build and run

```bash
make build
./blues-expert/blues-expert
```

The server listens on port 8080, or on `$PORT` if it's set, and serves:

- `/expert/mcp`: the MCP endpoint (Streamable HTTP)
- `/expert/health`: a health check that returns `OK`

Options:

- `-log-level`: `trace`, `debug`, `info` (the default), `warn`, `error`, `fatal` or `panic`
- `-env <path>`: load environment variables from a `.env` file

To point a client at the local server, use `http://localhost:8080/expert/mcp`.

### Environment

`docs_search` calls the Blues documentation search API, which needs an API key in `BLUES_DOCS_API_KEY`. Without one, `docs_search` returns an error and the other tools still work.

If you expose a local server through a tunnel (e.g. ngrok), set `MCP_DISABLE_LOCALHOST_PROTECTION=1`; otherwise the MCP SDK rejects tunneled requests with a 403.

`api_validate` and `api_docs` download the Notecard API schema from the latest [notecard-schema](https://github.com/blues/notecard-schema) release and cache it in `/tmp/notecard-schema/`, refreshing it after 24 hours.

### Test

```bash
make test
```

The tests download the Notecard API schema, so they need network access the first time (it's cached for 24 hours).

To try the tools by hand, start the server, then run the MCP Inspector in another terminal. It connects to `http://localhost:8080/expert/mcp`, as set in `mcp.json`:

```bash
make inspect-blues-expert
```

### Firmware docs

`firmware_entrypoint` and `firmware_best_practices` serve the Markdown in `blues-expert/lib/docs/`, embedded at build time, so rebuild and restart the server after editing it.

- `docs/<sdk>/` holds each SDK's documents: `index.md` is the entrypoint, and every other file is a `document_type`.
- `docs/common/` holds Notecard-side guidance written against note-c's C API, shared by `c` and `zephyr`. `docs/python-common/` holds the note-python guidance shared by `python` and `circuitpython`. The mapping is `commonDocDirs` in `blues-expert/lib/handlers.go`. For these SDKs, `firmware_best_practices` returns the SDK's document followed by the shared one.
- Arduino doesn't use a shared folder, so much of its Notecard-side text (templates, connectivity, ATTN, sync) is duplicated between `docs/arduino/` and `docs/common/`. When you fix one copy, check the other.

### Checks on the firmware docs

Two checks keep the code in the firmware docs correct. Both use the latest releases of the Notecard API schema and the libraries, so they can also fail when one of those changes.

**Notecard requests.** `make test` checks every Notecard request in the docs against the Notecard API schema, the one `api_validate` uses: requests written as JSON, and requests built in C, Arduino or Python code (`blues-expert/lib/docs_requests_test.go`).

**Samples that build.** A code block with a sample marker on the line above it is built in CI:

````markdown
<!-- sample: zephyr/basic src/main.c -->
```c
#include <zephyr/kernel.h>
...
```
````

The marker says the block is the file `src/main.c` of the sample `zephyr/basic`. The blocks marked with the same sample name build together, and the part of the name before the slash is the toolchain: `arduino`, `c`, `zephyr`, `python` or `circuitpython`. A block that belongs to several samples has one marker line for each. The tools strip the markers, so a model never sees them.

To add a sample, mark its blocks; `tools/samples/build.sh` builds every sample of a toolchain it finds. Mark only complete files, since a fragment can't build on its own.

```bash
make samples TOOLCHAINS="c python circuitpython"   # or arduino, zephyr
```

The script's header lists what each toolchain needs installed. It extracts the samples to `build/samples/` and keeps fetched sources in `build/deps/`. The `arduino` samples build for the Swan and the Cygnet, `zephyr` for the Swan, and `c` compiles against the STM32L4 HAL headers without linking. The Python samples are checked for syntax and undefined names, not run.

`.github/workflows/samples.yml` runs these builds on pull requests that change the docs, and weekly, to catch a library release the docs no longer match.

### Container

```bash
docker build -f blues-expert/Dockerfile --build-arg VERSION=0.0.0-dev -t blues-expert .
docker run -d --name blues-expert -p 8080:8080 -e BLUES_DOCS_API_KEY=<key> blues-expert
```

`VERSION` sets the version the server reports; without it, the server reports the git commit it was built from.

## Release

Publishing a GitHub release deploys the server to `mcp.blues.io`: `.github/workflows/docker-ecr.yml` builds the container image, with the release tag as the version the server reports. A prerelease builds its image without deploying it.
