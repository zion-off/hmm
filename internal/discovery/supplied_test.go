package discovery

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"hmm/internal/domain"
)

func TestDocumentedArguments(t *testing.T) {
	const text = `SYNOPSIS
    tool [--output <file>] [<source> [<item>...]]
    tool <collection>

OPTIONS
    <file>
        A flag value, not a positional argument.
    <item>
        Select one record.
    <source>
        A location or
        a saved name.
    <other>
        Not in the synopsis.
`
	acq, err := ReadSupplied("tool", strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	doc := acq.Document
	if acq.ViewerOnly() || len(doc.Arguments) != 2 {
		t.Fatalf("arguments = %+v", doc.Arguments)
	}
	first := doc.Arguments[0]
	if first.Name != "<source>" || first.Description != "A location or a saved name." || doc.Arguments[1].Name != "<item>" {
		t.Fatalf("unexpected arguments: %+v", doc.Arguments)
	}
	if got := doc.Text[first.Excerpt.Start:first.Excerpt.End]; got != "<source>\n        A location or\n        a saved name." {
		t.Fatalf("excerpt = %q", got)
	}
	cached := encodeDocument(doc)
	restored, err := cached.decode(doc.Command, doc.Source)
	if err != nil || !slices.Equal(restored.Arguments, doc.Arguments) {
		t.Fatalf("cached arguments = %+v, err = %v", restored.Arguments, err)
	}
	cached.Arguments[0].Excerpt[1] = len(doc.Text) + 1
	if _, err := cached.decode(doc.Command, doc.Source); err == nil {
		t.Fatal("accepted an out-of-bounds argument excerpt")
	}
}

func TestArgumentTableRequiresSynopsis(t *testing.T) {
	p := parseManual(`Usage: tool [OPTIONS] INPUT [OUTPUT]

Arguments:
  INPUT    Source data
  OUTPUT   Destination
  OTHER    Not a positional slot
`)
	if len(p.arguments) != 2 || p.arguments[1].Name != "OUTPUT" || p.arguments[1].Description != "Destination" {
		t.Fatalf("arguments = %+v", p.arguments)
	}
}

func TestArgumentDefinitionsFollowUsageAndScope(t *testing.T) {
	p := parseManual(`Usage:
  tool --verbose <source>
  tool --output=PATH <target>
  tool --label <label> <source>

Examples:
  <source>   Not a definition
Commands:
  copy
      tool copy <target>

      Copy files.

      <target>   Child target
Options:
  --verbose      Print progress
  --output=PATH  Save results
  --label TEXT   Add a label
Arguments:
  <source>   Original file
  <target>   Destination
  <label>    Value of the label flag
`)
	if len(p.arguments) != 2 || p.arguments[0].Description != "Original file" || p.arguments[1].Description != "Destination" {
		t.Fatalf("unexpected arguments: %+v", p.arguments)
	}
}

func TestMultipleIndentedUsageForms(t *testing.T) {
	p := parseManual("Usage:\n  tool <source>\n  tool <target>\n")
	if p.synopsis != "tool <source>\ntool <target>" {
		t.Fatalf("lost an alternative: %q", p.synopsis)
	}
}

func TestInlineArgumentTable(t *testing.T) {
	root, ok := normalize("tool", domain.SourceManual, "tool(1)", []byte(`SYNOPSIS
    tool command
COMMANDS
  copy
      tool copy INPUT

      Copy the file.

      Arguments:
          INPUT  Source file
`), Complete)
	if !ok {
		t.Fatal("missing parent manual")
	}
	doc, ok := InlineManual(&root, "copy", "tool-copy")
	if !ok || len(doc.Arguments) != 1 || doc.Arguments[0].Description != "Source file" {
		t.Fatalf("inline arguments = %+v", doc.Arguments)
	}
	span := doc.Arguments[0].Excerpt
	if got := doc.Text[span.Start:span.End]; got != "INPUT  Source file" {
		t.Fatalf("inline excerpt = %q", got)
	}
}

func TestReadSuppliedReporter(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", "")
	acq, err := ReadSupplied("reporter", bytes.NewReader(readFixture(t, "reporter.txt")))
	if err != nil {
		t.Fatal(err)
	}
	doc := acq.Document
	if doc.Command != "reporter" || doc.Source != domain.SourceSupplied || doc.Label != "supplied text" {
		t.Fatalf("document provenance = %q %v %q", doc.Command, doc.Source, doc.Label)
	}
	if acq.Completeness != Complete || acq.ViewerOnly() {
		t.Fatalf("completeness %v viewer-only %v", acq.Completeness, acq.ViewerOnly())
	}
	o := findOption(t, doc.Options, "", "--compact")
	if o.Description != "Omit blank lines" || doc.Text[o.Excerpt.Start:o.Excerpt.End] != "--compact    Omit blank lines" {
		t.Fatalf("--compact = %q, excerpt %q", o.Description, doc.Text[o.Excerpt.Start:o.Excerpt.End])
	}
	s.assertNeverRan(t)
}

func TestReadSuppliedEmptyIsMissing(t *testing.T) {
	for _, in := range []string{"", "  \n\t\n", "\x1b[0m\n"} {
		_, err := ReadSupplied("reporter", strings.NewReader(in))
		if m := asMissing(t, err); m.Reason != ReasonEmptyInput || m.Command != "reporter" {
			t.Fatalf("ReadSupplied(%q) = %+v", in, m)
		}
	}
}

func TestReadSuppliedTruncated(t *testing.T) {
	big := strings.Repeat("  --compact    Omit blank lines\n", 100)
	acq, err := readSupplied("reporter", strings.NewReader(big), 64)
	if err != nil {
		t.Fatal(err)
	}
	if acq.Completeness != Truncated || !acq.ViewerOnly() {
		t.Fatalf("completeness %v options %v; truncated text must not be parsed", acq.Completeness, acq.Document.Options)
	}
	if !strings.HasSuffix(acq.Document.Label, "(truncated at 2 MiB)") || len(acq.Document.Text) > 64 {
		t.Fatalf("label %q, %d bytes", acq.Document.Label, len(acq.Document.Text))
	}
}

func TestReadSuppliedReadError(t *testing.T) {
	boom := errors.New("boom")
	_, err := ReadSupplied("reporter", iotest.ErrReader(boom))
	if !errors.Is(err, boom) || errors.Is(err, ErrNoSource) {
		t.Fatalf("err = %v, want the read error, not a missing source", err)
	}
}

func TestReadSuppliedUnparseableOpensViewer(t *testing.T) {
	acq, err := ReadSupplied("tool", bytes.NewReader(readFixture(t, "malformed.txt")))
	if err != nil {
		t.Fatal(err)
	}
	if !acq.ViewerOnly() || acq.Completeness != Complete || !strings.Contains(acq.Document.Text, "--fast") {
		t.Fatalf("acquisition = %+v", acq)
	}
}
