package viewer

import (
	"sort"
	"strings"

	"github.com/clipperhouse/displaywidth"
)

// wrapLine breaks one display line into rows no wider than width cells,
// splitting each row into plain and matched parts. Rows break after a
// space when one is available and inside a word otherwise. A match that
// crosses a row boundary is matched on both rows, so every row reads on
// its own. An empty line yields one empty row, and a row always receives
// at least one rune so very small widths still progress.
func wrapLine(line []rune, matches []match, width int) []row {
	if len(line) == 0 {
		return []row{{}}
	}
	var rows []row
	for start := 0; start < len(line); {
		end, next := rowBounds(line, start, width)
		rows = append(rows, splitRow(line, matches, start, end))
		start = next
	}
	return rows
}

// row is one display row of a source line.
type row struct {
	parts  []part
	marked bool // the row contains at least one matched part
}

// part is a run of a row that is either inside a match or outside one.
type part struct {
	text  string
	match bool
}

// plainText is the row's text without any styling.
func (r row) plainText() string {
	var b strings.Builder
	for _, p := range r.parts {
		b.WriteString(p.text)
	}
	return b.String()
}

// rowBounds returns the end of the row beginning at start and where the
// following row begins. They differ only when the row ends at a space
// that is consumed by the line break.
func rowBounds(line []rune, start, width int) (end, next int) {
	col := 0
	lastSpace := -1 // last space after the row's first word began
	inWord := false
	i := start
	for ; i < len(line); i++ {
		w := displaywidth.Rune(line[i])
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

// splitRow splits runes [start, end) of line into parts inside and
// outside matches.
func splitRow(line []rune, matches []match, start, end int) row {
	var r row
	var b strings.Builder
	inMatch := false
	flush := func() {
		if b.Len() > 0 {
			r.parts = append(r.parts, part{text: b.String(), match: inMatch})
			b.Reset()
		}
	}
	next := firstMatchEndingAfter(matches, start)
	for i := start; i < end; i++ {
		for next < len(matches) && matches[next].end <= i {
			next++
		}
		matched := next < len(matches) && matches[next].start <= i
		if matched != inMatch {
			flush()
			inMatch = matched
		}
		if matched {
			r.marked = true
		}
		b.WriteRune(line[i])
	}
	flush()
	return r.trimTrailingSpaces()
}

// trimTrailingSpaces drops spaces left at the end of a row by wrapping;
// they are invisible. Matched spaces are styled, so they are kept.
func (r row) trimTrailingSpaces() row {
	for len(r.parts) > 0 {
		last := &r.parts[len(r.parts)-1]
		if last.match {
			break
		}
		last.text = strings.TrimRight(last.text, " ")
		if last.text != "" {
			break
		}
		r.parts = r.parts[:len(r.parts)-1]
	}
	return r
}
