package explain

import tea "charm.land/bubbletea/v2"

// actionKind is the closed set of things an input can mean to the
// explanation view. Bubble Tea messages are translated here; the model's
// logic never sees key names or terminal messages.
type actionKind uint8

const (
	actionIgnore actionKind = iota
	actionUp
	actionDown
	actionSource
	actionClose
	actionCancel
	actionResize
	actionExpand
	actionCollapse
)

// action is one translated input. width and height are set only for
// actionResize.
type action struct {
	kind   actionKind
	width  int
	height int
}

// lockMods are lock states that do not change what a key means.
const lockMods = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock

// translate maps a Bubble Tea message to an action with a checked type
// switch. Messages the view does not handle are ignored.
func translate(msg tea.Msg) action {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return translateKey(msg.Key())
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
			return action{kind: actionSource}
		case 'c':
			return action{kind: actionCancel}
		}
		return action{}
	}
	if mods == tea.ModShift {
		switch k.Code {
		case tea.KeyRight:
			return action{kind: actionExpand}
		case tea.KeyLeft:
			return action{kind: actionCollapse}
		}
		return action{}
	}
	if mods != 0 {
		return action{}
	}
	switch k.Code {
	case tea.KeyUp:
		return action{kind: actionUp}
	case tea.KeyDown:
		return action{kind: actionDown}
	case tea.KeyEnter:
		return action{kind: actionClose}
	case tea.KeyEscape:
		return action{kind: actionCancel}
	}
	return action{}
}
