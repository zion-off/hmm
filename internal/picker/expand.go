package picker

import (
	"strings"

	"hmm/internal/theme"
	"hmm/internal/viewer"
)

// detailWidth is the room for a row's details: what is left of the
// content width after the pointer, the mark and the spelling column.
func (m model) detailWidth(w, col int) int {
	return w - textWidth(cursorOff) - markWidth - col - 2
}

// expandedDetail is a row's whole details wrapped to width: the tag and
// the description with its matches marked, then each warning.
func (m model) expandedDetail(r row, state rowState, width int) [][]segment {
	opt := m.doc.Options[r.option]
	var tag []segment
	switch state {
	case stateLocked:
		tag = []segment{styled("in the line  ", theme.Faint())}
	case stateReadOnly:
		tag = []segment{styled("read-only  ", theme.Faint())}
	}
	runes := []rune(viewer.DisplayText(opt.Description))
	var lines [][]segment
	for i, rr := range wrapRunes(runes, width-segmentsWidth(tag), width) {
		segs := rangeSegments(runes, rr, r.highlights, theme.Plain(), theme.MatchCurrent())
		if i == 0 {
			segs = append(append([]segment{}, tag...), segs...)
		}
		lines = append(lines, segs)
	}
	if len(lines) == 0 && len(tag) > 0 {
		lines = append(lines, tag)
	}
	for _, warning := range opt.Enhancement.Warnings {
		for _, line := range wrap("warning: "+viewer.DisplayText(warning), width, "") {
			lines = append(lines, []segment{styled(line, theme.Bad())})
		}
	}
	return lines
}

// expansionRows is how many rows the expanded description adds below the
// highlighted row, at most the list height less the row itself.
func (m model) expansionRows() int {
	if !m.expanded || m.screen != screenList {
		return 0
	}
	r, ok := m.highlightedRow()
	if !ok {
		return 0
	}
	w := m.contentWidth()
	col, _ := m.spellingColumn(w)
	lines := len(m.expandedDetail(r, m.state(r), max(m.detailWidth(w, col), 1)))
	return min(max(lines-1, 0), max(m.frame().list-1, 0))
}

// expandedRowLines renders the highlighted row with its whole details:
// the first line in the row, the rest aligned under it, all on the
// current-row bar. Lines beyond limit are cut, marked with "...".
func (m model) expandedRowLines(r row, col int, short bool, w, limit int) []string {
	first := m.rowLine(r, true, col, short, w)
	state := m.state(r)
	detail := m.expandedDetail(r, state, max(m.detailWidth(w, col), 1))
	if len(detail) <= 1 || limit <= 1 {
		return []string{first}
	}
	head := m.rowHead(r, state, true, col, short)
	lines := []string{renderCurrent(append(head, detail[0]...), w)}
	indent := plain(strings.Repeat(" ", segmentsWidth(head)))
	for i, segs := range detail[1:] {
		if len(lines) == limit {
			break
		}
		if len(lines) == limit-1 && i < len(detail)-2 {
			segs = append(segs, styled(cutMark, theme.Faint()))
		}
		lines = append(lines, renderCurrent(append([]segment{indent}, segs...), w))
	}
	return lines
}

// truncated reports whether a row's details are cut at width.
func (m model) truncated(r row, state rowState, width int) bool {
	return segmentsWidth(m.rowDetail(r, state, true)) > width
}
