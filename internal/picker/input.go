package picker

import (
	tea "charm.land/bubbletea/v2"

	"hmm/internal/domain"
)

// actionKind is the closed set of things an input can mean to the picker.
// Bubble Tea messages are translated into actions at this boundary; the
// picker's logic never sees key names or terminal messages.
type actionKind uint8

const (
	actIgnore actionKind = iota
	actType
	actBackspace
	actUp
	actDown
	actToggle
	actEnter
	actDocs
	actLeft
	actRight
	actExpand
	actCollapse
	actCancel
	actResize
	actProbed
	actStartProbe // launch a probe approved before the session opened
)

// action is one translated input. text is set for actType (raw, as
// received), width and height for actResize, and the probe fields for
// actProbed.
type action struct {
	kind   actionKind
	text   string
	width  int
	height int
	probe  probeResult
}

// probeResult is what an approved probe produced.
type probeResult struct {
	doc domain.Document
	err error
}

// probedMsg carries a finished probe back into the event loop.
type probedMsg struct{ result probeResult }

// startProbeMsg launches a probe the settings approved before the
// session opened.
type startProbeMsg struct{}

// lockMods are lock states that do not change what a key means.
const lockMods = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock

// commandMods turn a printable key into a command rather than text.
const commandMods = tea.ModCtrl | tea.ModAlt | tea.ModMeta | tea.ModSuper | tea.ModHyper

// translate maps a Bubble Tea message to a picker action with a checked
// type switch. Messages the picker does not handle are ignored.
func translate(msg tea.Msg) action {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return translateKey(msg.Key())
	case tea.PasteMsg:
		return typed(msg.Content)
	case tea.WindowSizeMsg:
		return action{kind: actResize, width: msg.Width, height: msg.Height}
	case probedMsg:
		return action{kind: actProbed, probe: msg.result}
	case startProbeMsg:
		return action{kind: actStartProbe}
	default:
		return action{}
	}
}

func translateKey(k tea.Key) action {
	mods := k.Mod &^ lockMods
	if mods == tea.ModCtrl {
		switch k.Code {
		case 'c':
			return action{kind: actCancel}
		case 'd':
			return action{kind: actDocs}
		case 'h':
			return action{kind: actBackspace}
		}
		return action{}
	}
	switch k.Code {
	case tea.KeyEscape:
		return action{kind: actCancel}
	case tea.KeyUp:
		return action{kind: actUp}
	case tea.KeyDown:
		return action{kind: actDown}
	case tea.KeyRight:
		return horizontal(mods, actRight, actExpand)
	case tea.KeyLeft:
		return horizontal(mods, actLeft, actCollapse)
	case tea.KeyBackspace:
		return action{kind: actBackspace}
	case tea.KeyTab:
		if mods == 0 {
			return action{kind: actToggle}
		}
		return action{}
	case tea.KeyEnter:
		if mods == 0 {
			return action{kind: actEnter}
		}
		return action{}
	}
	if k.Text != "" && mods&commandMods == 0 {
		return typed(k.Text)
	}
	return action{}
}

// horizontal maps a left or right arrow: plain moves the query cursor,
// with Shift it expands or collapses the current row.
func horizontal(mods tea.KeyMod, move, shifted actionKind) action {
	switch mods {
	case 0:
		return action{kind: move}
	case tea.ModShift:
		return action{kind: shifted}
	}
	return action{}
}

// typed builds a typing action that carries the text exactly as received.
// Each consumer decides how to treat control characters: the query folds
// them into spaces, while a value keeps them so validation can explain
// the rejection in place.
func typed(text string) action {
	if text == "" {
		return action{}
	}
	return action{kind: actType, text: text}
}
