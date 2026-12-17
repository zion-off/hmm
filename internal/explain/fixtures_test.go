package explain

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	linectx "hmm/internal/context"
	"hmm/internal/domain"
)

const grepText = `GREP(1)

NAME
    grep - print lines that match patterns

OPTIONS
    -i, --ignore-case
        Ignore case distinctions in patterns and data.
    -n, --line-number
        Prefix each line of output with its line number.
    -c, --count
        Print a count of matching lines.
    -e PATTERNS, --regexp=PATTERNS
        Use PATTERNS as the patterns.
    -f FILE, --file=FILE
        Obtain patterns from FILE.
    -A NUM
        Print NUM lines of trailing context.
`

// excerpt returns the span of the first occurrence of s in text. A
// missing excerpt is a broken fixture, so it panics; the fixtures are
// also built in the pseudoterminal helper process, which has no test.
func excerpt(text, s string) domain.Span {
	at := strings.Index(text, s)
	if at < 0 {
		panic("fixture text lacks " + s)
	}
	return domain.Span{Start: at, End: at + len(s)}
}

func lineIndex(t testing.TB, text, s string) int {
	t.Helper()
	at := strings.Index(text, s)
	if at < 0 {
		t.Fatalf("fixture text lacks %q", s)
	}
	return strings.Count(text[:at], "\n")
}

func option(id, desc string, ex domain.Span, spellings ...domain.Spelling) domain.Option {
	return domain.Option{ID: domain.OptionID{Spelling: id}, Spellings: spellings, Description: desc, Excerpt: ex}
}

func flag(text string) domain.Spelling {
	return domain.Spelling{Text: text, Arity: domain.ArityNone}
}

func valued(text string, join domain.Join) domain.Spelling {
	return domain.Spelling{Text: text, Arity: domain.ArityRequired, Join: join}
}

// grepDoc is a small grep document: -i, -n and -c take no value; -e, -f
// and -A take one.
func grepDoc() *domain.Document {
	return &domain.Document{
		Command:  "grep",
		Source:   domain.SourceManual,
		Label:    "grep(1)",
		Text:     grepText,
		Purpose:  "Search for matching lines",
		Synopsis: "grep [OPTION]... PATTERNS [FILE]...",
		Options: []domain.Option{
			option("-i", "Ignore case", excerpt(grepText, "-i, --ignore-case"), flag("-i"), flag("--ignore-case")),
			option("-n", "Show line numbers", excerpt(grepText, "-n, --line-number"), flag("-n"), flag("--line-number")),
			option("-c", "Count matching lines", excerpt(grepText, "-c, --count"), flag("-c"), flag("--count")),
			option("-e", "Use PATTERNS as the patterns", excerpt(grepText, "-e PATTERNS"),
				valued("-e", domain.JoinSeparate), valued("--regexp", domain.JoinEquals)),
			option("-f", "Obtain patterns from FILE", excerpt(grepText, "-f FILE"),
				valued("-f", domain.JoinSeparate), valued("--file", domain.JoinEquals)),
			option("-A", "Print NUM lines of trailing context", excerpt(grepText, "-A NUM"), valued("-A", domain.JoinSeparate)),
		},
	}
}

const findText = `FIND(1)

NAME
    find - search for files in a directory hierarchy

EXPRESSION
    -name pattern
        Base of file name matches shell pattern.
    -type c
        File is of type c.
    -mtime n
        Data was last modified n*24 hours ago.
`

func findDoc() *domain.Document {
	return &domain.Document{
		Command:  "find",
		Source:   domain.SourceManual,
		Label:    "find(1)",
		Text:     findText,
		Purpose:  "Search for files in a directory hierarchy",
		Synopsis: "find [-H] [-L] [-P] path... [expression]",
		Options: []domain.Option{
			option("-name", "Base of file name matches shell pattern", excerpt(findText, "-name pattern"), valued("-name", domain.JoinSeparate)),
			option("-type", "File is of type c", excerpt(findText, "-type c"), valued("-type", domain.JoinSeparate)),
			option("-mtime", "Data was last modified n*24 hours ago", excerpt(findText, "-mtime n"), valued("-mtime", domain.JoinSeparate)),
		},
	}
}

// at returns a line whose cursor sits where the | marker stands, or at
// the end when there is no marker.
func at(s string) domain.Line {
	i := strings.Index(s, "|")
	if i < 0 {
		return domain.Line{Text: s, Cursor: len(s)}
	}
	return domain.Line{Text: strings.Replace(s, "|", "", 1), Cursor: i}
}

// session resolves the line against doc the way the entry point does and
// returns the session it would hand over. Terminal fields stay empty:
// model tests never run a program.
func session(t testing.TB, mode Mode, line domain.Line, doc *domain.Document) Session {
	t.Helper()
	res, rej := linectx.Resolve(line, linectx.SingleDoc(doc))
	return Session{Mode: mode, Line: line, Doc: doc, Resolved: res, Rejection: rej}
}

// shown is the comparable part of a row.
type shown struct {
	kind  rowKind
	text  string
	label string
}

func shownRows(rows []row) []shown {
	out := make([]shown, len(rows))
	for i, r := range rows {
		out[i] = shown{r.kind, r.text, r.label}
	}
	return out
}

func assertRows(t *testing.T, got []row, want []shown) {
	t.Helper()
	g := shownRows(got)
	if len(g) != len(want) {
		t.Fatalf("got %d rows, want %d:\n got %+v\nwant %+v", len(g), len(want), g, want)
	}
	for i := range want {
		if g[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, g[i], want[i])
		}
	}
}

// spanText returns the original bytes a row's span covers.
func spanText(line domain.Line, r row) string {
	return line.Text[r.span.Start:r.span.End]
}

var (
	keyUp    = tea.KeyPressMsg{Code: tea.KeyUp}
	keyDown  = tea.KeyPressMsg{Code: tea.KeyDown}
	keyEnter = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyEsc   = tea.KeyPressMsg{Code: tea.KeyEscape}
	keyCtrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	keyCtrlD = tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
)

// send applies messages in order and returns the model with the command
// the last one produced.
func send(t *testing.T, m model, msgs ...tea.Msg) (model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, msg := range msgs {
		var next tea.Model
		next, cmd = m.Update(msg)
		nm, ok := next.(model)
		if !ok {
			t.Fatalf("Update returned %T, want model", next)
		}
		m = nm
	}
	return m, cmd
}

// content is the rendered view without styling, as a terminal without
// color would show it.
func content(m model) string {
	return ansi.Strip(m.View().Content)
}
