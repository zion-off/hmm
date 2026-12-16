package viewer

import (
	"fmt"
	"strings"

	"github.com/clipperhouse/displaywidth"

	"hmm/internal/domain"
)

// Gutter markers in front of each source row.
const (
	gutterSelected = "> "
	gutterPlain    = "  "
)

const (
	searchPrompt      = "Search: "
	searchPromptShort = "/"
	statusGap         = "  "
	noMatches         = "No matches"
	emptySource       = "(no source text)"
	hintGap           = "   "
)

// View renders the visit as plain text lines: the command and source
// label, the search line with its status, the source rows, and the active
// keys. Secondary text is shortened or dropped on narrow or short
// terminals before any source row is given up.
func (m Model) View() string {
	width := max(m.width, 1)
	height := max(m.height, 1)

	header := TruncateRight(m.headerText(), width)
	search, status := m.searchLines(width)
	footer := m.footerText(width)

	// Keep at least one source row: on a very short terminal drop the
	// footer, then the header, then a separate status line.
	showFooter, showHeader, showStatus := true, true, status != ""
	chrome := func() int {
		n := 1 // the search line is the active input and always shown
		for _, shown := range []bool{showFooter, showHeader, showStatus} {
			if shown {
				n++
			}
		}
		return n
	}
	for _, drop := range []*bool{&showFooter, &showHeader, &showStatus} {
		if chrome()+1 > height {
			*drop = false
		}
	}

	var lines []string
	if showHeader {
		lines = append(lines, header)
	}
	lines = append(lines, search)
	if showStatus {
		lines = append(lines, status)
	}
	if rows := height - chrome(); rows > 0 {
		lines = append(lines, m.bodyRows(width, rows)...)
	}
	if showFooter {
		lines = append(lines, footer)
	}
	return strings.Join(lines, "\n")
}

func (m Model) headerText() string {
	label := m.doc.Label
	if label == "" {
		label = sourceKindLabel(m.doc.Source)
	}
	if m.doc.Command == "" {
		return label
	}
	return m.doc.Command + " - " + label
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

// searchLines renders the active query and the search status. The status
// shares the search line when it fits; otherwise it moves to its own line
// so the query stays visible.
func (m Model) searchLines(width int) (search, status string) {
	prompt := searchPrompt
	if displaywidth.String(prompt)+1 > width {
		prompt = searchPromptShort
	}
	query := TruncateLeft(m.query, width-displaywidth.String(prompt))
	search = prompt + query

	text := m.statusText()
	if text == "" {
		return search, ""
	}
	joined := search + statusGap + text
	if displaywidth.String(joined) <= width {
		return joined, ""
	}
	return search, TruncateRight(text, width)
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

// footerText lists the active keys, dropping the least important hints
// until the rest fit, and shortening the last one if even that is too
// wide.
func (m Model) footerText(width int) string {
	hints := []string{"Esc cancel"}
	if m.mode == ModeEmbedded {
		hints = append(hints, "Ctrl+D back")
	}
	if m.query == "" {
		hints = append(hints, "Up/Down scroll", "Type to search")
	} else {
		hints = append(hints, "Up/Down matches", "Backspace edit")
	}
	// hints are in priority order; display them in reading order.
	for n := len(hints); n > 0; n-- {
		line := strings.Join(reversed(hints[:n]), hintGap)
		if displaywidth.String(line) <= width {
			return line
		}
	}
	return TruncateRight(hints[0], width)
}

func reversed(items []string) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[len(items)-1-i] = item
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
		return []string{TruncateRight(gutterPlain+emptySource, width)}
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
			gutter := gutterPlain
			if i == m.line && j == 0 {
				gutter = gutterSelected
			}
			out = append(out, TruncateRight(gutter+r.text, width))
		}
	}
	return out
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
	return max(width-displaywidth.String(gutterPlain), 1)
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
