package domain

// Span is a half-open byte range [Start, End) into another value, such as
// a document's sanitized text or a line's original bytes.
type Span struct {
	Start int
	End   int
}
