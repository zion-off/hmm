package explain

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// markedSession is a widget session whose marks go under the shell line,
// with each Draw recorded as "draw:<marks>".
func markedSession(t *testing.T, line string) Session {
	t.Helper()
	s := session(t, ModeWidget, at(line), grepDoc())
	s.Marks = &LineMarks{Draw: func(marks string) string { return "draw:" + marks }, Width: 80, Height: 24}
	return s
}

func rawOut(t *testing.T, cmd tea.Cmd) string {
	t.Helper()
	if cmd == nil {
		return ""
	}
	raw, ok := cmd().(tea.RawMsg)
	if !ok {
		t.Fatalf("command produced %T, want raw terminal output", cmd())
	}
	return raw.Msg.(string)
}

// plainOut is the raw output as text, without styling.
func plainOut(t *testing.T, cmd tea.Cmd) string {
	t.Helper()
	return ansi.Strip(rawOut(t, cmd))
}

var asciiProfile = tea.ColorProfileMsg{Profile: colorprofile.Ascii}

func TestMarksGoUnderTheShellLine(t *testing.T) {
	m := newModel(markedSession(t, "grep -in TODO READ|ME.md"))
	if strings.Contains(content(m), "grep -in TODO") {
		t.Fatalf("the view repeats the line:\n%s", content(m))
	}

	m, cmd := send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	if got := rawOut(t, cmd); got != "" {
		t.Fatalf("marks drawn before the color profile is known: %q", got)
	}
	m, cmd = send(t, m, asciiProfile)
	if got, want := plainOut(t, cmd), "draw:"+strings.Repeat(" ", 14)+strings.Repeat("^", 9); got != want {
		t.Fatalf("first marks = %q, want %q", got, want)
	}
	m, cmd = send(t, m, keyUp)
	if got, want := plainOut(t, cmd), "draw:"+strings.Repeat(" ", 9)+"^^^^"; got != want {
		t.Fatalf("marks after moving up = %q, want %q", got, want)
	}
	_, cmd = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	if got := rawOut(t, cmd); got != "" {
		t.Fatalf("an unchanged selection redrew the marks: %q", got)
	}
}

func TestMarksFollowTheColorProfile(t *testing.T) {
	m := newModel(markedSession(t, "grep -in TODO README.md|"))
	_, cmd := send(t, m, tea.ColorProfileMsg{Profile: colorprofile.ANSI256})
	if got := rawOut(t, cmd); !strings.Contains(got, "38;5;161") {
		t.Fatalf("marks under a 256-color terminal are not in the pointer color: %q", got)
	}
	_, cmd = send(t, m, asciiProfile)
	if got := rawOut(t, cmd); strings.Contains(got, "38;") {
		t.Fatalf("marks under NO_COLOR are colored: %q", got)
	}
}

func TestResizeClearsTheMarksAndRepeatsTheLine(t *testing.T) {
	m, _ := send(t, newModel(markedSession(t, "grep -in TODO README.md|")), asciiProfile)
	m, cmd := send(t, m, tea.WindowSizeMsg{Width: 60, Height: 24})
	if got := rawOut(t, cmd); got != "draw:" {
		t.Fatalf("resize wrote %q, want the marks cleared", got)
	}
	if !strings.Contains(content(m), "grep -in TODO README.md") {
		t.Fatalf("after a resize the view does not repeat the line:\n%s", content(m))
	}
	if _, cmd = send(t, m, keyUp); rawOut(t, cmd) != "" {
		t.Fatal("marks drawn after they stopped")
	}
}

func TestHeightKeepsRoomForTheViewerWithinTheTerminal(t *testing.T) {
	s := session(t, ModeWidget, at("grep -in TODO README.md|"), grepDoc())
	if got := Height(s, 80, 24); got != markedViewRows {
		t.Fatalf("Height = %d, want the %d rows kept for the viewer", got, markedViewRows)
	}
	if got := Height(s, 80, 8); got != 6 {
		t.Fatalf("Height on 8 rows = %d, want 6 below the line and its marks", got)
	}
	m := newModel(markedSession(t, "grep -in TODO README.md|"))
	m, _ = send(t, m, keyCtrlD)
	if lines := strings.Count(m.View().Content, "\n") + 1; lines > m.height {
		t.Fatalf("the viewer takes %d rows, more than the %d kept", lines, m.height)
	}
}
