package explain

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"hmm/internal/domain"
	"hmm/internal/viewer"
)

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestEnterClosesAndEscOrCtrlCCancel(t *testing.T) {
	cases := []struct {
		name string
		key  tea.Msg
		want Outcome
	}{
		{"enter", keyEnter, OutcomeClosed},
		{"esc", keyEsc, OutcomeCancelled},
		{"ctrl+c", keyCtrlC, OutcomeCancelled},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := newModel(session(t, ModeStandalone, at("grep -in TODO README.md"), grepDoc()))
			m, cmd := send(t, m, c.key)
			if !isQuit(cmd) {
				t.Fatal("the session did not end")
			}
			if got := m.outcome(); got != c.want {
				t.Fatalf("outcome = %v, want %v", got, c.want)
			}
			if v := m.View(); v.Content != "" {
				t.Fatalf("view after the session ended = %q, want nothing left on the terminal", v.Content)
			}
		})
	}
	if OutcomeClosed == OutcomeCancelled {
		t.Fatal("closing and cancelling are indistinguishable")
	}
}

func TestOtherKeysNeitherCloseNorEdit(t *testing.T) {
	m := newModel(session(t, ModeStandalone, at("grep -in TODO README.md"), grepDoc()))
	m, cmd := send(t, m,
		tea.KeyPressMsg{Code: 'x', Text: "x"},
		tea.KeyPressMsg{Code: tea.KeyTab},
		tea.KeyPressMsg{Code: tea.KeyBackspace},
		tea.PasteMsg{Content: "rm -rf /"},
	)
	if cmd != nil || m.state != stateOpen {
		t.Fatalf("ordinary input changed the session: state %v", m.state)
	}
	if m.line.Text != "grep -in TODO README.md" {
		t.Fatalf("line changed to %q", m.line.Text)
	}
}

func TestUpAndDownMoveBetweenRowsWithinBounds(t *testing.T) {
	m := newModel(session(t, ModeStandalone, at("grep -in TODO README.md"), grepDoc()))
	m, _ = send(t, m, keyUp)
	if m.selected != 0 {
		t.Fatalf("Up at the first row selected %d", m.selected)
	}
	m, _ = send(t, m, keyDown, keyDown)
	if m.selected != 2 {
		t.Fatalf("two Downs selected %d, want 2", m.selected)
	}
	m, _ = send(t, m, keyDown, keyDown, keyDown, keyDown)
	if m.selected != 4 {
		t.Fatalf("Down past the end selected %d, want 4", m.selected)
	}
	m, _ = send(t, m, keyUp)
	if m.selected != 3 {
		t.Fatalf("Up selected %d, want 3", m.selected)
	}
}

func TestCtrlDOpensTheViewerAtTheExcerptAndRestoresTheRow(t *testing.T) {
	doc := grepDoc()
	m := newModel(session(t, ModeStandalone, at("grep -in TODO README.md"), doc))
	m, _ = send(t, m, keyDown, keyDown) // -n
	m, cmd := send(t, m, keyCtrlD)
	if cmd != nil || !m.viewing {
		t.Fatal("Ctrl+D did not open the viewer")
	}
	if got, want := m.viewer.SelectedLine(), lineIndex(t, grepText, "-n, --line-number"); got != want {
		t.Fatalf("viewer starts at line %d, want the -n excerpt at %d", got, want)
	}
	if m.viewer.Mode() != viewer.ModeEmbedded {
		t.Fatal("the viewer cannot return to the explanation")
	}
	if !strings.Contains(content(m), "grep(1)") {
		t.Fatalf("viewer view lacks its header:\n%s", content(m))
	}
	// typing searches the viewer, not the explanation
	m, _ = send(t, m, tea.KeyPressMsg{Code: 'q', Text: "q"}, keyUp, keyEnter)
	if !m.viewing || m.state != stateOpen {
		t.Fatal("viewer input ended the visit or the session")
	}
	m, _ = send(t, m, keyCtrlD)
	if m.viewing {
		t.Fatal("Ctrl+D in the viewer did not return")
	}
	if m.selected != 2 {
		t.Fatalf("returning selected row %d, want the -n row 2", m.selected)
	}
	// each visit is fresh: no query, back at the excerpt
	m, _ = send(t, m, keyCtrlD)
	if m.viewer.Query() != "" {
		t.Fatalf("second visit kept query %q", m.viewer.Query())
	}
	m, _ = send(t, m, keyCtrlD, keyEnter)
	if m.outcome() != OutcomeClosed {
		t.Fatal("Enter after returning did not close")
	}
}

func TestCommandRowOpensTheViewerAtTheBeginning(t *testing.T) {
	m := newModel(session(t, ModeStandalone, at("grep -in TODO README.md"), grepDoc()))
	m, _ = send(t, m, keyDown, keyCtrlD, keyCtrlD, keyUp, keyCtrlD)
	if !m.viewing || m.viewer.SelectedLine() != 0 {
		t.Fatalf("command row viewer at line %d, want 0", m.viewer.SelectedLine())
	}
}

func TestEscInTheViewerCancelsTheSession(t *testing.T) {
	for _, key := range []tea.Msg{keyEsc, keyCtrlC} {
		m := newModel(session(t, ModeStandalone, at("grep -in TODO README.md"), grepDoc()))
		m, cmd := send(t, m, keyCtrlD, key)
		if !isQuit(cmd) || m.outcome() != OutcomeCancelled {
			t.Fatalf("%v in the viewer: outcome %v, quit %v", key, m.outcome(), isQuit(cmd))
		}
	}
}

func TestResizeReachesTheViewer(t *testing.T) {
	m := newModel(session(t, ModeStandalone, at("grep -in TODO README.md"), grepDoc()))
	m, _ = send(t, m, keyCtrlD, tea.WindowSizeMsg{Width: 30, Height: 6})
	if m.width != 30 || m.height != 6 {
		t.Fatalf("explanation size %dx%d, want 30x6", m.width, m.height)
	}
	for _, line := range strings.Split(content(m), "\n") {
		if w := len([]rune(line)); w > 30 {
			t.Fatalf("viewer line wider than the terminal: %q", line)
		}
	}
	m, _ = send(t, m, keyCtrlD)
	for _, line := range strings.Split(content(m), "\n") {
		if w := len([]rune(line)); w > 30 {
			t.Fatalf("explanation line wider than the terminal: %q", line)
		}
	}
}

func TestNoSourceDisablesCtrlD(t *testing.T) {
	m := newModel(session(t, ModeStandalone, at("grep -i TODO notes.txt"), nil))
	assertRows(t, m.rows, []shown{
		{rowCommand, "grep", "Command"},
		{rowUnknown, "-i", "Unknown option"},
		{rowUnclassified, "TODO", "Unclassified"},
		{rowUnclassified, "notes.txt", "Unclassified"},
	})
	m, cmd := send(t, m, keyCtrlD)
	if m.viewing || cmd != nil {
		t.Fatal("Ctrl+D opened a viewer without a source")
	}
	view := content(m)
	if !strings.Contains(view, "grep -i TODO notes.txt") {
		t.Fatalf("the original line is not visible:\n%s", view)
	}
	if !strings.Contains(view, unavailableSource) {
		t.Fatalf("no unavailable-source notice:\n%s", view)
	}
	if strings.Contains(view, "ctrl+d source") {
		t.Fatalf("Ctrl+D is still offered:\n%s", view)
	}
	m, cmd = send(t, m, keyEnter)
	if !isQuit(cmd) || m.outcome() != OutcomeClosed {
		t.Fatal("Enter did not close normally without a source")
	}
}

func TestRejectedLinesShowTheLimitation(t *testing.T) {
	cases := []struct {
		name string
		line string
	}{
		{"substitution", "grep $(cat pattern) notes.txt"},
		{"unfinished quote", "grep 'TODO notes.txt"},
		{"wrapper", "env grep -i TODO /etc/hosts"},
		{"assignment", "LC_ALL=C grep -i TODO notes.txt"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := session(t, ModeWidget, domain.Line{Text: c.line, Cursor: len(c.line)}, nil)
			if s.Rejection.OK() {
				t.Fatal("the line was not rejected")
			}
			m := newModel(s)
			if len(m.rows) != 0 {
				t.Fatalf("guessed rows for a rejected line: %+v", shownRows(m.rows))
			}
			view := content(m)
			lines := strings.Split(view, "\n")
			if lines[0] != c.line {
				t.Fatalf("first line = %q, want the original line intact", lines[0])
			}
			if !strings.Contains(strings.Join(strings.Fields(view), " "), limitationPrefix+s.Rejection.Message) {
				t.Fatalf("view lacks the limitation %q:\n%s", s.Rejection.Message, view)
			}
			if strings.Contains(view, "↑/↓ inspect") || strings.Contains(view, "ctrl+d source") {
				t.Fatalf("inactive keys offered:\n%s", view)
			}
			m, _ = send(t, m, keyDown, keyUp, keyCtrlD)
			if m.viewing {
				t.Fatal("viewer opened without a source")
			}
			m, cmd := send(t, m, keyEnter)
			if !isQuit(cmd) || m.outcome() != OutcomeClosed {
				t.Fatal("Enter did not close a rejected explanation")
			}
		})
	}
}

func TestSessionValidation(t *testing.T) {
	good := session(t, ModeStandalone, at("grep -in TODO README.md"), grepDoc())
	good.Input, good.Output = strings.NewReader(""), &strings.Builder{}
	if err := good.validate(); err != nil {
		t.Fatalf("valid session rejected: %v", err)
	}
	noTerm := good
	noTerm.Input = nil
	if err := noTerm.validate(); err != ErrNoTerminal {
		t.Errorf("missing input: %v", err)
	}
	badMode := good
	badMode.Mode = ModeWidget + 1
	if err := badMode.validate(); err != ErrInvalidMode {
		t.Errorf("unknown mode: %v", err)
	}
	mismatch := good
	mismatch.Line.Text = "grep -iv TODO README.md"
	if err := mismatch.validate(); err != ErrResolvedMismatch {
		t.Errorf("mismatched line: %v", err)
	}
	cursor := good
	cursor.Line.Cursor = len(good.Line.Text) + 1
	if err := cursor.validate(); err == nil || strings.Contains(err.Error(), "TODO") {
		t.Errorf("cursor outside the line: %v (diagnostics must not quote the line)", err)
	}
	rejected := session(t, ModeWidget, domain.Line{Text: "grep x | wc", Cursor: 4}, nil)
	rejected.Input, rejected.Output = strings.NewReader(""), &strings.Builder{}
	if err := rejected.validate(); err != nil {
		t.Errorf("rejected line refused: %v", err)
	}
}

// TestUndocumentedNoticeFollowsTheProbe: the notice for an undocumented
// chain points at the picker's probe only when the picker would offer
// one.
func TestUndocumentedNoticeFollowsTheProbe(t *testing.T) {
	pop := &domain.Document{Command: "pop", Synopsis: "pop <command> [options]"}
	line := domain.Line{Text: "pop send ", Cursor: len("pop send ")}
	for _, probe := range []bool{true, false} {
		s := session(t, ModeWidget, line, pop)
		s.ProbeAvailable = probe
		m := newModel(s)
		view := content(m)
		want := "pop send isn't documented yet."
		if probe {
			want = "pop send isn't documented yet; the picker can run its --help probe to read it."
		}
		if !strings.Contains(strings.Join(strings.Fields(view), " "), want) {
			t.Fatalf("probe available = %v: view lacks %q:\n%s", probe, want, view)
		}
	}
}
