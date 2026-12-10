package lib

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// These tests check the Notecard requests in the firmware docs against the
// Notecard API schema, the same one api_validate uses, so a request an agent
// copies from a document is one api_validate accepts. They download the schema
// from the latest notecard-schema release (cached in /tmp for 24 hours), so
// they need network access the first time.
//
// A request is found in one of three forms:
//   - JSON, anywhere in a document: {"req":"hub.set","mode":"periodic"}
//   - C and Arduino code that builds one: NoteNewRequest("hub.set") or
//     notecard.newRequest("hub.set"), then JAdd...ToObject(req, "mode", ...)
//   - Python code that builds one: req = {"req": "hub.set"}, then
//     req["mode"] = ...
//
// For the code forms, every field must exist on the request. A request whose
// fields are all set to literal values is also validated whole; one with a
// field set from a variable or a constant is only checked by field name, since
// its value isn't known here.

// codeBlock is one fenced code block of a document.
type codeBlock struct {
	lang  string
	line  int // line number of the block's first line of code
	lines []string
}

var fenceRe = regexp.MustCompile("^\\s*```(\\w*)\\s*$")

// docsMarkdown returns every document under docs/, keyed by its path there.
func docsMarkdown(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := fs.WalkDir(docs, "docs", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		content, err := docs.ReadFile(path)
		if err != nil {
			return err
		}
		files[strings.TrimPrefix(path, "docs/")] = string(content)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no documents found under docs/")
	}
	return files
}

// codeBlocks returns a document's fenced code blocks.
func codeBlocks(content string) []codeBlock {
	var blocks []codeBlock
	var current *codeBlock
	for i, line := range strings.Split(content, "\n") {
		m := fenceRe.FindStringSubmatch(line)
		switch {
		case current == nil && m != nil:
			current = &codeBlock{lang: m[1], line: i + 2}
		case current != nil && m != nil:
			blocks = append(blocks, *current)
			current = nil
		case current != nil:
			current.lines = append(current.lines, line)
		}
	}
	return blocks
}

// requireSchema loads the Notecard API schema and returns the properties of
// every request, keyed by request name.
func requireSchema(t *testing.T) map[string]map[string]bool {
	t.Helper()
	if err := initSchema(defaultSchemaURL); err != nil {
		t.Fatalf("could not load the Notecard API schema (these tests need network access): %v", err)
	}
	paths, err := filepath.Glob(filepath.Join(cacheDir, "*.req.notecard.api.json"))
	if err != nil {
		t.Fatal(err)
	}
	requests := map[string]map[string]bool{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]json.RawMessage `json:"properties"`
		}
		if err := json.Unmarshal(data, &schema); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		props := map[string]bool{}
		for name := range schema.Properties {
			props[name] = true
		}
		requests[strings.TrimSuffix(filepath.Base(path), ".req.notecard.api.json")] = props
	}
	if len(requests) == 0 {
		t.Fatalf("no request schemas in %s", cacheDir)
	}
	return requests
}

func requestName(req map[string]any) (string, bool) {
	for _, key := range []string{"req", "cmd"} {
		if name, ok := req[key].(string); ok {
			return name, true
		}
	}
	return "", false
}

var pythonLiteralRe = regexp.MustCompile(`\b(True|False|None)\b`)

// pythonToJSON rewrites Python's True, False and None as JSON, so a dict
// literal that is otherwise JSON can be parsed as JSON.
func pythonToJSON(s string) string {
	return pythonLiteralRe.ReplaceAllStringFunc(s, func(word string) string {
		return map[string]string{"True": "true", "False": "false", "None": "null"}[word]
	})
}

// jsonRequests returns every JSON object in text that is a Notecard request,
// with the line it starts on.
func jsonRequests(text string) (requests []map[string]any, lines []int) {
	for i := strings.Index(text, "{"); i >= 0 && i < len(text); {
		dec := json.NewDecoder(strings.NewReader(text[i:]))
		var obj map[string]any
		next := i + 1
		if err := dec.Decode(&obj); err == nil {
			if _, ok := requestName(obj); ok {
				requests = append(requests, obj)
				lines = append(lines, 1+strings.Count(text[:i], "\n"))
			}
			next = i + int(dec.InputOffset())
		}
		offset := strings.Index(text[next:], "{")
		if offset < 0 {
			break
		}
		i = next + offset
	}
	return requests, lines
}

func TestDocsJSONRequestsAreValid(t *testing.T) {
	requireSchema(t)
	total := 0
	for file, content := range docsMarkdown(t) {
		// Python dict literals count as JSON once True/False/None are
		// rewritten; the rewrite keeps every line where it was. A dict
		// assigned to a variable may have fields added on later lines, so
		// TestDocsRequestsBuiltInCodeAreValid checks those instead.
		lines := strings.Split(content, "\n")
		for _, block := range codeBlocks(content) {
			if block.lang != "python" {
				continue
			}
			for i, text := range block.lines {
				if pyNewRe.MatchString(text) {
					text = ""
				}
				lines[block.line-1+i] = pythonToJSON(text)
			}
		}
		requests, at := jsonRequests(strings.Join(lines, "\n"))
		for i, req := range requests {
			total++
			// note-c and note-python add a "crc" field to what they send,
			// so the debug logs the docs quote have one. It isn't part of
			// the request.
			delete(req, "crc")
			if err := ValidateNotecardRequest(req, ""); err != nil {
				text, _ := json.Marshal(req)
				t.Errorf("%s:%d: %s: %v", file, at[i], text, err)
			}
		}
	}
	// Guards against the extraction silently finding nothing.
	if total < 20 {
		t.Errorf("found only %d JSON requests in the docs; expected at least 20", total)
	}
	t.Logf("validated %d JSON requests", total)
}

// builtRequest is a request assembled in code, one field at a time.
type builtRequest struct {
	line     int
	literals map[string]any // the request, with only the fields set to literals
	fields   map[string]int // every field set, and the line that set it
	partial  bool           // a field's value isn't a literal, so isn't known
}

var (
	// J *req = NoteNewRequest("hub.set");  req = notecard.newRequest("hub.set");
	cNewRe = regexp.MustCompile(`(\w+)\s*=\s*(?:\w+\.)?(NoteNewRequest|NoteNewCommand|newRequest|newCommand)\(\s*"([^"]+)"\s*\)`)
	// JAddStringToObject(req, "mode", "periodic");  J *body = JAddObjectToObject(req, "body");
	cAddRe = regexp.MustCompile(`JAdd(\w+)ToObject\(\s*(\w+)\s*,\s*"([^"]+)"\s*(?:,\s*(.*?))?\)\s*;`)
	// Any request named in a call, including NoteRequest(NoteNewRequest("hub.sync")).
	cNameRe = regexp.MustCompile(`\b(?:NoteNewRequest|NoteNewCommand|newRequest|newCommand)\(\s*"([^"]+)"\s*\)`)
	// req = {"req": "hub.set"}
	pyNewRe = regexp.MustCompile(`^\s*(\w+)\s*=\s*(\{\s*"(?:req|cmd)"\s*:.*\})\s*(?:#.*)?$`)
	// req["mode"] = "periodic"  # comment
	pySetRe = regexp.MustCompile(`^\s*(\w+)\["(\w+)"\]\s*=\s*(.+?)\s*$`)
	// A trailing Python comment, for values that hold no "#" of their own.
	pyCommentRe = regexp.MustCompile(`\s+#[^"']*$`)
)

// builtRequests returns the requests a code block assembles field by field.
func builtRequests(block codeBlock) []*builtRequest {
	var all []*builtRequest
	byVar := map[string]*builtRequest{}
	start := func(variable, key, name string, line int) *builtRequest {
		req := &builtRequest{line: line, literals: map[string]any{key: name}, fields: map[string]int{}}
		byVar[variable] = req
		all = append(all, req)
		return req
	}
	set := func(req *builtRequest, field, value string, line int) {
		req.fields[field] = line
		var literal any
		if json.Unmarshal([]byte(value), &literal) == nil {
			req.literals[field] = literal
		} else {
			req.partial = true
		}
	}

	for i, text := range block.lines {
		line := block.line + i
		switch block.lang {
		case "c", "cpp":
			if m := cNewRe.FindStringSubmatch(text); m != nil {
				key := "req"
				if strings.HasSuffix(m[2], "Command") {
					key = "cmd"
				}
				start(m[1], key, m[3], line)
			}
			for _, m := range cAddRe.FindAllStringSubmatch(text, -1) {
				if req, ok := byVar[m[2]]; ok {
					value := m[4]
					if m[1] == "Object" || m[1] == "Array" || m[1] == "Item" {
						value = "" // built elsewhere: check the field's name only
					}
					set(req, m[3], value, line)
				}
			}
		case "python":
			if m := pyNewRe.FindStringSubmatch(text); m != nil {
				var literal map[string]any
				if json.Unmarshal([]byte(pythonToJSON(m[2])), &literal) != nil {
					delete(byVar, m[1]) // not a literal this test can read
					continue
				}
				key := "req"
				if _, ok := literal["cmd"]; ok {
					key = "cmd"
				}
				req := start(m[1], key, fmt.Sprint(literal[key]), line)
				for field, value := range literal {
					req.literals[field] = value
					if field != key {
						req.fields[field] = line
					}
				}
			} else if m := pySetRe.FindStringSubmatch(text); m != nil {
				if req, ok := byVar[m[1]]; ok {
					set(req, m[2], pythonToJSON(pyCommentRe.ReplaceAllString(m[3], "")), line)
				}
			}
		}
	}
	return all
}

func TestDocsRequestsBuiltInCodeAreValid(t *testing.T) {
	schema := requireSchema(t)
	total, whole := 0, 0
	for file, content := range docsMarkdown(t) {
		for _, block := range codeBlocks(content) {
			// Request names, wherever a call names one.
			if block.lang == "c" || block.lang == "cpp" {
				for i, text := range block.lines {
					for _, m := range cNameRe.FindAllStringSubmatch(text, -1) {
						if _, ok := schema[m[1]]; !ok {
							t.Errorf("%s:%d: unknown Notecard request %q", file, block.line+i, m[1])
						}
					}
				}
			}

			for _, req := range builtRequests(block) {
				total++
				name, _ := requestName(req.literals)
				props, ok := schema[name]
				if !ok {
					if block.lang == "python" { // the loop above reports C's
						t.Errorf("%s:%d: unknown Notecard request %q", file, req.line, name)
					}
					continue
				}
				fields := make([]string, 0, len(req.fields))
				for field := range req.fields {
					fields = append(fields, field)
				}
				sort.Strings(fields)
				unknown := false
				for _, field := range fields {
					if !props[field] {
						unknown = true
						t.Errorf("%s:%d: %s has no field %q", file, req.fields[field], name, field)
					}
				}
				if unknown || req.partial {
					continue
				}
				whole++
				if err := ValidateNotecardRequest(req.literals, ""); err != nil {
					text, _ := json.Marshal(req.literals)
					t.Errorf("%s:%d: %s: %v", file, req.line, text, err)
				}
			}
		}
	}
	// Guards against the extraction silently finding nothing.
	if total < 60 {
		t.Errorf("found only %d requests built in code in the docs; expected at least 60", total)
	}
	t.Logf("checked the fields of %d requests built in code, and validated %d of them whole", total, whole)
}
