package context

import (
	"strings"
	"testing"

	"hmm/internal/domain"
)

// at returns a line whose cursor sits where the | marker stands.
func at(s string) domain.Line {
	i := strings.Index(s, "|")
	return domain.Line{Text: strings.Replace(s, "|", "", 1), Cursor: i}
}

func grepDoc() *domain.Document {
	return &domain.Document{
		Command:  "grep",
		Synopsis: "grep [OPTION]... PATTERNS [FILE]...",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-i"}, Spellings: []domain.Spelling{
				{Text: "-i", Arity: domain.ArityNone},
				{Text: "--ignore-case", Arity: domain.ArityNone},
			}},
			{ID: domain.OptionID{Spelling: "-n"}, Spellings: []domain.Spelling{
				{Text: "-n", Arity: domain.ArityNone},
				{Text: "--line-number", Arity: domain.ArityNone},
			}},
			{ID: domain.OptionID{Spelling: "-v"}, Spellings: []domain.Spelling{
				{Text: "-v", Arity: domain.ArityNone},
				{Text: "--invert-match", Arity: domain.ArityNone},
			}},
			{ID: domain.OptionID{Spelling: "-e"}, Spellings: []domain.Spelling{
				{Text: "-e", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
				{Text: "--regexp", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
			{ID: domain.OptionID{Spelling: "-f"}, Spellings: []domain.Spelling{
				{Text: "-f", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
				{Text: "--file", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
			{ID: domain.OptionID{Spelling: "--color"}, Spellings: []domain.Spelling{
				{Text: "--color", Arity: domain.ArityOptional, Join: domain.JoinEquals},
			}},
			{ID: domain.OptionID{Spelling: "--exclude"}, Spellings: []domain.Spelling{
				{Text: "--exclude", Arity: domain.ArityRequired, Join: domain.JoinEquals},
			}},
			{ID: domain.OptionID{Spelling: "-C"}, Spellings: []domain.Spelling{
				{Text: "-C", Arity: domain.ArityOptional, Join: domain.JoinSeparate},
			}},
			{ID: domain.OptionID{Spelling: "-I"}, Spellings: []domain.Spelling{
				{Text: "-I", Arity: domain.ArityRequired, Join: domain.JoinAttached},
			}},
		},
	}
}

func findDoc() *domain.Document {
	return &domain.Document{
		Command:  "find",
		Synopsis: "find [-H] [-L] [-P] path... [expression]",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-name"}, Spellings: []domain.Spelling{
				{Text: "-name", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
			{ID: domain.OptionID{Spelling: "-type"}, Spellings: []domain.Spelling{
				{Text: "-type", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
			{ID: domain.OptionID{Spelling: "-size"}, Spellings: []domain.Spelling{
				{Text: "-size", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
			{ID: domain.OptionID{Spelling: "-mtime"}, Spellings: []domain.Spelling{
				{Text: "-mtime", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
			{ID: domain.OptionID{Spelling: "-user"}, Spellings: []domain.Spelling{
				{Text: "-user", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
			{ID: domain.OptionID{Spelling: "-delete"}, Spellings: []domain.Spelling{
				{Text: "-delete", Arity: domain.ArityNone},
			}},
		},
	}
}

func tarDoc(synopsis string) *domain.Document {
	return &domain.Document{
		Command:  "tar",
		Synopsis: synopsis,
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-x"}, Spellings: []domain.Spelling{
				{Text: "-x", Arity: domain.ArityNone},
			}},
			{ID: domain.OptionID{Spelling: "-f"}, Spellings: []domain.Spelling{
				{Text: "-f", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
		},
	}
}

func mustResolve(t *testing.T, line domain.Line, doc *domain.Document) Resolved {
	t.Helper()
	res, r := Resolve(line, SingleDoc(doc))
	if !r.OK() {
		t.Fatalf("Resolve(%q) rejected: %s", line.Text, r.Message)
	}
	return res
}

func TestGrepWidgetExamples(t *testing.T) {
	doc := grepDoc()

	res := mustResolve(t, at(`grep |`), doc)
	if !res.Editable || res.Boundary != 5 {
		t.Fatalf("empty grep line: editable=%v boundary=%d", res.Editable, res.Boundary)
	}

	res = mustResolve(t, at(`grep -i |"TODO" ./src`), doc)
	if !res.Editable || res.Boundary != 8 {
		t.Fatalf("grep -i before operand: editable=%v boundary=%d", res.Editable, res.Boundary)
	}
	if len(res.Existing) != 1 || res.Existing[0].Spelling != "-i" {
		t.Fatalf("existing = %+v, want -i locked", res.Existing)
	}

	res = mustResolve(t, at(`grep -i|`), doc)
	if !res.Editable || res.Boundary != 7 {
		t.Fatalf("cursor right after a token: editable=%v boundary=%d", res.Editable, res.Boundary)
	}
}

// A cursor past the first operand or separator is not refused: the
// insertion lands where the options are, before that operand.
func TestGrepBoundaryMovesBeforeTheFirstOperand(t *testing.T) {
	doc := grepDoc()
	for _, tc := range []struct {
		line string
		want int
	}{
		{`grep -i x|`, 8},
		{`grep -i fo|o bar`, 8},
		{`grep -i x y|`, 8},
		{`grep --|`, 5},
	} {
		res := mustResolve(t, at(tc.line), doc)
		if !res.Editable || res.Boundary != tc.want {
			t.Fatalf("line %q: editable=%v boundary=%d (%s), want boundary %d", tc.line, res.Editable, res.Boundary, res.Reason, tc.want)
		}
	}
}

func TestGrepBoundaryRefusals(t *testing.T) {
	doc := grepDoc()
	cases := []struct {
		name string
		line string
	}{
		{"inside the command", `gr|ep -i x`},
		{"inside a token", `grep -|i x`},
		{"between a flag and its value", `grep -e |x`},
		{"before a missing value", `grep -e|`},
		{"after an unknown flag", `grep -Z|`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := mustResolve(t, at(tc.line), doc)
			if res.Editable {
				t.Fatalf("line %q is editable at the cursor; want refused (%s)", tc.line, res.Reason)
			}
			if res.Reason == "" {
				t.Fatal("refusal carries no reason")
			}
		})
	}

	res := mustResolve(t, at(`grep -e x|`), doc)
	if !res.Editable {
		t.Fatalf("cursor after a complete pair refused: %s", res.Reason)
	}
}

func TestGrepRoles(t *testing.T) {
	doc := grepDoc()

	res := mustResolve(t, at(`grep -in TODO README.md`), doc)
	if len(res.Existing) != 1 || res.Existing[0].Spelling != "-in" {
		t.Fatalf("existing = %+v, want one grouped cluster", res.Existing)
	}
	if len(res.Existing[0].Group) != 2 || res.Existing[0].Group[0] != "-i" || res.Existing[0].Group[1] != "-n" {
		t.Fatalf("group members = %v", res.Existing[0].Group)
	}
	line := `grep -in TODO README.md`
	for i, want := range []string{"i", "n"} {
		sp := res.Existing[0].MemberSpan(i)
		if got := line[sp.Start:sp.End]; got != want {
			t.Errorf("member %d span covers %q, want %q", i, got, want)
		}
	}
	wantLabels := []string{"", "", grepPatternLabel, grepFileLabel}
	for i, want := range wantLabels {
		if res.Roles[i].Label != want {
			t.Errorf("role %d label = %q, want %q", i, res.Roles[i].Label, want)
		}
	}

	res = mustResolve(t, at(`grep -e 'two words' -- -file`), doc)
	if len(res.Existing) != 1 || !res.Existing[0].HasValue || res.Existing[0].ValueText != "two words" {
		t.Fatalf("existing = %+v, want -e with its quoted value", res.Existing)
	}
	if res.Roles[2].Kind != RoleFlagValue || res.Roles[2].Label != "Value for -e" {
		t.Fatalf("value role = %+v", res.Roles[2])
	}
	if got := ValueLabel(res.Existing[0]); got != res.Roles[2].Label {
		t.Fatalf("ValueLabel = %q, want the value role's label %q", got, res.Roles[2].Label)
	}
	if res.Roles[3].Kind != RoleSeparator {
		t.Fatalf("separator role = %+v", res.Roles[3])
	}
	if res.Roles[4].Kind != RoleOperand || res.Roles[4].Label != grepFileLabel {
		t.Fatalf("post-separator operand = %+v, want a file (pattern supplied)", res.Roles[4])
	}

	res = mustResolve(t, at(`grep -- foo`), doc)
	if res.Roles[2].Kind != RoleOperand || res.Roles[2].Label != grepPatternLabel {
		t.Fatalf("first operand after separator = %+v, want the pattern", res.Roles[2])
	}

	res = mustResolve(t, at(`grep -Z foo bar`), doc)
	if res.Roles[2].Kind != RoleUnclassified || res.Roles[3].Kind != RoleUnclassified {
		t.Fatalf("words after an unknown flag = %+v %+v, want unclassified", res.Roles[2], res.Roles[3])
	}

	res = mustResolve(t, at(`grep x -i`), doc)
	if res.Roles[1].Kind != RoleOperand {
		t.Fatalf("first operand = %+v, want an operand", res.Roles[1])
	}
	if res.Roles[2].Kind != RoleUnclassified {
		t.Fatalf("post-operand flag = %+v, want unclassified (options lead the line)", res.Roles[2])
	}

	res = mustResolve(t, at(`grep TODO -n file`), doc)
	if res.Roles[2].Kind != RoleUnclassified || res.Roles[3].Kind != RoleOperand {
		t.Fatalf("mixed operands = %+v %+v, want unclassified then operand", res.Roles[2], res.Roles[3])
	}
}

func TestGrepEqualsSplit(t *testing.T) {
	doc := grepDoc()
	res := mustResolve(t, at(`grep --color=auto x|`), doc)
	if len(res.Existing) != 1 {
		t.Fatalf("existing = %+v", res.Existing)
	}
	p := res.Existing[0]
	if p.Spelling != "--color" || !p.HasValue || p.ValueText != "auto" || !p.Documented {
		t.Fatalf("split = %+v, want --color with attached value auto", p)
	}
	if res.Roles[1].Kind != RoleFlag || res.Roles[1].Present != 0 {
		t.Fatalf("flag role = %+v, want the split --color flag", res.Roles[1])
	}
	if res.Roles[2].Kind != RoleOperand || res.Roles[2].Label != grepPatternLabel {
		t.Fatalf("operand after split = %+v, want the pattern", res.Roles[2])
	}

	res = mustResolve(t, at(`grep --color|`), doc)
	if !res.Editable {
		t.Fatalf("complete optional flag at end refused: %s", res.Reason)
	}
}

func TestLongSeparateValueWrittenInline(t *testing.T) {
	doc := &domain.Document{
		Command: "rsync", Synopsis: "rsync [OPTIONS] SRC DEST",
		Options: []domain.Option{{
			ID: domain.OptionID{Spelling: "--exclude"},
			Spellings: []domain.Spelling{
				{Text: "--exclude", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			},
		}},
	}
	line := at(`rsync --exclude='build files' src/ backup/|`)
	res := mustResolve(t, line, doc)
	if len(res.Existing) != 1 || res.Roles[2].Kind != RoleOperand || res.Roles[3].Kind != RoleOperand {
		t.Fatalf("expected one flag and two operands: %+v", res.Roles)
	}
	p := res.Existing[0]
	if !p.Certain || p.Spelling != "--exclude" || p.Join != domain.JoinEquals || !p.HasValue ||
		p.ValueText != "build files" || line.Text[p.ValueSpan.Start:p.ValueSpan.End] != "'build files'" {
		t.Fatalf("inline value = %+v", p)
	}
	res = mustResolve(t, at(`rsync --exclude node_modules src/ backup/|`), doc)
	if res.Existing[0].Join != domain.JoinSeparate || res.Existing[0].ValueText != "node_modules" {
		t.Fatalf("separate value = %+v", res.Existing)
	}
}

func TestFindRules(t *testing.T) {
	doc := findDoc()

	res := mustResolve(t, at(`find . -type f -mtime -7|`), doc)
	if !res.Editable || res.Boundary != len("find . -type f -mtime -7") {
		t.Fatalf("complete find line: editable=%v boundary=%d", res.Editable, res.Boundary)
	}
	if res.Roles[1].Kind != RoleOperand || res.Roles[1].Label != findPathLabel {
		t.Fatalf("path role = %+v", res.Roles[1])
	}
	p := res.Existing[0] // -type
	if p.Spelling != "-type" || !p.HasValue || p.ValueText != "f" {
		t.Fatalf("-type present = %+v", p)
	}
	mtime := res.Existing[1] // -mtime
	if mtime.Spelling != "-mtime" || !mtime.HasValue || mtime.ValueText != "-7" {
		t.Fatalf("-mtime present = %+v", mtime)
	}
	if res.Roles[5].Kind != RoleFlagValue || res.Roles[5].Label != "Value for -mtime" {
		t.Fatalf("-mtime value role = %+v", res.Roles[5])
	}

	quoted := mustResolve(t, at(`find . -name '*.go'|`), doc)
	if !quoted.Editable {
		t.Fatalf("quoted predicate value refused: %s", quoted.Reason)
	}
	if quoted.Existing[0].ValueText != "*.go" {
		t.Fatalf("quoted value = %+v", quoted.Existing[0])
	}

	refusals := []struct {
		name string
		line string
	}{
		{"mid-line cursor", `find . -type f| -mtime -7`},
		{"no path at all", `find|`},
		{"flag where the path belongs", `find -type f|`},
		{"two paths", `find . /usr -type f|`},
		{"an action", `find . -name x -delete|`},
		{"a boolean operator", `find . -not -name x|`},
		{"grouping", `find . \( -name x \)|`},
		{"an unknown predicate", `find . -foo bar|`},
		{"a predicate missing its value", `find . -name|`},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			res := mustResolve(t, at(tc.line), doc)
			if res.Editable {
				t.Fatalf("line %q is editable; want read-only", tc.line)
			}
		})
	}

	user := mustResolve(t, at(`find . -user bob|`), doc)
	if !user.Editable {
		t.Fatalf("documented predicate with its value refused: %s", user.Reason)
	}
}

func TestGenericGrammar(t *testing.T) {
	doc := tarDoc("tar [OPTION...] [FILE]...")
	res := mustResolve(t, at(`tar -x|`), doc)
	if !res.Editable {
		t.Fatalf("generic leading options refused: %s", res.Reason)
	}
	if res.Grammar != GrammarGeneric {
		t.Fatalf("grammar = %v, want generic", res.Grammar)
	}

	res = mustResolve(t, at(`tar -f out.tar|`), doc)
	if !res.Editable || !res.Existing[0].HasValue || res.Existing[0].ValueText != "out.tar" {
		t.Fatalf("generic value pair: editable=%v existing=%+v", res.Editable, res.Existing)
	}

	noSynopsis := tarDoc("tar AFILE...")
	res = mustResolve(t, at(`tar -x|`), noSynopsis)
	if res.Editable {
		t.Fatal("generic without synopsis evidence must be browse-only")
	}

	res = mustResolve(t, at(`tar -x|`), nil)
	if res.Editable {
		t.Fatal("generic without a document must be browse-only")
	}

	res = mustResolve(t, at(`tar -? -x|`), doc)
	if res.Editable {
		t.Fatal("cursor after an unknown flag must be refused")
	}
}

func TestResolvePassesRejectionsThrough(t *testing.T) {
	cases := []struct {
		text string
		kind RejectionKind
	}{
		{"", RejectEmpty},
		{`grep -i x && wc`, RejectOperator},
		{`env grep x`, RejectWrapper},
		{`VAR=1 grep x`, RejectAssignment},
		{`grep $HOME x`, RejectExpansion},
	}
	for _, tc := range cases {
		res, r := Resolve(domain.Line{Text: tc.text, Cursor: 0}, SingleDoc(grepDoc()))
		if r.Kind != tc.kind {
			t.Errorf("Resolve(%q) rejection = %v, want %v", tc.text, r.Kind, tc.kind)
		}
		if res.Command != "" || len(res.Roles) != 0 {
			t.Errorf("Resolve(%q) returned a partial result with a rejection", tc.text)
		}
	}
}

func TestResolvedLineTokensCarrySpans(t *testing.T) {
	res := mustResolve(t, at(`grep -i 'туды' x`), grepDoc())
	tok := res.Line.Tokens[2]
	if tok.Text != "туды" || !tok.Quoted {
		t.Fatalf("token = %+v, want the quoted literal", tok)
	}
	if res.Line.Text[tok.Span.Start:tok.Span.End] != `'туды'` {
		t.Fatalf("span covers %q, want the original quoted bytes", res.Line.Text[tok.Span.Start:tok.Span.End])
	}
}

func TestBoundaryLineMovesTheCursorToTheBoundary(t *testing.T) {
	res := mustResolve(t, at(`grep -i "TO|DO" ./src`), grepDoc())
	line := res.BoundaryLine()
	if line.Text != res.Line.Text || line.Cursor != res.Boundary || len(line.Tokens) != len(res.Line.Tokens) {
		t.Fatalf("BoundaryLine = %+v, want the resolved line with its cursor at %d", line, res.Boundary)
	}
	for _, boundary := range []int{-3, len(res.Line.Text) + 4} {
		res.Boundary = boundary
		if got := res.BoundaryLine().Cursor; got < 0 || got > len(res.Line.Text) {
			t.Errorf("boundary %d: cursor %d lies outside the line", boundary, got)
		}
	}
}
