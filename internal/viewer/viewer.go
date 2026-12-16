// Package viewer is the inline, read-only documentation viewer. It shows
// a document's sanitized source, searches it for literal text, and
// reports when the visit ends. It never inserts or accepts text.
//
// Calling views embed a Model while the viewer is open: they construct a
// fresh Model for each visit, forward every message to Update, render
// View, and check Outcome after each update. Their own state stays in
// their own model, untouched by the visit, so returning restores it.
package viewer

import (
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"hmm/internal/domain"
)

// Mode says whether there is a calling view to return to.
type Mode uint8

const (
	// ModeEmbedded is a visit opened from the picker or Explain view.
	// Ctrl+D returns to that view.
	ModeEmbedded Mode = iota
	// ModeViewerOnly is a session with nothing parsed. There is no view
	// to return to, so Ctrl+D is inactive and not offered.
	ModeViewerOnly
)

// Outcome is how the visit stands after the latest update.
type Outcome uint8

const (
	// OutcomeViewing means the visit continues.
	OutcomeViewing Outcome = iota
	// OutcomeReturn asks the caller to restore the view that opened the
	// viewer, with that view's own state intact.
	OutcomeReturn
	// OutcomeCancel asks the caller to cancel the whole session without
	// output or edits.
	OutcomeCancel
)

// Default size used until the first window size message arrives.
const (
	defaultWidth  = 80
	defaultHeight = 20
)

// Model is the viewer's state for one visit. The zero value is an empty
// viewer; use New to show a document.
type Model struct {
	doc     domain.Document
	src     source
	mode    Mode
	outcome Outcome

	query   string
	matches []int // indexes of lines containing the query, ascending
	line    int   // selected line
	origin  int   // line a search starts from and returns to when cleared

	width  int
	height int
}

// New opens a visit showing doc's sanitized source at start with an
// empty query.
func New(doc domain.Document, start Start, mode Mode) Model {
	src := newSource(doc.Text)
	line := start.line(doc.Text, src)
	return Model{
		doc:    doc,
		src:    src,
		mode:   mode,
		line:   line,
		origin: line,
		width:  defaultWidth,
		height: defaultHeight,
	}
}

// WithSize returns the model laid out for the given number of terminal
// columns and the rows the caller allots to the viewer.
func (m Model) WithSize(width, height int) Model {
	m.width = width
	m.height = height
	return m
}

// Query returns the current search text.
func (m Model) Query() string {
	return m.query
}

// SelectedLine returns the zero-based index of the selected source line:
// the current match while searching, otherwise the line at the top of
// the view.
func (m Model) SelectedLine() int {
	return m.line
}

// Outcome reports whether the visit continues, returns to the caller, or
// cancels the session.
func (m Model) Outcome() Outcome {
	return m.outcome
}

// Mode reports whether the visit can return to a calling view.
func (m Model) Mode() Mode {
	return m.mode
}

// Update applies one Bubble Tea message. It never returns a command: the
// caller decides what to do with the outcome.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	return m.apply(translate(msg)), nil
}

func (m Model) apply(a action) Model {
	if a.kind == actionResize {
		return m.WithSize(a.width, a.height)
	}
	if m.outcome != OutcomeViewing {
		return m
	}
	switch a.kind {
	case actionType:
		if len(m.query) == 0 {
			m.origin = m.line
		}
		m.query += a.text
		m = m.research()
	case actionBackspace:
		if len(m.query) > 0 {
			_, size := utf8.DecodeLastRuneInString(m.query)
			m.query = m.query[:len(m.query)-size]
			m = m.research()
		}
	case actionUp:
		m = m.move(-1)
	case actionDown:
		m = m.move(1)
	case actionReturn:
		if m.mode == ModeEmbedded {
			m.outcome = OutcomeReturn
		}
	case actionCancel:
		m.outcome = OutcomeCancel
	}
	return m
}

// research recomputes the matching lines after the query changed and
// selects the first match at or after the search origin, wrapping to the
// first match in the source. With no query, or no match, the selection
// goes back to the origin.
func (m Model) research() Model {
	m.matches = matchingLines(m.src.lines, []rune(m.query))
	m.line = m.origin
	if len(m.matches) == 0 {
		return m
	}
	m.line = m.matches[0]
	for _, l := range m.matches {
		if l >= m.origin {
			m.line = l
			break
		}
	}
	return m
}

// move steps to the adjacent matching line while searching, or scrolls
// one line when the query is empty. Movement stops at either end.
func (m Model) move(step int) Model {
	if len(m.query) == 0 {
		m.line = clamp(m.line+step, 0, max(len(m.src.lines)-1, 0))
		return m
	}
	if step > 0 {
		for _, l := range m.matches {
			if l > m.line {
				m.line = l
				return m
			}
		}
		return m
	}
	for i := len(m.matches) - 1; i >= 0; i-- {
		if m.matches[i] < m.line {
			m.line = m.matches[i]
			return m
		}
	}
	return m
}

func clamp(v, lo, hi int) int {
	return min(max(v, lo), hi)
}
