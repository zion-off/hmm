package picker

import (
	"strings"
	"testing"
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
