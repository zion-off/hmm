package catalog

import (
	"reflect"
	"slices"
	"testing"

	"hmm/internal/domain"
)

func mustDecode(t *testing.T, origin Origin, command, body string) layer {
	t.Helper()
	l, ferr := decode([]byte(body), command)
	if ferr != nil {
		t.Fatalf("decode: %+v", ferr)
	}
	l.origin, l.path = origin, "test.yaml"
	return l
}

const bundledGrep = `command: grep
enhancements:
  - flag: '-v'
    common: true
    keywords: [without, invert, 'not matching']
    example: 'grep -v "DEBUG" app.log'
    warning: 'Bundled warning.'
    conflicts: ['-c']
  - flag: '-i'
    common: true
    keywords: [ignore case]
    example: 'grep -i "error" app.log'
    presets: [{value: a, label: b}]
`

// userGrep is the configuration spec's override of grep -v, extended with
// a repeated and a new warning and an extra conflict.
const userGrep = `command: grep
enhancements:
  - flag: '-v'
    keywords: [omit, skip, without]
    example: 'grep -v "TRACE" app.log'
    common: false
    warning: 'User warning.'
    conflicts: ['-l']
  - flag: '-x'
    keywords: [undocumented]
`

func TestExampleAppearsWhenFlagDocumented(t *testing.T) {
	out, diags := merge(grepGNU(), []layer{mustDecode(t, OriginBundled, "grep", bundledGrep)})
	if len(diags) != 0 {
		t.Fatalf("diagnostics: %v", diags)
	}
	v := mustOption(t, out, "-v")
	if v.Enhancement.Example != `grep -v "DEBUG" app.log` || !v.Enhancement.Common {
		t.Fatalf("-v enhancement = %+v", v.Enhancement)
	}
}

func TestRemovedFlagShowsNeitherFlagNorExample(t *testing.T) {
	doc := grepGNU()
	doc.Options = slices.DeleteFunc(doc.Options, func(o domain.Option) bool { return o.ID.Spelling == "-v" })
	out, diags := merge(doc, []layer{mustDecode(t, OriginBundled, "grep", bundledGrep)})
	if len(diags) != 0 {
		t.Fatalf("diagnostics: %v", diags)
	}
	if len(out.Options) != len(doc.Options) {
		t.Fatalf("merge changed the option count: %d, want %d", len(out.Options), len(doc.Options))
	}
	if _, ok := findOption(out, "-v"); ok {
		t.Fatal("-v appeared although the manual does not document it")
	}
	for _, o := range out.Options {
		if o.Enhancement.Example == `grep -v "DEBUG" app.log` {
			t.Fatalf("the -v example was attached to %s", o.ID.Spelling)
		}
	}
	// -v's conflict with -c must not surface either.
	if c := mustOption(t, out, "-c"); len(c.Enhancement.Conflicts) != 0 {
		t.Fatalf("-c conflicts = %v", c.Enhancement.Conflicts)
	}
}

func TestNoLayersLeavesDocumentUnenhanced(t *testing.T) {
	doc := grepGNU()
	out, diags := merge(doc, nil)
	if len(diags) != 0 || !reflect.DeepEqual(out, doc) {
		t.Fatalf("merge without layers changed the document: %v", diags)
	}
}

func TestUserOverrideReplacesFieldsAndPreservesSafety(t *testing.T) {
	bundled := mustDecode(t, OriginBundled, "grep", bundledGrep)
	user := mustDecode(t, OriginUser, "grep", userGrep)
	onlyBundled, _ := merge(grepGNU(), []layer{bundled})
	out, diags := merge(grepGNU(), []layer{bundled, user})
	if len(diags) != 0 {
		t.Fatalf("diagnostics: %v", diags)
	}
	v := mustOption(t, out, "-v").Enhancement
	if !slices.Equal(v.Keywords, []string{"omit", "skip", "without"}) {
		t.Errorf("keywords = %v, want the user's list", v.Keywords)
	}
	if v.Common {
		t.Error("common = true, want the user's false")
	}
	if v.Example != `grep -v "TRACE" app.log` {
		t.Errorf("example = %q", v.Example)
	}
	if !slices.Equal(v.Warnings, []string{"Bundled warning.", "User warning."}) {
		t.Errorf("warnings = %v, want bundled then user", v.Warnings)
	}
	if !slices.Equal(v.Conflicts, []string{"-c", "-l"}) {
		t.Errorf("conflicts = %v, want the union in document order", v.Conflicts)
	}
	// Conflicts apply in both directions.
	for _, other := range []string{"-c", "-l"} {
		if got := mustOption(t, out, other).Enhancement.Conflicts; !slices.Equal(got, []string{"-v"}) {
			t.Errorf("%s conflicts = %v, want [-v]", other, got)
		}
	}
	// -i has no user entry and keeps its bundled enhancement exactly.
	if got, want := mustOption(t, out, "-i").Enhancement, mustOption(t, onlyBundled, "-i").Enhancement; !reflect.DeepEqual(got, want) {
		t.Errorf("-i = %+v, want unchanged %+v", got, want)
	}
	// The undocumented -x entry is skipped, never added.
	if _, ok := findOption(out, "-x"); ok {
		t.Error("an unmatched user entry added -x")
	}
}

func TestOmittedFieldsInheritAndEmptyListsClear(t *testing.T) {
	bundled := mustDecode(t, OriginBundled, "grep", bundledGrep)
	user := mustDecode(t, OriginUser, "grep", `command: grep
enhancements:
  - flag: '-i'
    keywords: []
    presets: []
    conflicts: []
  - flag: '-v'
    warning: 'Bundled warning.'
    example: ''
`)
	out, _ := merge(grepGNU(), []layer{bundled, user})
	i := mustOption(t, out, "-i").Enhancement
	if len(i.Keywords) != 0 || len(i.Presets) != 0 {
		t.Errorf("empty lists did not clear: %+v", i)
	}
	if !i.Common || i.Example != `grep -i "error" app.log` {
		t.Errorf("omitted fields did not inherit: %+v", i)
	}
	v := mustOption(t, out, "-v").Enhancement
	if !slices.Equal(v.Warnings, []string{"Bundled warning."}) {
		t.Errorf("a repeated warning was duplicated: %v", v.Warnings)
	}
	if !slices.Equal(v.Conflicts, []string{"-c"}) {
		t.Errorf("conflicts = %v; an empty or omitted user list must not remove bundled conflicts", v.Conflicts)
	}
	if v.Example != "" || !v.Common || len(v.Keywords) != 3 {
		t.Errorf("-v = %+v, want cleared example and inherited fields", v)
	}
}

func TestAliasesResolveToTheirOption(t *testing.T) {
	l := mustDecode(t, OriginBundled, "grep", `command: grep
enhancements:
  - flag: '-r'
    keywords: [recurse]
  - flag: '--ignore-case'
    keywords: [ignore case]
    conflicts: ['--recursive']
`)
	out, diags := merge(grepBSD(), []layer{l})
	if len(diags) != 0 {
		t.Fatalf("diagnostics: %v", diags)
	}
	r := mustOption(t, out, "-R")
	if !slices.Equal(r.Enhancement.Keywords, []string{"recurse"}) {
		t.Errorf("-r entry did not reach BSD's -R/-r option: %+v", r.Enhancement)
	}
	// Conflicts are recorded by each option's identity spelling.
	if got := mustOption(t, out, "-i").Enhancement.Conflicts; !slices.Equal(got, []string{"-R"}) {
		t.Errorf("-i conflicts = %v, want [-R]", got)
	}
	if got := r.Enhancement.Conflicts; !slices.Equal(got, []string{"-i"}) {
		t.Errorf("-R conflicts = %v, want [-i]", got)
	}
}

func TestTwoEntriesForOneOptionDiscardTheLayer(t *testing.T) {
	bundled := mustDecode(t, OriginBundled, "grep", bundledGrep)
	user := mustDecode(t, OriginUser, "grep", `command: grep
enhancements:
  - flag: '-v'
    keywords: [first]
  - flag: '--invert-match'
    keywords: [second]
`)
	out, diags := merge(grepGNU(), []layer{bundled, user})
	if len(diags) != 1 {
		t.Fatalf("diagnostics = %v, want one", diags)
	}
	if d := diags[0]; d.Origin != OriginUser || d.Line != 5 || d.Field != "enhancements[1].flag" {
		t.Errorf("diagnostic = %+v", d)
	}
	if got := mustOption(t, out, "-v").Enhancement.Keywords; !slices.Equal(got, []string{"without", "invert", "not matching"}) {
		t.Errorf("keywords = %v, want bundled metadata after discarding the user file", got)
	}
}

func TestAmbiguousAndScopedSpellingsDoNotMatch(t *testing.T) {
	doc := document("tool", []string{"-a"}, []string{"-b", "-x"}, []string{"-c", "-x"})
	scoped := option("-s")
	scoped.ID.Scope = "remote"
	doc.Options = append(doc.Options, scoped)
	l := mustDecode(t, OriginBundled, "tool", `command: tool
enhancements:
  - flag: '-x'
    keywords: [ambiguous]
  - flag: '-s'
    keywords: [scoped]
  - flag: '-a'
    keywords: [root]
    conflicts: ['-x', '-s']
`)
	out, diags := merge(doc, []layer{l})
	if len(diags) != 0 {
		t.Fatalf("diagnostics: %v", diags)
	}
	for i, o := range out.Options {
		want := domain.Enhancement{}
		if i == 0 {
			want.Keywords = []string{"root"}
		}
		if !reflect.DeepEqual(o.Enhancement, want) {
			t.Errorf("%s enhancement = %+v, want %+v", o.ID.Spelling, o.Enhancement, want)
		}
	}
}

func TestReadOnlySpellingsStayReadOnly(t *testing.T) {
	doc := document("tool")
	doc.Options = []domain.Option{{
		ID: domain.OptionID{Spelling: "-o"},
		Spellings: []domain.Spelling{
			{Text: "-o", Arity: domain.ArityUnknown, ReadOnly: domain.ReadOnlyConflict},
			{Text: "--output", Arity: domain.ArityRequired, Join: domain.JoinEquals, ReadOnly: domain.ReadOnlyConflict},
		},
	}}
	want := slices.Clone(doc.Options[0].Spellings)
	l := mustDecode(t, OriginUser, "tool", `command: tool
enhancements:
  - flag: '--output'
    common: true
    keywords: [write]
    presets: [{value: out.txt, label: Output file}]
`)
	out, _ := merge(doc, []layer{l})
	o := out.Options[0]
	if !reflect.DeepEqual(o.Spellings, want) {
		t.Fatalf("spellings changed: %+v, want %+v", o.Spellings, want)
	}
	if !o.Enhancement.Common || len(o.Enhancement.Presets) != 1 {
		t.Fatalf("enhancement not applied for inspection: %+v", o.Enhancement)
	}
}

func TestTopLevelExamples(t *testing.T) {
	doc := document("chmod", []string{"-R"})
	bundled := mustDecode(t, OriginBundled, "chmod", "command: chmod\nexamples: ['chmod u+x a', 'chmod u-x a']\nenhancements: []\n")
	inherit := mustDecode(t, OriginUser, "chmod", "command: chmod\nenhancements: []\n")
	replace := mustDecode(t, OriginUser, "chmod", "command: chmod\nexamples: ['chmod +x a']\nenhancements: []\n")
	clear := mustDecode(t, OriginUser, "chmod", "command: chmod\nexamples: []\nenhancements: []\n")
	cases := []struct {
		name   string
		layers []layer
		want   []string
	}{
		{"bundled", []layer{bundled}, []string{"chmod u+x a", "chmod u-x a"}},
		{"omitted inherits", []layer{bundled, inherit}, []string{"chmod u+x a", "chmod u-x a"}},
		{"user replaces", []layer{bundled, replace}, []string{"chmod +x a"}},
		{"empty clears", []layer{bundled, clear}, nil},
	}
	for _, tc := range cases {
		out, _ := merge(doc, tc.layers)
		if len(out.Examples) != len(tc.want) || (len(tc.want) > 0 && !slices.Equal(out.Examples, tc.want)) {
			t.Errorf("%s: examples = %q, want %q", tc.name, out.Examples, tc.want)
		}
	}
}

func TestMergeNeverMutatesItsInput(t *testing.T) {
	doc := grepGNU()
	snapshot := grepGNU()
	layers := []layer{mustDecode(t, OriginBundled, "grep", bundledGrep), mustDecode(t, OriginUser, "grep", userGrep)}
	out, _ := merge(doc, layers)
	if !reflect.DeepEqual(doc, snapshot) {
		t.Fatal("merge modified the input document")
	}
	// Editing the result must not reach the layers either.
	mustOption(t, out, "-v").Enhancement.Keywords[0] = "changed"
	again, _ := merge(doc, layers)
	if got := mustOption(t, again, "-v").Enhancement.Keywords[0]; got != "omit" {
		t.Fatalf("result shares storage with the layers: %q", got)
	}
	// Merging an enhanced document again yields the same result.
	twice, _ := merge(again, layers)
	if !reflect.DeepEqual(twice, again) {
		t.Fatal("merge is not idempotent")
	}
}
