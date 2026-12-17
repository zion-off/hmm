package picker

import (
	"github.com/charmbracelet/x/ansi"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"

	hmmctx "hmm/internal/context"
	"hmm/internal/domain"
)

const grepText = `GREP(1)

NAME
    grep - print lines that match patterns

OPTIONS
    -i, --ignore-case   Ignore case distinctions in patterns and input data.
    -n, --line-number   Prefix each line of output with the 1-based line number.
    -v, --invert-match  Invert the sense of matching, to select non-matching lines.
    -e PATTERNS, --regexp=PATTERNS  Use PATTERNS as the patterns.
    -E, --extended-regexp  Interpret PATTERNS as extended regular expressions.
    -F, --fixed-strings  Interpret PATTERNS as fixed strings.
    -r, --recursive  Read all files under each directory, recursively.
    -x  Select only exact whole-line matches.
    -Z  Output a zero byte after each file name.
    --color[=WHEN]  Surround matched strings with markers.
`

// option builds a documented option whose excerpt is the line of text
// that declares it. Fixtures are fixed text, so a missing declaration is
// a programming error.
func option(text, declaration, description string, spellings ...domain.Spelling) domain.Option {
	at := strings.Index(text, declaration)
	if at < 0 {
		panic("fixture text lacks " + declaration)
	}
	return domain.Option{
		ID:          domain.OptionID{Spelling: spellings[0].Text},
		Spellings:   spellings,
		Description: description,
		Excerpt:     domain.Span{Start: at, End: at + len(declaration)},
	}
}

func flag(text string) domain.Spelling {
	return domain.Spelling{Text: text, Arity: domain.ArityNone}
}

func valued(text string, join domain.Join) domain.Spelling {
	return domain.Spelling{Text: text, Arity: domain.ArityRequired, Join: join}
}

func grepDoc() domain.Document {
	i := option(grepText, "-i, --ignore-case", "Ignore case distinctions in patterns and input data.", flag("-i"), flag("--ignore-case"))
	n := option(grepText, "-n, --line-number", "Prefix each line of output with the 1-based line number.", flag("-n"), flag("--line-number"))
	n.Enhancement.Keywords = []string{"line numbers"}
	v := option(grepText, "-v, --invert-match", "Invert the sense of matching, to select non-matching lines.", flag("-v"), flag("--invert-match"))
	v.Enhancement.Keywords = []string{"without"}
	v.Enhancement.Example = `grep -v "DEBUG" app.log`
	e := option(grepText, "-e PATTERNS", "Use PATTERNS as the patterns.", valued("-e", domain.JoinSeparate), valued("--regexp", domain.JoinEquals))
	e.Enhancement.Presets = []domain.Preset{{Value: "TODO", Label: "to-do markers"}, {Value: "FIXME", Label: "fix-me markers"}}
	upperE := option(grepText, "-E, --extended-regexp", "Interpret PATTERNS as extended regular expressions.", flag("-E"), flag("--extended-regexp"))
	upperE.Enhancement.Conflicts = []string{"-F"}
	upperF := option(grepText, "-F, --fixed-strings", "Interpret PATTERNS as fixed strings.", flag("-F"), flag("--fixed-strings"))
	upperF.Enhancement.Conflicts = []string{"-E"}
	r := option(grepText, "-r, --recursive", "Read all files under each directory, recursively.", flag("-r"), flag("--recursive"))
	r.Enhancement.Warnings = []string{"reads every file below the directory"}
	x := option(grepText, "-x  Select", "Select only exact whole-line matches.", domain.Spelling{Text: "-x", Arity: domain.ArityUnknown})
	z := option(grepText, "-Z  Output", "Output a zero byte after each file name.", domain.Spelling{Text: "-Z", Arity: domain.ArityNone, ReadOnly: domain.ReadOnlyConflict})
	color := option(grepText, "--color[=WHEN]", "Surround matched strings with markers.", domain.Spelling{Text: "--color", Arity: domain.ArityOptional, Join: domain.JoinEquals})
	return domain.Document{
		Command:  "grep",
		Source:   domain.SourceManual,
		Label:    "grep(1)",
		Text:     grepText,
		Purpose:  "print lines that match patterns",
		Synopsis: "grep [OPTION]... PATTERNS [FILE]...",
		Examples: []string{`grep -i "todo" notes.txt`},
		Options:  []domain.Option{i, n, v, e, upperE, upperF, r, x, z, color},
	}
}

const findText = `FIND(1)

EXPRESSION
    -name pattern  Base of file name matches shell pattern pattern.
    -type c  File is of type c.
    -mtime n  File's data was last modified n*24 hours ago.
    -empty  File is empty.
`

func findDoc() domain.Document {
	name := option(findText, "-name pattern", "Base of file name matches shell pattern pattern.", valued("-name", domain.JoinSeparate))
	typ := option(findText, "-type c", "File is of type c.", valued("-type", domain.JoinSeparate))
	typ.Enhancement.Presets = []domain.Preset{{Value: "f", Label: "regular file"}, {Value: "d", Label: "directory"}}
	mtime := option(findText, "-mtime n", "File's data was last modified n*24 hours ago.", valued("-mtime", domain.JoinSeparate))
	mtime.Enhancement.Keywords = []string{"modified"}
	mtime.Enhancement.Presets = []domain.Preset{
		{Value: "-7", Label: "fewer than seven complete days"},
		{Value: "7", Label: "exactly seven"},
		{Value: "+7", Label: "more than seven"},
	}
	empty := option(findText, "-empty", "File is empty.", flag("-empty"))
	return domain.Document{
		Command: "find",
		Source:  domain.SourceManual,
		Label:   "find(1)",
		Text:    findText,
		Options: []domain.Option{name, typ, mtime, empty},
	}
}

const binaryFirstGrepText = `GREP(1)

OPTIONS
    -I  Process a binary file as if it did not contain matching data; this is equivalent to the --binary-files=without-match option.
    -v, --invert-match  Invert the sense of matching, to select non-matching lines.
`

// binaryFirstGrepDoc lists an option whose description mentions
// "without-match" before the curated -v.
func binaryFirstGrepDoc() domain.Document {
	binary := option(binaryFirstGrepText, "-I  Process", "Process a binary file as if it did not contain matching data; this is equivalent to the --binary-files=without-match option.", flag("-I"))
	v := option(binaryFirstGrepText, "-v, --invert-match", "Invert the sense of matching, to select non-matching lines.", flag("-v"), flag("--invert-match"))
	v.Enhancement.Keywords = []string{"without"}
	return domain.Document{
		Command: "grep",
		Source:  domain.SourceManual,
		Label:   "grep(1)",
		Text:    binaryFirstGrepText,
		Options: []domain.Option{binary, v},
	}
}

const cookieFirstCurlText = `CURL(1)

OPTIONS
    -b, --cookie <data|filename>  Pass the data to the HTTP server in the Cookie header. The cookies are read-only here and are not stored again after redirects.
    -L, --location  If the server reports that the requested page has moved to a different location, redo the request on the new place.
`

// cookieFirstCurlDoc lists an option whose description mentions
// redirects before -L with its catalog keywords.
func cookieFirstCurlDoc() domain.Document {
	cookie := option(cookieFirstCurlText, "-b, --cookie", "Pass the data to the HTTP server in the Cookie header. The cookies are read-only here and are not stored again after redirects.", valued("-b", domain.JoinSeparate), valued("--cookie", domain.JoinSeparate))
	location := option(cookieFirstCurlText, "-L, --location", "If the server reports that the requested page has moved to a different location, redo the request on the new place.", flag("-L"), flag("--location"))
	location.Enhancement.Keywords = []string{"follow redirects", "redirect", "location", "follow"}
	return domain.Document{
		Command: "curl",
		Source:  domain.SourceManual,
		Label:   "curl(1)",
		Text:    cookieFirstCurlText,
		Options: []domain.Option{cookie, location},
	}
}

func standalone(doc *domain.Document) Session {
	command := "grep"
	if doc != nil {
		command = doc.Command
	}
	return Session{Mode: ModeStandalone, Command: command, Doc: doc, Fuzzy: true, Render: testRender}
}

// widget resolves line, where | marks the cursor, against doc.
func widget(t *testing.T, doc domain.Document, line string) Session {
	t.Helper()
	cursor := strings.Index(line, "|")
	text := strings.Replace(line, "|", "", 1)
	res, rejection := hmmctx.Resolve(domain.Line{Text: text, Cursor: cursor}, hmmctx.SingleDoc(&doc))
	if !rejection.OK() {
		t.Fatalf("Resolve(%q) rejected: %s", line, rejection.Message)
	}
	return Session{Mode: ModeWidget, Command: doc.Command, Doc: &doc, Resolved: &res, Fuzzy: true, Render: testRender}
}

// --- driving the model ---

func press(code rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: code} }

func ctrl(code rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: code, Mod: tea.ModCtrl} }

var (
	tab   = press(tea.KeyTab)
	enter = press(tea.KeyEnter)
	esc   = press(tea.KeyEscape)
	up    = press(tea.KeyUp)
	down  = press(tea.KeyDown)
	bksp  = press(tea.KeyBackspace)
)

// testModel opens a model whose approved probes belong to the test: the
// test context is cancelled and the probe goroutine awaited at cleanup,
// as Run does when a session ends.
func testModel(t *testing.T, s Session) model {
	t.Helper()
	var probes sync.WaitGroup
	t.Cleanup(probes.Wait)
	return newModel(s, probeScope{ctx: t.Context(), wg: &probes})
}

// keys returns one key press per rune of s, as a terminal delivers typing.
func keys(s string) []tea.Msg {
	var msgs []tea.Msg
	for _, r := range s {
		msgs = append(msgs, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return msgs
}

// drive sends msgs in order, running any non-quit command the model
// returns and feeding its message back, as the event loop would.
func drive(t *testing.T, m model, msgs ...tea.Msg) model {
	t.Helper()
	for _, msg := range msgs {
		m = step(t, m, msg)
	}
	return m
}

func step(t *testing.T, m model, msg tea.Msg) model {
	t.Helper()
	next, cmd := m.Update(msg)
	switch nm := next.(type) {
	case model:
		m = nm
	default:
		t.Fatalf("Update returned %T, want model", next)
	}
	if cmd == nil || m.done {
		return m
	}
	return step(t, m, cmd())
}

func typing(t *testing.T, m model, s string) model {
	t.Helper()
	return drive(t, m, keys(s)...)
}

// view is the rendered text without styling, as a terminal without
// color would show it.
func view(m model) string {
	return ansi.Strip(m.View().Content)
}

// highlighted returns the chosen spelling of the highlighted row.
func highlighted(t *testing.T, m model) string {
	t.Helper()
	r, ok := m.highlightedRow()
	if !ok {
		t.Fatal("nothing is highlighted")
	}
	return m.chosenSpelling(r)
}

func selected(m model) []string {
	var out []string
	for _, item := range m.selection {
		s := item.Spelling
		if item.Value != "" {
			s += "=" + item.Value
		}
		out = append(out, s)
	}
	return out
}

func mustContain(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Fatalf("missing %q in:\n%s", needle, haystack)
	}
}

func mustNotContain(t *testing.T, haystack, needle string) {
	t.Helper()
	if strings.Contains(haystack, needle) {
		t.Fatalf("unexpected %q in:\n%s", needle, haystack)
	}
}
