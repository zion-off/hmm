package viewer

import (
	"sort"
	"strings"

	"github.com/clipperhouse/displaywidth"
)

// Plain-text match markers. They need no color or special font, so they
// stay visible under NO_COLOR and on any terminal.
const (
	markOpen  = "[["
	markClose = "]]"
)

// ellipsis marks text shortened to fit the width.
const ellipsis = "..."

// wrapLine breaks one display line into rows no wider than width cells,
// surrounding matched text with markers. Rows break after a space when
// one is available and inside a word otherwise. A match that crosses a
// row boundary is closed at the end of the row and reopened on the next,
// so every row reads on its own. An empty line yields one empty row, and
// a row always receives at least one rune so very small widths still
// progress.
func wrapLine(line []rune, matches []match, width int) []row {
	if len(line) == 0 {
		return []row{{}}
	}
	var rows []row
	for start := 0; start < len(line); {
		end, next := rowBounds(line, matches, start, width)
		rows = append(rows, renderRow(line, matches, start, end))
		start = next
	}
	return rows
}

// row is one rendered display row of a source line.
type row struct {
	text   string
	marked bool // the row contains at least one marked match
}

// rowBounds returns the end of the row beginning at start and where the
// following row begins. They differ only when the row ends at a space
// that is consumed by the line break.
func rowBounds(line []rune, matches []match, start, width int) (end, next int) {
	fragment := displaywidth.String(markOpen) + displaywidth.String(markClose)
	col := 0
	lastSpace := -1 // last space after the row's first word began
	inWord := false
	k := firstMatchEndingAfter(matches, start)
	i := start
	for ; i < len(line); i++ {
		for k < len(matches) && matches[k].end <= i {
			k++
		}
		w := displaywidth.Rune(line[i])
		if w > 0 && k < len(matches) && startsFragment(matches[k], start, i) {
			w += fragment
		}
		if i > start && col+w > width {
			break
		}
		col += w
		switch {
		case line[i] != ' ':
			inWord = true
		case inWord:
			lastSpace = i
		}
	}
	switch {
	case i == len(line):
		return i, i
	case line[i] == ' ':
		return i, i + 1
	case lastSpace > start:
		return lastSpace + 1, lastSpace + 1
	default:
		return i, i
	}
}

// firstMatchEndingAfter returns the index of the first match that ends
// after rune i, or len(matches) when none does. Matches are sorted and do
// not overlap, so no earlier match can cover rune i or anything after it.
func firstMatchEndingAfter(matches []match, i int) int {
	return sort.Search(len(matches), func(k int) bool { return matches[k].end > i })
}

// startsFragment reports whether a marked fragment opens at rune i of a
// row beginning at start, given mt, the first match that ends after i: at
// the start of the match, or at the start of the row when the match
// continues from the previous one.
func startsFragment(mt match, start, i int) bool {
	return mt.start == i || (i == start && mt.start < i)
}

// renderRow writes runes [start, end) of line with markers around the
// parts that fall inside matches.
func renderRow(line []rune, matches []match, start, end int) row {
	var b strings.Builder
	open := false
	marked := false
	next := firstMatchEndingAfter(matches, start)
	for i := start; i < end; i++ {
		for next < len(matches) && matches[next].end <= i {
			next++
		}
		inMatch := next < len(matches) && matches[next].start <= i
		if open && !inMatch {
			b.WriteString(markClose)
			open = false
		}
		if inMatch && !open {
			b.WriteString(markOpen)
			open = true
			marked = true
		}
		b.WriteRune(line[i])
	}
	if open {
		b.WriteString(markClose)
	}
	// Spaces left at a row end by wrapping are invisible; marked spaces
	// end in a marker and are kept.
	return row{text: strings.TrimRight(b.String(), " "), marked: marked}
}

// truncateRight shortens text to width cells, marking the cut with an
// ellipsis when there is room for one.
func truncateRight(text string, width int) string {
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

// truncateLeft keeps the end of text within width cells, marking the cut
// with a leading ellipsis when there is room. It keeps the most recently
// typed part of an input visible.
func truncateLeft(text string, width int) string {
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
