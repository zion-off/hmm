package picker

import "testing"

func TestTextInputEditsAtTheCursor(t *testing.T) {
	q := textInput{}.insert("ignre").left().left().insert("o")
	if q.text != "ignore" || q.cursor != len("igno") {
		t.Fatalf("after inserting mid-word: %+v", q)
	}
	q = q.right().right().right().right().insert(" case")
	if q.text != "ignore case" || q.cursor != len(q.text) {
		t.Fatalf("right stops at the end: %+v", q)
	}
	q = q.left().left().left().left().left().backspace()
	if q.text != "ignor case" || q.cursor != len("ignor") {
		t.Fatalf("backspace removes the rune before the cursor: %+v", q)
	}
}

func TestTextInputMovesByRune(t *testing.T) {
	q := textInput{}.insert("café").left()
	if q.cursor != len("caf") {
		t.Fatalf("left over é: cursor %d, want %d", q.cursor, len("caf"))
	}
	q = q.backspace()
	if q.text != "caé" {
		t.Fatalf("backspace before é: %q", q.text)
	}
	q = textInput{}.left().backspace()
	if q != (textInput{}) {
		t.Fatalf("editing an empty query changed it: %+v", q)
	}
}
