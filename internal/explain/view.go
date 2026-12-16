package explain

import (
	"strings"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"

	"hmm/internal/domain"
	"hmm/internal/theme"
	"hmm/internal/viewer"
)

// The span marker and the pointer differ in shape as well as color, so
// the view reads the same under NO_COLOR.
const (
	gutterPlain = "  "
	columnGap   = "  "
	spanMarker  = "^"
)

// Notices shown in place of, or above, the rows.
const (
	limitationPrefix  = "Cannot explain this line: "
	unavailableSource = "Source unavailable: no local documentation was found."
)

// render draws the explanation as lines no wider than the
// terminal: the original line with the selected span marked beneath it,
// unless the marks go under the shell line itself, any notice, the rows
// around the selection, and the active keys. On a short terminal the
// spacer, then rows beyond the selection, then the key hints give way
// before the original line does.
func (m model) render() string {
	width := max(m.width, 1)
	height := max(m.height, 1)

	var lines []string
	if m.marks == nil {
		lines = m.lineBlock(width)
	}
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
// span, which is also drawn in the match color. Under NO_COLOR the
// markers alone show the span, so the line itself stays unstyled text.
// Every wrapped row has a
// marker row, blank when nothing on it is selected, so the layout does
// not shift as the selection moves.
func (m model) lineBlock(width int) []string {
	span := m.highlight()
	cells := cellsOf(m.line.Text)
	var out []string
	for _, r := range wrapCells(cells, width) {
		text, marks := markCells(cells[r.start:r.end], span)
		out = append(out, theme.Line(text, width), markerRow(marks))
	}
	return out
}

// lineMarks is the marker row for the whole line, as written under the
// shell line in the terminal's color profile.
func (m model) lineMarks() string {
	_, marks := markCells(cellsOf(m.line.Text), m.highlight())
	return theme.ForProfile(markerRow(marks), m.profile.Profile)
}

// markCells draws cells with the ones in span in the match color, and
// the plain marker row with markers beneath those cells.
func markCells(cells []cell, span domain.Span) ([]theme.Segment, string) {
	selected := theme.MatchCurrent()
	text := make([]theme.Segment, 0, len(cells))
	var marks strings.Builder
	for _, c := range cells {
		mark := " "
		style := theme.Plain()
		if c.start < span.End && c.end > span.Start {
			mark = spanMarker
			style = selected
		}
		text = append(text, theme.Styled(c.text, style))
		marks.WriteString(strings.Repeat(mark, c.width))
	}
	return text, marks.String()
}

// markerRow draws a row of span markers in the pointer color, without
// trailing spaces.
func markerRow(marks string) string {
	marks = strings.TrimRight(marks, " ")
	run := strings.TrimLeft(marks, " ")
	if run == "" {
		return ""
	}
	return marks[:len(marks)-len(run)] + theme.PointerStyle().Render(run)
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
		return styleLines(wrapWords(limitationPrefix+viewer.DisplayText(m.rejection.Message), width), theme.Bad().Render)
	case !m.sourceAvailable():
		return styleLines(wrapWords(unavailableSource, width), theme.Faint().Render)
	default:
		return nil
	}
}

func styleLines(lines []string, style func(...string) string) []string {
	for i, l := range lines {
		lines[i] = style(l)
	}
	return lines
}

// rowLines renders at most room rows, scrolled so the selection is
// visible, as a text column and a label column. The selected row has the
// pointer and the current-row bar; other labels are faint.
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
		current := i == m.selected
		segs := []theme.Segment{theme.Text(gutterPlain)}
		if current {
			segs = []theme.Segment{theme.Styled(theme.Pointer, theme.PointerStyle()), theme.Text(" ")}
		}
		if labelWidth < 1 {
			segs = append(segs, theme.Text(viewer.TruncateRight(viewer.DisplayText(r.text), width-gutter)))
		} else {
			text := viewer.TruncateRight(viewer.DisplayText(r.text), column)
			pad := strings.Repeat(" ", column-displaywidth.String(text))
			label := theme.Styled(viewer.TruncateRight(viewer.DisplayText(r.label), labelWidth), theme.Faint())
			if current {
				label.Style = theme.Plain()
			}
			segs = append(segs, theme.Text(text+pad+columnGap), label)
		}
		if current {
			out = append(out, theme.CurrentLine(segs, width))
			continue
		}
		out = append(out, theme.Line(segs, width))
	}
	return out
}

// footer lists the active keys, dropping the least important until the
// rest fit.
func (m model) footer(width int) string {
	// priority order: the ways out come first
	cancel := theme.Key{Key: "esc", Action: "cancel"}
	keys := []theme.Key{cancel, {Key: "enter", Action: "close"}}
	if m.sourceAvailable() {
		keys = append(keys, theme.Key{Key: "ctrl+d", Action: "source"})
	}
	if len(m.rows) > 1 {
		keys = append(keys, theme.Key{Key: "↑/↓", Action: "inspect"})
	}
	for n := len(keys); n > 0; n-- {
		shown := make([]theme.Key, n)
		for i := range n {
			shown[n-1-i] = keys[i]
		}
		if theme.HelpWidth(shown) <= width {
			return theme.Help(shown)
		}
	}
	return theme.Line([]theme.Segment{theme.Styled(cancel.Key+" "+cancel.Action, theme.Faint())}, width)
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
