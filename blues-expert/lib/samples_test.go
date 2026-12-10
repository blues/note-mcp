package lib

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestSampleFilesCoverEveryToolchain(t *testing.T) {
	files, err := SampleFiles()
	if err != nil {
		t.Fatal(err)
	}
	// Every toolchain CI builds must have a sample, so a document rewrite
	// that drops its markers fails here instead of building nothing.
	byToolchain := map[string]int{}
	for _, file := range files {
		byToolchain[strings.SplitN(file.Sample, "/", 2)[0]]++
		if strings.TrimSpace(file.Content) == "" {
			t.Errorf("%s:%d: sample file %s/%s is empty", file.Doc, file.Line, file.Sample, file.Path)
		}
	}
	for _, toolchain := range SampleToolchains {
		if byToolchain[toolchain] == 0 {
			t.Errorf("no sample is marked for the %s toolchain", toolchain)
		}
	}
}

func TestParseSampleFiles(t *testing.T) {
	doc := strings.Join([]string{
		"Text.",
		"",
		"<!-- sample: python/basic notecard_app.py -->",
		"<!-- sample: circuitpython/basic lib/notecard_app.py -->",
		"```python",
		"import notecard",
		"```",
		"",
		"```python",
		"not_marked = True",
		"```",
	}, "\n")
	files, err := parseSampleFiles("x.md", doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("got %d files, want 2: %+v", len(files), files)
	}
	want := []SampleFile{
		{Sample: "python/basic", Path: "notecard_app.py", Doc: "x.md", Line: 3, Content: "import notecard\n"},
		{Sample: "circuitpython/basic", Path: "lib/notecard_app.py", Doc: "x.md", Line: 4, Content: "import notecard\n"},
	}
	for i := range want {
		if files[i] != want[i] {
			t.Errorf("file %d = %+v, want %+v", i, files[i], want[i])
		}
	}
}

func TestParseSampleFilesRejectsBadMarkers(t *testing.T) {
	for name, doc := range map[string]string{
		"no path":           "<!-- sample: python/basic -->\n```python\nx = 1\n```",
		"no toolchain":      "<!-- sample: basic main.py -->\n```python\nx = 1\n```",
		"unknown toolchain": "<!-- sample: rust/basic main.rs -->\n```rust\nfn main() {}\n```",
		"path escapes":      "<!-- sample: python/basic ../main.py -->\n```python\nx = 1\n```",
		"absolute path":     "<!-- sample: python/basic /main.py -->\n```python\nx = 1\n```",
		"missing colon":     "<!-- sample python/basic main.py -->\n```python\nx = 1\n```",
		"not above a block": "<!-- sample: python/basic main.py -->\n\n```python\nx = 1\n```",
		"block not closed":  "<!-- sample: python/basic main.py -->\n```python\nx = 1\n",
	} {
		if files, err := parseSampleFiles("x.md", doc); err == nil {
			t.Errorf("%s: expected an error, got %+v", name, files)
		}
	}
}

func TestStripSampleMarkers(t *testing.T) {
	in := "Before.\n\n<!-- sample: c/basic notecard.c -->\n<!-- sample: zephyr/basic src/notecard.c -->\n```c\nint x; // <!-- not a marker -->\n```\n\n<!-- another comment -->\nAfter.\n"
	want := "Before.\n\n```c\nint x; // <!-- not a marker -->\n```\n\n<!-- another comment -->\nAfter.\n"
	if got := stripSampleMarkers(in); got != want {
		t.Errorf("stripSampleMarkers() = %q, want %q", got, want)
	}
}

// TestServedDocsHaveNoSampleMarkers checks every document the tools return:
// the markers are for CI, and a model shouldn't see them.
func TestServedDocsHaveNoSampleMarkers(t *testing.T) {
	files, err := SampleFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no sample markers in the docs, so this test checks nothing")
	}

	for _, sdk := range bestPracticesSDKs() {
		for _, docType := range bestPracticesDocTypes(sdk) {
			content, ok := readBestPracticesDoc(sdk, docType)
			if !ok {
				t.Errorf("%s %s did not resolve", sdk, docType)
			}
			if strings.Contains(content, "<!-- sample") {
				t.Errorf("firmware_best_practices returns a sample marker for %s %s", sdk, docType)
			}
		}

		res, _, err := HandleFirmwareEntrypointTool(context.Background(), &mcp.CallToolRequest{}, FirmwareEntrypointArgs{Sdk: sdk})
		if err != nil || res.IsError {
			t.Fatalf("firmware_entrypoint failed for %s: %v", sdk, err)
		}
		if text := res.Content[0].(*mcp.TextContent).Text; strings.Contains(text, "<!-- sample") {
			t.Errorf("firmware_entrypoint returns a sample marker for %s", sdk)
		}
	}
}
