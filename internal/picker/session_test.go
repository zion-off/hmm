package picker

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	hmmctx "hmm/internal/context"
	"hmm/internal/domain"
)

func TestArgumentRowsAreInspectableNotInsertable(t *testing.T) {
	const intro = "Usage: tool [options] <source>\nArguments:\n  "
	const desc = "Use a remote location or a previously configured name for the input."
	doc := domain.Document{
		Command: "tool", Synopsis: "tool [options] <source>",
		Text: intro + "<source>   " + desc,
		Arguments: []domain.Argument{{
			Name: "<source>", Description: desc,
			Excerpt: domain.Span{Start: len(intro), End: len(intro) + len("<source>   ") + len(desc)},
		}},
	}
	m := drive(t, testModel(t, widgetSession(t, doc, "tool |")), tea.WindowSizeMsg{Width: 52, Height: 24})
	m = typing(t, m, "remote")
	mustContain(t, view(m), "<source>")
	m = drive(t, m, tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift})
	mustContain(t, view(m), "input.")
	m = drive(t, m, tab, enter)
	if m.done || len(m.selection) != 0 || m.preview().text != "" {
		t.Fatal("argument was selectable or previewed as a literal")
	}
	m = drive(t, m, ctrl('d'))
	if m.screen != screenViewer || m.viewer.SelectedLine() != 2 {
		t.Fatalf("viewer did not open at argument: %s", view(m))
	}
	m = drive(t, m, ctrl('d'))
	if m.query.text != "remote" || m.screen != screenList {
		t.Fatal("lost argument search after closing the viewer")
	}
}

func TestArgumentSearchPreservesDefaultOption(t *testing.T) {
	doc := domain.Document{
		Command: "tool", Synopsis: "tool [options] <source>",
		Arguments: []domain.Argument{{Name: "<source>", Description: "Choose a location or the name of a previously configured alias."}},
		Options: []domain.Option{{
			ID:          domain.OptionID{Spelling: "--all"},
			Spellings:   []domain.Spelling{{Text: "--all", Arity: domain.ArityNone}},
			Description: "Use every source.",
		}},
	}
	m := drive(t, testModel(t, standalone(&doc)), tea.WindowSizeMsg{Width: 60, Height: 30})
	if got := highlighted(t, m); got != "--all" {
		t.Fatalf("default choice = %q", got)
	}
	m = typing(t, m, "source")
	if r, ok := m.highlightedRow(); !ok || r.kind != rowArgument {
		t.Fatalf("expected source argument first: %s", view(m))
	}
	m = drive(t, m, tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift})
	mustContain(t, view(m), "alias.")
	m = drive(t, m, down, enter)
	if !m.done || m.result().Text != "tool --all" {
		t.Fatalf("option no longer selectable: %+v", m.result())
	}
}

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
		Probe: &ProbeOffer{Path: "/opt/bin/reporter", Arg: "--help", Remembered: true, Run: func(context.Context) (domain.Document, error) {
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
			mustContain(t, out, "Run /opt/bin/reporter --help to read its help? [y/N]")
			mustContain(t, out, "The approval is remembered until the executable changes.")
			mustContain(t, out, "or Import a manual with: hmm --from-stdin reporter")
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
	mustContain(t, view(m), "Run /usr/bin/docker compose up --help to read its help? [y/N]")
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

// widgetProbeSession offers the probe in a widget session on line, where
// | marks the cursor, for a command with no documentation. The line is
// interpreted without a document, as the entry point does.
func widgetProbeSession(t *testing.T, calls *int, line string) Session {
	t.Helper()
	cursor := strings.Index(line, "|")
	text := strings.Replace(line, "|", "", 1)
	res, rejection := hmmctx.ResolveTarget(domain.Line{Text: text, Cursor: cursor}, hmmctx.SingleDoc(nil))
	if !rejection.OK() {
		t.Fatalf("ResolveTarget(%q) rejected: %s", line, rejection.Message)
	}
	doc := reporterDoc(t)
	doc.Synopsis = "reporter [OPTION]... [FILE]..."
	s := probeSession(t, calls, doc, nil)
	s.Mode, s.Resolved = ModeWidget, &res
	s.ReResolve = func(help domain.Document) *hmmctx.Resolved {
		res, rejection := hmmctx.ResolveTarget(domain.Line{Text: text, Cursor: cursor}, hmmctx.SingleDoc(&help))
		if !rejection.OK() {
			return nil
		}
		return &res
	}
	return s
}

func TestWidgetProbeConsentDefaultsToNo(t *testing.T) {
	for name, msgs := range map[string][]tea.Msg{
		"enter": {enter},
		"n":     keys("n"),
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			m := testModel(t, widgetProbeSession(t, &calls, "reporter |"))
			out := view(m)
			mustContain(t, out, "Run /opt/bin/reporter --help to read its help? [y/N]")
			mustNotContain(t, out, "--from-stdin")
			m = drive(t, m, msgs...)
			if res := m.result(); !m.done || res.Outcome != OutcomeNoSource || calls != 0 {
				t.Fatalf("result = %+v, calls = %d", res, calls)
			}
		})
	}
}

func TestWidgetApprovedProbeMakesTheLineEditable(t *testing.T) {
	for _, tc := range []struct{ line, text string }{
		{"reporter |", "--compact "},
		{"reporter log.txt|", "--compact "},
	} {
		t.Run(tc.line, func(t *testing.T) {
			calls := 0
			m := testModel(t, widgetProbeSession(t, &calls, tc.line))
			if m.resolved.Editable {
				t.Fatal("a line without documentation must start read-only")
			}
			m = typing(t, m, "y")
			if calls != 1 || m.screen != screenList || !m.resolved.Editable {
				t.Fatalf("calls = %d, screen = %d, editable = %v (%s)", calls, m.screen, m.resolved.Editable, m.resolved.Reason)
			}
			m = drive(t, typing(t, m, "blank"), enter)
			res := m.result()
			if res.Outcome != OutcomeAccepted || res.Text != tc.text || res.Resolved == nil || res.Resolved.InsertionStart() != len("reporter ") {
				t.Fatalf("result = %+v", res)
			}
		})
	}
}

// TestWidgetWithoutAnOfferSuggestsNoImport: supplied text and help
// probed from the CLI don't reach the widget, so it suggests neither.
func TestWidgetWithoutAnOfferSuggestsNoImport(t *testing.T) {
	calls := 0
	s := widgetProbeSession(t, &calls, "reporter |")
	s.Probe = nil
	m := testModel(t, s)
	out := view(m)
	mustContain(t, out, "reporter: no documentation was found.")
	mustNotContain(t, out, "[y/N]")
	mustNotContain(t, out, "--from-stdin")
	mustNotContain(t, out, "in a terminal")
	m = typing(t, m, "y")
	if m.done {
		t.Fatal("y without an offer must do nothing")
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

// chainProbeSession is a widget session on a line whose chain extends
// beyond its documentation: the target has a document and a probe is
// offered beside it on the list screen.
func chainProbeSession(t *testing.T, calls *int, line string) Session {
	t.Helper()
	cursor := strings.Index(line, "|")
	text := strings.Replace(line, "|", "", 1)
	root := &domain.Document{
		Command:  "docker",
		Synopsis: "docker [OPTIONS] COMMAND",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "--context"}, Spellings: []domain.Spelling{
				{Text: "--context", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
		},
	}
	res, rejection := hmmctx.ResolveTarget(domain.Line{Text: text, Cursor: cursor}, hmmctx.SingleDoc(root))
	if !rejection.OK() {
		t.Fatalf("ResolveTarget(%q) rejected: %s", line, rejection.Message)
	}
	if len(res.Pending) == 0 {
		t.Fatalf("%q has no pending chain to probe", line)
	}
	help := reporterDoc(t)
	s := probeSession(t, calls, help, nil)
	s.Mode, s.Resolved, s.Doc = ModeWidget, &res, root
	s.Probe.Words = res.Pending
	s.ReResolve = func(domain.Document) *hmmctx.Resolved { return &res }
	return s
}

// TestListProbeConsentShowsBesideTheOptions: the consent line appears
// with the target's own options, and typing a query dismisses it.
func TestListProbeConsentShowsBesideTheOptions(t *testing.T) {
	calls := 0
	m := testModel(t, chainProbeSession(t, &calls, "docker compose up |"))
	out := view(m)
	mustContain(t, out, "--context")
	mustContain(t, out, "Run /opt/bin/reporter compose up --help to read its help? [y/N]")
	mustContain(t, out, "The approval is remembered until the executable changes.")
	m = typing(t, m, "d")
	mustNotContain(t, view(m), "[y/N]")
	if calls != 0 {
		t.Fatalf("typing dismissed the offer but ran the probe %d times", calls)
	}
}

// TestListProbeRunsOnYesAndKeepsTheOptions: a literal y runs the probe
// once, and the help's options replace the list.
func TestListProbeRunsOnYesAndKeepsTheOptions(t *testing.T) {
	calls := 0
	m := testModel(t, chainProbeSession(t, &calls, "docker compose up |"))
	m = typing(t, m, "y")
	if calls != 1 {
		t.Fatalf("calls = %d, want the probe to run once", calls)
	}
	mustContain(t, view(m), "--compact")
	mustNotContain(t, view(m), "[y/N]")
	mustNotContain(t, view(m), "--context")
}

// TestListProbeDeclineKeepsTheList: n dismisses the offer, and the
// letter still types, so a search that starts with n works.
func TestListProbeDeclineKeepsTheList(t *testing.T) {
	calls := 0
	m := testModel(t, chainProbeSession(t, &calls, "docker compose up |"))
	m = typing(t, m, "n")
	if calls != 0 || m.done {
		t.Fatalf("n dismissed the offer: calls = %d, done = %v", calls, m.done)
	}
	mustNotContain(t, view(m), "[y/N]")
	mustContain(t, view(m), "> n")
	m = drive(t, m, press(tea.KeyBackspace))
	mustContain(t, view(m), "--context")
}

func TestScopedOnlyManualAllowsProbeConsent(t *testing.T) {
	calls := 0
	s := chainProbeSession(t, &calls, "docker compose up |")
	s.Doc.Options[0].ID.Scope = "other"
	s.Doc.Text = "Options for other:\n  --context NAME"
	m := testModel(t, s)
	mustContain(t, view(m), "Run /opt/bin/reporter compose up --help to read its help? [y/N]")
	mustNotContain(t, view(m), "--context")
	if declined := typing(t, m, "n"); declined.screen != screenViewer || calls != 0 {
		t.Fatal("declining should open the manual without running the probe")
	}
	approved := typing(t, m, "y")
	if calls != 1 {
		t.Fatalf("probe ran %d times, want once", calls)
	}
	mustContain(t, view(approved), "--compact")
}

func TestScopedOnlyProbeKeepsTheList(t *testing.T) {
	calls := 0
	s := chainProbeSession(t, &calls, "docker compose up |")
	help := reporterDoc(t)
	help.Options[0].ID.Scope = "other"
	s.Probe.Run = func(context.Context) (domain.Document, error) { return help, nil }
	s.ReResolve = func(domain.Document) *hmmctx.Resolved {
		t.Fatal("discarded probe changed the target")
		return nil
	}
	m := typing(t, testModel(t, s), "y")
	mustContain(t, view(m), "--context")
	mustContain(t, view(m), "The probed help showed no options")
}

// TestEmptyProbedHelpKeepsTheList: help with nothing to list keeps the
// options the probe was offered beside, with a note, instead of
// replacing them with the viewer.
func TestEmptyProbedHelpKeepsTheList(t *testing.T) {
	calls := 0
	s := chainProbeSession(t, &calls, "docker compose up |")
	s.Probe.Run = func(context.Context) (domain.Document, error) {
		calls++
		return domain.Document{Command: "docker compose up", Text: "docker compose up: no options"}, nil
	}
	m := testModel(t, s)
	m = typing(t, m, "y")
	if calls != 1 {
		t.Fatalf("calls = %d, want the probe to run once", calls)
	}
	mustContain(t, view(m), "The probed help showed no options; the ones you have stay.")
	mustContain(t, view(m), "--context")
	if m.screen != screenList {
		t.Fatalf("screen = %v, want the list", m.screen)
	}
}

// TestEntryScreenProbeFailureKeepsTheEntry: a probe that fails while a
// value is being typed keeps the entry screen and the list behind it.
func TestEntryScreenProbeFailureKeepsTheEntry(t *testing.T) {
	calls := 0
	s := chainProbeSession(t, &calls, "docker compose up |")
	s.Probe.Run = func(context.Context) (domain.Document, error) {
		calls++
		return domain.Document{}, errors.New("timed out")
	}
	m := testModel(t, s)
	// y starts the probe; its command is not awaited, so the result can
	// arrive while the user is typing a value.
	next, _ := m.Update(keys("y")[0])
	m = next.(model)
	m = drive(t, m, tab) // --context needs a value: the entry screen
	if m.screen != screenEntry {
		t.Fatalf("screen = %v, want the entry screen", m.screen)
	}
	m = step(t, m, probedMsg{result: probeResult{err: errors.New("timed out")}})
	if m.screen != screenEntry {
		t.Fatalf("screen = %v, want the entry screen kept", m.screen)
	}
	if m.probeRun {
		t.Fatal("the probe is still marked running")
	}
	if m.notice != "The help probe failed: timed out" {
		t.Fatalf("notice = %q, want the failure noted", m.notice)
	}
	if len(m.doc.Options) == 0 {
		t.Fatal("the list behind the entry screen was discarded")
	}
	m = typing(t, m, "prod")
	m = drive(t, m, enter)
	mustContain(t, view(m), "--context")
}

// TestEntryScreenEmptyProbedHelpKeepsTheEntry: help with nothing to
// list keeps the entry screen too, and the note says so.
func TestEntryScreenEmptyProbedHelpKeepsTheEntry(t *testing.T) {
	calls := 0
	s := chainProbeSession(t, &calls, "docker compose up |")
	s.Probe.Run = func(context.Context) (domain.Document, error) {
		calls++
		return domain.Document{Command: "docker compose up", Text: "no options"}, nil
	}
	m := testModel(t, s)
	next, _ := m.Update(keys("y")[0])
	m = next.(model)
	m = drive(t, m, tab)
	m = step(t, m, probedMsg{result: probeResult{doc: domain.Document{Command: "docker compose up", Text: "no options"}}})
	if m.screen != screenEntry {
		t.Fatalf("screen = %v, want the entry screen kept", m.screen)
	}
	if m.notice != "The probed help showed no options; the ones you have stay." {
		t.Fatalf("notice = %q, want the empty help noted", m.notice)
	}
	if len(m.doc.Options) == 0 {
		t.Fatal("the list behind the entry screen was discarded")
	}
	m = typing(t, m, "prod")
	m = drive(t, m, enter)
	mustContain(t, view(m), "--context")
}

// TestViewerProbeResultIsInstalled: a probe that finishes while the
// docs viewer is open installs its help instead of dropping it.
func TestViewerProbeResultIsInstalled(t *testing.T) {
	calls := 0
	m := testModel(t, chainProbeSession(t, &calls, "docker compose up |"))
	next, _ := m.Update(keys("y")[0])
	m = next.(model)
	m = drive(t, m, ctrl('d')) // the docs viewer
	if m.screen != screenViewer {
		t.Fatalf("screen = %v, want the viewer", m.screen)
	}
	m = step(t, m, probedMsg{result: probeResult{doc: reporterDoc(t)}})
	if m.probeRun {
		t.Fatal("the probe is still marked running")
	}
	if m.screen != screenList {
		t.Fatalf("screen = %v, want the list with the probed help", m.screen)
	}
	mustContain(t, view(m), "--compact")
}

// TestProbeResultClearsTheSelection: a selection made while the probe
// runs does not survive the document it brings.
func TestProbeResultClearsTheSelection(t *testing.T) {
	calls := 0
	m := testModel(t, chainProbeSession(t, &calls, "docker compose up |"))
	next, _ := m.Update(keys("y")[0])
	m = next.(model)
	m = drive(t, m, tab)
	m = typing(t, m, "prod")
	m = drive(t, m, enter)
	if got := selected(m); len(got) != 1 {
		t.Fatalf("selection = %v, want the value collected", got)
	}
	m = step(t, m, probedMsg{result: probeResult{doc: reporterDoc(t)}})
	if got := selected(m); len(got) != 0 {
		t.Fatalf("selection survived the document change: %v", got)
	}
	mustContain(t, view(m), "--compact")
}

// TestListProbeFailureKeepsTheList: a failed probe leaves the list it
// was offered beside, with the failure noted.
func TestListProbeFailureKeepsTheList(t *testing.T) {
	calls := 0
	s := chainProbeSession(t, &calls, "docker compose up |")
	s.Probe.Run = func(context.Context) (domain.Document, error) {
		calls++
		return domain.Document{}, errors.New("timed out")
	}
	m := testModel(t, s)
	m = typing(t, m, "y")
	if calls != 1 {
		t.Fatalf("calls = %d, want the probe to run once", calls)
	}
	mustContain(t, view(m), "The help probe failed: timed out")
	mustContain(t, view(m), "--context")
	if m.screen != screenList {
		t.Fatalf("screen = %v, want the list", m.screen)
	}
}

// TestLiveFrameUsesItsWholeReservation: a live session's frame fills
// exactly the rows reserved below the shell line, so the header blocks
// it needs still fit.
func TestLiveFrameUsesItsWholeReservation(t *testing.T) {
	doc := grepDoc()
	res, rejection := hmmctx.ResolveTarget(domain.Line{Text: "grep ", Cursor: len("grep ")}, hmmctx.SingleDoc(&doc))
	if !rejection.OK() {
		t.Fatalf("ResolveTarget rejected: %s", rejection.Message)
	}
	s := Session{
		Mode:     ModeWidget,
		Command:  "grep",
		Doc:      &doc,
		Resolved: &res,
		Render:   testRender,
	}
	reserve := Height(s, 100, 40)
	s.Line = &LinePreview{Draw: func(string) string { return "" }, Width: 100, Height: 40, Start: res.InsertionStart(), Rows: reserve}
	m := testModel(t, s)
	m = drive(t, m, tea.WindowSizeMsg{Width: 100, Height: 40})
	if h := m.frame().height(); h != reserve {
		t.Fatalf("frame height = %d, want the %d rows reserved below the line", h, reserve)
	}
	mustContain(t, view(m), `e.g. grep -i "todo" notes.txt`)
}

// TestHeightOfAProbeOfferCoversAnyDocument: a session that offers a
// probe may grow to any document once it runs, so its reservation is
// the most rows the picker can use, which covers the tallest document.
func TestHeightOfAProbeOfferCoversAnyDocument(t *testing.T) {
	offer := Session{
		Mode:    ModeStandalone,
		Command: "reporter",
		Render:  testRender,
		Probe:   &ProbeOffer{Path: "/opt/bin/reporter", Arg: "--help"},
	}
	if got := Height(offer, 80, 24); got != 21 {
		t.Fatalf("Height of a probe offer = %d, want the 21 rows below the line", got)
	}
	tall := domain.Document{Command: "reporter"}
	for i := range 40 {
		spelling := "--opt-" + string(rune('a'+i%26)) + string(rune('0'+i/26))
		tall.Options = append(tall.Options, domain.Option{
			ID:        domain.OptionID{Spelling: spelling},
			Spellings: []domain.Spelling{{Text: spelling, Arity: domain.ArityNone}},
		})
	}
	withDoc := Session{Mode: ModeStandalone, Command: "reporter", Doc: &tall, Render: testRender}
	if got := Height(withDoc, 80, 24); got > 21 {
		t.Fatalf("Height of a tall document = %d, want it within the 21 rows a probe reserves", got)
	}
}

// TestLineModeCapsTheFrameAtTheReservedRows: the terminal's own size
// never grows the picker past the rows reserved below the shell line,
// so on a short terminal the line and its preview stay on screen.
func TestLineModeCapsTheFrameAtTheReservedRows(t *testing.T) {
	root := &domain.Document{Command: "docker", Synopsis: "docker [OPTIONS] COMMAND"}
	for i := range 40 {
		spelling := "--opt-" + string(rune('a'+i%26)) + string(rune('0'+i/26))
		root.Options = append(root.Options, domain.Option{
			ID:        domain.OptionID{Spelling: spelling},
			Spellings: []domain.Spelling{{Text: spelling, Arity: domain.ArityNone}},
		})
	}
	res, rejection := hmmctx.ResolveTarget(domain.Line{Text: "docker compose up ", Cursor: len("docker compose up ")}, hmmctx.SingleDoc(root))
	if !rejection.OK() {
		t.Fatalf("ResolveTarget rejected: %s", rejection.Message)
	}
	s := Session{
		Mode:     ModeWidget,
		Command:  "docker",
		Doc:      root,
		Resolved: &res,
		Render:   testRender,
		Line:     &LinePreview{Draw: func(string) string { return "" }, Width: 100, Height: 19, Start: res.InsertionStart(), Rows: 16},
	}
	m := testModel(t, s)
	m = drive(t, m, tea.WindowSizeMsg{Width: 100, Height: 19})
	if m.height != 19 {
		t.Fatalf("height = %d, want the terminal's size, which the resize check compares against", m.height)
	}
	if h := m.frame().height(); h > 16 {
		t.Fatalf("frame height = %d, want it within the 16 rows reserved below the line", h)
	}
}

// TestNoSourceConsentWithoutRemembering: with caching off the prompt
// doesn't promise a remembered approval.
func TestNoSourceConsentWithoutRemembering(t *testing.T) {
	calls := 0
	s := probeSession(t, &calls, reporterDoc(t), nil)
	s.Probe.Remembered = false
	m := testModel(t, s)
	out := view(m)
	mustContain(t, out, "Run /opt/bin/reporter --help once to read its help? [y/N]")
	mustNotContain(t, out, "approval is remembered")
	mustContain(t, out, "y run once")
}

// TestListConsentWithoutRemembering: with caching off the list's
// consent doesn't promise a remembered approval either.
func TestListConsentWithoutRemembering(t *testing.T) {
	calls := 0
	s := chainProbeSession(t, &calls, "docker compose up |")
	s.Probe.Remembered = false
	m := testModel(t, s)
	out := view(m)
	mustContain(t, out, "Run /opt/bin/reporter compose up --help once to read its help? [y/N]")
	mustNotContain(t, out, "approval is remembered")
	mustContain(t, out, "y run once")
}

// TestLineSuffixFollowsTheAnchorAfterAProbe: the probe's re-resolution
// moves the insertion boundary, but the preview draws from the anchor
// the shell line was placed for, so the words before the new boundary
// stay on screen.
func TestLineSuffixFollowsTheAnchorAfterAProbe(t *testing.T) {
	root := &domain.Document{
		Command:  "docker",
		Synopsis: "docker [OPTIONS] COMMAND",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "--context"}, Spellings: []domain.Spelling{
				{Text: "--context", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
		},
	}
	composeUp := &domain.Document{
		Command:  "docker compose up",
		Source:   domain.SourceProbe,
		Synopsis: "docker compose up [OPTIONS] [SERVICE...]",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "--abort-on-container-exit"}, Spellings: []domain.Spelling{
				{Text: "--abort-on-container-exit", Arity: domain.ArityNone},
			}},
		},
	}
	lookup := func(command string, words []string) *domain.Document {
		switch len(words) {
		case 0:
			return root
		case 2:
			return composeUp
		}
		return nil
	}
	line := domain.Line{Text: "docker compose up ", Cursor: len("docker compose up ")}
	rootOnly := func(command string, words []string) *domain.Document {
		if len(words) == 0 {
			return root
		}
		return nil
	}
	res, rejection := hmmctx.ResolveTarget(line, rootOnly)
	if !rejection.OK() || res.InsertionStart() != len("docker ") || len(res.Pending) != 2 {
		t.Fatalf("the first resolution targets the root: %+v (%s)", res, rejection.Message)
	}
	s := Session{
		Mode:     ModeWidget,
		Command:  "docker",
		Doc:      root,
		Resolved: &res,
		Render:   testRender,
		Line:     &LinePreview{Draw: func(string) string { return "" }, Width: 100, Height: 19, Start: res.InsertionStart(), Rows: 16},
	}
	m := testModel(t, s)
	// The approved probe re-resolves the chain and installs its help.
	res2, rejection2 := hmmctx.ResolveTarget(line, lookup)
	if !rejection2.OK() || res2.InsertionStart() != len("docker compose up ") {
		t.Fatalf("the re-resolution targets the chain: %+v (%s)", res2, rejection2.Message)
	}
	m.resolved = &res2
	m = m.withDocument(*composeUp, nil)
	m = drive(t, m, down)
	want := "compose up --abort-on-container-exit "
	if got := m.lineSuffix(); got != want {
		t.Fatalf("line suffix = %q, want %q drawn from the anchor", got, want)
	}
}

// TestPreapprovedProbeRunsAsTheSessionOpens: an offer the settings
// approved never shows the prompt; the first view already says the
// probe is running, Init launches it once, and its options replace the
// no-source screen.
func TestPreapprovedProbeRunsAsTheSessionOpens(t *testing.T) {
	calls := 0
	s := probeSession(t, &calls, reporterDoc(t), nil)
	s.Probe.Preapproved = true
	m := testModel(t, s)
	out := view(m)
	mustNotContain(t, out, "[y/N]")
	mustContain(t, out, "Running /opt/bin/reporter --help ...")
	cmd := m.Init()
	if cmd == nil {
		t.Fatal("Init must launch a preapproved probe")
	}
	m = step(t, m, cmd())
	if calls != 1 || m.screen != screenList {
		t.Fatalf("calls = %d, screen = %d", calls, m.screen)
	}
	mustContain(t, view(m), "--compact")
	m = step(t, m, startProbeMsg{})
	if calls != 1 {
		t.Fatalf("a second start ran the probe %d times", calls)
	}
}

// TestPreapprovedChainProbeRunsBesideTheList: with options already on
// screen, a preapproved chain probe runs while the list stays, with no
// consent line.
func TestPreapprovedChainProbeRunsBesideTheList(t *testing.T) {
	calls := 0
	s := chainProbeSession(t, &calls, "docker compose up |")
	s.Probe.Preapproved = true
	m := testModel(t, s)
	out := view(m)
	mustNotContain(t, out, "[y/N]")
	mustContain(t, out, "--context")
	m = step(t, m, m.Init()())
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	mustContain(t, view(m), "--compact")
}

// TestUnapprovedProbeWaitsForConsent: without preapproval, opening the
// session launches nothing.
func TestUnapprovedProbeWaitsForConsent(t *testing.T) {
	calls := 0
	m := testModel(t, probeSession(t, &calls, reporterDoc(t), nil))
	if m.Init() != nil {
		t.Fatal("Init launched a probe nobody approved")
	}
	m = step(t, m, startProbeMsg{})
	if calls != 0 || m.screen != screenNoSource {
		t.Fatalf("calls = %d, screen = %d", calls, m.screen)
	}
}

// TestPreapprovedProbeStartsBehindTheViewer: the docs viewer opened
// before the probe started doesn't stop it.
func TestPreapprovedProbeStartsBehindTheViewer(t *testing.T) {
	calls := 0
	s := chainProbeSession(t, &calls, "docker compose up |")
	s.Probe.Preapproved = true
	m := testModel(t, s)
	start := m.Init()
	m = drive(t, m, ctrl('d'))
	if m.screen != screenViewer {
		t.Fatalf("screen = %d, want the viewer", m.screen)
	}
	m = step(t, m, start())
	if calls != 1 {
		t.Fatalf("calls = %d, want the probe to run behind the viewer", calls)
	}
}

// TestPreapprovedProbeNeverStartsAfterTheSession: a cancel that arrives
// before the probe starts ends the session with nothing run.
func TestPreapprovedProbeNeverStartsAfterTheSession(t *testing.T) {
	calls := 0
	s := probeSession(t, &calls, reporterDoc(t), nil)
	s.Probe.Preapproved = true
	m := testModel(t, s)
	start := m.Init()
	m = drive(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if !m.done {
		t.Fatal("esc must end the session")
	}
	m = step(t, m, start())
	if calls != 0 {
		t.Fatalf("calls = %d, want none after the session ended", calls)
	}
}
