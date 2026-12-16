package picker

import "unicode/utf8"

// textInput is one line of typed text and a cursor into it, used for the
// search textInput and for a typed value. The cursor is a byte
// offset that always sits on a rune boundary.
type textInput struct {
	text   string
	cursor int
}

// insert adds s at the cursor and moves the cursor past it.
func (q textInput) insert(s string) textInput {
	q.text = q.text[:q.cursor] + s + q.text[q.cursor:]
	q.cursor += len(s)
	return q
}

// backspace removes the rune before the cursor.
func (q textInput) backspace() textInput {
	if q.cursor == 0 {
		return q
	}
	_, size := utf8.DecodeLastRuneInString(q.text[:q.cursor])
	q.text = q.text[:q.cursor-size] + q.text[q.cursor:]
	q.cursor -= size
	return q
}

// left moves the cursor back one rune.
func (q textInput) left() textInput {
	if q.cursor > 0 {
		_, size := utf8.DecodeLastRuneInString(q.text[:q.cursor])
		q.cursor -= size
	}
	return q
}

// right moves the cursor forward one rune.
func (q textInput) right() textInput {
	if q.cursor < len(q.text) {
		_, size := utf8.DecodeRuneInString(q.text[q.cursor:])
		q.cursor += size
	}
	return q
}
