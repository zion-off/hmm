package picker

import (
	"unicode/utf8"

	"hmm/internal/domain"
)

// entryKind says what an entry field collects.
type entryKind uint8

const (
	entryValue entryKind = iota
	entryPath
)

// field is the active input during value or path entry. Focus 0 is the
// custom text; focus i > 0 is presets[i-1]. Entry starts on an empty
// custom field: no preset or example is ever pre-accepted.
type field struct {
	kind    entryKind
	custom  string
	focus   int
	presets []domain.Preset
}

// current is the value Enter would confirm.
func (f field) current() string {
	if f.focus > 0 {
		return f.presets[f.focus-1].Value
	}
	return f.custom
}

// editable moves focus to the custom field, carrying the focused preset's
// value so typing edits the current value.
func (f field) editable() field {
	if f.focus > 0 {
		f.custom = f.presets[f.focus-1].Value
		f.focus = 0
	}
	return f
}

func (f field) typed(text string) field {
	f = f.editable()
	f.custom += text
	return f
}

func (f field) backspace() field {
	f = f.editable()
	if f.custom != "" {
		_, size := utf8.DecodeLastRuneInString(f.custom)
		f.custom = f.custom[:len(f.custom)-size]
	}
	return f
}

// cycle moves through the custom field and the presets, wrapping around.
func (f field) cycle(step int) field {
	n := len(f.presets) + 1
	f.focus = ((f.focus+step)%n + n) % n
	return f
}
