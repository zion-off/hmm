package viewer

import tea "charm.land/bubbletea/v2"

// actionKind is the closed set of things a viewer input can mean. Bubble
// Tea messages are translated into actions at this boundary; the model's
// logic never sees key names or terminal messages.
type actionKind uint8

const (
	actionIgnore actionKind = iota
	actionType
	actionBackspace
	actionUp
	actionDown
	actionReturn
	actionCancel
	actionResize
)

// action is one translated input. text is set only for actionType, and
// width and height only for actionResize.
type action struct {
	kind   actionKind
	text   string
	width  int
	height int
}

// lockMods are lock states that do not change what a key means.
const lockMods = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock

// commandMods turn a printable key into a command rather than text.
const commandMods = tea.ModCtrl | tea.ModAlt | tea.ModMeta | tea.ModSuper | tea.ModHyper

// translate maps a Bubble Tea message to a viewer action with a checked
// type switch. Messages the viewer does not handle are ignored.
func translate(msg tea.Msg) action {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return translateKey(msg.Key())
	case tea.PasteMsg:
		return typed(msg.Content)
	case tea.WindowSizeMsg:
		return action{kind: actionResize, width: msg.Width, height: msg.Height}
	default:
		return action{}
	}
}

func translateKey(k tea.Key) action {
	mods := k.Mod &^ lockMods
	if mods == tea.ModCtrl {
		switch k.Code {
		case 'd':
			return action{kind: actionReturn}
		case 'c':
			return action{kind: actionCancel}
		case 'h':
			return action{kind: actionBackspace}
		}
		return action{}
	}
	switch k.Code {
	case tea.KeyEscape:
		return action{kind: actionCancel}
	case tea.KeyUp:
		return action{kind: actionUp}
	case tea.KeyDown:
		return action{kind: actionDown}
	case tea.KeyBackspace:
		return action{kind: actionBackspace}
	case tea.KeyEnter, tea.KeyTab:
		// Enter never inserts or accepts text in the viewer.
		return action{}
	}
	if k.Text != "" && mods&commandMods == 0 {
		return typed(k.Text)
	}
	return action{}
}

// typed builds a typing action from received text, folded by QueryText.
func typed(text string) action {
	clean := QueryText(text)
	if clean == "" {
		return action{}
	}
	return action{kind: actionType, text: clean}
}
