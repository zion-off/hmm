package picker

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	hmmctx "hmm/internal/context"
	"hmm/internal/viewer"
)

// withLine redraws the shell line when the text Enter would produce
// changes. A resize moves the line on screen, so it puts the original
// text back once and stops the preview.
func (m model) withLine(cmd tea.Cmd) (tea.Model, tea.Cmd) {
	if m.line == nil || m.done {
		return m, cmd
	}
	if m.width != m.line.Width || m.height != m.line.Height {
		restore := m.line.Draw(m.originalSuffix())
		m.line = nil
		return m, tea.Batch(cmd, tea.Raw(restore))
	}
	suffix := m.lineSuffix()
	if suffix == m.drawn {
		return m, cmd
	}
	m.drawn = suffix
	return m, tea.Batch(cmd, tea.Raw(m.line.Draw(suffix)))
}

// lineSuffix is the edited line from the shell cursor on, as the result
// line shows it: the insertion followed by the original right half. A
// blocked result, or any screen without a result, leaves the original.
func (m model) lineSuffix() string {
	switch m.screen {
	case screenList, screenEntry, screenViewer:
	default:
		return m.originalSuffix()
	}
	p := m.preview()
	left := m.resolved.Line.Text[:m.resolved.Line.Cursor]
	if p.blocked != "" || !strings.HasPrefix(p.text, left) {
		return m.originalSuffix()
	}
	return viewer.DisplayText(p.text[len(left):])
}

func (m model) originalSuffix() string {
	return LineSuffix(*m.resolved)
}

// LineSuffix is the shell line from the cursor on, as displayed: the
// text a live preview replaces and puts back.
func LineSuffix(res hmmctx.Resolved) string {
	return viewer.DisplayText(res.Line.Text[res.Line.Cursor:])
}
