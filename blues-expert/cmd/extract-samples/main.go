// extract-samples writes the code samples marked in the firmware docs to a
// directory, one folder per sample, so they can be built. See lib/samples.go
// for the markers and tools/samples/build.sh for the builds.
//
//	go run ./blues-expert/cmd/extract-samples build/samples
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"note-mcp/blues-expert/lib"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: extract-samples <output-directory>")
		os.Exit(2)
	}
	out := os.Args[1]

	files, err := lib.SampleFiles()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	// Start from an empty directory, so a sample or file that was removed
	// from the docs doesn't linger.
	if err := os.RemoveAll(out); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	for _, file := range files {
		path := filepath.Join(out, filepath.FromSlash(file.Sample), filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		if err := os.WriteFile(path, []byte(file.Content), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		fmt.Printf("%s/%s  (%s:%d)\n", file.Sample, file.Path, file.Doc, file.Line)
	}
}
