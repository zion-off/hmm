package discovery

import (
	"strings"

	"hmm/internal/domain"
)

// normalize sanitizes raw source bytes into one document. Only complete
// text is parsed: incomplete output is shown for reading but never
// treated as verified syntax, so it carries no options. It returns false
// when the source has no readable text.
func normalize(command string, kind domain.SourceKind, label string, raw []byte, c Completeness) (domain.Document, bool) {
	text := sanitize(raw)
	if strings.TrimSpace(text) == "" {
		return domain.Document{}, false
	}
	doc := domain.Document{
		Command: command,
		Source:  kind,
		Label:   label + incompleteSuffix(c),
		Text:    text,
	}
	if c == Complete {
		p := parse(text)
		doc.Purpose, doc.Synopsis, doc.Options = p.purpose, p.synopsis, p.options
		doc.Subcommands = p.subcommands
		doc.Arguments = p.arguments
	}
	return doc, true
}

// incompleteSuffix labels a failed or partial source for display.
func incompleteSuffix(c Completeness) string {
	switch c {
	case TimedOut:
		return " (timed out; incomplete)"
	case Truncated:
		return " (truncated at 2 MiB)"
	case ExitFailed:
		return " (exited with an error)"
	}
	return ""
}
