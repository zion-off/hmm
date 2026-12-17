package context

import (
	"testing"

	"hmm/internal/domain"
)

// TestReviewParseRejections covers the shell forms the subset must
// refuse: separators, backgrounding, negation, ANSI-C and locale
// quoting, brace expansion, and tilde at the start of the original bytes.
func TestReviewParseRejections(t *testing.T) {
	cases := []struct {
		name string
		text string
		kind RejectionKind
	}{
		{"trailing semicolon", `find . -name x;`, RejectOperator},
		{"background", `grep -i x &`, RejectOperator},
		{"negation", `! grep -i x`, RejectOperator},
		{"ANSI-C quoting", `grep -e $'a\tb' x`, RejectExpansion},
		{"locale quoting", `grep $"x" y`, RejectExpansion},
		{"brace list", `grep -e {a,b} x`, RejectExpansion},
		{"brace range", `grep {1..3} x`, RejectExpansion},
		{"tilde before quotes", `grep ~'x' y`, RejectExpansion},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, r := parse(t, tc.text)
			if r.Kind != tc.kind {
				t.Fatalf("parse(t, %q) rejection = %v (%q), want %v", tc.text, r.Kind, r.Message, tc.kind)
			}
		})
	}
}

func TestReviewLiteralBraceWithoutListIsAccepted(t *testing.T) {
	words, r := parse(t, `grep -e '{a}' x`)
	if !r.OK() {
		t.Fatalf("a quoted brace is literal: %s", r.Message)
	}
	if words[2].text != "{a}" {
		t.Fatalf("word = %q, want the literal {a}", words[2].text)
	}
}

func TestReviewEscapedTildeIsLiteral(t *testing.T) {
	words, r := parse(t, `grep \~x y`)
	if !r.OK() {
		t.Fatalf("an escaped tilde is literal: %s", r.Message)
	}
	if words[1].text != "~x" {
		t.Fatalf("word = %q, want the literal ~x", words[1].text)
	}
}

// TestReviewUncertainFlagsBlockBoundaries covers the flags whose value
// has not arrived: no insertion may land where that value would go.
func TestReviewUncertainFlagsBlockBoundaries(t *testing.T) {
	doc := grepDoc()
	cases := []struct {
		name string
		line string
	}{
		{"required equals without =", `grep --exclude |foo bar`},
		{"optional separate", `grep -C |foo bar`},
		{"required attached bare", `grep -I |foo`},
		{"unknown flag", `grep -Z|`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, r := Resolve(at(tc.line), SingleDoc(doc))
			if !r.OK() {
				t.Fatalf("Resolve rejected: %s", r.Message)
			}
			if res.Editable {
				t.Fatalf("line %q is editable; want refused (%s)", tc.line, res.Reason)
			}
		})
	}
}

// TestReviewUncertainFlagsUnclassifyLaterWords covers Explain's rule:
// after an uncertain flag, nothing can be labelled with confidence.
func TestReviewUncertainFlagsUnclassifyLaterWords(t *testing.T) {
	doc := grepDoc()

	res := mustResolve(t, at(`grep -Z -i -e x foo`), doc)
	for i := 2; i <= 5; i++ {
		if res.Roles[i].Kind != RoleUnclassified {
			t.Fatalf("role %d = %+v, want unclassified after the unknown flag", i, res.Roles[i])
		}
	}

	res = mustResolve(t, at(`grep -Z -- foo`), doc)
	if res.Roles[2].Kind != RoleUnclassified {
		t.Fatalf("separator after an unknown flag = %+v, want unclassified", res.Roles[2])
	}
}

// TestReviewReadOnlySpellingIsUncertain keeps ambiguous groups whole
// and blocks insertion after a read-only declaration.
func TestReviewReadOnlySpellingIsUncertain(t *testing.T) {
	doc := domain.Document{
		Command:  "x",
		Synopsis: "x [OPTION]... FILE",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-i"}, Spellings: []domain.Spelling{
				{Text: "-i", Arity: domain.ArityNone},
			}},
			{ID: domain.OptionID{Spelling: "-n"}, Spellings: []domain.Spelling{
				{Text: "-n", Arity: domain.ArityNone, ReadOnly: domain.ReadOnlyConflict},
			}},
			{ID: domain.OptionID{Spelling: "-c"}, Spellings: []domain.Spelling{
				{Text: "-c", Arity: domain.ArityNone, ReadOnly: domain.ReadOnlyConflict},
			}},
		},
	}

	res := mustResolve(t, at(`x -in|`), &doc)
	if len(res.Existing) != 1 || len(res.Existing[0].Group) != 0 || res.Existing[0].Certain {
		t.Fatalf("a group with a read-only member must stay whole and uncertain: %+v", res.Existing)
	}
	res = mustResolve(t, at(`x -c |5 file`), &doc)
	if res.Editable {
		t.Fatalf("a read-only flag leaves the line editable: %s", res.Reason)
	}
}

// TestReviewFindReadOnlyActionsAndGlobPaths covers the action predicates
// and non-literal paths that make a find line read-only.
func TestReviewFindReadOnlyActionsAndGlobPaths(t *testing.T) {
	doc := findDoc()
	for _, line := range []string{
		`find . -name x -quit|`,
		`find . -name x -prune|`,
		`find . -fprint0 out|`,
		`find * -name x|`,
		`find .[a] -name x|`,
	} {
		res, r := Resolve(at(line), SingleDoc(doc))
		if !r.OK() {
			t.Fatalf("Resolve(%q) rejected: %s", line, r.Message)
		}
		if res.Editable {
			t.Fatalf("line %q is editable; want read-only (%s)", line, res.Reason)
		}
	}
}

// TestReviewSynopsisEvidence accepts the GNU, BSD and single-flag
// synopsis styles as evidence of leading options.
func TestReviewSynopsisEvidence(t *testing.T) {
	cases := []struct{ command, synopsis string }{
		{"reporter", "reporter [--compact] [--output=FILE] [FILE]..."},
		{"grep", "grep [-abcABDE] [file ...]"},
		{"cut", "cut OPTION... [FILE]..."},
		{"grep", "grep [OPTION]... PATTERNS [FILE]..."},
		{"awk", "gawk [ POSIX or GNU style options ] -f program-file [ -- ] file ...\ngawk [ POSIX or GNU style options ] [ -- ] program-text file ..."},
		{"tool", "tool FILE\ntool [options] FILE"},
		{"acme", "acme secrets list --env <env> [--filter <name>]"},
		{"tool", "tool -e ENV FILE"},
	}
	for _, tc := range cases {
		doc := domain.Document{Command: tc.command, Synopsis: tc.synopsis, Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-x"}, Spellings: []domain.Spelling{
				{Text: "-x", Arity: domain.ArityNone},
			}},
		}}
		res, r := Resolve(at(tc.command+" -x|"), SingleDoc(&doc))
		if !r.OK() {
			t.Fatalf("Resolve rejected: %s", r.Message)
		}
		if !res.Editable {
			t.Fatalf("synopsis %q not accepted as evidence: %s", tc.synopsis, res.Reason)
		}
	}
	doc := domain.Document{Command: "tar", Synopsis: "tar FILE...", Options: []domain.Option{
		{ID: domain.OptionID{Spelling: "-x"}, Spellings: []domain.Spelling{
			{Text: "-x", Arity: domain.ArityNone},
		}},
	}}
	res := mustResolve(t, at(`tar -x|`), &doc)
	if res.Editable {
		t.Fatal("an operands-first synopsis must not allow insertion")
	}
	for _, synopsis := range []string{"tar [FILE]...", "tar [ input files ]", "tar", "tar - FILE", "tool FILE -o OUT", "tool FILE -- ARGS", "tool <file> --out <path>"} {
		doc.Synopsis = synopsis
		if res := mustResolve(t, at(`tar -x|`), &doc); res.Editable {
			t.Errorf("synopsis %q was accepted as evidence of leading options", synopsis)
		}
	}
}

// TestReviewGrammarFacts pins the grammar facts composition consumes:
// insertability and value kinds, keyed by grammar, never by branching
// on command names in the composer.
func TestReviewGrammarFacts(t *testing.T) {
	if !GrammarFind.Insertable("-name") || !GrammarFind.Insertable("-mtime") {
		t.Fatal("-name and -mtime must be insertable under find")
	}
	for _, spelling := range []string{"-delete", "-o", "(", "-user"} {
		if GrammarFind.Insertable(spelling) {
			t.Fatalf("%s must not be insertable under find", spelling)
		}
	}
	if !GrammarGrep.Insertable("-i") || !GrammarGeneric.Insertable("-x") {
		t.Fatal("grep and generic insert any documented spelling")
	}
	if GrammarFind.ValueKindFor("-mtime") != ValueSignedDays {
		t.Fatal("-mtime takes a signed day count")
	}
	if GrammarFind.ValueKindFor("-name") != ValueLiteral || GrammarGrep.ValueKindFor("-e") != ValueLiteral {
		t.Fatal("other spellings take literal values")
	}
	if !TakesStartingPath("find") || TakesStartingPath("grep") {
		t.Fatal("only find collects a starting path")
	}
}

// TestReviewActiveExpansionSyntax checks that only unquoted, unescaped
// characters count as brace expansion: a quoted fragment protects only
// itself, and quoting or escaping the braces keeps them literal.
func TestReviewActiveExpansionSyntax(t *testing.T) {
	if _, r := parse(t, `grep -e 'x'{a,b} y`); r.Kind != RejectExpansion {
		t.Fatalf("brace list after a quoted fragment: rejection = %v (%q), want %v", r.Kind, r.Message, RejectExpansion)
	}
	for _, tc := range []struct{ line, want string }{
		{`grep -e '{a,b}' y`, "{a,b}"},
		{`grep -e \{a,b} y`, "{a,b}"},
		{`grep -e "{1..3}" y`, "{1..3}"},
	} {
		words, r := parse(t, tc.line)
		if !r.OK() {
			t.Fatalf("parse(t, %q) rejected: %s", tc.line, r.Message)
		}
		if words[2].text != tc.want {
			t.Fatalf("parse(t, %q) word = %q, want %q", tc.line, words[2].text, tc.want)
		}
	}
}

// TestReviewFindPathGlobsAreActiveCharactersOnly checks that a quoted
// fragment does not protect the rest of a starting path, and that an
// escaped glob character is part of a literal path.
func TestReviewFindPathGlobsAreActiveCharactersOnly(t *testing.T) {
	doc := findDoc()
	res, r := Resolve(at(`find "src"* -name x|`), SingleDoc(doc))
	if !r.OK() {
		t.Fatalf("Resolve rejected: %s", r.Message)
	}
	if res.Editable {
		t.Fatal(`find "src"* is editable; an unquoted * can expand into several paths`)
	}

	words, r := parse(t, `find src\* -name x`)
	if !r.OK() {
		t.Fatalf("parseSimple rejected: %s", r.Message)
	}
	if words[1].text != "src*" || words[1].globbing {
		t.Fatalf("path = %+v, want the literal src*", words[1])
	}
	res, r = Resolve(at(`find src\* -name x|`), SingleDoc(doc))
	if !r.OK() {
		t.Fatalf("Resolve rejected: %s", r.Message)
	}
	if !res.Editable {
		t.Fatalf(`find src\* is read-only: %s`, res.Reason)
	}
}

// TestReviewFindUndocumentedPredicateTakesNoValue checks that only a
// documented required separate value consumes the next word: without a
// document, -name has an unknown arity and its argument stays
// unclassified.
func TestReviewFindUndocumentedPredicateTakesNoValue(t *testing.T) {
	res := mustResolve(t, at(`find . -name x|`), nil)
	if res.Roles[2].Kind != RoleFlag || res.Roles[3].Kind != RoleUnclassified {
		t.Fatalf("roles = %+v %+v, want a flag then an unclassified word", res.Roles[2], res.Roles[3])
	}
	p := res.Existing[res.Roles[2].Present]
	if p.Documented || p.Arity != domain.ArityUnknown || p.HasValue || p.Certain {
		t.Fatalf("-name = %+v, want an undocumented flag of unknown arity without a value", p)
	}
	if res.Editable {
		t.Fatal("a line with an unknown predicate is editable")
	}

	res = mustResolve(t, at(`find . -name x|`), findDoc())
	if res.Roles[3].Kind != RoleFlagValue || res.Roles[3].Present != res.Roles[2].Present {
		t.Fatalf("documented -name value role = %+v, want the value of -name", res.Roles[3])
	}
	p = res.Existing[res.Roles[2].Present]
	if !p.HasValue || p.ValueText != "x" || p.Arity != domain.ArityRequired {
		t.Fatalf("documented -name = %+v, want the value x", p)
	}
}
