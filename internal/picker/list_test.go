package picker

import (
	"github.com/charmbracelet/x/ansi"
	"hmm/internal/theme"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"hmm/internal/domain"
)

func TestBlankQueryListsCommonOptionsFirst(t *testing.T) {
	doc := grepDoc()
	doc.Options[2].Enhancement.Common = true // -v
	m := testModel(t, standalone(&doc))
	if got := highlighted(t, m); got != "-v" {
		t.Fatalf("first row = %s, want the common -v", got)
	}
	m = drive(t, m, down)
	if got := highlighted(t, m); got != "-i" {
		t.Fatalf("second row = %s, want -i in source order", got)
	}
}

func TestTypingFiltersImmediatelyAndHighlightsFirstResult(t *testing.T) {
	doc := grepDoc()
	m := testModel(t, standalone(&doc))
	m = drive(t, m, down, down)
	m = typing(t, m, "without")
	if got := highlighted(t, m); got != "-v" {
		t.Fatalf("highlight after search = %s, want -v", got)
	}
	if m.highlight != 0 {
		t.Fatalf("highlight index = %d, want the first result", m.highlight)
	}
	mustContain(t, view(m), "> without")
	mustContain(t, view(m), "on accept: grep -v")

	m = typing(t, m, " zzzz")
	if _, ok := m.highlightedRow(); ok {
		t.Fatal("a query matching nothing must leave no highlight")
	}
	mustContain(t, view(m), "No matches. Ctrl+D opens the source.")
	for range len(" zzzz") {
		m = drive(t, m, bksp)
	}
	if m.query.text != "without" || highlighted(t, m) != "-v" {
		t.Fatalf("Backspace restored query %q highlight %s", m.query.text, highlighted(t, m))
	}
}

func TestSpacesAreTypedIntoTheQuery(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "ignore case")
	if m.query.text != "ignore case" || highlighted(t, m) != "-i" {
		t.Fatalf("query %q highlight %s", m.query.text, highlighted(t, m))
	}
}

func TestMatchedSpellingStaysVisible(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "--invert")
	mustContain(t, view(m), "--invert-match")
	m = m.resize(24, 20)
	mustContain(t, view(m), "--invert-match")
}

func TestNavigationClampsAtListEnds(t *testing.T) {
	doc := grepDoc()
	m := testModel(t, standalone(&doc))
	m = drive(t, m, up)
	if m.highlight != 0 {
		t.Fatalf("Up at the top moved to %d", m.highlight)
	}
	for range len(doc.Options) + 3 {
		m = drive(t, m, down)
	}
	if m.highlight != len(doc.Options)-1 {
		t.Fatalf("Down past the end = %d, want %d", m.highlight, len(doc.Options)-1)
	}
}

func TestPickerAcceptance(t *testing.T) {
	doc := grepDoc()
	m := testModel(t, standalone(&doc))
	m = drive(t, m, tab) // -i is highlighted first
	m = typing(t, m, "line numbers")
	if got := highlighted(t, m); got != "-n" {
		t.Fatalf("search highlighted %s, want -n", got)
	}
	m = drive(t, m, tab, enter)
	if !m.done {
		t.Fatal("Enter did not accept the selection")
	}
	res := m.result()
	if res.Outcome != OutcomeAccepted || res.Text != "grep -i -n" {
		t.Fatalf("result = %+v, want accepted grep -i -n", res)
	}
	if got := selected(m); !slices.Equal(got, []string{"-i", "-n"}) {
		t.Fatalf("selection = %v", got)
	}
	if res.Selection.Command != "grep" || len(res.Selection.Items) != 2 {
		t.Fatalf("selection value = %+v", res.Selection)
	}
}

func TestPickerAcceptanceHighlightIsNotSelection(t *testing.T) {
	doc := grepDoc()
	m := testModel(t, standalone(&doc))
	m = drive(t, m, tab)
	m = typing(t, m, "line numbers")
	mustContain(t, view(m), "on accept: grep -i\n")
	m = drive(t, m, enter)
	if res := m.result(); res.Outcome != OutcomeAccepted || res.Text != "grep -i" {
		t.Fatalf("result = %+v, want accepted grep -i", res)
	}
}

func TestEnterAcceptsTheHighlightWhenNothingIsSelected(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "without")
	m = drive(t, m, enter)
	if res := m.result(); res.Text != "grep -v" {
		t.Fatalf("result = %+v", res)
	}
}

func TestEnterAcceptsTheKeywordBackedMatchOverADescriptionHit(t *testing.T) {
	cases := []struct {
		doc   domain.Document
		query string
		want  string
	}{
		{binaryFirstGrepDoc(), "without", "grep -v"},
		{cookieFirstCurlDoc(), "redirects", "curl -L"},
	}
	for _, c := range cases {
		m := typing(t, testModel(t, standalone(&c.doc)), c.query)
		m = drive(t, m, enter)
		if res := m.result(); res.Outcome != OutcomeAccepted || res.Text != c.want {
			t.Errorf("Enter after %q = %+v, want accepted %q", c.query, res, c.want)
		}
	}
}

func TestEnterDoesNothingWithoutSelectionOrHighlight(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "zzzz")
	m = drive(t, m, enter, tab)
	if m.done || len(m.selection) != 0 {
		t.Fatalf("done=%v selection=%v", m.done, selected(m))
	}
}

func TestSelectionsSurviveSearchesAndStayListed(t *testing.T) {
	doc := grepDoc()
	m := testModel(t, standalone(&doc))
	m = drive(t, m, tab) // -i
	m = typing(t, m, "without")
	m = drive(t, m, tab) // -v
	m = typing(t, m, "zzzz")
	if got := selected(m); !slices.Equal(got, []string{"-i", "-v"}) {
		t.Fatalf("selection after searches = %v", got)
	}
	out := view(m)
	mustContain(t, out, "┃ -i, --ignore-case")
	mustContain(t, out, "┃ -v, --invert-match")
	mustContain(t, out, "on accept: grep -i -v")

	// A filtered-out selection can still be reached and toggled off.
	m = drive(t, m, down, tab)
	if got := selected(m); !slices.Equal(got, []string{"-v"}) {
		t.Fatalf("selection after toggling the hidden -i off = %v", got)
	}
}

func TestAliasesToggleTheSameOption(t *testing.T) {
	doc := grepDoc()
	m := testModel(t, standalone(&doc))
	m = drive(t, m, tab) // -i
	m = typing(t, m, "--ignore-case")
	m = drive(t, m, tab)
	if len(m.selection) != 0 {
		t.Fatalf("toggling the alias left %v selected", selected(m))
	}
	m = drive(t, m, tab)
	if got := selected(m); !slices.Equal(got, []string{"--ignore-case"}) {
		t.Fatalf("an exact typed spelling is preferred; got %v", got)
	}
}

func TestToggleOffDiscardsValueAndReAddAppends(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-e")
	m = drive(t, m, tab)
	m = typing(t, m, "first")
	m = drive(t, m, enter)
	for range len("-e") {
		m = drive(t, m, bksp)
	}
	m = drive(t, m, tab) // -i
	m = typing(t, m, "-e")
	m = drive(t, m, tab) // off
	if got := selected(m); !slices.Equal(got, []string{"-i"}) {
		t.Fatalf("after toggling -e off = %v", got)
	}
	m = drive(t, m, tab)
	if m.screen != screenEntry || m.field.current() != "" {
		t.Fatalf("re-adding must collect a fresh value; screen %d value %q", m.screen, m.field.current())
	}
	m = typing(t, m, "second")
	m = drive(t, m, enter)
	if got := selected(m); !slices.Equal(got, []string{"-i", "-e=second"}) {
		t.Fatalf("re-added option must append; got %v", got)
	}
}

func TestReadOnlyEntriesExplainWhy(t *testing.T) {
	doc := grepDoc()
	cases := []struct {
		query, reason string
	}{
		{"-x", "the source does not say whether it takes a value"},
		{"-Z", "declared more than once with different values"},
		{"--color", "optional values can be inspected but not added"},
	}
	for _, c := range cases {
		t.Run(c.query, func(t *testing.T) {
			m := typing(t, testModel(t, standalone(&doc)), c.query)
			out := view(m)
			mustContain(t, out, "  "+c.query)
			mustContain(t, out, "read-only")
			mustContain(t, out, c.query+" can't be added: "+c.reason)
			m = drive(t, m, tab)
			if len(m.selection) != 0 || m.screen != screenList {
				t.Fatalf("read-only %s was added: %v", c.query, selected(m))
			}
			if m.notice == "" {
				t.Fatal("refusal has no explanation")
			}
			m = drive(t, m, enter)
			if m.done {
				t.Fatal("Enter accepted a read-only option")
			}
		})
	}
}

func TestConflictingAdditionIsBlockedWithExplanation(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-E")
	m = drive(t, m, tab)
	for range 2 {
		m = drive(t, m, bksp)
	}
	m = typing(t, m, "-F")
	m = drive(t, m, tab)
	if got := selected(m); !slices.Equal(got, []string{"-E"}) {
		t.Fatalf("conflicting -F changed the selection: %v", got)
	}
	mustContain(t, view(m), "-F conflicts with -E")
}

func TestCancelEndsTheSessionWithoutOutput(t *testing.T) {
	doc := grepDoc()
	for name, key := range map[string]tea.Msg{"esc": esc, "ctrl+c": ctrl('c')} {
		t.Run(name, func(t *testing.T) {
			m := drive(t, testModel(t, standalone(&doc)), tab)
			next, cmd := m.Update(key)
			m = next.(model)
			if !m.done || cmd == nil {
				t.Fatal("cancel did not quit")
			}
			res := m.result()
			if res.Outcome != OutcomeCancelled || res.Text != "" || len(res.Selection.Items) != 0 {
				t.Fatalf("result = %+v", res)
			}
			if view(m) != "" {
				t.Fatalf("a closed session still renders %q", view(m))
			}
		})
	}
}

func TestExampleIsDistinctFromResult(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "without")
	out := view(m)
	mustContain(t, out, `e.g. grep -v "DEBUG" app.log`)
	mustContain(t, out, "on accept: grep -v\n")
}

func TestHeaderShowsPurposeUsageAndExamples(t *testing.T) {
	doc := grepDoc()
	out := view(testModel(t, standalone(&doc)))
	mustContain(t, out, "grep  print lines that match patterns")
	mustContain(t, out, "grep [OPTION]... PATTERNS [FILE]...")
	mustContain(t, out, "e.g. grep -i \"todo\" notes.txt")
	mustContain(t, out, "tab select • enter accept • ctrl+d docs • esc cancel")
}

func TestWarningsAreShownAsText(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-r")
	out := view(m)
	mustContain(t, out, "warning: reads every file below the directory")
}

func TestPendingValueIsShownIncomplete(t *testing.T) {
	doc := grepDoc()
	m := typing(t, testModel(t, standalone(&doc)), "-e")
	out := view(m)
	mustContain(t, out, "on accept: grep\n")
	mustContain(t, out, "-e needs a value")
	mustNotContain(t, out, "TODO")
}

func TestHelpLineKeepsCancel(t *testing.T) {
	keys := []theme.Key{{Key: "tab", Action: "select"}, {Key: "enter", Action: "accept"}, {Key: "ctrl+d", Action: "docs"}, {Key: "esc", Action: "cancel"}}
	cases := []struct {
		width int
		want  string
	}{
		{80, "tab select • enter accept • ctrl+d docs • esc cancel"},
		{40, "tab select • enter accept • esc cancel"},
		{10, "esc cancel"},
		{5, "es..."},
	}
	for _, c := range cases {
		if got := ansi.Strip(helpLine(keys, c.width)); got != c.want {
			t.Errorf("helpLine(%d) = %q, want %q", c.width, got, c.want)
		}
	}
}

func TestSubcommandOptionsAreReadOnlyWithTheComposeReason(t *testing.T) {
	text := "Options:\n  -v  Print more detail\nCommands:\n  clean\n      --all  Also remove caches\n"
	root := option(text, "-v  Print", "Print more detail", flag("-v"))
	all := option(text, "--all  Also", "Also remove caches", flag("--all"))
	all.ID.Scope = "clean"
	doc := domain.Document{Command: "tool", Source: domain.SourceManual, Label: "tool(1)", Text: text, Options: []domain.Option{root, all}}

	m := typing(t, testModel(t, standalone(&doc)), "--all")
	out := view(m)
	mustContain(t, out, "  --all")
	mustContain(t, out, "read-only")
	mustContain(t, out, "--all can't be added: belongs to the clean subcommand")
	m = drive(t, m, tab)
	if len(m.selection) != 0 {
		t.Fatalf("subcommand option was added: %v", selected(m))
	}
	if m.notice == "" {
		t.Fatal("refusal has no explanation")
	}
}
