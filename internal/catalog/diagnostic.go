package catalog

import (
	"strconv"
	"strings"
)

// Origin says which layer an enhancement file belongs to.
type Origin uint8

const (
	// OriginBundled is a file embedded in the binary under data/.
	OriginBundled Origin = iota + 1
	// OriginUser is a file read from the user's enhancements directory.
	OriginUser
)

// Fallback states what still applies after a file was discarded.
type Fallback uint8

const (
	// FallbackNone means no other enhancements apply: the document keeps
	// only its documented options.
	FallbackNone Fallback = iota
	// FallbackBundled means the user file was discarded and bundled
	// enhancements still apply.
	FallbackBundled
	// FallbackUser means the bundled file was discarded and the user's
	// enhancements still apply.
	FallbackUser
)

// Diagnostic describes one enhancement file that was discarded as a unit.
// It never contains file contents: Field names schema keys only, and
// Reason is fixed text chosen by this package. The entry point decides
// whether and where to print it.
type Diagnostic struct {
	Origin   Origin
	Path     string // file path, or the bundled file's location in the source tree
	Line     int    // 1-based; 0 when unknown
	Field    string // schema path such as "enhancements[2].flag"; empty when unknown
	Reason   string
	Fallback Fallback
}

// diagnosticFor locates a schema violation in one file.
func diagnosticFor(origin Origin, displayPath string, ferr *fieldError) Diagnostic {
	return Diagnostic{Origin: origin, Path: displayPath, Line: ferr.line, Field: ferr.field, Reason: ferr.reason}
}

// String renders the diagnostic as one concise line, for example
// "/home/me/.config/hmm/enhancements/grep.yaml:4: enhancements[0].common:
// must be true or false; using bundled enhancements".
func (d Diagnostic) String() string {
	var b strings.Builder
	b.WriteString(d.Path)
	if d.Line > 0 {
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(d.Line))
	}
	b.WriteString(": ")
	if d.Field != "" {
		b.WriteString(d.Field)
		b.WriteString(": ")
	}
	b.WriteString(d.Reason)
	b.WriteString("; ")
	b.WriteString(d.Fallback.String())
	return b.String()
}

// String describes the fallback for a diagnostic line.
func (f Fallback) String() string {
	switch f {
	case FallbackBundled:
		return "using bundled enhancements"
	case FallbackUser:
		return "skipping bundled enhancements; user enhancements still apply"
	default:
		return "using documented options without enhancements"
	}
}
