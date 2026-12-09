package main

import (
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Every tool's name, title, description, input schema and annotations live
// here, so everything a client shows a model about the tools is in one file.
// The argument structs in lib/handlers.go carry only JSON field names.
//
// Don't rename a tool or change which inputs are required: installed clients
// and the docs depend on them. The SDK checks arguments against these schemas
// before a handler runs, so enum values are matched case-sensitively.

// readOnlyAnnotations returns the annotations shared by every tool here: each
// one only reads documentation or a schema, so repeated calls change nothing.
// openWorld is set explicitly because the spec defaults it to true.
func readOnlyAnnotations(title string, openWorld bool) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    true,
		DestructiveHint: new(false),
		IdempotentHint:  true,
		OpenWorldHint:   new(openWorld),
	}
}

// noAdditionalProperties is the JSON schema `false`: no other fields allowed.
func noAdditionalProperties() *jsonschema.Schema {
	return &jsonschema.Schema{Not: &jsonschema.Schema{}}
}

// Firmware Tools
func CreateFirmwareEntrypointTool() *mcp.Tool {
	const title = "Start a Notecard Firmware Project"
	return &mcp.Tool{
		Name:  "firmware_entrypoint",
		Title: title,
		Description: "Returns the getting-started guide for writing Notecard firmware with one SDK: the library to install, the requirements to gather from the user before writing code (such as the Notehub ProductUID and the host board), a recommended workflow, code layout, and the firmware_best_practices documents to read at each step. " +
			"ALWAYS use this tool when writing code, before using any other tools, as it contains critical information about Notecard implementation. " +
			"Call it once per project; afterwards use firmware_best_practices for a topic, api_docs for a request's fields, and api_validate for every request you write. " +
			"Not for questions that involve no firmware, such as Notecard specifications; use docs_search for those. " +
			`Example: {"sdk": "Arduino"}.`,
		InputSchema: &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"sdk": {
					Type:        "string",
					Description: "The SDK the firmware uses, capitalized as listed: Arduino (note-arduino, for Arduino-compatible boards), C (note-c, for other C and C++ hosts), Zephyr (note-zephyr), Python (note-python on Linux hosts such as a Raspberry Pi), or CircuitPython (note-python on CircuitPython and MicroPython boards).",
					Enum: []any{
						"Arduino",
						"C",
						"Zephyr",
						"Python",
						"CircuitPython",
					},
				},
			},
			Required: []string{"sdk"},
		},
		Annotations: readOnlyAnnotations(title, false),
	}
}

func CreateFirmwareBestPracticesTool() *mcp.Tool {
	const title = "Get Notecard Firmware Best Practices"
	return &mcp.Tool{
		Name:  "firmware_best_practices",
		Title: title,
		Description: "Returns detailed firmware guidance on one topic for one SDK, as Markdown with code examples: best_practices, templates (Note templates for compact data), debugging, connectivity (cellular, WiFi and sync behavior), power_management, or sensors (Arduino only). " +
			"Use it after firmware_entrypoint, when that guide's workflow calls for a topic or the firmware needs one, such as sleeping between readings or sending Notes over a metered connection. " +
			"Not for one request's fields (use api_docs) or general product questions (use docs_search). " +
			"An unknown document_type returns the types available for that SDK. " +
			`Example: {"sdk": "zephyr", "document_type": "power_management"}.`,
		InputSchema: &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"sdk": {
					Type:        "string",
					Description: "The SDK the firmware uses, in lower case: arduino, c, zephyr, python, or circuitpython.",
					Enum: []any{
						"arduino",
						"c",
						"zephyr",
						"python",
						"circuitpython",
					},
				},
				"document_type": {
					Type:        "string",
					Description: "The topic to retrieve: 'best_practices', 'templates', 'debugging', 'connectivity', or 'power_management' ('sensors' is Arduino only). Not every SDK has every type; the firmware_entrypoint document for the SDK lists the ones to use, and an unknown type returns the available list.",
				},
			},
			Required: []string{"sdk", "document_type"},
		},
		Annotations: readOnlyAnnotations(title, false),
	}
}

// Notecard API Tools
func CreateAPIValidateTool() *mcp.Tool {
	const title = "Validate a Notecard Request"
	return &mcp.Tool{
		Name:  "api_validate",
		Title: title,
		Description: "Checks one Notecard JSON request against the Notecard API schema and returns either a success message or the first error found: an unknown request name, an unknown field, a value outside the allowed set, or a value of the wrong type. " +
			"After generating any Notecard JSON request, always call this tool before returning code, and fix every error it reports, calling it again until the request passes. " +
			"For code that builds a request through an SDK (for example note-arduino's NoteNewRequest and JAddStringToObject), validate the JSON that code produces. " +
			"It checks a request's syntax only, not whether the request suits the user's product or Notecard. " +
			`Examples: {"request": "{\"req\":\"hub.set\",\"product\":\"com.your-company.your-name:your_product\",\"mode\":\"periodic\"}"} and {"request": "{\"cmd\":\"note.add\",\"file\":\"sensors.qo\",\"body\":{\"temp\":21.5}}"}.`,
		InputSchema: &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"request": {
					Type:        "string",
					Description: `One Notecard request as a JSON string, using "req" if the code expects a response or "cmd" if it doesn't (e.g., '{"req":"card.version"}', '{"req":"card.temp","minutes":60}'). Validate each request separately; a JSON array is rejected.`,
				},
			},
			Required:             []string{"request"},
			AdditionalProperties: noAdditionalProperties(),
		},
		Annotations: readOnlyAnnotations(title, false),
	}
}

func CreateAPIDocsTool() *mcp.Tool {
	const title = "Look Up Notecard API Requests"
	return &mcp.Tool{
		Name:  "api_docs",
		Title: title,
		Description: "Returns the Notecard API reference for one request as JSON: its description, each field's type, allowed values and meaning, the Notecard SKUs that support it, and sample requests. " +
			"Without an api, returns the name and description of every Notecard request, which is the way to find the request for a task. " +
			"Use it before writing a request whose fields you are not certain of; not for how-to guidance that spans several requests (use firmware_best_practices or docs_search). " +
			"Requests can be sent with 'req', which returns a response, or 'cmd', which does not. " +
			"Links in descriptions are relative: prepend https://dev.blues.io to follow them. " +
			`Examples: {"api": "card.voltage"} and {}.`,
		InputSchema: &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"api": {
					Type:        "string",
					Description: "The Notecard request to document, named exactly as in the API reference (e.g., 'card.attn', 'card.version', 'hub.status', 'note.add'). Omit it to list every request.",
				},
			},
			AdditionalProperties: noAdditionalProperties(),
		},
		Annotations: readOnlyAnnotations(title, false),
	}
}

// Blues Documentation Tools
func CreateDocsSearchTool() *mcp.Tool {
	const title = "Search Blues Documentation"
	return &mcp.Tool{
		Name:  "docs_search",
		Title: title,
		Description: "Searches the Blues documentation at dev.blues.io and returns the most relevant passages, each with its title and source URL. " +
			"Use it for questions about the Notecard that the other tools don't cover: product features and specifications, cellular, WiFi, LoRa and satellite connectivity, GPS, power consumption, and troubleshooting, and for how Notehub features such as routes and fleets work. " +
			"Ask one specific question in plain language. " +
			"Not for one request's fields (use api_docs), how to structure firmware (use firmware_entrypoint), or the user's own Notehub projects, devices and events (use the Notehub MCP server). " +
			"If the passages don't answer the question, say so instead of guessing, and suggest the Blues community forum at https://discuss.blues.com. " +
			`Examples: {"query": "How can I use cellular and GPS at the same time?"} and {"query": "Notecard power consumption in periodic mode"}.`,
		InputSchema: &jsonschema.Schema{
			Type: "object",
			Properties: map[string]*jsonschema.Schema{
				"query": {
					Type:        "string",
					Description: "The question or search terms (e.g., 'How can I use cellular and GPS at the same time?', 'Notecard power consumption', 'Troubleshooting connectivity issues').",
				},
			},
			Required:             []string{"query"},
			AdditionalProperties: noAdditionalProperties(),
		},
		Annotations: readOnlyAnnotations(title, true),
	}
}
