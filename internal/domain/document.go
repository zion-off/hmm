package domain

// Document is the normalized snapshot for one command: sanitized text,
// provenance, and the options parsed from that text in source order.
// Excerpt spans refer to Text.
type Document struct {
	Command  string
	Source   SourceKind
	Label    string   // human-readable source label, such as "grep(1)"
	Text     string   // sanitized text
	Purpose  string   // optional one-line purpose
	Synopsis string   // optional usage synopsis
	Examples []string // display-only examples from enhancements
	Options  []Option
}
