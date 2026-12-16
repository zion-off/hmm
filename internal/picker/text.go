package picker

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

// ellipsis marks text shortened to fit the width.
const ellipsis = "..."

// displayText makes user and source text safe to print: control
// characters become '?', so input is shown as text and never interpreted
// as a terminal control.
func displayText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return '?'
		}
		return r
	}, s)
}

func textWidth(s string) int {
	return displaywidth.String(s)
}

// truncateRight keeps the start of s within width cells, marking the cut.
func truncateRight(s string, width int) string {
	if textWidth(s) <= width {
		return s
	}
	if width <= len(ellipsis) {
		return cutWidth(s, width)
	}
	return cutWidth(s, width-len(ellipsis)) + ellipsis
}

// truncateLeft keeps the end of s within width cells, so the most recent
// input stays visible.
func truncateLeft(s string, width int) string {
	if textWidth(s) <= width {
		return s
	}
	runes := []rune(s)
	keep := max(width-len(ellipsis), 0)
	w := 0
	i := len(runes)
	for i > 0 && w+displaywidth.Rune(runes[i-1]) <= keep {
		i--
		w += displaywidth.Rune(runes[i])
	}
	if width <= len(ellipsis) {
		return string(runes[i:])
	}
	return ellipsis + string(runes[i:])
}

// cutWidth returns the longest prefix of s that fits width cells.
func cutWidth(s string, width int) string {
	w := 0
	for i, r := range s {
		rw := displaywidth.Rune(r)
		if w+rw > width {
			return s[:i]
		}
		w += rw
	}
	return s
}

// wrap breaks text into lines of at most width cells, breaking at spaces
// where possible and inside a word otherwise. Continuation lines start
// with indent. Every line receives at least one character, so very small
// widths still progress.
func wrap(text string, width int, indent string) []string {
	width = max(width, 1)
	if textWidth(indent) >= width {
		indent = ""
	}
	var lines []string
	line, hasWord := "", false
	for _, word := range strings.Fields(text) {
		if hasWord && textWidth(line)+1+textWidth(word) > width {
			lines = append(lines, line)
			line, hasWord = indent, false
		}
		if hasWord {
			line += " "
		}
		line += word
		hasWord = true
		for textWidth(line) > width {
			head := cutWidth(line, width)
			if len(head) <= len(indent) {
				_, size := utf8.DecodeRuneInString(line[len(indent):])
				head = line[:len(indent)+size]
			}
			lines = append(lines, head)
			line = indent + line[len(head):]
		}
	}
	return append(lines, line)
}

// pad extends s with spaces to width cells.
func pad(s string, width int) string {
	if w := textWidth(s); w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
}

// hardWrap splits s into lines of at most width cells without touching
// its spaces, so exact text such as a composed command keeps every
// character. Continuation lines start with indent.
func hardWrap(s string, width int, indent string) []string {
	width = max(width, 1)
	if textWidth(indent) >= width {
		indent = ""
	}
	var lines []string
	line := ""
	for _, r := range s {
		if line != "" && line != indent && textWidth(line)+displaywidth.Rune(r) > width {
			lines = append(lines, line)
			line = indent
		}
		line += string(r)
	}
	return append(lines, line)
}
