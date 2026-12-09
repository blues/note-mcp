package lib

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestReadBestPracticesDocCombinesSDKAndCommon(t *testing.T) {
	content, ok := readBestPracticesDoc("zephyr", "connectivity")
	if !ok {
		t.Fatal("expected zephyr connectivity documentation")
	}
	sdkIdx := strings.Index(content, "# Zephyr Notecard Connectivity")
	commonIdx := strings.Index(content, "# Notecard Connectivity (note-c)")
	if sdkIdx < 0 || commonIdx < 0 {
		t.Fatalf("expected both the zephyr and common sections, got sdk=%d common=%d", sdkIdx, commonIdx)
	}
	if sdkIdx > commonIdx {
		t.Error("expected the zephyr section before the common section")
	}
}

func TestReadBestPracticesDocFallsBackToCommon(t *testing.T) {
	content, ok := readBestPracticesDoc("zephyr", "templates")
	if !ok {
		t.Fatal("expected zephyr templates documentation from docs/common")
	}
	if !strings.HasPrefix(content, "# Note Templates") {
		t.Errorf("expected the common templates document, got %q", content[:min(len(content), 40)])
	}
}

func TestReadBestPracticesDocArduinoIgnoresCommon(t *testing.T) {
	content, ok := readBestPracticesDoc("arduino", "connectivity")
	if !ok {
		t.Fatal("expected arduino connectivity documentation")
	}
	if strings.Contains(content, "(note-c)") {
		t.Error("arduino documentation should not include the common note-c sections")
	}
}

func TestReadBestPracticesDocRejectsUnknownAndPaths(t *testing.T) {
	for _, tc := range []struct{ sdk, docType string }{
		{"zephyr", "nonexistent"},
		{"python", "sensors"},
		{"python-common", "templates"},
		{"common", "templates"},
		{"zephyr", "../arduino/templates"},
		{"../docs/arduino", "templates"},
	} {
		if _, ok := readBestPracticesDoc(tc.sdk, tc.docType); ok {
			t.Errorf("expected no documentation for sdk=%q docType=%q", tc.sdk, tc.docType)
		}
	}
}

func TestBestPracticesDocTypes(t *testing.T) {
	zephyr := bestPracticesDocTypes("zephyr")
	for _, want := range []string{"best_practices", "connectivity", "debugging", "power_management", "templates"} {
		if !slices.Contains(zephyr, want) {
			t.Errorf("zephyr document types %v missing %q", zephyr, want)
		}
	}
	if slices.Contains(zephyr, "index") {
		t.Error("index should not be listed as a document type")
	}
	if arduino := bestPracticesDocTypes("arduino"); slices.Contains(arduino, "debugging") && !slices.Contains(arduino, "sensors") {
		t.Errorf("arduino should only get its own document types, got %v", arduino)
	}
	python := bestPracticesDocTypes("python")
	for _, want := range []string{"best_practices", "connectivity", "debugging", "power_management", "templates"} {
		if !slices.Contains(python, want) {
			t.Errorf("python document types %v missing %q", python, want)
		}
	}
}

func TestPythonSDKsUsePythonCommon(t *testing.T) {
	for _, sdk := range []string{"python", "circuitpython"} {
		for _, docType := range []string{"best_practices", "templates", "debugging", "connectivity", "power_management"} {
			content, ok := readBestPracticesDoc(sdk, docType)
			if !ok {
				t.Errorf("expected %s %s documentation", sdk, docType)
				continue
			}
			if strings.Contains(content, "(note-c)") || strings.Contains(content, "```c\n") {
				t.Errorf("%s %s should not include the note-c sections", sdk, docType)
			}
		}
	}
	content, _ := readBestPracticesDoc("python", "templates")
	if !strings.Contains(content, "```python") {
		t.Error("expected the Python templates document for python")
	}
}

func TestCommonDirsAreNotSDKs(t *testing.T) {
	for _, sdk := range bestPracticesSDKs() {
		if isCommonDocDir(sdk) {
			t.Errorf("shared folder %q listed as an SDK", sdk)
		}
	}
}

func TestEveryWorkflowDocTypeResolves(t *testing.T) {
	for _, sdk := range []string{"c", "zephyr", "python", "circuitpython"} {
		index, err := docs.ReadFile("docs/" + sdk + "/index.md")
		if err != nil {
			t.Fatal(err)
		}
		for _, docType := range []string{"best_practices", "templates", "debugging", "connectivity", "power_management"} {
			if !strings.Contains(string(index), "`"+docType+"`") {
				t.Errorf("%s index does not mention %q", sdk, docType)
			}
			if _, ok := readBestPracticesDoc(sdk, docType); !ok {
				t.Errorf("%s index mentions %q but it does not resolve", sdk, docType)
			}
		}
	}
}

func TestReadBestPracticesDocCCombinesSDKAndCommon(t *testing.T) {
	for _, tc := range []struct{ docType, sdkHeading, commonHeading string }{
		{"connectivity", "# C (note-c) Notecard Connectivity", "# Notecard Connectivity (note-c)"},
		{"debugging", "# C (note-c) Notecard Debugging", "# Debugging the Notecard (note-c)"},
		{"power_management", "# C (note-c) Notecard Power Management", "# Notecard Power Management (note-c)"},
	} {
		content, ok := readBestPracticesDoc("c", tc.docType)
		if !ok {
			t.Fatalf("expected c %s documentation", tc.docType)
		}
		sdkIdx := strings.Index(content, tc.sdkHeading)
		commonIdx := strings.Index(content, tc.commonHeading)
		if sdkIdx < 0 || commonIdx < 0 || sdkIdx > commonIdx {
			t.Errorf("c %s: expected the c section before the common section, got sdk=%d common=%d", tc.docType, sdkIdx, commonIdx)
		}
	}
}

func TestHandleFirmwareBestPracticesToolUnknownTypeListsAvailable(t *testing.T) {
	result, _, err := HandleFirmwareBestPracticesTool(context.Background(), &mcp.CallToolRequest{}, FirmwareBestPracticesArgs{Sdk: "Zephyr", DocumentType: "sensors"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatal("expected an error result")
	}
	text := result.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "templates") || !strings.Contains(text, "power_management") {
		t.Errorf("expected the available document types in the error, got %q", text)
	}
}

func TestBestPracticesSDKWithoutDocs(t *testing.T) {
	for _, sdk := range []string{"foo"} {
		result, _, err := HandleFirmwareBestPracticesTool(context.Background(), &mcp.CallToolRequest{}, FirmwareBestPracticesArgs{Sdk: sdk, DocumentType: "templates"})
		if err != nil {
			t.Fatal(err)
		}
		if !result.IsError {
			t.Errorf("sdk %q: expected an error result", sdk)
		}
		text := result.Content[0].(*mcp.TextContent).Text
		if !strings.Contains(text, "has no best-practices documentation") || !strings.Contains(text, "arduino") || !strings.Contains(text, "c, ") || !strings.Contains(text, "zephyr") {
			t.Errorf("sdk %q: unexpected error text %q", sdk, text)
		}
	}
}

func TestFirmwareEntrypointUnknownSDK(t *testing.T) {
	for _, sdk := range []string{"foo", "../docs/arduino"} {
		result, _, err := HandleFirmwareEntrypointTool(context.Background(), &mcp.CallToolRequest{}, FirmwareEntrypointArgs{Sdk: sdk})
		if err != nil {
			t.Fatal(err)
		}
		if !result.IsError {
			t.Errorf("sdk %q: expected an error result", sdk)
		}
		if text := result.Content[0].(*mcp.TextContent).Text; !strings.Contains(text, "unknown SDK") {
			t.Errorf("sdk %q: unexpected error text %q", sdk, text)
		}
	}
}
