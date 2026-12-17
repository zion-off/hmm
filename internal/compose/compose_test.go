package compose

import (
	"strings"
	"testing"

	hmmctx "hmm/internal/context"
	"hmm/internal/domain"
	"hmm/internal/zsh"
)

func at(s string) domain.Line {
	i := strings.Index(s, "|")
	return domain.Line{Text: strings.Replace(s, "|", "", 1), Cursor: i}
}

func grepDoc() domain.Document {
	return domain.Document{
		Command:  "grep",
		Synopsis: "grep [OPTION]... PATTERNS [FILE]...",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-i"}, Spellings: []domain.Spelling{
				{Text: "-i", Arity: domain.ArityNone},
				{Text: "--ignore-case", Arity: domain.ArityNone},
			}},
			{ID: domain.OptionID{Spelling: "-n"}, Spellings: []domain.Spelling{
				{Text: "-n", Arity: domain.ArityNone},
			}},
			{ID: domain.OptionID{Spelling: "-v"}, Spellings: []domain.Spelling{
				{Text: "-v", Arity: domain.ArityNone},
				{Text: "--invert-match", Arity: domain.ArityNone},
			}},
			{ID: domain.OptionID{Spelling: "-e"}, Spellings: []domain.Spelling{
				{Text: "-e", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
			{ID: domain.OptionID{Spelling: "--color"}, Spellings: []domain.Spelling{
				{Text: "--color", Arity: domain.ArityOptional, Join: domain.JoinEquals},
			}},
		},
	}
}

func findDoc() domain.Document {
	return domain.Document{
		Command: "find",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-name"}, Spellings: []domain.Spelling{
				{Text: "-name", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
			{ID: domain.OptionID{Spelling: "-mtime"}, Spellings: []domain.Spelling{
				{Text: "-mtime", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
		},
	}
}

func joinDoc() domain.Document {
	return domain.Document{
		Command: "tar",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-I"}, Spellings: []domain.Spelling{
				{Text: "-I", Arity: domain.ArityRequired, Join: domain.JoinAttached},
			}},
			{ID: domain.OptionID{Spelling: "--output"}, Spellings: []domain.Spelling{
				{Text: "--output", Arity: domain.ArityRequired, Join: domain.JoinEquals},
			}},
		},
	}
}

func conflictDoc() domain.Document {
	return domain.Document{
		Command:  "x",
		Synopsis: "x [OPTION]... FILE",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-a"}, Spellings: []domain.Spelling{
				{Text: "-a", Arity: domain.ArityNone},
			}, Enhancement: domain.Enhancement{Conflicts: []string{"-b"}}},
			{ID: domain.OptionID{Spelling: "-b"}, Spellings: []domain.Spelling{
				{Text: "-b", Arity: domain.ArityNone},
			}, Enhancement: domain.Enhancement{Conflicts: []string{"-a"}}},
		},
	}
}

func TestSubcommandCannotDiscardOtherSelections(t *testing.T) {
	doc := domain.Document{Subcommands: []domain.Subcommand{{Name: "config"}}}
	for _, sel := range []domain.Selection{
		{Subcommand: "config", Path: "."},
		{Subcommand: "config", Items: []domain.SelectionItem{{Spelling: "-v"}}},
	} {
		_, err := Standalone(hmmctx.GrammarGeneric, doc, sel)
		if e, ok := err.(*Error); !ok || e.Kind != ErrConflict {
			t.Fatalf("mixed selection %+v: want conflict, got %v", sel, err)
		}
	}
}

func TestStandaloneGrepPrefix(t *testing.T) {
	d := grepDoc()
	ins, err := Standalone(hmmctx.GrammarGrep, d, domain.Selection{Command: "grep", Items: []domain.SelectionItem{
		{Option: d.Options[0].ID, Spelling: "-i"},
		{Option: d.Options[1].ID, Spelling: "-n"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := zsh.RenderStandalone("grep", ins); got != "grep -i -n" {
		t.Fatalf("rendered %q, want grep -i -n", got)
	}
}

func TestStandaloneFindPath(t *testing.T) {
	d := findDoc()
	ins, err := Standalone(hmmctx.GrammarFind, d, domain.Selection{Command: "find", Path: ".", Items: []domain.SelectionItem{
		{Option: d.Options[0].ID, Spelling: "-name", Value: "*.go"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := zsh.RenderStandalone("find", ins); got != `find . -name '*.go'` {
		t.Fatalf("rendered %q", got)
	}
}

func TestChosenSpellingWins(t *testing.T) {
	d := grepDoc()
	ins, err := Standalone(hmmctx.GrammarGrep, d, domain.Selection{Command: "grep", Items: []domain.SelectionItem{
		{Option: d.Options[2].ID, Spelling: "--invert-match"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := zsh.RenderStandalone("grep", ins); got != "grep --invert-match" {
		t.Fatalf("rendered %q, want the chosen spelling", got)
	}
}

func TestDuplicateSelectionIsSingleUse(t *testing.T) {
	d := grepDoc()
	ins, err := Standalone(hmmctx.GrammarGrep, d, domain.Selection{Command: "grep", Items: []domain.SelectionItem{
		{Option: d.Options[0].ID, Spelling: "-i"},
		{Option: d.Options[0].ID, Spelling: "--ignore-case"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := zsh.RenderStandalone("grep", ins); got != "grep -i" {
		t.Fatalf("rendered %q, want one -i", got)
	}
}

func mustResolveEditable(t *testing.T, line string, d *domain.Document) hmmctx.Resolved {
	t.Helper()
	res, r := hmmctx.Resolve(at(line), hmmctx.SingleDoc(d))
	if !r.OK() {
		t.Fatalf("Resolve rejected: %s", r.Message)
	}
	return res
}

func TestWidgetOmitsPresentAliasesAndGroupMembers(t *testing.T) {
	d := grepDoc()

	res := mustResolveEditable(t, `grep -i |x`, &d)
	ins, err := Widget(res, d, domain.Selection{Command: "grep", Items: []domain.SelectionItem{
		{Option: d.Options[0].ID, Spelling: "--ignore-case"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(ins.Args) != 0 {
		t.Fatalf("args = %+v, want the present alias omitted", ins.Args)
	}

	res = mustResolveEditable(t, `grep -in |x`, &d)
	ins, err = Widget(res, d, domain.Selection{Command: "grep", Items: []domain.SelectionItem{
		{Option: d.Options[1].ID, Spelling: "-n"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(ins.Args) != 0 {
		t.Fatalf("args = %+v, want the grouped member omitted", ins.Args)
	}
}

func TestConflictsAreRefused(t *testing.T) {
	d := conflictDoc()

	_, err := Standalone(hmmctx.GrammarGeneric, d, domain.Selection{Command: "x", Items: []domain.SelectionItem{
		{Option: d.Options[0].ID, Spelling: "-a"},
		{Option: d.Options[1].ID, Spelling: "-b"},
	}})
	if err == nil {
		t.Fatal("conflicting selection composed without error")
	}
	if e, ok := err.(*Error); !ok || e.Kind != ErrConflict {
		t.Fatalf("err = %v, want a conflict error", err)
	}

	res := mustResolveEditable(t, `x -b |y`, &d)
	_, err = Widget(res, d, domain.Selection{Command: "x", Items: []domain.SelectionItem{
		{Option: d.Options[0].ID, Spelling: "-a"},
	}})
	if err == nil {
		t.Fatal("conflict with a present flag composed without error")
	}
	if e, ok := err.(*Error); !ok || e.Kind != ErrConflict || !strings.Contains(e.Message, "-b") {
		t.Fatalf("err = %+v, want a conflict with -b", err)
	}
}

func TestUnselectableSpellingsAreRefused(t *testing.T) {
	d := grepDoc()
	cases := []struct {
		name    string
		doc     domain.Document
		sel     domain.Selection
		wantErr ErrorKind
	}{
		{
			name: "optional argument",
			doc:  d,
			sel: domain.Selection{Command: "grep", Items: []domain.SelectionItem{
				{Option: d.Options[4].ID, Spelling: "--color", Value: "auto"},
			}},
			wantErr: ErrReadOnly,
		},
		{
			name: "missing value",
			doc:  d,
			sel: domain.Selection{Command: "grep", Items: []domain.SelectionItem{
				{Option: d.Options[3].ID, Spelling: "-e", Value: ""},
			}},
			wantErr: ErrValue,
		},
		{
			name: "multiline value",
			doc:  d,
			sel: domain.Selection{Command: "grep", Items: []domain.SelectionItem{
				{Option: d.Options[3].ID, Spelling: "-e", Value: "two\nwords"},
			}},
			wantErr: ErrValue,
		},
		{
			name: "control character in value",
			doc:  d,
			sel: domain.Selection{Command: "grep", Items: []domain.SelectionItem{
				{Option: d.Options[3].ID, Spelling: "-e", Value: "a\x07b"},
			}},
			wantErr: ErrValue,
		},
		{
			name: "read-only spelling",
			doc: domain.Document{Command: "x", Options: []domain.Option{
				{ID: domain.OptionID{Spelling: "-r"}, Spellings: []domain.Spelling{
					{Text: "-r", Arity: domain.ArityNone, ReadOnly: domain.ReadOnlyConflict},
				}},
			}},
			sel: domain.Selection{Command: "x", Items: []domain.SelectionItem{
				{Option: domain.OptionID{Spelling: "-r"}, Spelling: "-r"},
			}},
			wantErr: ErrReadOnly,
		},
		{
			name: "unknown arity",
			doc: domain.Document{Command: "x", Options: []domain.Option{
				{ID: domain.OptionID{Spelling: "-u"}, Spellings: []domain.Spelling{
					{Text: "-u", Arity: domain.ArityUnknown},
				}},
			}},
			sel: domain.Selection{Command: "x", Items: []domain.SelectionItem{
				{Option: domain.OptionID{Spelling: "-u"}, Spelling: "-u"},
			}},
			wantErr: ErrReadOnly,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Standalone(hmmctx.GrammarGeneric, tc.doc, tc.sel)
			if err == nil {
				t.Fatal("composed without error")
			}
			if e, ok := err.(*Error); !ok || e.Kind != tc.wantErr {
				t.Fatalf("err = %v, want kind %v", err, tc.wantErr)
			}
		})
	}
}

func TestValueWithSpacesAndQuotesStaysOneArgument(t *testing.T) {
	d := grepDoc()
	ins, err := Standalone(hmmctx.GrammarGrep, d, domain.Selection{Command: "grep", Items: []domain.SelectionItem{
		{Option: d.Options[3].ID, Spelling: "-e", Value: "it's a file.txt"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := zsh.RenderStandalone("grep", ins); got != `grep -e 'it'\''s a file.txt'` {
		t.Fatalf("rendered %q", got)
	}
}

func TestPathIsAValidatedLiteral(t *testing.T) {
	d := findDoc()
	_, err := Standalone(hmmctx.GrammarFind, d, domain.Selection{Command: "find", Path: "a\nb", Items: []domain.SelectionItem{
		{Option: d.Options[0].ID, Spelling: "-name", Value: "*.go"},
	}})
	if err == nil {
		t.Fatal("multiline path composed without error")
	}
}

func TestWidgetRefusesUneditableLines(t *testing.T) {
	d := grepDoc()
	res := mustResolveEditable(t, `grep -Z|`, &d)
	if res.Editable {
		t.Fatal("cursor after an unknown flag should not be editable")
	}
	_, err := Widget(res, d, domain.Selection{Command: "grep"})
	if err == nil {
		t.Fatal("uneditable line composed without error")
	}
	if e, ok := err.(*Error); !ok || e.Kind != ErrUneditable || !strings.Contains(e.Message, res.Reason) {
		t.Fatalf("err = %+v, want the boundary reason carried through", err)
	}
}

func TestAttachedAndEqualsJoinsRenderExactly(t *testing.T) {
	d := joinDoc()
	ins, err := Standalone(hmmctx.GrammarGeneric, d, domain.Selection{Command: "tar", Items: []domain.SelectionItem{
		{Option: d.Options[0].ID, Spelling: "-I", Value: "my dir"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := zsh.RenderStandalone("tar", ins); got != `tar -I'my dir'` {
		t.Fatalf("attached render %q", got)
	}

	ins, err = Standalone(hmmctx.GrammarGeneric, d, domain.Selection{Command: "tar", Items: []domain.SelectionItem{
		{Option: d.Options[1].ID, Spelling: "--output", Value: "my file"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := zsh.RenderStandalone("tar", ins); got != `tar --output='my file'` {
		t.Fatalf("equals render %q", got)
	}
}

func TestWidgetInsertionRendersWithSpacing(t *testing.T) {
	d := grepDoc()
	res := mustResolveEditable(t, `grep -i |"TODO" ./src`, &d)
	ins, err := Widget(res, d, domain.Selection{Command: "grep", Items: []domain.SelectionItem{
		{Option: d.Options[1].ID, Spelling: "-n"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	insert := zsh.RenderInsertion(res.Line, ins)
	want := "-n "
	if insert != want {
		t.Fatalf("insertion %q, want %q", insert, want)
	}
}

// subcommandDoc mirrors the subcommands fixture: a root option and an
// option scoped to the clean subcommand.
func subcommandDoc() domain.Document {
	return domain.Document{
		Command:  "tool",
		Synopsis: "tool [OPTIONS] COMMAND",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-v"}, Spellings: []domain.Spelling{
				{Text: "-v", Arity: domain.ArityNone},
			}},
			{ID: domain.OptionID{Scope: "clean", Spelling: "--all"}, Spellings: []domain.Spelling{
				{Text: "--all", Arity: domain.ArityNone},
			}},
		},
	}
}

func TestSubcommandScopedOptionsAreRefused(t *testing.T) {
	d := subcommandDoc()
	scoped := domain.Selection{Command: "tool", Items: []domain.SelectionItem{
		{Option: d.Options[1].ID, Spelling: "--all"},
	}}
	check := func(t *testing.T, err error) {
		t.Helper()
		if err == nil {
			t.Fatal("a subcommand option composed without error")
		}
		e, ok := err.(*Error)
		if !ok || e.Kind != ErrReadOnly || !strings.Contains(e.Message, "clean subcommand") {
			t.Fatalf("err = %+v, want a read-only refusal naming the clean subcommand", err)
		}
	}

	t.Run("standalone", func(t *testing.T) {
		_, err := Standalone(hmmctx.GrammarGeneric, d, scoped)
		check(t, err)
	})
	t.Run("widget", func(t *testing.T) {
		res := mustResolveEditable(t, `tool -v |`, &d)
		if !res.Editable {
			t.Fatalf("line should be editable: %s", res.Reason)
		}
		_, err := Widget(res, d, scoped)
		check(t, err)
	})
	t.Run("root option still composes", func(t *testing.T) {
		ins, err := Standalone(hmmctx.GrammarGeneric, d, domain.Selection{Command: "tool", Items: []domain.SelectionItem{
			{Option: d.Options[0].ID, Spelling: "-v"},
		}})
		if err != nil {
			t.Fatal(err)
		}
		if got := zsh.RenderStandalone("tool", ins); got != "tool -v" {
			t.Fatalf("rendered %q, want tool -v", got)
		}
	})
}

func TestRefusalNamesTheSubcommand(t *testing.T) {
	d := subcommandDoc()
	if got := Refusal(d.Options[0], d.Options[0].Spellings[0]); got != "" {
		t.Fatalf("root option refused: %q", got)
	}
	got := Refusal(d.Options[1], d.Options[1].Spellings[0])
	if want := "belongs to the clean subcommand, which cannot be composed yet"; got != want {
		t.Fatalf("Refusal = %q, want %q", got, want)
	}
}

// Each reason a spelling can't be added gets its own explanation, so an
// unknown value requirement is never reported as a conflict.
func TestRefusalNamesTheReason(t *testing.T) {
	cases := []struct {
		spelling domain.Spelling
		want     string
	}{
		{domain.Spelling{Text: "-o", Arity: domain.ArityUnknown}, "the source does not say whether it takes a value"},
		{domain.Spelling{Text: "-c", Arity: domain.ArityNone, ReadOnly: domain.ReadOnlyConflict}, "declared more than once with different values"},
		{domain.Spelling{Text: "-NUM", Arity: domain.ArityUnknown, ReadOnly: domain.ReadOnlyPlaceholder}, "stands for a family of options, not one flag"},
		{domain.Spelling{Text: "-exec", Arity: domain.ArityUnknown, ReadOnly: domain.ReadOnlyMultiWord}, "takes more than one value word"},
		{domain.Spelling{Text: "-v", Arity: domain.ArityNone}, ""},
	}
	for _, c := range cases {
		opt := domain.Option{ID: domain.OptionID{Spelling: c.spelling.Text}, Spellings: []domain.Spelling{c.spelling}}
		if got := Refusal(opt, c.spelling); got != c.want {
			t.Errorf("Refusal(%s) = %q, want %q", c.spelling.Text, got, c.want)
		}
	}
}
