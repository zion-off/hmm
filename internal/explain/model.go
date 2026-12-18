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
	// undocumented names the end of a subcommand chain no
	// documentation covers yet, when there is one.
	undocumented string
	// probeAvailable says the notice may point at the picker's probe.
	probeAvailable bool

	selected int
	expanded bool // the selected row shows its whole label, wrapped
	width    int
	height   int
	state    state

	viewing bool
	viewer  viewer.Model

	marks   *LineMarks           // widget only; nil repeats the line in the view
	marked  bool                 // marks were drawn at least once
	drawn   string               // the marks the shell line shows now
	pending string               // terminal output still to write
	profile *tea.ColorProfileMsg // the terminal's color profile, once known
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
		if len(s.Resolved.Pending) > 0 {
			words := make([]string, 0, len(s.Resolved.Words)+len(s.Resolved.Pending))
			words = append(words, s.Resolved.Words...)
			words = append(words, s.Resolved.Pending...)
			m.undocumented = linectx.DisplayOf(s.Resolved.Root, words)
			m.probeAvailable = s.ProbeAvailable
		}
	}
	if s.Mode == ModeWidget && s.Marks != nil {
		m.marks = s.Marks
		m.width = s.Marks.Width
		m.height = markedHeight(m, s.Marks.Height)
	}
	return m
}

// sourceAvailable reports whether Ctrl+D can open the viewer.
func (m model) sourceAvailable() bool {
	return m.selectedDocument() != nil
}

func (m model) selectedDocument() *domain.Document {
	if m.selected >= 0 && m.selected < len(m.rows) && m.rows[m.selected].document != nil {
		return m.rows[m.selected].document
	}
	return m.doc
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
	if p, ok := msg.(tea.ColorProfileMsg); ok {
		m.profile = &p
	}
	if m.viewing {
		m = m.updateViewer(msg)
	} else {
		m = m.apply(translate(msg))
	}
	if m.state != stateOpen {
		return m, tea.Quit
	}
	return m.withMarks()
}

// withMarks writes the marks under the shell line when the selection
// they show changed, along with any output still pending. Marks wait for
// the terminal's color profile, since they bypass the renderer.
func (m model) withMarks() (tea.Model, tea.Cmd) {
	out := m.pending
	m.pending = ""
	if m.marks != nil && m.profile != nil {
		if marks := m.lineMarks(); !m.marked || marks != m.drawn {
			m.marked, m.drawn = true, marks
			out += m.marks.Draw(marks)
		}
	}
	if out == "" {
		return m, nil
	}
	return m, tea.Raw(out)
}

// resize applies a terminal size. With marks under the shell line, the
// view keeps the height it was placed with; any other size moves the
// line, so the marks are cleared and the view repeats the line again.
func (m model) resize(width, height int) model {
	if m.marks != nil {
		if width == m.marks.Width && height == m.marks.Height {
			return m
		}
		m.pending += m.marks.Draw("")
		m.marks = nil
	}
	m.width, m.height = width, height
	return m
}

func (m model) updateViewer(msg tea.Msg) model {
	if a := translate(msg); a.kind == actionResize {
		m = m.resize(a.width, a.height)
		m.viewer = m.viewer.WithSize(m.width, m.height)
		return m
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
		m = m.resize(a.width, a.height)
	case actionUp:
		m.selected = max(m.selected-1, 0)
	case actionDown:
		m.selected = min(m.selected+1, max(len(m.rows)-1, 0))
	case actionSource:
		if doc := m.selectedDocument(); doc != nil {
			m.viewer = viewer.New(*doc, m.selectedSource(), viewer.ModeEmbedded).WithSize(m.width, m.height)
			m.viewing = true
		}
	case actionExpand:
		m.expanded = true
	case actionCollapse:
		m.expanded = false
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
	if m.selected >= 0 && m.selected < len(m.rows) {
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
