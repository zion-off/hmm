package viewer

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/clipperhouse/displaywidth"

	"hmm/internal/domain"
	"hmm/internal/theme"
)

// gutterWidth is the column in front of each source row: the pointer on
// the selected line's first row, blank otherwise, then a space.
const gutterWidth = 2

const (
	searchPlaceholder = "search the source"
	statusGap         = 2
	noMatches         = "No matches"
	emptySource       = "(no source text)"
)

// View renders the visit as styled lines: the command and source label,
// the search line with its status, the source rows, and the active keys.
// Secondary text is shortened or dropped on narrow or short terminals
// before any source row is given up.
func (m Model) View() string {
	width := max(m.width, 1)
	height := max(m.height, 1)

	header := theme.Line(m.headerSegments(), width)
	search, status := m.searchLines(width)
	footer := m.footerText(width)

	c := chromeFor(height, status != "")

	var lines []string
	if c.header {
		lines = append(lines, header)
	}
	lines = append(lines, search)
	if c.status {
		lines = append(lines, status)
	}
	if rows := height - c.rows(); rows > 0 {
		lines = append(lines, m.bodyRows(width, rows)...)
	}
	if c.footer {
		lines = append(lines, footer)
	}
	return strings.Join(lines, "\n")
}

// Cursor is where the terminal's cursor goes in the view: in the search
// line, after the query.
func (m Model) Cursor() (x, y int) {
	width := max(m.width, 1)
	_, x = m.searchSegments(width)
	_, status := m.searchLines(width)
	if chromeFor(max(m.height, 1), status != "").header {
		y = 1
	}
	return x, y
}

// chrome is which lines besides the source rows the view shows. The
// search line is the active input and always shown.
type chrome struct {
	header, status, footer bool
}

func (c chrome) rows() int {
	n := 1
	for _, shown := range []bool{c.footer, c.header, c.status} {
		if shown {
			n++
		}
	}
	return n
}

// chromeFor keeps at least one source row: on a very short terminal it
// drops the footer, then the header, then a separate status line.
func chromeFor(height int, status bool) chrome {
	c := chrome{header: true, status: status, footer: true}
	for _, drop := range []*bool{&c.footer, &c.header, &c.status} {
		if c.rows()+1 > height {
			*drop = false
		}
	}
	return c
}

// headerSegments are the command in bold and the source label, faint.
func (m Model) headerSegments() []theme.Segment {
	label := m.doc.Label
	if label == "" {
		label = sourceKindLabel(m.doc.Source)
	}
	if m.doc.Command == "" {
		return []theme.Segment{theme.Styled(label, theme.Faint())}
	}
	return []theme.Segment{theme.Styled(m.doc.Command, theme.Bold()), theme.Styled("  "+label, theme.Faint())}
}

// sourceKindLabel names a source kind for display when the document has
// no label of its own.
func sourceKindLabel(kind domain.SourceKind) string {
	switch kind {
	case domain.SourceManual:
		return "manual"
	case domain.SourceSupplied:
		return "supplied documentation"
	case domain.SourceProbe:
		return "help output"
	default:
		return "unknown source"
	}
}

// searchSegments are the prompt and the query, or a placeholder when the
// query is empty, and the cursor's column after the query.
func (m Model) searchSegments(width int) ([]theme.Segment, int) {
	prompt := theme.Styled(theme.PromptMark+" ", theme.Prompt())
	if theme.Width([]theme.Segment{prompt}) >= width {
		prompt.Text = theme.PromptMark
	}
	room := width - theme.Width([]theme.Segment{prompt})
	if m.query == "" {
		segs := []theme.Segment{prompt, theme.Styled(TruncateRight(searchPlaceholder, max(room, 0)), theme.Placeholder())}
		return segs, theme.Width([]theme.Segment{prompt})
	}
	query := theme.Text(TruncateLeft(m.query, max(room-1, 0)))
	segs := []theme.Segment{prompt, query}
	return segs, theme.Width(segs)
}

// searchLines renders the search line and the search status. The status
// sits at the right edge of the search line when it fits; otherwise it
// moves to its own line so the query stays visible.
func (m Model) searchLines(width int) (search, status string) {
	segs, _ := m.searchSegments(width)

	text := m.statusText()
	if text == "" {
		return theme.Line(segs, width), ""
	}
	if gap := width - theme.Width(segs) - displaywidth.String(text); gap >= statusGap {
		segs = append(segs, theme.Text(strings.Repeat(" ", gap)), theme.Styled(text, theme.Info()))
		return theme.Line(segs, width), ""
	}
	return theme.Line(segs, width), theme.Line([]theme.Segment{theme.Styled(text, theme.Info())}, width)
}

func (m Model) statusText() string {
	total := len(m.src.lines)
	switch {
	case total == 0:
		return ""
	case m.query == "":
		return fmt.Sprintf("Line %d/%d", m.line+1, total)
	case len(m.matches) == 0:
		return noMatches
	default:
		return fmt.Sprintf("Match %d/%d", m.matchIndex()+1, len(m.matches))
	}
}

func (m Model) matchIndex() int {
	for i, l := range m.matches {
		if l == m.line {
			return i
		}
	}
	return 0
}

// footerText lists the active keys, dropping the least important until
// the rest fit, and shortening the last one if even that is too wide.
func (m Model) footerText(width int) string {
	keys := []theme.Key{{Key: "esc", Action: "cancel"}}
	if m.mode == ModeEmbedded {
		keys = append(keys, theme.Key{Key: "ctrl+d", Action: "back"})
	}
	if m.query == "" {
		keys = append(keys, theme.Key{Key: "↑/↓", Action: "scroll"}, theme.Key{Key: "type", Action: "to search"})
	} else {
		keys = append(keys, theme.Key{Key: "↑/↓", Action: "matches"}, theme.Key{Key: "backspace", Action: "edit"})
	}
	// keys are in priority order; display them in reading order.
	for n := len(keys); n > 0; n-- {
		if shown := reversed(keys[:n]); theme.HelpWidth(shown) <= width {
			return theme.Help(shown)
		}
	}
	return theme.Line([]theme.Segment{theme.Styled(keys[0].Key+" "+keys[0].Action, theme.Faint())}, width)
}

func reversed(keys []theme.Key) []theme.Key {
	out := make([]theme.Key, len(keys))
	for i, k := range keys {
		out[len(keys)-1-i] = k
	}
	return out
}

// bodyRows renders up to rows source rows starting from the selected
// line, or from the last full page when the selection is near the end.
// When the selected line alone wraps past the view, its leading rows give
// way so the first marked match stays visible.
func (m Model) bodyRows(width, rows int) []string {
	if rows <= 0 {
		return nil
	}
	if len(m.src.lines) == 0 {
		return []string{theme.Line([]theme.Segment{theme.Text(strings.Repeat(" ", gutterWidth)), theme.Styled(emptySource, theme.Faint())}, width)}
	}
	content := m.contentWidth(width)
	first := min(m.line, m.lastPageStart(content, rows))

	var out []string
	for i := first; i < len(m.src.lines) && len(out) < rows; i++ {
		wrapped := m.wrapped(i, content)
		if i == m.line && i == first {
			wrapped = wrapped[m.hiddenRows(wrapped, rows):]
		}
		for j, r := range wrapped {
			if len(out) == rows {
				break
			}
			out = append(out, m.renderRow(r, i == m.line, j == 0, width))
		}
	}
	return out
}

// renderRow draws one source row: the gutter, then the row's parts with
// matches underlined. Rows of the selected line sit on the current-row
// bar, and its first row carries the pointer.
func (m Model) renderRow(r row, selected, first bool, width int) string {
	gutter := theme.Text(strings.Repeat(" ", gutterWidth))
	if selected && first {
		gutter = theme.Styled(theme.Pointer+strings.Repeat(" ", gutterWidth-displaywidth.String(theme.Pointer)), theme.PointerStyle())
	}
	segs := []theme.Segment{gutter}
	for _, p := range r.parts {
		style := theme.Plain()
		if p.match {
			style = matchStyle(selected)
		}
		segs = append(segs, theme.Styled(p.text, style))
	}
	if selected {
		return theme.CurrentLine(segs, width)
	}
	return theme.Line(segs, width)
}

// matchStyle marks matched source text. The underline keeps matches
// visible without color.
func matchStyle(selected bool) lipgloss.Style {
	if selected {
		return theme.MatchCurrent().Underline(true)
	}
	return theme.Match().Underline(true)
}

// hiddenRows returns how many leading rows of the selected line to skip
// so that its first marked row fits within rows.
func (m Model) hiddenRows(wrapped []row, rows int) int {
	for j, r := range wrapped {
		if r.marked {
			return max(j-rows+1, 0)
		}
	}
	return 0
}

func (m Model) contentWidth(width int) int {
	return max(width-gutterWidth, 1)
}

// lastPageStart returns the first line of the final page: the earliest
// line from which every remaining row fits in the view.
func (m Model) lastPageStart(content, rows int) int {
	last := len(m.src.lines) - 1
	used := 0
	for i := last; i >= 0; i-- {
		used += len(m.wrapped(i, content))
		if used > rows {
			return min(i+1, last)
		}
	}
	return 0
}

func (m Model) wrapped(line, content int) []row {
	runes := m.src.lines[line]
	return wrapLine(runes, findMatches(runes, []rune(m.query)), content)
}
