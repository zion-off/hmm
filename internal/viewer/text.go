package viewer

import (
	"strings"
	"unicode"

	"github.com/clipperhouse/displaywidth"

	"hmm/internal/domain"
)

// ellipsis marks text shortened to fit the width.
const ellipsis = "..."

// DisplayText makes user input safe to print on one row: a tab renders as
// a space, every other control rune and every bidirectional formatting
// character as '?', and each invalid UTF-8 byte as U+FFFD, so input is
// shown as text and never interpreted as a terminal control or reordered
// by an invisible direction override. Manual text keeps its own tab-stop layout in the
// viewer's source.
func DisplayText(text string) string {
	// strings.Map reads each invalid byte as utf8.RuneError and writes
	// it back as the encoded U+FFFD.
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case unicode.IsControl(r), domain.IsBidiControl(r):
			return '?'
		}
		return r
	}, text)
}

// QueryText folds typed or pasted text into one line of plain text for a
// search query: line breaks and tabs become spaces and other control
// characters are dropped.
func QueryText(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, text)
}

// TruncateRight shortens text to width cells, marking the cut with an
// ellipsis when there is room for one.
func TruncateRight(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if displaywidth.String(text) <= width {
		return text
	}
	if width <= len(ellipsis) {
		return displaywidth.TruncateString(text, width, "")
	}
	return displaywidth.TruncateString(text, width, ellipsis)
}

// TruncateLeft keeps the end of text within width cells, marking the cut
// with a leading ellipsis when there is room. It keeps the most recently
// typed part of an input visible.
func TruncateLeft(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if displaywidth.String(text) <= width {
		return text
	}
	prefix := ellipsis
	if width <= len(ellipsis) {
		prefix = ""
	}
	room := width - len(prefix)
	runes := []rune(text)
	used := 0
	start := len(runes)
	for start > 0 {
		w := displaywidth.Rune(runes[start-1])
		if used+w > room {
			break
		}
		used += w
		start--
	}
	return prefix + string(runes[start:])
}
