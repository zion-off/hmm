package picker

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// The picker keeps the same number of rows, and its descriptions start in
// the same column, whichever option is highlighted, whatever the query
// matches, and during value entry.
func TestLayoutStaysFixedWhileMoving(t *testing.T) {
	doc := grepDoc()
	m := testModel(t, standalone(&doc))
	rows := len(strings.Split(view(m), "\n"))
	column := descriptionColumn(t, view(m), "Ignore case")

	check := func(step string, m model) {
		t.Helper()
		out := view(m)
		if got := len(strings.Split(out, "\n")); got != rows {
			t.Fatalf("%s: view has %d rows, want %d:\n%s", step, got, rows, out)
		}
	}
	for i := range doc.Options {
		m = drive(t, m, down)
		check("after moving down "+string(rune('1'+i)), m)
	}
	m = drive(t, m, keys("invert")...)
	check("after filtering to one option", m)
	if got := descriptionColumn(t, view(m), "Invert the sense"); got != column {
		t.Fatalf("description column moved from %d to %d after filtering", column, got)
	}
	m = drive(t, m, keys("xyz")...)
	check("with no matches", m)
	for range len("invertxyz") {
		m = drive(t, m, bksp)
	}
	m = drive(t, m, keys("PATTERNS")...)
	m = drive(t, m, tab)
	check("during value entry", m)
}

func descriptionColumn(t *testing.T, view, description string) int {
	t.Helper()
	for _, line := range strings.Split(view, "\n") {
		if i := strings.Index(line, description); i >= 0 {
			return i
		}
	}
	t.Fatalf("no row shows %q in:\n%s", description, view)
	return -1
}

// On a terminal wider than the breakpoint the picker stops at
// maxContentWidth; on a narrower one it uses the full width.
func TestContentWidthCapsAtTheBreakpoint(t *testing.T) {
	doc := grepDoc()
	for _, c := range []struct{ width, want int }{{60, 60}, {maxContentWidth, maxContentWidth}, {200, maxContentWidth}} {
		m := drive(t, testModel(t, standalone(&doc)), tea.WindowSizeMsg{Width: c.width, Height: 30})
		widest := 0
		for _, line := range strings.Split(view(m), "\n") {
			widest = max(widest, textWidth(line))
		}
		if widest != c.want {
			t.Errorf("terminal %d wide: widest line is %d, want %d", c.width, widest, c.want)
		}
	}
}

// Shift+Right wraps the current row's whole description below it without
// changing the picker's height, the expansion follows the highlight, and
// Shift+Left collapses it. Plain arrows move the query cursor instead.
func TestShiftArrowsExpandTheCurrentDescription(t *testing.T) {
	doc := grepDoc()
	m := drive(t, testModel(t, standalone(&doc)), tea.WindowSizeMsg{Width: 60, Height: 30})
	rows := len(strings.Split(view(m), "\n"))
	mustNotContain(t, view(m), "input data.")
	mustContain(t, view(m), "shift+→ more")

	m = drive(t, m, tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift})
	out := view(m)
	mustContain(t, out, "input data.")
	mustContain(t, out, "shift+← less")
	if got := len(strings.Split(out, "\n")); got != rows {
		t.Fatalf("expanding changed the height from %d to %d:\n%s", rows, got, out)
	}

	m = drive(t, m, down)
	mustContain(t, view(m), "1-based line number.")

	m = drive(t, m, tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModShift})
	mustNotContain(t, view(m), "1-based line number.")

	m = drive(t, m, keys("ab")...)
	m = drive(t, m, append([]tea.Msg{press(tea.KeyLeft)}, keys("x")...)...)
	if m.query.text != "axb" || m.expanded {
		t.Fatalf("plain Left moved the cursor? query %q, expanded %v", m.query.text, m.expanded)
	}
}

// A warning the current row shows in full isn't repeated below the list;
// one the row has to cut is.
func TestWarningAppearsOnceWhenTheRowShowsIt(t *testing.T) {
	doc := grepDoc()
	for i := range doc.Options {
		if doc.Options[i].ID.Spelling == "-r" {
			doc.Options[i].Description = "Recurse."
		}
	}
	const warning = "reads every file below the directory"
	m := drive(t, testModel(t, standalone(&doc)), tea.WindowSizeMsg{Width: 100, Height: 30})
	m = drive(t, m, keys("-r")...)
	if got := strings.Count(view(m), warning); got != 1 {
		t.Fatalf("warning shown %d times at width 100, want 1:\n%s", got, view(m))
	}
	m = drive(t, m, tea.WindowSizeMsg{Width: 60, Height: 30})
	if got := strings.Count(view(m), warning); got != 1 {
		t.Fatalf("cut warning shown %d times in full at width 60, want 1 below the list:\n%s", got, view(m))
	}
}

// The empty search line shows the first line of a multi-line synopsis as
// its placeholder, instead of a separate usage row with the line breaks
// drawn as question marks.
func TestSynopsisIsTheSearchPlaceholder(t *testing.T) {
	doc := grepDoc()
	doc.Synopsis = "grep [OPTION...] PATTERNS [FILE...]\ngrep [OPTION...] -e PATTERNS ... [FILE...]"
	m := testModel(t, standalone(&doc))
	out := view(m)
	mustContain(t, out, "> grep [OPTION...] PATTERNS [FILE...]")
	mustNotContain(t, out, "-e PATTERNS ...")
	mustNotContain(t, out, "?")
	m = drive(t, m, keys("x")...)
	mustNotContain(t, view(m), "[OPTION...]")
}

// Tab on a read-only row explains the refusal once, not as a second copy
// of the note already below the list.
func TestReadOnlyRefusalIsShownOnce(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-Z")
	m = drive(t, m, tab)
	if got := strings.Count(view(m), "declared more than once"); got != 1 {
		t.Fatalf("refusal shown %d times, want 1:\n%s", got, view(m))
	}
}

// The terminal's own cursor shows as a bar in the search line, after the
// typed text and moved by Left, and in the value input.
func TestCursorIsABarInTheInputs(t *testing.T) {
	doc := grepDoc()
	m := drive(t, testModel(t, standalone(&doc)), tea.WindowSizeMsg{Width: 80, Height: 30})
	row := len(m.frame().header) + 1
	check := func(step string, m model, x, y int) {
		t.Helper()
		c := m.View().Cursor
		if c == nil || c.Shape != tea.CursorBar || c.X != x || c.Y != y {
			t.Fatalf("%s: cursor = %+v, want a bar at %d,%d", step, c, x, y)
		}
	}
	check("empty query", m, 2, row)
	m = drive(t, m, keys("-e")...)
	check("after typing", m, 4, row)
	m = drive(t, m, press(tea.KeyLeft))
	check("after Left", m, 3, row)
	m = drive(t, m, press(tea.KeyRight), tab)
	check("value input", m, valueIndent(), row+1)
	m = drive(t, m, down)
	if c := m.View().Cursor; c != nil {
		t.Fatalf("a preset is focused but the cursor shows at %+v", c)
	}
}
