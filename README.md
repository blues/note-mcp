# Blues Expert

Blues Expert is a Model Context Protocol (MCP) server that helps you build products with Notecard and Notehub.

When used with an LLM, Blues Expert provides best practices for firmware development, helps developers take advantage of Notecard capabilities, and supplies accurate information about Blues products to reduce hallucinations and errors.

## Build

Requirements:

- Go (at least v1.27)
- Make
- [Docker](https://www.docker.com/products/docker-desktop/)

```bash
make build
```

## Install

Add the following to your `mcp.json` file (e.g. for Claude Desktop, this is `claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "blues-expert": {
      "type": "http",
      "url": "http://localhost:8080/expert/mcp"
    }
  }
}
```

## Development

To run the MCP inspector, you'll need Node.js installed (at least v18).

```bash
make inspect-blues-expert
```

If you expose a local server through a tunnel (e.g. ngrok), set `MCP_DISABLE_LOCALHOST_PROTECTION=1`; otherwise the MCP SDK rejects tunneled requests with a 403.

### Firmware docs

`firmware_entrypoint` and `firmware_best_practices` serve the Markdown in `blues-expert/lib/docs/`, embedded at build time, so restart the server after editing it.

- `docs/<sdk>/` holds each SDK's documents: `index.md` is the entrypoint, and every other file is a `document_type`.
- `docs/common/` holds Notecard-side guidance written against note-c's C API. For SDKs listed in `commonDocSDKs` (`blues-expert/lib/handlers.go`), `firmware_best_practices` returns the SDK's document followed by the shared one.
- Arduino doesn't use `docs/common/`, so much of its Notecard-side text (templates, connectivity, ATTN, sync) is duplicated between `docs/arduino/` and `docs/common/`. When you fix one copy, check the other.
