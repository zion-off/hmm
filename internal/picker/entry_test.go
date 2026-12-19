package picker

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"hmm/internal/domain"
)

func TestValueEntryStartsEmptyAndCyclesPresets(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-e")
	m = drive(t, m, tab)
	if m.screen != screenEntry {
		t.Fatal("a value option must collect its value before selecting")
	}
	if len(m.selection) != 0 {
		t.Fatalf("selected before the value was confirmed: %v", selected(m))
	}
	out := view(m)
	mustContain(t, out, "Value for -e  Use PATTERNS as the patterns.")
	mustContain(t, out, "▌  > type a value")
	mustContain(t, out, "  TODO  to-do markers")
	mustContain(t, out, "-e needs a value")
	mustContain(t, out, "↑/↓ presets • enter confirm • ctrl+d docs • esc cancel")

	m = drive(t, m, down)
	if m.field.current() != "TODO" {
		t.Fatalf("Down focused %q, want the first preset", m.field.current())
	}
	mustContain(t, view(m), "on accept: grep -e TODO")
	m = drive(t, m, down, down)
	if m.field.current() != "" || m.field.focus != 0 {
		t.Fatal("Down past the last must cycle back to the custom field")
	}
	m = drive(t, m, up)
	if m.field.current() != "FIXME" {
		t.Fatalf("Up from the custom field focused %q, want the last preset", m.field.current())
	}
	m = drive(t, m, enter)
	if m.screen != screenList || m.done {
		t.Fatal("a Tab-initiated value must return to the list after confirmation")
	}
	if got := selected(m); !slices.Equal(got, []string{"-e=FIXME"}) {
		t.Fatalf("selection = %v", got)
	}
}

const rebaseText = `GIT-REBASE(1)

OPTIONS
    --empty={drop,keep,ask}  How to handle commits that become empty.
    -s, --strategy=STRATEGY  Use the given merge strategy.
`

func rebaseDoc() domain.Document {
	choices := []string{"drop", "keep", "ask"}
	empty := option(rebaseText, "--empty={drop,keep,ask}", "How to handle commits that become empty.",
		domain.Spelling{Text: "--empty", Arity: domain.ArityRequired, Join: domain.JoinEquals, Choices: choices})
	strategy := option(rebaseText, "-s, --strategy=STRATEGY", "Use the given merge strategy.",
		valued("-s", domain.JoinSeparate), valued("--strategy", domain.JoinEquals))
	return domain.Document{
		Command: "git",
		Source:  domain.SourceManual,
		Label:   "git-rebase(1)",
		Text:    rebaseText,
		Options: []domain.Option{empty, strategy},
	}
}

func TestValueEntryOffersDocumentedChoices(t *testing.T) {
	doc := rebaseDoc()
	m := typing(t, testModel(t, standalone(&doc)), "--empty")
	listHeight := strings.Count(view(m), "\n")
	m = drive(t, m, tab)
	out := view(m)
	if got := strings.Count(out, "\n"); got != listHeight {
		t.Fatalf("value entry draws %d lines, the list draws %d", got, listHeight)
	}
	mustContain(t, out, "▌  > type a value")
	mustContain(t, out, "  drop")
	mustContain(t, out, "  keep")
	mustContain(t, out, "  ask")
	mustContain(t, out, "↑/↓ presets • enter confirm • ctrl+d docs • esc cancel")

	m = drive(t, m, down, down, enter)
	if got := selected(m); !slices.Equal(got, []string{"--empty=keep"}) {
		t.Fatalf("selection = %v", got)
	}
}

func TestValueEntryWithoutChoicesOffersNone(t *testing.T) {
	doc := rebaseDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-s")
	m = drive(t, m, tab)
	if len(m.field.presets) != 0 {
		t.Fatalf("presets = %v, want none for an option the manual lists no values for", m.field.presets)
	}
	mustContain(t, view(m), "enter confirm • ctrl+d docs • esc cancel")
}

func TestTypingEditsTheCurrentValue(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-e")
	m = drive(t, m, tab, down)
	m = typing(t, m, "S")
	if m.field.focus != 0 || m.field.current() != "TODOS" {
		t.Fatalf("typing on a = focus %d value %q, want custom TODOS", m.field.focus, m.field.current())
	}
	m = drive(t, m, bksp, bksp)
	if m.field.current() != "TOD" {
		t.Fatalf("Backspace = %q", m.field.current())
	}
}

func TestEnterInitiatedValueFinishesAfterConfirmation(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-e")
	m = drive(t, m, enter)
	if m.screen != screenEntry || m.done {
		t.Fatal("Enter on a value option must collect the value first")
	}
	m = typing(t, m, "it's a b")
	mustContain(t, view(m), `on accept: grep -e 'it'\''s a b'`)
	m = drive(t, m, enter)
	res := m.result()
	if !m.done || res.Outcome != OutcomeAccepted || res.Text != `grep -e 'it'\''s a b'` {
		t.Fatalf("result = %+v", res)
	}
}

func TestInvalidValuesAreExplainedInPlace(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-e")
	m = drive(t, m, tab, enter)
	if m.screen != screenEntry || len(m.selection) != 0 {
		t.Fatal("an empty value was accepted")
	}
	mustContain(t, view(m), "a value is required")

	m = drive(t, m, tea.PasteMsg{Content: "two\nlines"})
	m = drive(t, m, enter)
	if m.screen != screenEntry || len(m.selection) != 0 {
		t.Fatal("a multiline value was accepted")
	}
	mustContain(t, view(m), "values cannot contain control characters")
	mustContain(t, view(m), "> two?lines")
}

func TestTabIsInactiveDuringValueEntry(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-e")
	m = drive(t, m, tab, tab)
	if m.screen != screenEntry {
		t.Fatalf("screen = %d, want value entry to continue", m.screen)
	}
}

func TestCtrlDOpensTheOptionDocsDuringValueEntry(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-e")
	m = typing(t, drive(t, m, tab), "TO")

	m = drive(t, m, ctrl('d'))
	if m.screen != screenViewer {
		t.Fatalf("screen = %d, want the viewer", m.screen)
	}
	mustContain(t, view(m), "-e PATTERNS, --regexp=PATTERNS  Use PATTERNS as the patterns.")

	m = drive(t, m, ctrl('d'))
	if m.screen != screenEntry || m.done {
		t.Fatalf("screen = %d done = %v, want the value prompt again", m.screen, m.done)
	}
	if m.field.current() != "TO" {
		t.Fatalf("value = %q, want what was typed before opening the docs", m.field.current())
	}
	m = drive(t, m, enter)
	if got := selected(m); !slices.Equal(got, []string{"-e=TO"}) {
		t.Fatalf("selection = %v", got)
	}
	if m.screen != screenList {
		t.Fatalf("screen = %d, want the list after confirming", m.screen)
	}
}

func TestCtrlDFromTheListStillReturnsToTheList(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-e")
	m = drive(t, m, ctrl('d'))
	if m.screen != screenViewer {
		t.Fatalf("screen = %d, want the viewer", m.screen)
	}
	m = drive(t, m, ctrl('d'))
	if m.screen != screenList {
		t.Fatalf("screen = %d, want the list", m.screen)
	}
}

func TestCancelDuringValueEntryCancelsTheSession(t *testing.T) {
	doc := grepDoc()
	for name, key := range map[string]tea.Msg{"esc": esc, "ctrl+c": ctrl('c')} {
		t.Run(name, func(t *testing.T) {
			m := drive(t, testModel(t, standalone(&doc)), tab) // -i selected
			m = typing(t, m, "-e")
			m = drive(t, m, tab)
			m = typing(t, m, "partial")
			m = drive(t, m, key)
			res := m.result()
			if !m.done || res.Outcome != OutcomeCancelled || res.Text != "" || len(res.Selection.Items) != 0 {
				t.Fatalf("result = %+v, want a cancelled session with no partial edit", res)
			}
		})
	}
}

func TestFindCollectsOneStartingPathFirst(t *testing.T) {
	doc := findDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-name")
	m = drive(t, m, tab)
	if m.screen != screenEntry || m.field.kind != entryPath {
		t.Fatal("find must ask for the starting path before the first value")
	}
	mustContain(t, view(m), "Starting path for find")
	mustContain(t, view(m), "find needs a starting path")
	m = drive(t, m, enter)
	if m.field.kind != entryPath {
		t.Fatal("an empty path was accepted")
	}
	mustContain(t, view(m), "hmm never invents one")

	m = typing(t, m, ".")
	m = drive(t, m, enter)
	if m.field.kind != entryValue {
		t.Fatal("the value prompt must follow the path")
	}
	m = typing(t, m, "*.go")
	m = drive(t, m, enter)
	mustContain(t, view(m), "on accept: find . -name '*.go'")

	// The path is kept: the next predicate goes straight to its value.
	for range len("-name") {
		m = drive(t, m, bksp)
	}
	m = typing(t, m, "modified")
	m = drive(t, m, tab)
	if m.field.kind != entryValue {
		t.Fatal("the starting path must be collected once per session")
	}
	m = drive(t, m, down)
	mustContain(t, view(m), "-7  fewer than seven complete days")
	m = drive(t, m, enter, enter)
	res := m.result()
	if res.Outcome != OutcomeAccepted || res.Text != "find . -name '*.go' -mtime -7" {
		t.Fatalf("result = %+v", res)
	}
	if res.Selection.Path != "." {
		t.Fatalf("selection path = %q", res.Selection.Path)
	}
}

func TestFindLiteralValuesStayOneArgument(t *testing.T) {
	doc := findDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-name")
	m = drive(t, m, enter)
	m = typing(t, m, "my dir")
	m = drive(t, m, enter)
	m = typing(t, m, "it's here *.txt")
	m = drive(t, m, enter)
	if res := m.result(); res.Text != `find 'my dir' -name 'it'\''s here *.txt'` {
		t.Fatalf("result = %+v", res)
	}
}

func TestFindPredicateStillNeedsThePathFirst(t *testing.T) {
	doc := findDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-type")
	m = drive(t, m, tab)
	if m.field.kind != entryPath {
		t.Fatal("the starting path must come first")
	}
	m = typing(t, m, "src")
	m = drive(t, m, enter)
	if m.screen != screenEntry {
		t.Fatal("the predicate's value comes after the path")
	}
	m = typing(t, m, "f")
	m = drive(t, m, enter)
	if m.screen != screenList {
		t.Fatal("a Tab-started predicate returns to the list after confirmation")
	}
	if got := selected(m); !slices.Equal(got, []string{"-type=f"}) {
		t.Fatalf("selection = %v", got)
	}
	m = drive(t, m, enter)
	if res := m.result(); res.Text != "find src -type f" {
		t.Fatalf("result = %+v", res)
	}
}

func TestFindUnsupportedPredicateIsNotSelectable(t *testing.T) {
	doc := findDoc()
	m := testModel(t, standalone(&doc))
	m = m.withDocument(doc, nil)
	// -empty is documented and takes no value, but the find grammar
	// inserts only the predicates whose values it knows.
	m = typing(t, m, "-empty")
	if idx := m.highlight; idx < 0 || m.state(m.rows[idx]) != stateReadOnly {
		t.Fatalf("an unsupported predicate must be read-only in the list: %+v", m.rows)
	}
}

func TestOtherCommandsNeverAskForAPath(t *testing.T) {
	doc := grepDoc()
	m := testModel(t, standalone(&doc))
	if m.needsPath {
		t.Fatal("grep does not take a starting path")
	}
}

// The value field edits at a cursor like the search line: Left and Right
// move it, typing inserts there and Backspace removes the rune before it.
func TestValueFieldEditsAtTheCursor(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-e")
	m = drive(t, m, tab)
	m = drive(t, m, keys("TOD")...)
	m = drive(t, m, press(tea.KeyLeft), press(tea.KeyLeft))
	m = drive(t, m, keys("x")...)
	m = drive(t, m, press(tea.KeyRight), bksp)
	if got := m.field.current(); got != "TxD" {
		t.Fatalf("value = %q, want %q", got, "TxD")
	}
}
