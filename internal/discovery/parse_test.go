package discovery

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"hmm/internal/domain"
)

// want describes one expected spelling.
type want struct {
	text     string
	arity    domain.Arity
	join     domain.Join
	readOnly domain.ReadOnlyReason
}

const (
	selectable  = domain.NotReadOnly
	conflict    = domain.ReadOnlyConflict
	placeholder = domain.ReadOnlyPlaceholder
	multiWord   = domain.ReadOnlyMultiWord
)

func parseFixture(t *testing.T, name string) (string, parsed) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	text := sanitize(raw)
	return text, parse(text)
}

func findOption(t *testing.T, opts []domain.Option, scope, first string) domain.Option {
	t.Helper()
	for _, o := range opts {
		if o.ID == (domain.OptionID{Scope: scope, Spelling: first}) {
			return o
		}
	}
	t.Fatalf("option %q in scope %q not found among %v", first, scope, ids(opts))
	return domain.Option{}
}

func ids(opts []domain.Option) []string {
	var out []string
	for _, o := range opts {
		id := o.ID.Spelling
		if o.ID.Scope != "" {
			id = o.ID.Scope + ":" + id
		}
		out = append(out, id)
	}
	return out
}

func checkSpellings(t *testing.T, o domain.Option, wants ...want) {
	t.Helper()
	if len(o.Spellings) != len(wants) {
		t.Fatalf("%s spellings = %+v, want %d", o.ID.Spelling, o.Spellings, len(wants))
	}
	for k, w := range wants {
		s := o.Spellings[k]
		if got := (want{s.Text, s.Arity, s.Join, s.ReadOnly}); got != w {
			t.Errorf("%s spelling %d = %+v, want %+v", o.ID.Spelling, k, got, w)
		}
	}
}

func checkNoOption(t *testing.T, opts []domain.Option, spelling string) {
	t.Helper()
	for _, o := range opts {
		if _, ok := o.FindSpelling(spelling); ok {
			t.Errorf("unexpected option declaring %q: %+v", spelling, o)
		}
	}
}

const (
	none   = domain.ArityNone
	req    = domain.ArityRequired
	opt    = domain.ArityOptional
	unk    = domain.ArityUnknown
	nojoin = domain.JoinNone
	sep    = domain.JoinSeparate
	att    = domain.JoinAttached
	eq     = domain.JoinEquals
)

func TestParseReporterFixture(t *testing.T) {
	text, p := parseFixture(t, "reporter.txt")
	compact := findOption(t, p.options, "", "--compact")
	checkSpellings(t, compact, want{"--compact", none, nojoin, selectable})
	if compact.Description != "Omit blank lines" {
		t.Errorf("description = %q, want %q", compact.Description, "Omit blank lines")
	}
	if got := text[compact.Excerpt.Start:compact.Excerpt.End]; got != "--compact    Omit blank lines" {
		t.Errorf("excerpt = %q", got)
	}
	output := findOption(t, p.options, "", "--output")
	checkSpellings(t, output, want{"--output", req, eq, selectable})
	if output.Description != "Write the report to FILE instead of standard output." {
		t.Errorf("--output description = %q (page footer must not join it)", output.Description)
	}
	if len(p.options) != 2 {
		t.Errorf("options = %v; prose mentioning --compact is not a declaration", ids(p.options))
	}
	if p.purpose != "summarize log files into a short report" {
		t.Errorf("purpose = %q", p.purpose)
	}
	if p.synopsis != "reporter [--compact] [--output=FILE] [FILE]..." {
		t.Errorf("synopsis = %q", p.synopsis)
	}
}

func TestParseSpecForms(t *testing.T) {
	text, p := parseFixture(t, "forms.txt")
	cases := []struct {
		first string
		desc  string
		wants []want
	}{
		{"-i", "Ignore case", []want{{"-i", none, nojoin, selectable}, {"--ignore-case", none, nojoin, selectable}}},
		{"-e", "Use PATTERN", []want{{"-e", req, sep, selectable}}},
		{"--output", "Write to FILE", []want{{"--output", req, eq, selectable}}},
		{"-I", "Add a directory", []want{{"-I", req, att, selectable}}},
		{"--color", "Control color", []want{{"--color", opt, eq, selectable}}},
		{"-mtime", "Test modification time", []want{{"-mtime", req, sep, selectable}}},
	}
	if len(p.options) != len(cases) {
		t.Fatalf("options = %v, want %d", ids(p.options), len(cases))
	}
	for k, tc := range cases {
		o := p.options[k]
		if o.ID.Spelling != tc.first {
			t.Errorf("option %d = %s, want %s (source order)", k, o.ID.Spelling, tc.first)
			continue
		}
		checkSpellings(t, o, tc.wants...)
		if o.Description != tc.desc {
			t.Errorf("%s description = %q, want %q", tc.first, o.Description, tc.desc)
		}
		if !strings.HasPrefix(text[o.Excerpt.Start:o.Excerpt.End], tc.first) {
			t.Errorf("%s excerpt = %q", tc.first, text[o.Excerpt.Start:o.Excerpt.End])
		}
	}
}

func TestParseGNUManual(t *testing.T) {
	_, p := parseFixture(t, "gnu-grep.txt")
	if p.purpose != "print lines that match patterns" {
		t.Errorf("purpose = %q", p.purpose)
	}
	if !strings.HasPrefix(p.synopsis, "grep [OPTION...] PATTERNS [FILE...]\n") || strings.Count(p.synopsis, "\n") != 2 {
		t.Errorf("synopsis = %q", p.synopsis)
	}
	checkSpellings(t, findOption(t, p.options, "", "--help"), want{"--help", none, nojoin, selectable})
	checkSpellings(t, findOption(t, p.options, "", "-V"), want{"-V", none, nojoin, selectable}, want{"--version", none, nojoin, selectable})
	checkSpellings(t, findOption(t, p.options, "", "-e"), want{"-e", req, sep, selectable}, want{"--regexp", req, eq, selectable})
	checkSpellings(t, findOption(t, p.options, "", "--color"), want{"--color", opt, eq, selectable}, want{"--colour", opt, eq, selectable})
	checkSpellings(t, findOption(t, p.options, "", "-C"),
		want{"-C", req, sep, selectable}, want{"-NUM", unk, nojoin, placeholder}, want{"--context", req, eq, selectable})
	checkSpellings(t, findOption(t, p.options, "", "-I"), want{"-I", none, nojoin, selectable})

	ic := findOption(t, p.options, "", "-i")
	if ic.Description != "Ignore case distinctions in patterns and input data, so that characters that differ only in case match each other." {
		t.Errorf("-i description not joined: %q", ic.Description)
	}
	if got := findOption(t, p.options, "", "--help").Description; got != "Output a usage message and exit." {
		t.Errorf("--help description = %q", got)
	}
	// Mentions in prose, SYNOPSIS, ENVIRONMENT and EXAMPLES are not
	// declarations, and nothing is declared twice.
	checkNoOption(t, p.options, "-f (--file)")
	checkNoOption(t, p.options, "--binary-files")
	if len(p.options) != 13 {
		t.Errorf("options = %v, want 13", ids(p.options))
	}
}

func TestParseBSDManual(t *testing.T) {
	_, p := parseFixture(t, "bsd-grep.txt")
	if p.purpose != "file pattern searcher" {
		t.Errorf("purpose = %q", p.purpose)
	}
	if strings.Contains(p.synopsis, "\n") || !strings.Contains(p.synopsis, "[--null] [pattern] [file ...]") {
		t.Errorf("wrapped synopsis not joined: %q", p.synopsis)
	}
	checkSpellings(t, findOption(t, p.options, "", "-A"), want{"-A", req, sep, selectable}, want{"--after-context", req, eq, selectable})
	checkSpellings(t, findOption(t, p.options, "", "-C"), want{"-C", opt, att, selectable}, want{"--context", opt, eq, selectable})
	checkSpellings(t, findOption(t, p.options, "", "--colour"), want{"--colour", opt, eq, selectable}, want{"--color", opt, eq, selectable})
	checkSpellings(t, findOption(t, p.options, "", "-y"), want{"-y", none, nojoin, selectable})
	if got := findOption(t, p.options, "", "-y").Description; got != "Equivalent to -i. Obsoleted." {
		t.Errorf("-y description = %q", got)
	}
	got := ids(p.options)
	wantIDs := []string{"-A", "-a", "-C", "--colour", "-e", "-i", "-v", "-y"}
	if strings.Join(got, " ") != strings.Join(wantIDs, " ") {
		t.Errorf("options = %v, want %v", got, wantIDs)
	}
}

func TestParseSingleDashPredicates(t *testing.T) {
	_, p := parseFixture(t, "gnu-find.txt")
	checkSpellings(t, findOption(t, p.options, "", "-mtime"), want{"-mtime", req, sep, selectable})
	checkSpellings(t, findOption(t, p.options, "", "-name"), want{"-name", req, sep, selectable})
	checkSpellings(t, findOption(t, p.options, "", "-perm"), want{"-perm", req, sep, selectable})
	checkSpellings(t, findOption(t, p.options, "", "-delete"), want{"-delete", none, nojoin, selectable})
	checkSpellings(t, findOption(t, p.options, "", "-exec"), want{"-exec", unk, nojoin, multiWord})
	pr := findOption(t, p.options, "", "-print")
	checkSpellings(t, pr, want{"-print", none, nojoin, selectable})
	if pr.Description != "True; print the full file name on the standard output, followed by a newline." {
		t.Errorf("-print description = %q", pr.Description)
	}
	// Synopsis brackets and prose mentions such as -newerXY are not options.
	checkNoOption(t, p.options, "-newerXY")
	checkNoOption(t, p.options, "-H")
	if len(p.options) != 6 {
		t.Errorf("options = %v, want 6", ids(p.options))
	}
}

func TestParseSubcommandScopes(t *testing.T) {
	_, p := parseFixture(t, "subcommands.txt")
	if p.purpose != "Manage example projects." || p.synopsis != "tool [OPTIONS] COMMAND" {
		t.Errorf("purpose %q synopsis %q", p.purpose, p.synopsis)
	}
	checkSpellings(t, findOption(t, p.options, "", "-v"), want{"-v", none, nojoin, selectable}, want{"--verbose", none, nojoin, selectable})
	checkSpellings(t, findOption(t, p.options, "", "-C"), want{"-C", req, sep, selectable})
	// The build subcommand's -v is a different option from the root -v.
	bv := findOption(t, p.options, "build", "-v")
	if bv.Description != "Show compiler invocations" {
		t.Errorf("build -v description = %q", bv.Description)
	}
	// A required argument written once after the group applies to the
	// bare alias too.
	checkSpellings(t, findOption(t, p.options, "build", "-o"), want{"-o", req, sep, selectable}, want{"--out", req, eq, selectable})
	// The commands section lists the subcommands, in order. A section
	// heading naming a scope, like Options for deploy, lists none.
	listed := []domain.Subcommand{
		{Name: "build", Description: "Build the project"},
		{Name: "clean", Description: "Remove build output"},
	}
	if !slices.Equal(p.subcommands, listed) {
		t.Errorf("subcommands = %v, want %v", p.subcommands, listed)
	}
	checkSpellings(t, findOption(t, p.options, "clean", "--all"), want{"--all", none, nojoin, selectable})
	checkSpellings(t, findOption(t, p.options, "deploy", "--target"), want{"--target", req, eq, selectable})
	if len(p.options) != 6 {
		t.Errorf("options = %v, want 6", ids(p.options))
	}
}

func TestParseMalformedFallsBackToText(t *testing.T) {
	text, p := parseFixture(t, "malformed.txt")
	if len(p.options) != 0 {
		t.Fatalf("options = %v, want none from prose", ids(p.options))
	}
	if !strings.Contains(text, "stray colour and a control byte \ufffd invalid byte.") {
		t.Errorf("sanitized text = %q", text)
	}
	if strings.ContainsAny(text, "\x1b\x01") {
		t.Errorf("controls survived: %q", text)
	}
}

func TestParseGNUShortArgumentConvention(t *testing.T) {
	body := "  -e, --regexp=PATTERN    use PATTERN\n  -c, --color[=WHEN]       colorize\n"
	// Without the sentence, a trailing required argument still applies to
	// the whole group, but an optional one leaves the short alias unknown.
	without := parse(body)
	checkSpellings(t, findOption(t, without.options, "", "-e"), want{"-e", req, sep, selectable}, want{"--regexp", req, eq, selectable})
	checkSpellings(t, findOption(t, without.options, "", "-c"), want{"-c", unk, nojoin, selectable}, want{"--color", opt, eq, selectable})

	with := parse("Mandatory arguments to long options are mandatory for short options too.\n" + body)
	checkSpellings(t, findOption(t, with.options, "", "-e"), want{"-e", req, sep, selectable}, want{"--regexp", req, eq, selectable})
	checkSpellings(t, findOption(t, with.options, "", "-c"), want{"-c", opt, att, selectable}, want{"--color", opt, eq, selectable})
}

// curl writes the argument once, after the last spelling of each group.
// Every spelling in the group takes it.
func TestParseTrailingArgumentAppliesToTheGroup(t *testing.T) {
	p := parse("OPTIONS\n       -o, --output <file>\n              Write output to <file> instead of stdout.\n\n" +
		"       -H, --header <header/@file>\n              Extra header to include.\n\n" +
		"       -O, --remote-name\n              Write output to a local file named like the remote file.\n")
	checkSpellings(t, findOption(t, p.options, "", "-o"), want{"-o", req, sep, selectable}, want{"--output", req, sep, selectable})
	checkSpellings(t, findOption(t, p.options, "", "-H"), want{"-H", req, sep, selectable}, want{"--header", req, sep, selectable})
	checkSpellings(t, findOption(t, p.options, "", "-O"), want{"-O", none, nojoin, selectable}, want{"--remote-name", none, nojoin, selectable})
}

func TestParseDocumentedChoices(t *testing.T) {
	p := parse("OPTIONS\n" +
		"       --empty={drop,keep,ask}\n              How to handle commits that become empty.\n\n" +
		"       --long-section-names {enable,disable,keep}\n              Control long section names.\n\n" +
		"       -s, --strategy={ort,recursive}\n              Use the given merge strategy.\n\n" +
		"       --mode={fast}\n              Pick a mode.\n\n" +
		"       --level={low,,high}\n              Pick a level.\n\n" +
		"       --color[={always,never}]\n              Control color.\n")
	cases := []struct {
		first   string
		spell   int
		choices []string
	}{
		{"--empty", 0, []string{"drop", "keep", "ask"}},
		{"--long-section-names", 0, []string{"enable", "disable", "keep"}},
		{"-s", 0, []string{"ort", "recursive"}},
		{"-s", 1, []string{"ort", "recursive"}},
		{"--mode", 0, nil},
		{"--level", 0, nil},
		{"--color", 0, nil},
	}
	for _, tc := range cases {
		o := findOption(t, p.options, "", tc.first)
		if got := o.Spellings[tc.spell].Choices; !slices.Equal(got, tc.choices) {
			t.Errorf("%s spelling %d choices = %v, want %v", tc.first, tc.spell, got, tc.choices)
		}
	}
}

func TestParseConflictsAreReadOnly(t *testing.T) {
	p := parse("  -c        count matches\n  -x NUM    stop after NUM\n\nLEGACY\n  -c NUM    count NUM lines\n  -y, -x    other meaning\n")
	c := findOption(t, p.options, "", "-c")
	checkSpellings(t, c, want{"-c", none, nojoin, conflict})
	x := findOption(t, p.options, "", "-x")
	checkSpellings(t, x, want{"-x", req, sep, conflict})
	y := findOption(t, p.options, "", "-y")
	checkSpellings(t, y, want{"-y", none, nojoin, selectable}, want{"-x", none, nojoin, conflict})
	if len(p.options) != 3 {
		t.Errorf("options = %v, want 3", ids(p.options))
	}
}

func TestParseRepeatedDeclarationAddsNothing(t *testing.T) {
	p := parse("  -q, --quiet    be quiet\n\nSEE MORE\n  -q, --silent   same thing\n")
	q := findOption(t, p.options, "", "-q")
	checkSpellings(t, q, want{"-q", none, nojoin, selectable}, want{"--quiet", none, nojoin, selectable})
	if len(p.options) != 1 {
		t.Errorf("options = %v, want 1", ids(p.options))
	}
}

func TestParseStackedAliases(t *testing.T) {
	text := "OPTIONS\n       -x\n       --extra\n              Turn on the extra mode,\n              which wraps.\n\n       -y     Plain.\n"
	p := parse(text)
	x := findOption(t, p.options, "", "-x")
	checkSpellings(t, x, want{"-x", none, nojoin, selectable}, want{"--extra", none, nojoin, selectable})
	if x.Description != "Turn on the extra mode, which wraps." {
		t.Errorf("description = %q", x.Description)
	}
	if got := text[x.Excerpt.Start:x.Excerpt.End]; !strings.HasPrefix(got, "-x\n") || !strings.HasSuffix(got, "which wraps.") {
		t.Errorf("excerpt = %q", got)
	}
}

func TestParseDescriptionParagraphs(t *testing.T) {
	p := parse("  --mode=M\n        First para line one\n        line two.\n\n        Second para.\n  --next  n\n")
	m := findOption(t, p.options, "", "--mode")
	if m.Description != "First para line one line two.\nSecond para." {
		t.Errorf("description = %q", m.Description)
	}
}

func TestParseIgnoresProseFlags(t *testing.T) {
	cases := []string{
		"       -v is like grep and inverts the match.\n",
		"       -q to silence it.  Nothing else.\n",
		"   The flag below\n   -r recurses when needed\n",
		"   Numeric arguments\n\n   +n     for greater than n,\n\n   -n     for less than n,\n",
		"   Numeric arguments\n\n   +n     greater than n\n\n   -n     less than n\n          but not equal to n\n",
		"   -v inverts the sense\n   of matching when given.\n",
		"   -r means walk the tree recursively\n",
	}
	for _, c := range cases {
		if p := parse(c); len(p.options) != 0 {
			t.Errorf("parse(%q) = %v, want no options", c, ids(p.options))
		}
	}
}

func TestParseReferenceSectionsAreNotDeclarations(t *testing.T) {
	p := parse("OPTIONS\n       -a     All.\n\nHISTORY\n       Feature   Added in\n       -b        4.3\n\nSTANDARDS\n       -a  Supported.\n")
	if got := ids(p.options); strings.Join(got, " ") != "-a" {
		t.Errorf("options = %v, want only -a", got)
	}
	checkSpellings(t, findOption(t, p.options, "", "-a"), want{"-a", none, nojoin, selectable})
}

func TestParseIntroductionAboveList(t *testing.T) {
	p := parse("  Options:\n  -h, --help     show help\n  -v             be verbose\n")
	if got := strings.Join(ids(p.options), " "); got != "-h -v" {
		t.Fatalf("options = %v, want -h -v", got)
	}
}

func TestParsePlaceholderSpellingIsReadOnly(t *testing.T) {
	p := parse("  -NUM      same as --context=NUM\n")
	checkSpellings(t, findOption(t, p.options, "", "-NUM"), want{"-NUM", none, nojoin, placeholder})
}

func TestSanitizedOverstrikeStillParses(t *testing.T) {
	raw := "OPTIONS\n       \x1b[1m-\b--\b-c\bco\bom\bmp\bpa\bac\bct\bt\x1b[0m    Omit blank lines\n"
	p := parse(sanitize([]byte(raw)))
	if len(p.options) != 1 || p.options[0].ID.Spelling != "--compact" {
		t.Fatalf("options = %+v, want --compact", p.options)
	}
	if p.options[0].Description != "Omit blank lines" {
		t.Fatalf("description = %q", p.options[0].Description)
	}
}

func TestParseFixturesInvariants(t *testing.T) {
	for _, name := range []string{"reporter.txt", "gnu-grep.txt", "bsd-grep.txt", "forms.txt", "gnu-find.txt", "subcommands.txt", "malformed.txt"} {
		t.Run(name, func(t *testing.T) {
			text, p := parseFixture(t, name)
			seen := map[domain.OptionID]bool{}
			for _, o := range p.options {
				if seen[o.ID] {
					t.Errorf("duplicate identity %+v", o.ID)
				}
				seen[o.ID] = true
				if len(o.Spellings) == 0 || o.ID.Spelling != o.Spellings[0].Text {
					t.Errorf("identity %+v does not match first spelling of %+v", o.ID, o.Spellings)
				}
				if o.Excerpt.Start < 0 || o.Excerpt.Start > o.Excerpt.End || o.Excerpt.End > len(text) {
					t.Fatalf("excerpt %+v outside text of %d bytes", o.Excerpt, len(text))
				}
				if !strings.HasPrefix(text[o.Excerpt.Start:o.Excerpt.End], o.ID.Spelling) {
					t.Errorf("excerpt for %s starts %q", o.ID.Spelling, text[o.Excerpt.Start:o.Excerpt.End])
				}
				for _, s := range o.Spellings {
					if !s.Consistent() {
						t.Errorf("%s has arity %d with join %d", s.Text, s.Arity, s.Join)
					}
				}
			}
		})
	}
}

func TestCacheRoundTripsSubcommands(t *testing.T) {
	doc := domain.Document{
		Command:     "git",
		Source:      domain.SourceManual,
		Label:       "git(1)",
		Text:        "GIT(1)\n\nCOMMANDS\n       log Show commits\n",
		Subcommands: []domain.Subcommand{{Name: "log", Description: "Show commit logs"}},
	}
	back, err := encodeDocument(doc).decode("git", domain.SourceManual)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	wantList := []domain.Subcommand{{Name: "log", Description: "Show commit logs"}}
	if !slices.Equal(back.Subcommands, wantList) {
		t.Fatalf("subcommands = %v, want %v", back.Subcommands, wantList)
	}
}

func TestCacheRoundTripsChoices(t *testing.T) {
	doc := domain.Document{
		Command: "git",
		Source:  domain.SourceManual,
		Label:   "git-rebase(1)",
		Text:    "--empty={drop,keep,ask}\n",
		Options: []domain.Option{{
			ID:        domain.OptionID{Spelling: "--empty"},
			Spellings: []domain.Spelling{{Text: "--empty", Arity: domain.ArityRequired, Join: domain.JoinEquals, Choices: []string{"drop", "keep", "ask"}}},
			Excerpt:   domain.Span{Start: 0, End: 23},
		}},
	}
	back, err := encodeDocument(doc).decode("git", domain.SourceManual)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got := back.Options[0].Spellings[0].Choices; !slices.Equal(got, []string{"drop", "keep", "ask"}) {
		t.Fatalf("choices = %v, want [drop keep ask]", got)
	}
}
