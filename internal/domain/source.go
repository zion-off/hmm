package domain

// SourceKind identifies where a document's text came from. The set is
// closed: parse external spellings into these constants once, at the
// acquisition boundary.
type SourceKind uint8

const (
	// SourceManual is a manual resolved through the local man utility.
	SourceManual SourceKind = iota
	// SourceSupplied is text supplied with the invocation, such as
	// documentation piped over standard input.
	SourceSupplied
	// SourceProbe is the output of an explicitly approved help probe.
	SourceProbe
)
