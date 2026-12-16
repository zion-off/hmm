package explain

import (
	"strings"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"

	"hmm/internal/domain"
	"hmm/internal/viewer"
)

// Plain-text markers: they need no color, so they stay visible under
// NO_COLOR and on any terminal.
const (
	gutterSelected = "> "
	gutterPlain    = "  "
	columnGap      = "  "
	hintGap        = "   "
	spanMarker     = "^"
)

// Notices shown in place of, or above, the rows.
const (
	limitationPrefix  = "Cannot explain this line: "
	unavailableSource = "Source unavailable: no local documentation was found."
)

// Key hints, in reading order.
const (
	hintInspect = "Up/Down inspect"
	hintSource  = "Ctrl+D source"
	hintClose   = "Enter close"
	hintCancel  = "Esc cancel"
)

// render draws the explanation as plain text lines no wider than the
// terminal: the original line with the selected span marked beneath it,
// any notice, the rows around the selection, and the active keys. On a
// short terminal the spacer, then rows beyond the selection, then the
// key hints give way before the original line does.
func (m model) render() string {
	width := max(m.width, 1)
	height := max(m.height, 1)

	lines := m.lineBlock(width)
	lines = append(lines, m.notice(width)...)

	showSpacer, showFooter := true, true
	room := height - len(lines) - 2
	if room < 1 {
		showSpacer = false
		room++
	}
	if room < 1 {
		showFooter = false
		room++
	}
	lines = append(lines, m.rowLines(width, max(room, 1))...)
	if showSpacer {
		lines = append(lines, "")
	}
	if showFooter {
		lines = append(lines, m.footer(width))
	}
	return strings.Join(lines, "\n")
}

// highlight returns the span of the selected row, or an empty span when
// nothing is selected.
func (m model) highlight() domain.Span {
	if m.selected < len(m.rows) {
		return m.rows[m.selected].span
	}
	return domain.Span{}
}

// lineBlock wraps the original line to the width and puts a marker row
// under each wrapped row, with markers beneath the cells of the selected
// span. Every wrapped row has a marker row, blank when nothing on it is
// selected, so the layout does not shift as the selection moves.
func (m model) lineBlock(width int) []string {
	span := m.highlight()
	cells := cellsOf(m.line.Text)
	var out []string
	for _, r := range wrapCells(cells, width) {
		var text, marks strings.Builder
		for _, c := range cells[r.start:r.end] {
			text.WriteString(c.text)
			mark := " "
			if c.start < span.End && c.end > span.Start {
				mark = spanMarker
			}
			marks.WriteString(strings.Repeat(mark, c.width))
		}
		out = append(out, text.String(), strings.TrimRight(marks.String(), " "))
	}
	return out
}

// cellRange is a half-open range of cells shown on one row.
type cellRange struct {
	start int
	end   int
}

// wrapCells breaks cells into rows no wider than width, after the last
// space that fits when there is one and between any two cells otherwise.
// Every row holds at least one cell, and an empty line is one empty row.
func wrapCells(cells []cell, width int) []cellRange {
	if len(cells) == 0 {
		return []cellRange{{}}
	}
	var rows []cellRange
	start, used, lastSpace := 0, 0, -1
	for i := 0; i < len(cells); i++ {
		c := cells[i]
		if used > 0 && used+c.width > width {
			end := i
			if lastSpace >= start {
				end = lastSpace + 1
			}
			rows = append(rows, cellRange{start, end})
			start, used, lastSpace = end, 0, -1
			i = end - 1
			continue
		}
		if c.text == " " {
			lastSpace = i
		}
		used += c.width
	}
	return append(rows, cellRange{start, len(cells)})
}

// notice explains a rejected line or a missing source.
func (m model) notice(width int) []string {
	switch {
	case !m.rejection.OK():
		return wrapWords(limitationPrefix+viewer.DisplayText(m.rejection.Message), width)
	case !m.sourceAvailable():
		return wrapWords(unavailableSource, width)
	default:
		return nil
	}
}

// rowLines renders at most room rows, scrolled so the selection is
// visible, as a text column and a label column.
func (m model) rowLines(width, room int) []string {
	if len(m.rows) == 0 {
		return nil
	}
	room = min(room, len(m.rows))
	top := max(m.selected-room+1, 0)

	gutter := displaywidth.String(gutterPlain)
	column := 0
	for _, r := range m.rows {
		column = max(column, displaywidth.String(viewer.DisplayText(r.text)))
	}
	column = min(column, max((width-gutter)/2, 1))
	labelWidth := width - gutter - column - displaywidth.String(columnGap)

	out := make([]string, 0, room)
	for i := top; i < top+room; i++ {
		r := m.rows[i]
		prefix := gutterPlain
		if i == m.selected {
			prefix = gutterSelected
		}
		var line string
		if labelWidth < 1 {
			line = prefix + viewer.TruncateRight(viewer.DisplayText(r.text), width-gutter)
		} else {
			text := viewer.TruncateRight(viewer.DisplayText(r.text), column)
			pad := strings.Repeat(" ", column-displaywidth.String(text))
			line = prefix + text + pad + columnGap + viewer.TruncateRight(viewer.DisplayText(r.label), labelWidth)
		}
		out = append(out, viewer.TruncateRight(line, width))
	}
	return out
}

// footer lists the active keys, dropping the least important hints until
// the rest fit.
func (m model) footer(width int) string {
	// priority order: the ways out come first
	hints := []string{hintCancel, hintClose}
	if m.sourceAvailable() {
		hints = append(hints, hintSource)
	}
	if len(m.rows) > 1 {
		hints = append(hints, hintInspect)
	}
	for n := len(hints); n > 0; n-- {
		shown := make([]string, n)
		for i := range n {
			shown[n-1-i] = hints[i]
		}
		line := gutterPlain + strings.Join(shown, hintGap)
		if displaywidth.String(line) <= width {
			return line
		}
	}
	return viewer.TruncateRight(hints[0], width)
}

// cell is one rune of the original line as displayed: its printable text,
// its width in terminal cells, and the original bytes it came from.
type cell struct {
	text  string
	width int
	start int
	end   int
}

// cellsOf lays out text for display, one cell per rune shown the way
// viewer.DisplayText shows it, so user input is always shown as text and
// never interpreted by the terminal.
func cellsOf(text string) []cell {
	cells := make([]cell, 0, len(text))
	for i := range text {
		_, size := utf8.DecodeRuneInString(text[i:])
		shown := viewer.DisplayText(text[i : i+size])
		r, _ := utf8.DecodeRuneInString(shown)
		cells = append(cells, cell{text: shown, width: displaywidth.Rune(r), start: i, end: i + size})
	}
	return cells
}

// wrapWords breaks text into rows no wider than width, between words when
// possible and inside a word that is wider than a row.
func wrapWords(text string, width int) []string {
	var rows []string
	current := ""
	for _, word := range strings.Fields(text) {
		candidate := word
		if current != "" {
			candidate = current + " " + word
		}
		if displaywidth.String(candidate) <= width {
			current = candidate
			continue
		}
		if current != "" {
			rows = append(rows, current)
		}
		current = word
		for displaywidth.String(current) > width {
			head := truncateNoEllipsis(current, width)
			if head == "" {
				break
			}
			rows = append(rows, head)
			current = current[len(head):]
		}
	}
	if current != "" {
		rows = append(rows, current)
	}
	return rows
}

// truncateNoEllipsis returns the longest prefix of text no wider than
// width cells, and at least one rune so callers always progress.
func truncateNoEllipsis(text string, width int) string {
	used := 0
	for i, r := range text {
		w := displaywidth.Rune(r)
		if used+w > width && i > 0 {
			return text[:i]
		}
		used += w
	}
	return text
}
