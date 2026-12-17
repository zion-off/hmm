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

// maxContentWidth is the widest the view draws, as in the picker. On a
// wider terminal rows, the current-row bar and the key hints stop here,
// so long labels don't stretch across the screen.
const maxContentWidth = 100

// Notices shown in place of, or above, the rows.
const (
	limitationPrefix        = "Cannot explain this line: "
	unavailableSource       = "Source unavailable: no local documentation was found."
	undocumentedTail        = " isn't documented yet; the picker can run its --help probe to read it."
	undocumentedNoProbeTail = " isn't documented yet."
)

// render draws the explanation as lines no wider than the
// terminal: the original line with the selected span marked beneath it,
// unless the marks go under the shell line itself, any notice, the rows
// around the selection, and the active keys. On a short terminal the
// spacer, then rows beyond the selection, then the key hints give way
// before the original line does.
func (m model) render() string {
	width := max(min(m.width, maxContentWidth), 1)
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

// notice explains a rejected line, a missing source, or the part of a
// subcommand chain no documentation covers yet.
func (m model) notice(width int) []string {
	switch {
	case !m.rejection.OK():
		return styleLines(wrapWords(limitationPrefix+viewer.DisplayText(m.rejection.Message), width), theme.Bad().Render)
	case !m.sourceAvailable():
		return styleLines(wrapWords(unavailableSource, width), theme.Faint().Render)
	case m.undocumented != "":
		tail := undocumentedTail
		if !m.probeAvailable {
			tail = undocumentedNoProbeTail
		}
		return styleLines(wrapWords(viewer.DisplayText(m.undocumented+tail), width), theme.Faint().Render)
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

// rowLines renders at most room lines, scrolled so the selection is
// visible, as a text column and a label column. The selected row has the
// pointer and the current-row bar; other labels are faint. An expanded
// selection wraps its whole label under itself, taking lines from the
// rows around it.
func (m model) rowLines(width, room int) []string {
	if len(m.rows) == 0 {
		return nil
	}
	cols := m.columns(width)
	extra := min(max(len(m.expandedLabel(cols))-1, 0), max(room-1, 0))
	shown := min(room-extra, len(m.rows))
	top := max(m.selected-shown+1, 0)

	out := make([]string, 0, room)
	for i := top; i < top+shown; i++ {
		if i == m.selected {
			out = append(out, m.selectedLines(cols, width, extra+1)...)
			continue
		}
		out = append(out, theme.Line(m.rowSegments(m.rows[i], false, cols, m.rowLabel(m.rows[i], cols)), width))
	}
	return out
}

// columns is the row layout at a width: the text column, sized to the
// widest text up to half the room, and what is left for labels, which is
// less than one cell when only the text fits.
type columns struct {
	width int // the whole row
	text  int
	label int
}

func (m model) columns(width int) columns {
	gutter := displaywidth.String(gutterPlain)
	text := 0
	for _, r := range m.rows {
		text = max(text, displaywidth.String(viewer.DisplayText(r.text)))
	}
	text = min(text, max((width-gutter)/2, 1))
	return columns{width: width, text: text, label: width - gutter - text - displaywidth.String(columnGap)}
}

// rowSegments lays out one row line: the pointer or gutter, the text
// padded to its column, and label, faint unless the row is selected.
func (m model) rowSegments(r row, current bool, cols columns, label string) []theme.Segment {
	gutter := displaywidth.String(gutterPlain)
	segs := []theme.Segment{theme.Text(gutterPlain)}
	if current {
		segs = []theme.Segment{theme.Styled(theme.Pointer, theme.PointerStyle()), theme.Text(" ")}
	}
	if cols.label < 1 {
		return append(segs, theme.Text(viewer.TruncateRight(viewer.DisplayText(r.text), cols.width-gutter)))
	}
	text := viewer.TruncateRight(viewer.DisplayText(r.text), cols.text)
	pad := strings.Repeat(" ", cols.text-displaywidth.String(text))
	style := theme.Faint()
	if current {
		style = theme.Plain()
	}
	return append(segs, theme.Text(text+pad+columnGap), theme.Styled(label, style))
}

// rowLabel is a row's label cut to the label column.
func (m model) rowLabel(r row, cols columns) string {
	return viewer.TruncateRight(viewer.DisplayText(r.label), max(cols.label, 0))
}

// selectedLines renders the selected row on the current-row bar: one
// line, or, expanded, its whole label wrapped under the label column in
// at most limit lines, the last cut with "..." when more remains.
func (m model) selectedLines(cols columns, width, limit int) []string {
	r := m.rows[m.selected]
	label := m.expandedLabel(cols)
	if len(label) <= 1 || limit <= 1 {
		return []string{theme.CurrentLine(m.rowSegments(r, true, cols, m.rowLabel(r, cols)), width)}
	}
	out := []string{theme.CurrentLine(m.rowSegments(r, true, cols, label[0]), width)}
	indent := strings.Repeat(" ", width-cols.label)
	for i, l := range label[1:] {
		if len(out) == limit {
			break
		}
		segs := []theme.Segment{theme.Text(indent + l)}
		if len(out) == limit-1 && i < len(label)-2 {
			segs = append(segs, theme.Styled(theme.CutMark, theme.Faint()))
		}
		out = append(out, theme.CurrentLine(segs, width))
	}
	return out
}

// expandedLabel is the selected row's whole label wrapped to the label
// column while expanded, and nothing otherwise.
func (m model) expandedLabel(cols columns) []string {
	if !m.expanded || m.selected >= len(m.rows) || cols.label < 1 {
		return nil
	}
	return wrapWords(viewer.DisplayText(m.rows[m.selected].label), cols.label)
}

// labelCut reports whether the selected row's label doesn't fit its
// column, so expanding it shows more.
func (m model) labelCut(cols columns) bool {
	if m.selected >= len(m.rows) || cols.label < 1 {
		return false
	}
	return displaywidth.String(viewer.DisplayText(m.rows[m.selected].label)) > cols.label
}

// footer lists the active keys, dropping the least important until the
// rest fit.
func (m model) footer(width int) string {
	width -= len(gutterPlain)
	// priority order: the ways out come first
	cancel := theme.Key{Key: "esc", Action: "cancel"}
	keys := []theme.Key{cancel, {Key: "enter", Action: "close"}}
	if m.sourceAvailable() {
		keys = append(keys, theme.Key{Key: "ctrl+d", Action: "source"})
	}
	if m.expanded {
		keys = append(keys, theme.Key{Key: "shift+←", Action: "less"})
	} else if m.labelCut(m.columns(width)) {
		keys = append(keys, theme.Key{Key: "shift+→", Action: "more"})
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
			return gutterPlain + theme.Help(shown)
		}
	}
	return theme.Line([]theme.Segment{theme.Styled(gutterPlain, theme.Plain()), theme.Styled(cancel.Key+" "+cancel.Action, theme.Faint())}, width+len(gutterPlain))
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
