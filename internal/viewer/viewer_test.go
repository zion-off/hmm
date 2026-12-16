package viewer

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/clipperhouse/displaywidth"

	"charm.land/lipgloss/v2"

	"hmm/internal/domain"
	"hmm/internal/theme"
)

const reporterText = `NAME
    reporter - summarize log files

OPTIONS
    --compact  Omit blank lines between sections of the report so that the output is denser than usual.
    --verbose  Explain each step.
    --blank-marker TEXT  Replace blank fields with TEXT.

NOTES
    Reports are written to standard output.
`

func reporterDoc() domain.Document {
	return domain.Document{
		Command: "reporter",
		Source:  domain.SourceManual,
		Label:   "reporter(1)",
		Text:    reporterText,
	}
}

// lineOf returns the index of the first line of reporterText containing s.
func lineOf(t *testing.T, s string) int {
	t.Helper()
	for i, line := range strings.Split(reporterText, "\n") {
		if strings.Contains(line, s) {
			return i
		}
	}
	t.Fatalf("no line contains %q", s)
	return -1
}

func excerptOf(t *testing.T, s string) domain.Span {
	t.Helper()
	at := strings.Index(reporterText, s)
	if at < 0 {
		t.Fatalf("text lacks %q", s)
	}
	return domain.Span{Start: at, End: at + len(s)}
}

func send(t *testing.T, m Model, msgs ...tea.Msg) Model {
	t.Helper()
	for _, msg := range msgs {
		var cmd tea.Cmd
		m, cmd = m.Update(msg)
		if cmd != nil {
			t.Fatalf("Update(%T) returned a command", msg)
		}
	}
	return m
}

func typeText(t *testing.T, m Model, text string) Model {
	t.Helper()
	for _, r := range text {
		code := r
		if r == ' ' {
			code = tea.KeySpace
		}
		m = send(t, m, tea.KeyPressMsg{Code: code, Text: string(r)})
	}
	return m
}

var (
	keyUp        = tea.KeyPressMsg{Code: tea.KeyUp}
	keyDown      = tea.KeyPressMsg{Code: tea.KeyDown}
	keyEnter     = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyTab       = tea.KeyPressMsg{Code: tea.KeyTab}
	keyBackspace = tea.KeyPressMsg{Code: tea.KeyBackspace}
	keyEscape    = tea.KeyPressMsg{Code: tea.KeyEscape}
	keyCtrlC     = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	keyCtrlD     = tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
	keyCtrlH     = tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl}
)

// plainView is the view as a terminal without color shows it.
func (m Model) plainView() string {
	return ansi.Strip(m.View())
}

// marks counts the places a view draws text in the match style, on a
// plain row or on the current-row bar.
func marks(view, text string) int {
	return strings.Count(view, matchStyle(false).Render(text)) +
		strings.Count(view, theme.Current(matchStyle(true)).Render(text))
}

// hasMatchStyling reports whether a view draws any text in the match
// style, whatever the text.
func hasMatchStyling(view string) bool {
	for _, style := range []lipgloss.Style{matchStyle(false), theme.Current(matchStyle(true))} {
		rendered := style.Render("x")
		if strings.Contains(view, rendered[:strings.Index(rendered, "x")]) {
			return true
		}
	}
	return false
}

func open(t *testing.T) Model {
	t.Helper()
	return New(reporterDoc(), FromBeginning(), ModeEmbedded).WithSize(80, 20)
}

func TestNewStartsAtBeginningWithEmptyQuery(t *testing.T) {
	m := open(t)
	if m.Query() != "" || m.SelectedLine() != 0 || m.Outcome() != OutcomeViewing {
		t.Fatalf("query %q line %d outcome %v", m.Query(), m.SelectedLine(), m.Outcome())
	}
	view := m.plainView()
	if !strings.HasPrefix(view, "reporter  reporter(1)\n") {
		t.Fatalf("header missing command and source label:\n%s", view)
	}
	if !strings.Contains(view, "▌ NAME") {
		t.Fatalf("first line not selected:\n%s", view)
	}
}

func TestHeaderFallsBackToSourceKind(t *testing.T) {
	doc := reporterDoc()
	doc.Label = ""
	doc.Source = domain.SourceSupplied
	view := New(doc, FromBeginning(), ModeViewerOnly).plainView()
	if !strings.HasPrefix(view, "reporter  supplied documentation\n") {
		t.Fatalf("got:\n%s", view)
	}
}

func TestStartsAtExcerpt(t *testing.T) {
	m := New(reporterDoc(), AtExcerpt(excerptOf(t, "--verbose")), ModeEmbedded).WithSize(80, 6)
	want := lineOf(t, "--verbose")
	if m.SelectedLine() != want {
		t.Fatalf("selected line %d, want %d", m.SelectedLine(), want)
	}
	if !strings.Contains(m.plainView(), "\n▌     --verbose  Explain each step.") {
		t.Fatalf("excerpt line not selected:\n%s", m.plainView())
	}
}

func TestUnknownExcerptStartsAtBeginning(t *testing.T) {
	m := New(reporterDoc(), AtExcerpt(domain.Span{}), ModeEmbedded)
	if m.SelectedLine() != 0 {
		t.Fatalf("selected line %d", m.SelectedLine())
	}
}

func TestExcerptNearEndShowsFullLastPage(t *testing.T) {
	m := New(reporterDoc(), AtExcerpt(excerptOf(t, "Reports are")), ModeEmbedded).WithSize(80, 8)
	view := m.plainView()
	if !strings.Contains(view, "▌     Reports are written") {
		t.Fatalf("excerpt line not visible:\n%s", view)
	}
	if lines := strings.Split(view, "\n"); len(lines) != 8 {
		t.Fatalf("view has %d lines, want a full page of 8:\n%s", len(lines), view)
	}
}

func TestTypingFiltersLiterallyAndCaseInsensitively(t *testing.T) {
	m := typeText(t, open(t), "BLANK")
	if m.Query() != "BLANK" {
		t.Fatalf("query %q", m.Query())
	}
	if want := lineOf(t, "--compact"); m.SelectedLine() != want {
		t.Fatalf("selected line %d, want %d", m.SelectedLine(), want)
	}
	view := m.plainView()
	for _, want := range []string{"> BLANK ", "Match 1/2", "Omit blank lines", "--blank-marker", "Replace blank fields"} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q:\n%s", want, view)
		}
	}
	if got := marks(m.View(), "blank"); got != 3 {
		t.Errorf("%d occurrences of blank are marked, want 3:\n%s", got, view)
	}
}

func TestQueryIsNotARegularExpression(t *testing.T) {
	m := typeText(t, open(t), "bl.nk")
	if !strings.Contains(m.plainView(), "No matches") {
		t.Fatalf("pattern syntax matched:\n%s", m.plainView())
	}
	m = typeText(t, open(t), "-mark")
	if want := lineOf(t, "--blank-marker"); m.SelectedLine() != want {
		t.Fatalf("selected line %d, want %d", m.SelectedLine(), want)
	}
}

func TestQueryWithSpaces(t *testing.T) {
	m := typeText(t, open(t), "each step")
	if want := lineOf(t, "Explain each step"); m.SelectedLine() != want {
		t.Fatalf("selected line %d, want %d", m.SelectedLine(), want)
	}
	if !strings.Contains(m.plainView(), "Explain each step.") || marks(m.View(), "each step") != 1 {
		t.Fatalf("each step is not marked once:\n%s", m.plainView())
	}
}

func TestUpDownMoveBetweenMatchingLines(t *testing.T) {
	m := typeText(t, open(t), "blank")
	compact, marker := lineOf(t, "--compact"), lineOf(t, "--blank-marker")
	steps := []struct {
		key  tea.KeyPressMsg
		want int
	}{
		{keyDown, marker},
		{keyDown, marker}, // clamped at the last match
		{keyUp, compact},
		{keyUp, compact}, // clamped at the first match
	}
	for i, s := range steps {
		m = send(t, m, s.key)
		if m.SelectedLine() != s.want {
			t.Fatalf("step %d: selected line %d, want %d", i, m.SelectedLine(), s.want)
		}
	}
	if !strings.Contains(m.plainView(), "Match 1/2") {
		t.Fatalf("got:\n%s", m.plainView())
	}
}

func TestUpDownScrollWhenQueryEmpty(t *testing.T) {
	m := send(t, open(t), keyDown, keyDown)
	if m.SelectedLine() != 2 {
		t.Fatalf("selected line %d, want 2", m.SelectedLine())
	}
	m = send(t, m, keyUp, keyUp, keyUp)
	if m.SelectedLine() != 0 {
		t.Fatalf("selected line %d, want 0 (clamped)", m.SelectedLine())
	}
	last := len(newSource(reporterText).lines) - 1
	for range last + 5 {
		m = send(t, m, keyDown)
	}
	if m.SelectedLine() != last {
		t.Fatalf("selected line %d, want %d (clamped)", m.SelectedLine(), last)
	}
}

func TestScrollMovesViewOneLine(t *testing.T) {
	m := open(t).WithSize(80, 5) // header, search, two rows, footer
	m = send(t, m, keyDown)
	lines := strings.Split(m.plainView(), "\n")
	if strings.TrimRight(lines[2], " ") != "▌     reporter - summarize log files" {
		t.Fatalf("top row %q", lines[2])
	}
}

func TestBackspaceEditsQuery(t *testing.T) {
	m := typeText(t, open(t), "verbosé")
	m = send(t, m, keyBackspace)
	if m.Query() != "verbos" {
		t.Fatalf("query %q", m.Query())
	}
	if want := lineOf(t, "--verbose"); m.SelectedLine() != want {
		t.Fatalf("selected line %d, want %d", m.SelectedLine(), want)
	}
	m = send(t, m, keyCtrlH)
	if m.Query() != "verbo" {
		t.Fatalf("ctrl+h: query %q", m.Query())
	}
}

func TestClearingQueryReturnsToSearchOrigin(t *testing.T) {
	m := send(t, open(t), keyDown, keyDown)
	m = typeText(t, m, "out")
	if m.SelectedLine() == 2 {
		t.Fatal("search did not move the selection")
	}
	m = send(t, m, keyBackspace, keyBackspace, keyBackspace, keyBackspace)
	if m.Query() != "" || m.SelectedLine() != 2 {
		t.Fatalf("query %q line %d, want empty query at line 2", m.Query(), m.SelectedLine())
	}
}

func TestSearchStartsFromOriginAndWraps(t *testing.T) {
	start := AtExcerpt(excerptOf(t, "--verbose"))
	m := typeText(t, New(reporterDoc(), start, ModeEmbedded), "blank")
	if want := lineOf(t, "--blank-marker"); m.SelectedLine() != want {
		t.Fatalf("selected line %d, want the first match after the excerpt %d", m.SelectedLine(), want)
	}
	m = typeText(t, New(reporterDoc(), start, ModeEmbedded), "summarize")
	if want := lineOf(t, "summarize"); m.SelectedLine() != want {
		t.Fatalf("selected line %d, want wrapped match %d", m.SelectedLine(), want)
	}
}

func TestNoMatchesKeepsSourceVisible(t *testing.T) {
	m := typeText(t, open(t), "zzz")
	view := m.plainView()
	if search := strings.Split(view, "\n")[1]; !strings.HasPrefix(search, "> zzz ") || !strings.HasSuffix(search, "No matches") {
		t.Fatalf("missing No matches:\n%s", view)
	}
	if !strings.Contains(view, "reporter - summarize log files") {
		t.Fatalf("source hidden:\n%s", view)
	}
	before := m.SelectedLine()
	m = send(t, m, keyDown, keyUp)
	if m.SelectedLine() != before {
		t.Fatalf("navigation without matches moved the selection")
	}
}

func TestEnterDoesNothing(t *testing.T) {
	for _, mode := range []Mode{ModeEmbedded, ModeViewerOnly} {
		m := typeText(t, New(reporterDoc(), FromBeginning(), mode), "blank")
		after := send(t, m, keyEnter, keyTab)
		if after.Query() != m.Query() || after.SelectedLine() != m.SelectedLine() || after.Outcome() != OutcomeViewing {
			t.Fatalf("mode %v: Enter changed state: query %q line %d outcome %v", mode, after.Query(), after.SelectedLine(), after.Outcome())
		}
	}
}

func TestFreshVisitStartsWithEmptyQuery(t *testing.T) {
	start := AtExcerpt(excerptOf(t, "--compact"))
	m := typeText(t, New(reporterDoc(), start, ModeEmbedded), "notes")
	m = send(t, m, keyCtrlD)
	if m.Outcome() != OutcomeReturn {
		t.Fatalf("outcome %v", m.Outcome())
	}
	again := New(reporterDoc(), start, ModeEmbedded)
	if again.Query() != "" || again.SelectedLine() != lineOf(t, "--compact") || again.Outcome() != OutcomeViewing {
		t.Fatalf("query %q line %d outcome %v", again.Query(), again.SelectedLine(), again.Outcome())
	}
}

func TestCtrlDReturnsToCaller(t *testing.T) {
	m := send(t, typeText(t, open(t), "blank"), keyCtrlD)
	if m.Outcome() != OutcomeReturn {
		t.Fatalf("outcome %v, want return", m.Outcome())
	}
	if !strings.Contains(open(t).plainView(), "ctrl+d back") {
		t.Fatal("embedded footer does not offer ctrl+d")
	}
}

func TestViewerOnlyHasNoReturn(t *testing.T) {
	m := send(t, New(reporterDoc(), FromBeginning(), ModeViewerOnly), keyCtrlD)
	if m.Outcome() != OutcomeViewing {
		t.Fatalf("outcome %v, want viewing", m.Outcome())
	}
	if strings.Contains(m.plainView(), "ctrl+d") {
		t.Fatalf("viewer-only footer offers ctrl+d:\n%s", m.plainView())
	}
}

func TestEscAndCtrlCCancel(t *testing.T) {
	for _, mode := range []Mode{ModeEmbedded, ModeViewerOnly} {
		for _, key := range []tea.KeyPressMsg{keyEscape, keyCtrlC} {
			m := send(t, typeText(t, New(reporterDoc(), FromBeginning(), mode), "x"), key)
			if m.Outcome() != OutcomeCancel {
				t.Fatalf("mode %v key %v: outcome %v", mode, key, m.Outcome())
			}
			m = send(t, typeText(t, m, "y"), keyCtrlD)
			if m.Query() != "x" || m.Outcome() != OutcomeCancel {
				t.Fatalf("input after cancel changed state: query %q outcome %v", m.Query(), m.Outcome())
			}
		}
	}
}

func TestPasteAppendsSingleLineText(t *testing.T) {
	m := send(t, open(t), tea.PasteMsg{Content: "each\nstep\x1b"})
	if m.Query() != "each step" {
		t.Fatalf("query %q", m.Query())
	}
}

func TestControlTextIsNotTyped(t *testing.T) {
	m := send(t, open(t),
		tea.KeyPressMsg{Code: 'x', Text: "\x1b[2J"},
		tea.KeyPressMsg{Code: 'a', Mod: tea.ModAlt, Text: "a"},
		tea.KeyPressMsg{Code: 'q', Mod: tea.ModCtrl},
	)
	if m.Query() != "[2J" {
		t.Fatalf("query %q", m.Query())
	}
}

func TestCapsLockDoesNotBreakCtrlD(t *testing.T) {
	m := send(t, open(t), tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl | tea.ModCapsLock})
	if m.Outcome() != OutcomeReturn {
		t.Fatalf("outcome %v", m.Outcome())
	}
}

type unrelatedMsg struct{}

func TestUnhandledMessagesAreIgnored(t *testing.T) {
	m := typeText(t, open(t), "blank")
	after := send(t, m, unrelatedMsg{}, tea.FocusMsg{}, tea.KeyReleaseMsg{Code: 'z', Text: "z"})
	if after.Query() != "blank" || after.SelectedLine() != m.SelectedLine() || after.Outcome() != OutcomeViewing {
		t.Fatalf("query %q line %d outcome %v", after.Query(), after.SelectedLine(), after.Outcome())
	}
}

func TestWindowSizeMessageResizes(t *testing.T) {
	m := send(t, open(t), tea.WindowSizeMsg{Width: 30, Height: 7})
	lines := strings.Split(m.plainView(), "\n")
	if len(lines) != 7 {
		t.Fatalf("view has %d lines, want 7:\n%s", len(lines), m.plainView())
	}
	for _, l := range lines {
		if displaywidth.String(l) > 30 {
			t.Fatalf("line %q wider than 30", l)
		}
	}
}

func TestNarrowWidthsKeepMatchedLineVisible(t *testing.T) {
	base := typeText(t, open(t), "denser")
	for width := 8; width <= 60; width++ {
		for height := 4; height <= 12; height++ {
			view := base.WithSize(width, height).plainView()
			lines := strings.Split(view, "\n")
			if len(lines) > height {
				t.Fatalf("%dx%d: %d lines:\n%s", width, height, len(lines), view)
			}
			for _, l := range lines {
				if displaywidth.String(l) > width {
					t.Fatalf("%dx%d: line %q too wide:\n%s", width, height, l, view)
				}
			}
			if !strings.Contains(view, "\n▌ ") {
				t.Fatalf("%dx%d: selected line hidden:\n%s", width, height, view)
			}
			if !hasMatchStyling(base.WithSize(width, height).View()) {
				t.Fatalf("%dx%d: match marker hidden:\n%s", width, height, view)
			}
			if !strings.HasPrefix(view, "> ") && !strings.Contains(view, "\n> ") {
				t.Fatalf("%dx%d: search line missing:\n%s", width, height, view)
			}
		}
	}
}

func TestNarrowWidthShortensSecondaryText(t *testing.T) {
	m := typeText(t, open(t), "zzz").WithSize(16, 8)
	lines := strings.Split(m.plainView(), "\n")
	if lines[0] != "reporter  rep..." {
		t.Fatalf("header %q", lines[0])
	}
	if strings.TrimRight(lines[1], " ") != "> zzz" || lines[2] != "No matches" {
		t.Fatalf("search lines %q, %q", lines[1], lines[2])
	}
	if footer := lines[len(lines)-1]; footer != "esc cancel" {
		t.Fatalf("footer %q", footer)
	}
}

func TestExtremeNarrowWidthsFitAndHeightOneIsOneLine(t *testing.T) {
	doc := domain.Document{Command: "x", Source: domain.SourceSupplied, Text: "a b c x y z"}
	for width := 1; width <= 7; width++ {
		m := New(doc, FromBeginning(), ModeEmbedded).WithSize(width, 10)
		m = send(t, m, tea.KeyPressMsg{Code: 'x', Text: "x"})
		view := m.plainView()
		for _, line := range strings.Split(view, "\n") {
			if got := displaywidth.String(line); got > width {
				t.Fatalf("width %d: a row is %d cells wide:\n%s", width, got, view)
			}
		}
	}
	doc = domain.Document{Command: "x", Source: domain.SourceSupplied, Text: "some text"}
	for height := 1; height <= 4; height++ {
		m := New(doc, FromBeginning(), ModeEmbedded).WithSize(40, height)
		view := m.plainView()
		if lines := strings.Count(view, "\n") + 1; lines > height {
			t.Fatalf("height %d: the view has %d lines:\n%s", height, lines, view)
		}
	}
	m := New(domain.Document{Command: "x", Source: domain.SourceSupplied, Text: "some text"}, FromBeginning(), ModeEmbedded).WithSize(40, 1)
	if lines := strings.Count(m.plainView(), "\n") + 1; lines != 1 {
		t.Fatalf("height 1: the view has %d lines, want exactly the search line:\n%s", lines, m.plainView())
	}
}

func TestTinySizesDoNotPanic(t *testing.T) {
	m := typeText(t, open(t), "blank")
	for width := -1; width <= 8; width++ {
		for height := -1; height <= 4; height++ {
			if m.WithSize(width, height).plainView() == "" {
				t.Fatalf("%dx%d: empty view", width, height)
			}
		}
	}
	if (Model{}).plainView() == "" {
		t.Fatal("zero model rendered nothing")
	}
}

func TestEmptySource(t *testing.T) {
	doc := domain.Document{Command: "reporter", Label: "reporter(1)"}
	m := typeText(t, New(doc, AtExcerpt(domain.Span{Start: 0, End: 4}), ModeViewerOnly), "x")
	m = send(t, m, keyDown, keyUp)
	if m.SelectedLine() != 0 || !strings.Contains(m.plainView(), emptySource) {
		t.Fatalf("line %d view:\n%s", m.SelectedLine(), m.plainView())
	}
}

func TestSourceControlsDisplayAsText(t *testing.T) {
	doc := domain.Document{Command: "reporter", Text: "safe\x1b[2Jtext\n"}
	view := New(doc, FromBeginning(), ModeViewerOnly).View()
	if strings.Contains(view, "\x1b[2J") || !strings.Contains(ansi.Strip(view), "safe?[2Jtext") {
		t.Fatalf("source control reached the terminal: %q", view)
	}
}

// Acceptance: with a manual containing only prose, search for a word on a
// wrapped line and exit. The viewer produces no output of its own; the
// session cancels.
func TestProseOnlySearchOnWrappedLineThenExit(t *testing.T) {
	prose := domain.Document{
		Command: "reporter",
		Label:   "reporter(1)",
		Text:    "Reporter reads log files and writes a summary that groups related entries together so that a long morning of noisy output becomes a handful of readable paragraphs.\n",
	}
	m := New(prose, FromBeginning(), ModeViewerOnly).WithSize(30, 12)
	m = typeText(t, m, "Readable")
	view := m.plainView()
	if marks(m.View(), "readable") != 1 || !strings.Contains(view, "Match 1/1") {
		t.Fatalf("wrapped match not highlighted:\n%s", view)
	}
	if strings.Count(view, "\n  ") < 2 {
		t.Fatalf("line did not wrap:\n%s", view)
	}
	m = send(t, m, keyEnter)
	if m.Outcome() != OutcomeViewing {
		t.Fatal("Enter ended a viewer-only session")
	}
	m = send(t, m, keyEscape)
	if m.Outcome() != OutcomeCancel {
		t.Fatalf("outcome %v, want cancel", m.Outcome())
	}
}
