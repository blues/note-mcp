package lib

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Sample markers name the code blocks in the docs that CI builds. A marker is
// an HTML comment on the line before a code block's opening fence:
//
//	<!-- sample: zephyr/basic src/main.c -->
//	```c
//	...
//	```
//
// It says the block is the file src/main.c of the sample zephyr/basic. A
// sample is a set of files that build together; the part of its name before
// the slash is the toolchain that builds it (see tools/samples/build.sh). A
// block used by more than one sample has one marker line per sample.
//
// Markers are for CI only. The tools strip them from the documents they
// return, so a model never sees them.

// SampleToolchains are the toolchains a sample's name can start with.
var SampleToolchains = []string{"arduino", "c", "circuitpython", "python", "zephyr"}

// SampleFile is one file of a sample: the content of a marked code block.
type SampleFile struct {
	Sample  string // e.g. "zephyr/basic"
	Path    string // the file's path within the sample, e.g. "src/main.c"
	Doc     string // the document the block is in, e.g. "zephyr/best_practices.md"
	Line    int    // the line of the marker in that document
	Content string
}

var (
	// Anything that sets out to be a marker, so a malformed one is an error
	// rather than a comment served to the model.
	sampleMarkerLineRe = regexp.MustCompile(`^\s*<!--\s*sample\b.*$`)
	sampleMarkerRe     = regexp.MustCompile(`^<!-- sample: ([a-z]+)/([a-z0-9_]+) ([A-Za-z0-9_./-]+) -->$`)
	openingFenceRe     = regexp.MustCompile("^```\\w+$")
)

// stripSampleMarkers removes the sample marker lines from a document.
func stripSampleMarkers(content string) string {
	if !strings.Contains(content, "<!--") {
		return content
	}
	lines := strings.Split(content, "\n")
	kept := lines[:0]
	for _, line := range lines {
		if !sampleMarkerLineRe.MatchString(line) {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// SampleFiles returns the files of every sample marked in the docs, sorted by
// sample and path. It returns an error for a marker that is malformed, that
// isn't directly above a code block, or that names a file another block
// already provides.
func SampleFiles() ([]SampleFile, error) {
	var files []SampleFile
	seen := map[string]SampleFile{}

	err := fs.WalkDir(docs, "docs", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(name, ".md") {
			return err
		}
		content, err := docs.ReadFile(name)
		if err != nil {
			return err
		}
		found, err := parseSampleFiles(strings.TrimPrefix(name, "docs/"), string(content))
		if err != nil {
			return err
		}
		for _, file := range found {
			key := file.Sample + " " + file.Path
			if other, ok := seen[key]; ok {
				return fmt.Errorf("%s:%d: sample %s already has a file %s, from %s:%d", file.Doc, file.Line, file.Sample, file.Path, other.Doc, other.Line)
			}
			seen[key] = file
			files = append(files, file)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(files, func(a, b int) bool {
		if files[a].Sample != files[b].Sample {
			return files[a].Sample < files[b].Sample
		}
		return files[a].Path < files[b].Path
	})
	return files, nil
}

// parseSampleFiles returns the sample files marked in one document.
func parseSampleFiles(doc, content string) ([]SampleFile, error) {
	var files []SampleFile
	lines := strings.Split(content, "\n")

	for i := 0; i < len(lines); i++ {
		if !sampleMarkerLineRe.MatchString(lines[i]) {
			continue
		}
		// One or more marker lines, then the block they describe.
		first := i
		var markers [][]string
		for ; i < len(lines) && sampleMarkerLineRe.MatchString(lines[i]); i++ {
			m := sampleMarkerRe.FindStringSubmatch(lines[i])
			if m == nil {
				return nil, fmt.Errorf("%s:%d: malformed sample marker %q; expected <!-- sample: toolchain/name path -->", doc, i+1, lines[i])
			}
			markers = append(markers, m)
		}
		if i >= len(lines) || !openingFenceRe.MatchString(lines[i]) {
			return nil, fmt.Errorf("%s:%d: a sample marker must be directly above a code block's opening fence", doc, first+1)
		}
		end := i + 1
		for end < len(lines) && lines[end] != "```" {
			end++
		}
		if end == len(lines) {
			return nil, fmt.Errorf("%s:%d: code block is never closed", doc, i+1)
		}
		body := strings.Join(lines[i+1:end], "\n") + "\n"

		for j, m := range markers {
			toolchain, filePath := m[1], m[3]
			line := first + j + 1
			if !isSampleToolchain(toolchain) {
				return nil, fmt.Errorf("%s:%d: unknown sample toolchain %q; expected one of %s", doc, line, toolchain, strings.Join(SampleToolchains, ", "))
			}
			if path.IsAbs(filePath) || path.Clean(filePath) != filePath || strings.HasPrefix(filePath, "..") {
				return nil, fmt.Errorf("%s:%d: sample file path %q must be a clean relative path", doc, line, filePath)
			}
			files = append(files, SampleFile{Sample: toolchain + "/" + m[2], Path: filePath, Doc: doc, Line: line, Content: body})
		}
		i = end
	}
	return files, nil
}

func isSampleToolchain(name string) bool {
	for _, toolchain := range SampleToolchains {
		if toolchain == name {
			return true
		}
	}
	return false
}
