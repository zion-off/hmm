package picker

import (
	"strings"
	"testing"

	hmmctx "hmm/internal/context"
	"hmm/internal/domain"
	"hmm/internal/search"
)

// listedDoc has one option and three listed subcommands.
func listedDoc() domain.Document {
	return domain.Document{
		Command:  "pop",
		Synopsis: "pop <command> [options]",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "--verbose"}, Spellings: []domain.Spelling{
				{Text: "--verbose", Arity: domain.ArityNone},
			}},
		},
		Subcommands: []domain.Subcommand{
			{Name: "send", Description: "Send a notification"},
			{Name: "ask", Description: "Ask a question and print the answer"},
			{Name: "logs", Description: "Print recent messages"},
		},
	}
}

// subRows returns the listed subcommand rows in order.
func subRows(t *testing.T, m model) []string {
	t.Helper()
	var names []string
	for _, r := range m.rows {
		if r.isSubcommand() {
			names = append(names, m.doc.Subcommands[r.sub].Name)
		}
	}
	return names
}

// TestSubcommandsListedWhereOneCanBeTyped: the list shows the
// subcommands next to the command's own options where a subcommand can
// go, and not once an operand has taken that place.
func TestSubcommandsListedWhereOneCanBeTyped(t *testing.T) {
	m := testModel(t, widgetSession(t, listedDoc(), "pop |"))
	if got := strings.Join(subRows(t, m), ","); got != "send,ask,logs" {
		t.Fatalf("subcommand rows = %q, want send,ask,logs", got)
	}
	mustContain(t, view(m), "--verbose")
	if got := m.preview().text; got != "pop send " {
		t.Fatalf("initial preview = %q, want first command", got)
	}

	m = testModel(t, widgetSession(t, listedDoc(), "pop message |"))
	if rows := subRows(t, m); len(rows) != 0 {
		t.Fatalf("an operand took the position, yet %v listed", rows)
	}
}

// TestSubcommandSearchFindsByDescription: the query searches
// subcommand descriptions too.
func TestSubcommandSearchFindsByDescription(t *testing.T) {
	m := testModel(t, widgetSession(t, listedDoc(), "pop |"))
	m = typing(t, m, "notification")
	if got := strings.Join(subRows(t, m), ","); got != "send" {
		t.Fatalf("notification found %q, want send", got)
	}
}

// TestSelectingSubcommandInsertsItsName: choosing a subcommand ends
// the session with its name and a space in the widget.
func TestSelectingSubcommandInsertsItsName(t *testing.T) {
	m := testModel(t, widgetSession(t, listedDoc(), "pop |"))
	m = typing(t, m, "notification")
	m = drive(t, m, enter)
	res := m.result()
	if res.Outcome != OutcomeAccepted || res.Text != "send " {
		t.Fatalf("result = %+v, want send ", res)
	}
}

func TestWidgetSubcommandWithoutFlagsOrTrailingSpace(t *testing.T) {
	doc := domain.Document{
		Command: "pop-config", Source: domain.SourceManual, Synopsis: "pop config [url [URL]]",
		Subcommands: []domain.Subcommand{{Name: "url"}},
	}
	m := testModel(t, widgetSession(t, doc, "pop config|"))
	if got := m.preview().text; got != "pop config url " {
		t.Fatalf("preview = %q", got)
	}
	m = drive(t, m, enter)
	if res := m.result(); res.Outcome != OutcomeAccepted || res.Text != " url " || res.Selection.Subcommand != "url" {
		t.Fatalf("result = %+v", res)
	}
}

func TestChildFlagsDoNotBlockRootSubcommands(t *testing.T) {
	doc := listedDoc()
	doc.Synopsis = "pop COMMAND"
	doc.Options[0].ID.Scope = "send"
	m := testModel(t, widgetSession(t, doc, "pop|"))
	if got := strings.Join(subRows(t, m), ","); got != "send,ask,logs" || len(m.rows) != 3 {
		t.Fatalf("child flags blocked the command list: %q", got)
	}
	doc.Options[0].ID.Scope = ""
	m = testModel(t, widgetSession(t, doc, "pop|"))
	if m.editable() {
		t.Fatal("root flags still require a documented option slot")
	}
}

// TestStandaloneListsSubcommands: a command whose help lists commands
// but no options opens the list, and choosing one yields the command
// prefix.
func TestStandaloneListsSubcommands(t *testing.T) {
	doc := listedDoc()
	doc.Options = nil
	s := Session{
		Mode:    ModeStandalone,
		Command: "pop",
		Doc:     &doc,
		Render:  testRender,
		Input:   strings.NewReader(""),
		Output:  &strings.Builder{},
	}
	m := testModel(t, s)
	if m.screen != screenList {
		t.Fatalf("screen = %v, want the list, not the viewer", m.screen)
	}
	m = typing(t, m, "question")
	m = drive(t, m, enter)
	res := m.result()
	if res.Outcome != OutcomeAccepted || res.Text != "pop ask" {
		t.Fatalf("result = %+v, want pop ask", res)
	}
}

// widgetSession builds a widget session for line, where | marks the
// cursor, resolved against doc the way the entry point does.
func widgetSession(t *testing.T, doc domain.Document, line string) Session {
	t.Helper()
	cursor := strings.Index(line, "|")
	text := strings.Replace(line, "|", "", 1)
	res, rejection := hmmctx.ResolveTarget(domain.Line{Text: text, Cursor: cursor}, hmmctx.SingleDoc(&doc))
	if !rejection.OK() {
		t.Fatalf("ResolveTarget(%q) rejected: %s", line, rejection.Message)
	}
	return Session{Mode: ModeWidget, Command: doc.Command, Doc: &doc, Resolved: &res, Fuzzy: true, Render: testRender}
}

// TestSubcommandRowsFitTheFrame: a document with subcommands and no
// options still sizes the list for all of them, so every row is drawn.
func TestSubcommandRowsFitTheFrame(t *testing.T) {
	doc := listedDoc()
	doc.Options = nil
	s := Session{
		Mode:    ModeStandalone,
		Command: "pop",
		Doc:     &doc,
		Render:  testRender,
		Input:   strings.NewReader(""),
		Output:  &strings.Builder{},
	}
	m := testModel(t, s)
	if m.screen != screenList {
		t.Fatalf("screen = %v, want the list", m.screen)
	}
	out := view(m)
	for _, name := range []string{"send", "ask", "logs"} {
		if !strings.Contains(out, name) {
			t.Fatalf("the frame hides %q; a document with subcommands and no options:\n%s", name, out)
		}
	}
}

// TestReadOnlyLineRefusesSubcommands: a line that cannot take an edit
// lists no subcommands, and accepting one directly is refused with the
// read-only notice.
func TestReadOnlyLineRefusesSubcommands(t *testing.T) {
	root := &domain.Document{
		Command:  "git",
		Synopsis: "git [-C path] command",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-C"}, Spellings: []domain.Spelling{
				{Text: "-C", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
		},
		Subcommands: []domain.Subcommand{{Name: "log", Description: "Show commit logs"}},
	}
	m := testModel(t, widgetSession(t, *root, "git -C |"))
	if m.editable() {
		t.Fatal("the line is editable; the test needs a read-only one")
	}
	if !m.resolved.SubcommandPositionOpen() {
		t.Fatal("the subcommand position is closed; the test needs it open")
	}
	if m.subcommandsOpen() {
		t.Fatal("subcommands are listed on a read-only line")
	}
	mustNotContain(t, view(m), "Show commit logs")
	m = m.acceptSubcommand(subcommandRow(0, search.SubcommandResult{Subcommand: 0}))
	if m.done || m.accepted != "" {
		t.Fatalf("a read-only line accepted a subcommand: %+v", m.result())
	}
	if m.notice != m.readOnlyNotice() {
		t.Fatalf("notice = %q, want the read-only notice %q", m.notice, m.readOnlyNotice())
	}
}
