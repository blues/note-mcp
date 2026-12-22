package lib

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCleanContentKeepsLaterTableRows(t *testing.T) {
	// A chunk from a long table, like the reserved environment variables table:
	// every row holds several sentences, and the row the user asked about is
	// well past the first eight sentences.
	var b strings.Builder
	b.WriteString("| Variable | Description | Type |\n| --- | --- | --- |\n")
	for i := 0; i < 12; i++ {
		fmt.Fprintf(&b, "| `_var_%d` | Does thing %d. Defaults to off. See the guide. | int |\n", i, i)
	}
	b.WriteString("| `_gps_hdop_minimum` | Used to set the HDOP threshold above which GPS readings are ignored. Defaults to 0. | int |\n")

	got := cleanContent(b.String())

	if !strings.Contains(got, "`_gps_hdop_minimum`") {
		t.Fatalf("expected the last table row to survive, got:\n%s", got)
	}
	if strings.Count(got, "\n") < 14 {
		t.Errorf("expected table rows to stay on their own lines, got:\n%s", got)
	}
	if strings.Contains(got, "[Truncated") {
		t.Error("did not expect a short chunk to be marked as truncated")
	}
}

func TestCleanContentLeavesShortTextAlone(t *testing.T) {
	in := "Use `card.transport` to set the order. Is Wi-Fi first?"
	if got := cleanContent(in); got != in {
		t.Errorf("expected %q unchanged, got %q", in, got)
	}
}

func TestCleanContentNormalizesWhitespace(t *testing.T) {
	in := "\r\n  first line  \t\r\nsecond line\n\n\n\n\nthird line\n\n"
	want := "first line\nsecond line\n\nthird line"
	if got := cleanContent(in); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCleanContentTruncatesLongChunks(t *testing.T) {
	in := strings.Repeat("Notecard sentence. ", 400) // 7,600 characters

	got := cleanContent(in)

	if !strings.HasSuffix(got, truncatedNote) {
		t.Fatalf("expected the truncation note at the end, got ...%q", got[len(got)-80:])
	}
	if body := strings.TrimSuffix(got, truncatedNote); utf8.RuneCountInString(body) > maxContentChars {
		t.Errorf("expected at most %d characters before the note, got %d", maxContentChars, utf8.RuneCountInString(body))
	}
}

func TestCleanContentTruncatesOnCharacterBoundaries(t *testing.T) {
	got := cleanContent(strings.Repeat("é", maxContentChars+10))

	if !utf8.ValidString(got) {
		t.Error("expected valid UTF-8 after truncating multibyte text")
	}
	if body := strings.TrimSuffix(got, truncatedNote); utf8.RuneCountInString(body) != maxContentChars {
		t.Errorf("expected %d characters before the note, got %d", maxContentChars, utf8.RuneCountInString(body))
	}
}
