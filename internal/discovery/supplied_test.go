package discovery

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"testing/iotest"

	"hmm/internal/domain"
)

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
