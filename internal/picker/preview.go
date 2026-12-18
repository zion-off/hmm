package picker

import (
	"slices"

	"hmm/internal/domain"
)

// preview is what the Result area shows: the composed result, or the
// composer's explanation when the proposal is blocked, plus any field
// still waiting for input.
type preview struct {
	text    string
	blocked string
	pending string
}

// preview composes exactly what Enter would accept, through the same
// path as acceptance. In the widget the result is the full edited line.
// A highlighted subcommand previews the same text choosing it accepts.
func (m model) preview() preview {
	if r, ok := m.highlightedRow(); ok && m.screen == screenList && len(m.selection) == 0 && r.kind == rowArgument {
		return preview{blocked: argumentHint}
	}
	if r, ok := m.highlightedRow(); ok && m.screen == screenList && len(m.selection) == 0 && r.isSubcommand() {
		text, err := m.renderer(m.mode, m.doc, m.resolved, m.subcommandSelection(r))
		if err != nil {
			return preview{blocked: err.Error()}
		}
		if m.mode == ModeWidget {
			text = editedLine(*m.resolved, text)
		}
		return preview{text: text}
	}
	items, path, pending := m.previewSelection()
	text, err := m.render(items, path)
	if err != nil {
		return preview{blocked: err.Error(), pending: pending}
	}
	if m.mode == ModeWidget {
		text = editedLine(*m.resolved, text)
	}
	return preview{text: text, pending: pending}
}

// previewSelection returns the items and starting path to preview and a
// description of any field that is still incomplete. With no selection
// the highlight is previewed; with any selection, exactly the selection.
// Pending values are never filled in with examples or placeholders.
func (m model) previewSelection() ([]domain.SelectionItem, string, string) {
	switch m.screen {
	case screenEntry:
		return m.entryPreview()
	case screenList:
		if len(m.selection) > 0 {
			return m.selection, m.path, ""
		}
		r, ok := m.highlightedRow()
		if !ok || r.kind != rowOption {
			return nil, m.path, ""
		}
		opt := m.doc.Options[r.option]
		if m.locked[opt.ID] {
			return nil, m.path, ""
		}
		spelling := m.chosenSpelling(r)
		sp, _ := opt.FindSpelling(spelling)
		if needsValue(sp) && !sp.IsReadOnly() {
			return nil, m.path, spelling + " needs a value"
		}
		return []domain.SelectionItem{{Option: opt.ID, Spelling: spelling}}, m.path, ""
	}
	return m.selection, m.path, ""
}

func (m model) entryPreview() ([]domain.SelectionItem, string, string) {
	opt := m.doc.Options[m.pend.option]
	sp, _ := opt.FindSpelling(m.pend.spelling)
	value := m.field.current()
	switch m.field.kind {
	case entryPath:
		if value == "" {
			return m.selection, "", m.command + " needs a starting path"
		}
		if needsValue(sp) {
			return m.selection, value, m.pend.spelling + " needs a value"
		}
		item := domain.SelectionItem{Option: opt.ID, Spelling: m.pend.spelling}
		return append(slices.Clip(m.selection), item), value, ""
	case entryValue:
		if value == "" {
			return m.selection, m.path, m.pend.spelling + " needs a value"
		}
		item := domain.SelectionItem{Option: opt.ID, Spelling: m.pend.spelling, Value: value}
		return append(slices.Clip(m.selection), item), m.path, ""
	}
	return m.selection, m.path, ""
}
