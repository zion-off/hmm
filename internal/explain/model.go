package explain

import (
	tea "charm.land/bubbletea/v2"

	linectx "hmm/internal/context"
	"hmm/internal/domain"
	"hmm/internal/theme"
	"hmm/internal/viewer"
)

// state is where the session stands.
type state uint8

const (
	stateOpen state = iota
	stateClosed
	stateCancelled
)

// Default size used until the first window size message arrives.
const (
	defaultWidth  = 80
	defaultHeight = 24
)

// model is the explanation view. Its rows and the original line never
// change during a session; only the selection, the size and whether the
// embedded viewer is open do.
type model struct {
	line      domain.Line
	rows      []row
	rejection linectx.Rejection
	doc       *domain.Document

	selected int
	width    int
	height   int
	state    state

	viewing bool
	viewer  viewer.Model
}

func newModel(s Session) model {
	m := model{
		line:      s.Line,
		rejection: s.Rejection,
		doc:       s.Doc,
		width:     defaultWidth,
		height:    defaultHeight,
	}
	if s.Rejection.OK() {
		m.rows = buildRows(s.Resolved, s.Doc)
		m.selected = initialRow(m.rows, s.Mode, s.Line.Cursor, s.Resolved.Line.Tokens)
	}
	return m
}

// sourceAvailable reports whether Ctrl+D can open the viewer.
func (m model) sourceAvailable() bool {
	return m.doc != nil
}

func (m model) outcome() Outcome {
	if m.state == stateClosed {
		return OutcomeClosed
	}
	return OutcomeCancelled
}

func (m model) Init() tea.Cmd {
	return nil
}

// Update forwards input to the embedded viewer while it is open, and
// otherwise applies it to the explanation. It quits once the session is
// closed or cancelled.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.viewing {
		m = m.updateViewer(msg)
	} else {
		m = m.apply(translate(msg))
	}
	if m.state != stateOpen {
		return m, tea.Quit
	}
	return m, nil
}

func (m model) updateViewer(msg tea.Msg) model {
	if a := translate(msg); a.kind == actionResize {
		m.width, m.height = a.width, a.height
	}
	m.viewer, _ = m.viewer.Update(msg)
	switch m.viewer.Outcome() {
	case viewer.OutcomeReturn:
		m.viewing = false
	case viewer.OutcomeCancel:
		m.viewing = false
		m.state = stateCancelled
	case viewer.OutcomeViewing:
	}
	return m
}

func (m model) apply(a action) model {
	switch a.kind {
	case actionResize:
		m.width, m.height = a.width, a.height
	case actionUp:
		m.selected = max(m.selected-1, 0)
	case actionDown:
		m.selected = min(m.selected+1, max(len(m.rows)-1, 0))
	case actionSource:
		if m.sourceAvailable() {
			m.viewer = viewer.New(*m.doc, m.selectedSource(), viewer.ModeEmbedded).WithSize(m.width, m.height)
			m.viewing = true
		}
	case actionClose:
		m.state = stateClosed
	case actionCancel:
		m.state = stateCancelled
	case actionIgnore:
	}
	return m
}

// selectedSource is where a viewer visit starts: the selected row's
// excerpt when one is known, otherwise the beginning of the source.
func (m model) selectedSource() viewer.Start {
	if m.selected < len(m.rows) {
		return m.rows[m.selected].source
	}
	return viewer.FromBeginning()
}

// View renders the embedded viewer while it is open, the explanation
// otherwise, and nothing once the session has ended so the terminal is
// left as it was found.
func (m model) View() tea.View {
	switch {
	case m.state != stateOpen:
		return tea.NewView("")
	case m.viewing:
		v := tea.NewView(m.viewer.View())
		x, y := m.viewer.Cursor()
		v.Cursor = theme.TextCursor(x, y)
		return v
	default:
		return tea.NewView(m.render())
	}
}
