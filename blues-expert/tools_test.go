package main

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// listTools connects a client to the server over an in-memory transport and
// returns the server's info and its tools/list result, as a client sees them.
func listTools(t *testing.T) (*mcp.InitializeResult, []*mcp.Tool) {
	t.Helper()
	ctx := context.Background()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := newServer(nil).Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { serverSession.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })

	res, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	return session.InitializeResult(), res.Tools
}

func TestServerInfo(t *testing.T) {
	init, _ := listTools(t)
	if init.ServerInfo.Name != "Blues Expert MCP" {
		t.Errorf("serverInfo.name = %q; clients and the blues.dev manifest expect %q", init.ServerInfo.Name, "Blues Expert MCP")
	}
	if init.ServerInfo.Title == "" || init.ServerInfo.WebsiteURL == "" {
		t.Errorf("serverInfo is missing title or websiteUrl: %+v", init.ServerInfo)
	}
}

// TestToolsListContract pins what installed clients and the docs depend on:
// the five tool names and their required inputs.
func TestToolsListContract(t *testing.T) {
	_, tools := listTools(t)
	want := map[string][]string{
		"firmware_entrypoint":     {"sdk"},
		"firmware_best_practices": {"sdk", "document_type"},
		"api_validate":            {"request"},
		"api_docs":                nil,
		"docs_search":             {"query"},
	}
	if len(tools) != len(want) {
		t.Errorf("got %d tools, want %d", len(tools), len(want))
	}
	for _, tool := range tools {
		required, ok := want[tool.Name]
		if !ok {
			t.Errorf("unexpected tool %q", tool.Name)
			continue
		}
		var schema struct {
			Required []string `json:"required"`
		}
		raw, _ := json.Marshal(tool.InputSchema)
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(schema.Required, required) {
			t.Errorf("%s: required = %v, want %v", tool.Name, schema.Required, required)
		}
	}
}

func TestToolAnnotations(t *testing.T) {
	_, tools := listTools(t)
	for _, tool := range tools {
		a := tool.Annotations
		if a == nil {
			t.Errorf("%s: no annotations", tool.Name)
			continue
		}
		if tool.Title == "" || a.Title != tool.Title {
			t.Errorf("%s: title %q, annotations.title %q; want both set and equal", tool.Name, tool.Title, a.Title)
		}
		if !a.ReadOnlyHint || !a.IdempotentHint {
			t.Errorf("%s: want readOnlyHint and idempotentHint true", tool.Name)
		}
		if a.DestructiveHint == nil || *a.DestructiveHint {
			t.Errorf("%s: want destructiveHint set to false", tool.Name)
		}
		// openWorldHint defaults to true when omitted, so it must be explicit.
		wantOpenWorld := tool.Name == "docs_search"
		if a.OpenWorldHint == nil || *a.OpenWorldHint != wantOpenWorld {
			t.Errorf("%s: want openWorldHint set to %v", tool.Name, wantOpenWorld)
		}
	}
}

// TestInputValidation checks that the explicit schemas in tools.go keep the
// argument checks clients saw when the schemas were inferred from structs.
func TestInputValidation(t *testing.T) {
	ctx := context.Background()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := newServer(nil).Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	cases := []struct {
		tool    string
		args    map[string]any
		wantErr bool
	}{
		{"api_validate", map[string]any{"request": `{"req":"card.version"}`, "extra": 1}, true},
		{"api_validate", map[string]any{}, true},
		{"docs_search", map[string]any{"query": "x", "extra": 1}, true},
		{"api_docs", map[string]any{"extra": 1}, true},
		{"firmware_entrypoint", map[string]any{"sdk": "arduino"}, true},
		{"firmware_entrypoint", map[string]any{"sdk": "Arduino"}, false},
		{"firmware_best_practices", map[string]any{"sdk": "Arduino", "document_type": "templates"}, true},
		{"firmware_best_practices", map[string]any{"sdk": "arduino", "document_type": "templates"}, false},
	}
	for _, c := range cases {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: c.tool, Arguments: c.args})
		if err != nil {
			t.Fatalf("%s %v: %v", c.tool, c.args, err)
		}
		if res.IsError != c.wantErr {
			t.Errorf("%s %v: isError = %v, want %v", c.tool, c.args, res.IsError, c.wantErr)
		}
	}
}
