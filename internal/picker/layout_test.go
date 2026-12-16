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

// The empty search line shows the first line of a multi-line synopsis as
// its placeholder, instead of a separate usage row with the line breaks
// drawn as question marks.
func TestSynopsisIsTheSearchPlaceholder(t *testing.T) {
	doc := grepDoc()
	doc.Synopsis = "grep [OPTION...] PATTERNS [FILE...]\ngrep [OPTION...] -e PATTERNS ... [FILE...]"
	m := testModel(t, standalone(&doc))
	out := view(m)
	mustContain(t, out, ">  grep [OPTION...] PATTERNS [FILE...]")
	mustNotContain(t, out, "-e PATTERNS ...")
	mustNotContain(t, out, "?")
	m = drive(t, m, keys("x")...)
	mustNotContain(t, view(m), "[OPTION...]")
}
