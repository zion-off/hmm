package explain

import (
	"testing"

	linectx "hmm/internal/context"
	"hmm/internal/domain"
)

var exampleRows = []shown{
	{rowCommand, "grep", "Search for matching lines"},
	{rowOption, "-i", "Ignore case"},
	{rowOption, "-n", "Show line numbers"},
	{rowOperand, "TODO", "Pattern to search for"},
	{rowOperand, "README.md", "File to search"},
}

func TestDocumentedOperandRoles(t *testing.T) {
	doc := &domain.Document{
		Command:  "tool",
		Synopsis: "tool [<options>] [<source> [<item>...]]\ntool <collection>\ntool --all [<options>]",
		Arguments: []domain.Argument{
			{Name: "<source>", Description: "Where to read."},
			{Name: "<item>", Description: "Record to read."},
			{Name: "<collection>", Description: "A set of sources."},
		},
		Options: []domain.Option{{
			ID:          domain.OptionID{Spelling: "--output"},
			Spellings:   []domain.Spelling{{Text: "--output", Arity: domain.ArityRequired, Join: domain.JoinSeparate}},
			Description: "Save results.",
		}},
	}
	m := newModel(session(t, ModeWidget, at("tool --output out here a b|"), doc))
	assertRows(t, m.rows, []shown{
		{rowCommand, "tool", "Command"},
		{rowOption, "--output", "Save results."},
		{rowValue, "out", "Value for --output"},
		{rowOperand, "here", "<source>: Where to read."},
		{rowOperand, "a", "<item>: Record to read."},
		{rowOperand, "b", "<item>: Record to read."},
	})
	m = newModel(session(t, ModeStandalone, at("tool here"), doc))
	if got := m.rows[1].label; got != "Argument" {
		t.Fatalf("ambiguous operand labeled %q", got)
	}
}

func TestOperandAmbiguityWithAliasedFlags(t *testing.T) {
	doc := &domain.Document{
		Command: "tool", Synopsis: "tool <source>\ntool --remove <target>",
		Arguments: []domain.Argument{
			{Name: "<source>", Description: "Input."},
			{Name: "<target>", Description: "Destination."},
		},
		Options: []domain.Option{
			option("-r", "Remove.", domain.Span{}, flag("-r"), flag("--remove")),
			option("-v", "Verbose.", domain.Span{}, flag("-v")),
		},
	}
	for _, line := range []string{"tool -r x", "tool -vr x"} {
		m := newModel(session(t, ModeStandalone, at(line), doc))
		if got := m.rows[len(m.rows)-1]; got.kind != rowOperand || got.label != "Argument" {
			t.Errorf("%q: ambiguous operand labeled %q", line, got.label)
		}
	}
}

func TestArgumentSourceBelongsToSubcommand(t *testing.T) {
	root := &domain.Document{Command: "tool", Synopsis: "tool <command>", Text: "Parent help"}
	const text = "Usage: tool copy INPUT\nArguments:\n  INPUT  Source file"
	child := &domain.Document{
		Command: "tool", Source: domain.SourceProbe, Synopsis: "tool copy INPUT", Text: text,
		Arguments: []domain.Argument{{Name: "INPUT", Description: "Source file", Excerpt: excerpt(text, "INPUT  Source file")}},
	}
	line := at("tool copy data")
	res, rej := linectx.Resolve(line, func(name string, words []string) *domain.Document {
		switch linectx.ManualOf(name, words) {
		case "tool":
			return root
		case "tool-copy":
			return child
		}
		return nil
	})
	m := newModel(Session{Mode: ModeStandalone, Line: line, Doc: root, Resolved: res, Rejection: rej})
	m.selected = len(m.rows) - 1
	m = m.apply(action{kind: actionSource})
	if !m.viewing || m.viewer.SelectedLine() != 2 {
		t.Fatalf("wrong argument source: %s", m.viewer.View())
	}
}

func TestExampleRowsMatchInBothModes(t *testing.T) {
	doc := grepDoc()
	standalone := newModel(session(t, ModeStandalone, at("grep -in TODO README.md"), doc))
	widget := newModel(session(t, ModeWidget, at("grep -in TODO READ|ME.md"), doc))
	assertRows(t, standalone.rows, exampleRows)
	assertRows(t, widget.rows, exampleRows)
	for i := range standalone.rows {
		if standalone.rows[i].span != widget.rows[i].span {
			t.Errorf("row %d span differs: standalone %v, widget %v", i, standalone.rows[i].span, widget.rows[i].span)
		}
	}
	if standalone.selected != 0 {
		t.Errorf("standalone starts at row %d, want the command row", standalone.selected)
	}
	if widget.selected != 4 {
		t.Errorf("widget with the cursor inside README.md starts at row %d, want the file row 4", widget.selected)
	}
}

func TestExampleSpansCoverTheOriginalBytes(t *testing.T) {
	line := at("grep -in TODO README.md")
	m := newModel(session(t, ModeStandalone, line, grepDoc()))
	want := []string{"grep", "i", "n", "TODO", "README.md"}
	for i, r := range m.rows {
		if got := spanText(line, r); got != want[i] {
			t.Errorf("row %d span covers %q, want %q", i, got, want[i])
		}
	}
}

func TestWidgetInitialFocus(t *testing.T) {
	doc := grepDoc()
	cases := []struct {
		line string
		want int
	}{
		{"grep -in TODO README.md|", 4},  // end of line: preceding token
		{"grep -in TODO | README.md", 3}, // gap: preceding token
		{"grep -in TODO |README.md", 4},  // first byte of a token
		{"gr|ep -in TODO README.md", 0},
		{"grep -i|n TODO README.md", 1}, // grouped: first member
		{"grep -|in TODO README.md", 1},
		{"grep -in| TODO README.md", 1},
		{"|grep -in TODO README.md", 0},
		{"grep -e 'two |words' -- -file", 2}, // inside a quoted value
		{"grep --regexp=f|oo x", 2},          // attached value under the cursor
		{"grep --reg|exp=foo x", 1},
	}
	for _, c := range cases {
		m := newModel(session(t, ModeWidget, at(c.line), doc))
		if m.selected != c.want {
			t.Errorf("%q: widget starts at row %d, want %d (rows %+v)", c.line, m.selected, c.want, shownRows(m.rows))
		}
		s := newModel(session(t, ModeStandalone, at(c.line), doc))
		if s.selected != 0 {
			t.Errorf("%q: standalone starts at row %d, want 0", c.line, s.selected)
		}
	}
}

func TestQuotedPatternAndSeparator(t *testing.T) {
	line := at("grep -e 'two words' -- -file")
	m := newModel(session(t, ModeStandalone, line, grepDoc()))
	assertRows(t, m.rows, []shown{
		{rowCommand, "grep", "Search for matching lines"},
		{rowOption, "-e", "Use PATTERNS as the patterns"},
		{rowValue, "two words", "Value for -e"},
		{rowSeparator, "--", "End of options"},
		{rowOperand, "-file", "File to search"},
	})
	if got := spanText(line, m.rows[2]); got != "'two words'" {
		t.Errorf("value span covers %q, want the quoted word", got)
	}
	if got := spanText(line, m.rows[4]); got != "-file" {
		t.Errorf("operand span covers %q, want -file", got)
	}
}

func TestAttachedValueStaysWithItsOption(t *testing.T) {
	line := at("grep --regexp=foo notes.txt")
	m := newModel(session(t, ModeStandalone, line, grepDoc()))
	assertRows(t, m.rows, []shown{
		{rowCommand, "grep", "Search for matching lines"},
		{rowOption, "--regexp", "Use PATTERNS as the patterns"},
		{rowValue, "foo", "Value for --regexp"},
		{rowOperand, "notes.txt", "File to search"},
	})
	if spanText(line, m.rows[1]) != "--regexp" || spanText(line, m.rows[2]) != "foo" {
		t.Errorf("spans cover %q and %q", spanText(line, m.rows[1]), spanText(line, m.rows[2]))
	}
}

func TestUndocumentedFlagIsOnlyUnknown(t *testing.T) {
	line := at("grep --frobnicate TODO notes.txt")
	m := newModel(session(t, ModeStandalone, line, grepDoc()))
	assertRows(t, m.rows, []shown{
		{rowCommand, "grep", "Search for matching lines"},
		{rowUnknown, "--frobnicate", "Unknown option"},
		{rowUnclassified, "TODO", "Unclassified"},
		{rowUnclassified, "notes.txt", "Unclassified"},
	})
	if spanText(line, m.rows[1]) != "--frobnicate" {
		t.Errorf("unknown flag span covers %q", spanText(line, m.rows[1]))
	}
}

func TestGroupedFlags(t *testing.T) {
	doc := grepDoc()
	cases := []struct {
		name string
		line string
		doc  *domain.Document
		want []shown
	}{
		{"documented no-value members split", "grep -inc x", doc, []shown{
			{rowCommand, "grep", "Search for matching lines"},
			{rowOption, "-i", "Ignore case"},
			{rowOption, "-n", "Show line numbers"},
			{rowOption, "-c", "Count matching lines"},
			{rowOperand, "x", "Pattern to search for"},
		}},
		{"a last member taking a value takes the next word", "grep -iA 3 x", doc, []shown{
			{rowCommand, "grep", "Search for matching lines"},
			{rowOption, "-i", "Ignore case"},
			{rowOption, "-A", "Print NUM lines of trailing context"},
			{rowValue, "3", "Value for -A"},
			{rowOperand, "x", "Pattern to search for"},
		}},
		{"a member taking a value takes the rest of the word", "grep -iA3 x", doc, []shown{
			{rowCommand, "grep", "Search for matching lines"},
			{rowOption, "-i", "Ignore case"},
			{rowOption, "-A", "Print NUM lines of trailing context"},
			{rowValue, "3", "Value for -A"},
			{rowOperand, "x", "Pattern to search for"},
		}},
		{"an undocumented member keeps the group intact", "grep -iz x", doc, []shown{
			{rowCommand, "grep", "Search for matching lines"},
			{rowUnknown, "-iz", "Unknown option"},
			{rowUnclassified, "x", "Unclassified"},
		}},
		{"a whole spelling wins over a group", "grep -in x", withOption(doc, option("-in", "Whole spelling", domain.Span{}, flag("-in"))), []shown{
			{rowCommand, "grep", "Search for matching lines"},
			{rowOption, "-in", "Whole spelling"},
			{rowOperand, "x", "Pattern to search for"},
		}},
		{"no grouping without documentation", "grep -in x", nil, []shown{
			{rowCommand, "grep", "Command"},
			{rowUnknown, "-in", "Unknown option"},
			{rowUnclassified, "x", "Unclassified"},
		}},
		{"any command groups short options", "tar -xv archive", tarDoc(), []shown{
			{rowCommand, "tar", "Command"},
			{rowOption, "-x", "Extract"},
			{rowOption, "-v", "Verbose"},
			{rowOperand, "archive", "Argument"},
		}},
		{"a manual with single-dash word options keeps the token whole", "tar -xv archive", withOption(tarDoc(), option("-name", "Word option", domain.Span{}, flag("-name"))), []shown{
			{rowCommand, "tar", "Command"},
			{rowUnknown, "-xv", "Unknown option"},
			{rowUnclassified, "archive", "Unclassified"},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := newModel(session(t, ModeStandalone, at(c.line), c.doc))
			assertRows(t, m.rows, c.want)
		})
	}
}

func TestGroupValuesPointAtTheirMember(t *testing.T) {
	doc := grepDoc()
	excerptA := excerptStart(doc.Options[5])
	for _, text := range []string{"grep -iA3 x", "grep -iA 3 x"} {
		line := at(text)
		m := newModel(session(t, ModeStandalone, line, doc))
		value := m.rows[3]
		if spanText(line, value) != "3" {
			t.Errorf("%s: value span covers %q", text, spanText(line, value))
		}
		if value.source != excerptA {
			t.Errorf("%s: value source = %+v, want -A's excerpt %+v", text, value.source, excerptA)
		}
	}
}

func TestGroupMembersCarryTheirOwnSpansAndExcerpts(t *testing.T) {
	line := at("grep -in x")
	m := newModel(session(t, ModeStandalone, line, grepDoc()))
	if spanText(line, m.rows[1]) != "i" || spanText(line, m.rows[2]) != "n" {
		t.Errorf("member spans cover %q and %q", spanText(line, m.rows[1]), spanText(line, m.rows[2]))
	}
	if !m.rows[1].member || !m.rows[2].member {
		t.Error("split rows are not marked as members")
	}
}

// The explanation follows the cluster split the context package decided:
// a flag carrying members becomes member rows, and the same flag without
// members stays whole.
func TestGroupRowsFollowTheResolvedSplit(t *testing.T) {
	doc := grepDoc()
	line := at("grep -in x")
	res, rej := linectx.Resolve(line, linectx.SingleDoc(doc))
	if !rej.OK() {
		t.Fatalf("Resolve rejected the line: %s", rej.Message)
	}
	split := buildRows(res, doc)
	assertRows(t, split[1:3], []shown{{rowOption, "-i", "Ignore case"}, {rowOption, "-n", "Show line numbers"}})
	if spanText(line, split[1]) != "i" || spanText(line, split[2]) != "n" {
		t.Errorf("member spans cover %q and %q", spanText(line, split[1]), spanText(line, split[2]))
	}

	whole := res
	whole.Roles[1].Flags = []linectx.Present{res.Roles[1].Flags[0]}
	whole.Roles[1].Flags[0].Group = nil
	whole.Roles[1].Flags[0].Documented = false
	assertRows(t, buildRows(whole, doc)[1:2], []shown{{rowUnknown, "-in", "Unknown option"}})
}

func TestFindRows(t *testing.T) {
	line := at("find . -name '*.go' -type f \\( -mtime -7 \\)")
	m := newModel(session(t, ModeStandalone, line, findDoc()))
	assertRows(t, m.rows, []shown{
		{rowCommand, "find", "Search for files in a directory hierarchy"},
		{rowOperand, ".", "Starting path"},
		{rowOption, "-name", "Base of file name matches shell pattern"},
		{rowValue, "*.go", "Value for -name"},
		{rowOption, "-type", "File is of type c"},
		{rowValue, "f", "Value for -type"},
		{rowUnclassified, "(", "Unclassified"},
		{rowOption, "-mtime", "Data was last modified n*24 hours ago"},
		{rowValue, "-7", "Value for -mtime"},
		{rowUnclassified, ")", "Unclassified"},
	})
}

func TestUnknownFindPredicateMakesLaterWordsUnclassified(t *testing.T) {
	m := newModel(session(t, ModeStandalone, at("find . -frob x y"), findDoc()))
	assertRows(t, m.rows, []shown{
		{rowCommand, "find", "Search for files in a directory hierarchy"},
		{rowOperand, ".", "Starting path"},
		{rowUnknown, "-frob", "Unknown option"},
		{rowUnclassified, "x", "Unclassified"},
		{rowUnclassified, "y", "Unclassified"},
	})
}

func TestGenericOperands(t *testing.T) {
	m := newModel(session(t, ModeStandalone, at("tar -x archive.tar"), tarDoc()))
	assertRows(t, m.rows, []shown{
		{rowCommand, "tar", "Command"},
		{rowOption, "-x", "Extract"},
		{rowOperand, "archive.tar", "Argument"},
	})
}

func TestValueRowsStartTheViewerAtTheirOptionsExcerpt(t *testing.T) {
	doc := grepDoc()
	m := newModel(session(t, ModeStandalone, at("grep -e x notes.txt"), doc))
	for _, i := range []int{1, 2} {
		if m.rows[i].source != m.rows[1].source {
			t.Errorf("row %d does not share the -e excerpt", i)
		}
	}
}

func withOption(doc *domain.Document, opt domain.Option) *domain.Document {
	copied := *doc
	copied.Options = append([]domain.Option{opt}, doc.Options...)
	return &copied
}

func withoutOption(doc *domain.Document, id string) *domain.Document {
	copied := *doc
	copied.Options = nil
	for _, opt := range doc.Options {
		if opt.ID.Spelling != id {
			copied.Options = append(copied.Options, opt)
		}
	}
	return &copied
}

func tarDoc() *domain.Document {
	return &domain.Document{
		Command:  "tar",
		Synopsis: "tar [OPTION...] [FILE]...",
		Options: []domain.Option{
			option("-x", "Extract", domain.Span{}, flag("-x")),
			option("-v", "Verbose", domain.Span{}, flag("-v")),
		},
	}
}

func TestSubcommandRows(t *testing.T) {
	// pop's own help lists send with a description; the approved pop
	// send help documents -c.
	pop := &domain.Document{
		Command:     "pop",
		Source:      domain.SourceProbe,
		Purpose:     "Send notifications from the terminal",
		Subcommands: []domain.Subcommand{{Name: "send", Description: "Send a notification"}},
	}
	send := &domain.Document{
		Command:  "pop",
		Source:   domain.SourceProbe,
		Purpose:  "Send a notification and print its id",
		Synopsis: "pop send [-c CHANNEL] [MESSAGE...]",
		Options: []domain.Option{
			option("-c", "Channel to send to", domain.Span{}, valued("-c", domain.JoinSeparate)),
		},
	}
	docs := func(name string, words []string) *domain.Document {
		switch linectx.ManualOf(name, words) {
		case "pop":
			return pop
		case "pop-send":
			return send
		}
		return nil
	}
	line := at("pop send -c deploys")
	res, rej := linectx.Resolve(line, docs)
	if !rej.OK() {
		t.Fatalf("Resolve rejected the line: %s", rej.Message)
	}
	m := newModel(Session{Mode: ModeStandalone, Line: line, Doc: send, Resolved: res, Rejection: rej})
	assertRows(t, m.rows, []shown{
		{rowCommand, "pop", "Send notifications from the terminal"},
		{rowSubcommand, "send", "Send a notification"},
		{rowOption, "-c", "Channel to send to"},
		{rowValue, "deploys", "Value for -c"},
	})
}

func TestPipelineRows(t *testing.T) {
	line := at("grep -i |TODO | head -20")
	m := newModel(session(t, ModeStandalone, line, grepDoc()))
	assertRows(t, m.rows, []shown{
		{rowCommand, "grep", "Search for matching lines"},
		{rowOption, "-i", "Ignore case"},
		{rowOperand, "TODO", "Pattern to search for"},
		{rowSeparator, "|", "Pipe to the next command"},
		{rowCommand, "head", "Command"},
		{rowUnknown, "-20", "Unknown option"},
	})
	if got := spanText(line, m.rows[3]); got != "|" {
		t.Errorf("pipe span covers %q, want |", got)
	}
}

// TestSudoRowsAtTheStandaloneCursor: standalone Explain resolves with
// the cursor at the start, on the wrapper: every option still reads
// the manual of the command it belongs to, named when that is not the
// command being edited.
func TestSudoRowsAtTheStandaloneCursor(t *testing.T) {
	sudo := &domain.Document{
		Command:  "sudo",
		Source:   domain.SourceManual,
		Label:    "sudo(8)",
		Purpose:  "Execute a command as another user",
		Synopsis: "sudo [OPTION]... command",
		Options: []domain.Option{
			option("-u", "Run the command as the named user", domain.Span{}, valued("-u", domain.JoinSeparate)),
		},
	}
	docs := func(name string, words []string) *domain.Document {
		if linectx.ManualOf(name, words) == "sudo" {
			return sudo
		}
		if linectx.ManualOf(name, words) == "grep" {
			return grepDoc()
		}
		return nil
	}
	// The standalone entry point resolves with the cursor at the start.
	line := domain.Line{Text: "sudo -u deploy grep -i x", Cursor: 0}
	res, rej := linectx.Resolve(line, docs)
	if !rej.OK() {
		t.Fatalf("Resolve rejected the line: %s", rej.Message)
	}
	m := newModel(Session{Mode: ModeStandalone, Line: line, Doc: sudo, Resolved: res, Rejection: rej})
	assertRows(t, m.rows, []shown{
		{rowCommand, "sudo", "Execute a command as another user"},
		{rowOption, "-u", "Run the command as the named user"},
		{rowValue, "deploy", "Value for -u"},
		{rowCommand, "grep", "Search for matching lines"},
		{rowOption, "-i", "grep: Ignore case"},
		{rowOperand, "x", "Pattern to search for"},
	})
}

// TestChainRowsAtTheStandaloneCursor: the root's option reads the
// root's manual, the subcommand's option reads the subcommand's and
// is labelled with it.
func TestChainRowsAtTheStandaloneCursor(t *testing.T) {
	git := &domain.Document{
		Command:  "git",
		Source:   domain.SourceManual,
		Label:    "git(1)",
		Purpose:  "The stupid content tracker",
		Synopsis: "git [-C path] command",
		Options: []domain.Option{
			option("-C", "Run as if git was started in path", domain.Span{}, valued("-C", domain.JoinSeparate)),
		},
		Subcommands: []domain.Subcommand{{Name: "log", Description: "Show commit logs"}},
	}
	gitLog := &domain.Document{
		Command:  "git",
		Source:   domain.SourceManual,
		Label:    "git-log(1)",
		Purpose:  "Show commit logs",
		Synopsis: "git log [--oneline] [revision]",
		Options: []domain.Option{
			option("--oneline", "Show commits in a one-line format", domain.Span{}, flag("--oneline")),
		},
	}
	docs := func(name string, words []string) *domain.Document {
		switch linectx.ManualOf(name, words) {
		case "git":
			return git
		case "git-log":
			return gitLog
		}
		return nil
	}
	line := domain.Line{Text: "git -C src log --oneline", Cursor: 0}
	res, rej := linectx.Resolve(line, docs)
	if !rej.OK() {
		t.Fatalf("Resolve rejected the line: %s", rej.Message)
	}
	m := newModel(Session{Mode: ModeStandalone, Line: line, Doc: git, Resolved: res, Rejection: rej})
	assertRows(t, m.rows, []shown{
		{rowCommand, "git", "The stupid content tracker"},
		{rowOption, "-C", "Run as if git was started in path"},
		{rowValue, "src", "Value for -C"},
		{rowSubcommand, "log", "Show commit logs"},
		{rowOption, "--oneline", "git log: Show commits in a one-line format"},
	})
}

// TestPipelineRowsLabelEveryStage: with the cursor in the last stage,
// the earlier stage's documented option is described by its own manual
// and labelled with its command.
func TestPipelineRowsLabelEveryStage(t *testing.T) {
	head := &domain.Document{
		Command:  "head",
		Source:   domain.SourceManual,
		Label:    "head(1)",
		Purpose:  "Output the first part of files",
		Synopsis: "head [OPTION]... [FILE]...",
		Options: []domain.Option{
			option("-n", "Print the first NUM lines", domain.Span{}, valued("-n", domain.JoinSeparate)),
		},
	}
	docs := func(name string, words []string) *domain.Document {
		switch linectx.ManualOf(name, words) {
		case "grep":
			return grepDoc()
		case "head":
			return head
		}
		return nil
	}
	line := domain.Line{Text: "grep -i TODO | head -n 3", Cursor: len("grep -i TODO | head -n 3")}
	res, rej := linectx.Resolve(line, docs)
	if !rej.OK() {
		t.Fatalf("Resolve rejected the line: %s", rej.Message)
	}
	m := newModel(Session{Mode: ModeWidget, Line: line, Doc: head, Resolved: res, Rejection: rej})
	assertRows(t, m.rows, []shown{
		{rowCommand, "grep", "Search for matching lines"},
		{rowOption, "-i", "grep: Ignore case"},
		{rowOperand, "TODO", "Pattern to search for"},
		{rowSeparator, "|", "Pipe to the next command"},
		{rowCommand, "head", "Output the first part of files"},
		{rowOption, "-n", "Print the first NUM lines"},
		{rowValue, "3", "Value for -n"},
	})
}
