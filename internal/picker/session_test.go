package picker

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"hmm/internal/domain"
)

func TestViewerVisitRestoresPickerState(t *testing.T) {
	doc := grepDoc()
	m := drive(t, testModel(t, standalone(&doc)), tab) // -i
	m = typing(t, m, "without")
	m = drive(t, m, ctrl('d'))
	if m.screen != screenViewer {
		t.Fatal("Ctrl+D did not open the viewer")
	}
	out := view(m)
	mustContain(t, out, "grep  grep(1)")
	mustContain(t, out, "▌ ") // the excerpt line is selected
	mustContain(t, out, "-v, --invert-match")
	if m.viewer.Query() != "" {
		t.Fatal("each viewer visit starts with an empty query")
	}
	m = typing(t, m, "number")
	m = drive(t, m, enter, tab) // never accept from the viewer
	if m.done {
		t.Fatal("Enter in the viewer accepted the session")
	}
	m = drive(t, m, ctrl('d'))
	if m.screen != screenList || m.query.text != "without" || highlighted(t, m) != "-v" {
		t.Fatalf("returned with screen %d query %q", m.screen, m.query.text)
	}
	if got := selected(m); !slices.Equal(got, []string{"-i"}) {
		t.Fatalf("selection after the visit = %v", got)
	}
	// A second visit starts fresh.
	m = drive(t, m, ctrl('d'))
	if m.viewer.Query() != "" {
		t.Fatalf("second visit query = %q", m.viewer.Query())
	}
	m = drive(t, m, ctrl('d'))
	m = drive(t, m, bksp, bksp, bksp, bksp, bksp, bksp, bksp) // clear "without"
	m = typing(t, m, "ignore")
	m = drive(t, m, enter)
	if res := m.result(); res.Text != "grep -i" {
		t.Fatalf("accepting after the visit = %+v", res)
	}
}

func TestViewerCancelCancelsTheSession(t *testing.T) {
	doc := grepDoc()
	m := drive(t, testModel(t, standalone(&doc)), tab, ctrl('d'), esc)
	if res := m.result(); !m.done || res.Outcome != OutcomeCancelled || res.Text != "" {
		t.Fatalf("result = %+v", res)
	}
}

func TestViewerOpensAtTheBeginningWithoutHighlight(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "zzzz")
	m = drive(t, m, ctrl('d'))
	if m.screen != screenViewer || m.viewer.SelectedLine() != 0 {
		t.Fatalf("screen %d line %d", m.screen, m.viewer.SelectedLine())
	}
}

func TestWidgetPreviewsTheEditedLineAndLocksPresentOptions(t *testing.T) {
	doc := grepDoc()
	m := testModel(t, widget(t, doc, `grep -i |"TODO" ./src`))
	out := view(m)
	mustContain(t, out, "┃ -i, --ignore-case")
	mustContain(t, out, "in the line  Ignore case")
	mustContain(t, out, "-i is already in the line and stays as typed")
	mustContain(t, out, `on accept: grep -i "TODO" ./src`)

	m = drive(t, m, tab)
	if len(m.selection) != 0 || m.notice == "" {
		t.Fatalf("a locked option was toggled: %v", selected(m))
	}
	m = typing(t, m, "line numbers")
	mustContain(t, view(m), `on accept: grep -i -n "TODO" ./src`)
	m = drive(t, m, enter)
	res := m.result()
	if res.Outcome != OutcomeAccepted || res.Text != "-n " {
		t.Fatalf("result = %+v, want the insertion only", res)
	}
}

func TestWidgetAtEndOfLineAddsLeadingSpace(t *testing.T) {
	doc := grepDoc()
	m := testModel(t, widget(t, doc, `grep|`))
	m = typing(t, m, "ignore case")
	mustContain(t, view(m), "on accept: grep -i \n")
	m = drive(t, m, enter)
	if res := m.result(); res.Text != " -i " {
		t.Fatalf("result = %+v", res)
	}
}

// With no rows for notes, the result row keeps the reason a read-only
// line is refused.
func TestReadOnlyReasonSurvivesATerminalWithoutNoteRows(t *testing.T) {
	doc := grepDoc()
	s := widget(t, doc, `grep -Z |`)
	m := drive(t, testModel(t, s), tea.WindowSizeMsg{Width: 80, Height: 6})
	if m.frame().details != 0 {
		t.Fatalf("fixture has %d note rows, want none", m.frame().details)
	}
	mustContain(t, view(m), "can't accept: "+s.Resolved.Reason)
}

func TestWidgetReadOnlyAllowsExplorationButRefusesAcceptance(t *testing.T) {
	doc := grepDoc()
	s := widget(t, doc, `grep -Z |`)
	if s.Resolved.Editable {
		t.Fatal("fixture line should be read-only")
	}
	m := testModel(t, s)
	out := view(m)
	mustContain(t, out, "Read-only: "+s.Resolved.Reason)
	if got := strings.Count(out, s.Resolved.Reason); got != 1 {
		t.Fatalf("reason shown %d times, want 1:\n%s", got, out)
	}
	mustContain(t, out, "↑/↓ move • ctrl+d docs • esc cancel")
	m = typing(t, m, "without")
	m = drive(t, m, tab, enter)
	if m.done || len(m.selection) != 0 {
		t.Fatalf("read-only line accepted: done=%v selection=%v", m.done, selected(m))
	}
	mustContain(t, view(m), "Read-only: "+s.Resolved.Reason)
	if got := strings.Count(view(m), "Read-only: "); got != 1 {
		t.Fatalf("refusal shown %d times, want 1:\n%s", got, view(m))
	}
	m = drive(t, m, ctrl('d'))
	if m.screen != screenViewer {
		t.Fatal("the viewer must stay available on a read-only line")
	}
}

func TestResizeKeepsStateAndFlagsVisible(t *testing.T) {
	doc := grepDoc()
	m := drive(t, testModel(t, standalone(&doc)), tab)
	m = typing(t, m, "PATTERNS")
	m = drive(t, m, down)
	before := highlighted(t, m)
	m = drive(t, m, tea.WindowSizeMsg{Width: 20, Height: 8})
	if highlighted(t, m) != before || m.query.text != "PATTERNS" || len(m.selection) != 1 {
		t.Fatal("resize lost state")
	}
	out := view(m)
	lines := strings.Split(out, "\n")
	if len(lines) > 7 {
		t.Fatalf("view uses %d rows of an 8-row terminal:\n%s", len(lines), out)
	}
	for _, line := range lines {
		if textWidth(line) > 20 {
			t.Fatalf("line %q is wider than 20 cells", line)
		}
	}
	mustContain(t, out, "▌  "+before)
	mustContain(t, out, "> PATTERNS")

	m = drive(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	if highlighted(t, m) != before {
		t.Fatal("growing the terminal lost the highlight")
	}
}

func TestScrollingKeepsTheHighlightVisible(t *testing.T) {
	doc := grepDoc()
	m := drive(t, testModel(t, standalone(&doc)), tea.WindowSizeMsg{Width: 60, Height: 7})
	for range len(doc.Options) - 1 {
		m = drive(t, m, down)
	}
	mustContain(t, view(m), "▌  --color")
	for range len(doc.Options) {
		m = drive(t, m, up)
	}
	mustContain(t, view(m), "▌  -i")
}

func TestNoDocumentShowsImportHint(t *testing.T) {
	s := Session{Mode: ModeStandalone, Command: "reporter", Render: testRender}
	m := testModel(t, s)
	out := view(m)
	mustContain(t, out, "reporter: no documentation was found.")
	mustContain(t, out, "hmm --from-stdin reporter")
	mustContain(t, out, "enter close • esc cancel")
	m = drive(t, m, tab, ctrl('d'))
	if m.done || m.screen != screenNoSource {
		t.Fatal("the no-source view must stay read-only")
	}
	m = drive(t, m, enter)
	if res := m.result(); res.Outcome != OutcomeNoSource {
		t.Fatalf("result = %+v", res)
	}
}

func probeSession(t *testing.T, calls *int, doc domain.Document, err error) Session {
	t.Helper()
	return Session{
		Mode:    ModeStandalone,
		Command: "reporter",
		Render:  testRender,
		Probe: &ProbeOffer{Path: "/opt/bin/reporter", Arg: "--help", Run: func(context.Context) (domain.Document, error) {
			*calls++
			return doc, err
		}},
	}
}

func reporterDoc(t *testing.T) domain.Document {
	t.Helper()
	text := "reporter [options]\n  --compact  Omit blank lines\n"
	compact := option(text, "--compact", "Omit blank lines", flag("--compact"))
	return domain.Document{Command: "reporter", Source: domain.SourceProbe, Label: "reporter --help", Text: text, Options: []domain.Option{compact}}
}

func TestProbeConsentDefaultsToNo(t *testing.T) {
	for name, msgs := range map[string][]tea.Msg{
		"enter": {enter},
		"n":     keys("n"),
		"N":     keys("N"),
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			m := testModel(t, probeSession(t, &calls, reporterDoc(t), nil))
			out := view(m)
			mustContain(t, out, "Run /opt/bin/reporter --help once to read its help? [y/N]")
			m = drive(t, m, keys("x")...)
			m = drive(t, m, msgs...)
			if res := m.result(); !m.done || res.Outcome != OutcomeNoSource {
				t.Fatalf("result = %+v", res)
			}
			if calls != 0 {
				t.Fatalf("declining ran the probe %d times", calls)
			}
		})
	}
}

func TestProbePromptShowsTheSubcommandWords(t *testing.T) {
	calls := 0
	s := probeSession(t, &calls, reporterDoc(t), nil)
	s.Probe.Path, s.Probe.Words = "/usr/bin/docker", []string{"compose", "up"}
	m := testModel(t, s)
	mustContain(t, view(m), "Run /usr/bin/docker compose up --help once to read its help? [y/N]")
	m.probeUsed, m.screen = true, screenProbing
	mustContain(t, view(m), "Running /usr/bin/docker compose up --help ...")
	if calls != 0 {
		t.Fatalf("showing the prompt ran the probe %d times", calls)
	}
}

func TestProbeCancelIsNotConsent(t *testing.T) {
	calls := 0
	m := drive(t, testModel(t, probeSession(t, &calls, reporterDoc(t), nil)), esc)
	if res := m.result(); res.Outcome != OutcomeCancelled || calls != 0 {
		t.Fatalf("result = %+v, calls = %d", res, calls)
	}
}

func TestApprovedProbeRunsOnceAndOpensThePicker(t *testing.T) {
	for _, answer := range []string{"y", "Y"} {
		t.Run(answer, func(t *testing.T) {
			calls := 0
			m := testModel(t, probeSession(t, &calls, reporterDoc(t), nil))
			m = typing(t, m, answer)
			if calls != 1 || m.screen != screenList {
				t.Fatalf("calls = %d, screen = %d", calls, m.screen)
			}
			m = typing(t, m, "blank")
			m = drive(t, m, enter)
			res := m.result()
			if res.Outcome != OutcomeAccepted || res.Text != "reporter --compact" || res.Document.Source != domain.SourceProbe {
				t.Fatalf("result = %+v", res)
			}
		})
	}
}

func TestIncompleteProbeOutputIsReadOnly(t *testing.T) {
	calls := 0
	m := testModel(t, probeSession(t, &calls, reporterDoc(t), errors.New("output truncated")))
	m = typing(t, m, "y")
	if m.screen != screenViewer {
		t.Fatalf("screen = %d, want the viewer", m.screen)
	}
	out := view(m)
	mustContain(t, out, "incomplete (output truncated)")
	mustContain(t, out, "--compact")
	mustNotContain(t, out, "Ctrl+D")
	m = drive(t, m, enter, ctrl('d'))
	if m.done {
		t.Fatal("viewer-only mode accepted or toggled")
	}
	m = drive(t, m, esc)
	if res := m.result(); res.Outcome != OutcomeCancelled {
		t.Fatalf("result = %+v", res)
	}
}

func TestFailedProbeLeavesTheImportHint(t *testing.T) {
	calls := 0
	m := testModel(t, probeSession(t, &calls, domain.Document{}, errors.New("timed out")))
	m = typing(t, m, "y")
	out := view(m)
	mustContain(t, out, "The help probe failed: timed out")
	mustNotContain(t, out, "[y/N]")
	m = typing(t, m, "y")
	if calls != 1 {
		t.Fatalf("probe ran %d times, want once", calls)
	}
	m = drive(t, m, enter)
	if res := m.result(); res.Outcome != OutcomeNoSource {
		t.Fatalf("result = %+v", res)
	}
}

func TestWidgetNeverProbes(t *testing.T) {
	calls := 0
	s := probeSession(t, &calls, reporterDoc(t), nil)
	s.Mode = ModeWidget
	m := testModel(t, s)
	mustNotContain(t, view(m), "[y/N]")
	mustContain(t, view(m), "try hmm reporter in a terminal")
	m = typing(t, m, "y")
	if calls != 0 || m.done {
		t.Fatalf("calls = %d", calls)
	}
}

func TestDocumentWithoutOptionsOpensViewerOnly(t *testing.T) {
	doc := domain.Document{Command: "prose", Label: "prose(1)", Text: "Only prose here.\nNothing parsed.\n"}
	m := testModel(t, standalone(&doc))
	if m.screen != screenViewer {
		t.Fatalf("screen = %d", m.screen)
	}
	m = typing(t, m, "parsed")
	m = drive(t, m, enter, ctrl('d'))
	if m.done || m.screen != screenViewer {
		t.Fatal("viewer-only mode must not accept or return")
	}
}

func TestRunRejectsIncompleteSessions(t *testing.T) {
	doc := grepDoc()
	cases := map[string]Session{
		"no terminal":     {Mode: ModeStandalone, Command: "grep", Doc: &doc, Render: testRender},
		"widget, no line": {Mode: ModeWidget, Command: "grep", Doc: &doc, Render: testRender, Input: strings.NewReader(""), Output: &strings.Builder{}},
		"no command":      {Mode: ModeStandalone, Doc: &doc, Render: testRender, Input: strings.NewReader(""), Output: &strings.Builder{}},
		"no render":       {Mode: ModeStandalone, Command: "grep", Doc: &doc, Input: strings.NewReader(""), Output: &strings.Builder{}},
	}
	for name, s := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Run(t.Context(), s); !errors.Is(err, ErrSession) {
				t.Fatalf("Run error = %v, want ErrSession", err)
			}
		})
	}
}
