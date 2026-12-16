package explain

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/clipperhouse/displaywidth"
)

func TestExampleLayout(t *testing.T) {
	m := newModel(session(t, ModeStandalone, at("grep -in TODO README.md"), grepDoc()))
	want := strings.Join([]string{
		"grep -in TODO README.md",
		"^^^^",
		"▌ grep       Search for matching lines",
		"  -i         Ignore case",
		"  -n         Show line numbers",
		"  TODO       Pattern to search for",
		"  README.md  File to search",
		"",
		"  ↑/↓ inspect • ctrl+d source • enter close • esc cancel",
	}, "\n")
	if got := trimLines(content(m)); got != want {
		t.Fatalf("layout:\n%s\nwant:\n%s", got, want)
	}
}

func TestMarkerFollowsTheSelection(t *testing.T) {
	m := newModel(session(t, ModeStandalone, at("grep -in TODO README.md"), grepDoc()))
	wants := []string{"^^^^", "      ^", "       ^", "         ^^^^", "              ^^^^^^^^^"}
	for i, want := range wants {
		if got := strings.Split(content(m), "\n")[1]; got != want {
			t.Errorf("row %d marker = %q, want %q", i, got, want)
		}
		m, _ = send(t, m, keyDown)
	}
}

func TestNonASCIISpansAlignByDisplayWidth(t *testing.T) {
	cases := []struct {
		line   string
		marker string
	}{
		{"grep -i café| naïve.txt", "        ^^^^"},
		{"grep -i 'café' |naïve.txt", "               ^^^^^^^^^"},
		{"grep 日本|語 文書.txt", "     ^^^^^^"},
		{"grep 日本語 文書|.txt", "            ^^^^^^^^"},
	}
	for _, c := range cases {
		line := at(c.line)
		m := newModel(session(t, ModeWidget, line, grepDoc()))
		lines := strings.Split(content(m), "\n")
		if lines[0] != line.Text {
			t.Errorf("%q: first line %q", c.line, lines[0])
		}
		if lines[1] != c.marker {
			t.Errorf("%q: marker %q, want %q", c.line, lines[1], c.marker)
		}
	}
}

func TestNarrowTerminalStaysWithinWidth(t *testing.T) {
	line := at("grep -e 'a long pattern with spaces' --regexp=další -- -file README.md")
	for _, width := range []int{1, 5, 12, 20, 40} {
		m := newModel(session(t, ModeStandalone, line, grepDoc()))
		m, _ = send(t, m, tea.WindowSizeMsg{Width: width, Height: 30})
		for range m.rows {
			for _, l := range strings.Split(content(m), "\n") {
				if displaywidth.String(l) > width {
					t.Fatalf("width %d: line %q is %d cells wide", width, l, displaywidth.String(l))
				}
			}
			m, _ = send(t, m, keyDown)
		}
	}
}

func TestWrappedLineMarksTheRightRow(t *testing.T) {
	line := at("grep -in TODO README.md")
	m := newModel(session(t, ModeStandalone, line, grepDoc()))
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 10, Height: 30}, keyDown, keyDown, keyDown, keyDown)
	lines := strings.Split(content(m), "\n")
	want := []string{"grep -in ", "", "TODO ", "", "README.md", "^^^^^^^^^"}
	for i, w := range want {
		if lines[i] != w {
			t.Fatalf("wrapped line %d = %q, want %q\n%s", i, lines[i], w, content(m))
		}
	}
}

func TestShortTerminalKeepsTheSelectionVisible(t *testing.T) {
	m := newModel(session(t, ModeStandalone, at("grep -in TODO README.md"), grepDoc()))
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 5}, keyDown, keyDown, keyDown, keyDown)
	view := content(m)
	lines := strings.Split(view, "\n")
	if len(lines) > 5 {
		t.Fatalf("%d lines on a 5-line terminal:\n%s", len(lines), view)
	}
	if lines[0] != "grep -in TODO README.md" {
		t.Fatalf("original line dropped:\n%s", view)
	}
	if !strings.Contains(view, "▌ README.md") {
		t.Fatalf("selection scrolled out of view:\n%s", view)
	}
}

func TestUserTextIsDisplayedAsText(t *testing.T) {
	line := at("grep 'a\tb\x1b[31m' notes.txt")
	m := newModel(session(t, ModeStandalone, line, grepDoc()))
	if raw := m.View().Content; strings.Contains(raw, "\x1b[31m") || strings.Contains(raw, "\t") {
		t.Fatalf("control characters reached the terminal: %q", raw)
	}
	view := content(m)
	if !strings.Contains(view, "a b?[31m") {
		t.Fatalf("value not shown as text: %q", view)
	}
}

func TestWrapCellsBreaksInsideLongWords(t *testing.T) {
	cells := cellsOf("abcdefgh ij")
	got := wrapCells(cells, 3)
	want := []cellRange{{0, 3}, {3, 6}, {6, 9}, {9, 11}}
	if len(got) != len(want) {
		t.Fatalf("wrapCells = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("wrapCells = %v, want %v", got, want)
		}
	}
	if wide := wrapCells(cellsOf("日本"), 1); len(wide) != 2 {
		t.Fatalf("a cell wider than the row must still progress: %v", wide)
	}
}

func TestCellsShowUserInputAsText(t *testing.T) {
	cells := cellsOf("a\tb\x1b\xff")
	want := []cell{
		{text: "a", width: 1, start: 0, end: 1},
		{text: " ", width: 1, start: 1, end: 2},
		{text: "b", width: 1, start: 2, end: 3},
		{text: "?", width: 1, start: 3, end: 4},
		{text: "\uFFFD", width: 1, start: 4, end: 5},
	}
	if len(cells) != len(want) {
		t.Fatalf("cellsOf = %+v, want %+v", cells, want)
	}
	for i := range want {
		if cells[i] != want[i] {
			t.Errorf("cell %d = %+v, want %+v", i, cells[i], want[i])
		}
	}
}

// trimLines drops trailing spaces, such as the padding of the current-row
// bar, from each line.
func trimLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
