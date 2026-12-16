package catalog

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"hmm/internal/domain"
)

func userDir(t *testing.T) string {
	t.Helper()
	isolate(t)
	return filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "hmm", "enhancements")
}

func TestEnhanceUserOverrideOverEmbeddedGrep(t *testing.T) {
	dir := userDir(t)
	bundledOnly, diags := Enhance(grepGNU(), dir)
	if len(diags) != 0 {
		t.Fatalf("diagnostics with no user file: %v", diags)
	}
	if !slices.Contains(mustOption(t, bundledOnly, "-v").Enhancement.Keywords, "without") {
		t.Fatal("bundled grep -v lacks the keyword without")
	}

	writeUserFile(t, dir, "grep.yaml", `command: grep
enhancements:
  - flag: '-v'
    keywords: [omit, skip, without]
    example: 'grep -v "TRACE" app.log'
    common: false
`)
	out, diags := Enhance(grepGNU(), dir)
	if len(diags) != 0 {
		t.Fatalf("diagnostics: %v", diags)
	}
	v := mustOption(t, out, "-v").Enhancement
	if !slices.Contains(v.Keywords, "omit") || v.Common || v.Example != `grep -v "TRACE" app.log` {
		t.Fatalf("-v = %+v, want the user override", v)
	}
	if got, want := mustOption(t, out, "-i").Enhancement, mustOption(t, bundledOnly, "-i").Enhancement; !reflect.DeepEqual(got, want) {
		t.Fatalf("-i changed: %+v, want %+v", got, want)
	}

	// Removing the file restores bundled behavior on the next merge of
	// the same (cached) document.
	if err := os.Remove(filepath.Join(dir, "grep.yaml")); err != nil {
		t.Fatal(err)
	}
	restored, diags := Enhance(grepGNU(), dir)
	if len(diags) != 0 || !reflect.DeepEqual(restored, bundledOnly) {
		t.Fatalf("bundled behavior did not return: %v", diags)
	}
}

func TestEnhanceCommandWithoutBundledEntry(t *testing.T) {
	dir := userDir(t)
	doc := document("reporter", []string{"--compact"}, []string{"--verbose"})
	unenhanced, diags := Enhance(doc, dir)
	if len(diags) != 0 || !reflect.DeepEqual(unenhanced, doc) {
		t.Fatalf("an uncurated command was changed: %v", diags)
	}
	writeUserFile(t, dir, "reporter.yaml", `command: reporter
examples: ['reporter --compact report.txt']
enhancements:
  - flag: '--compact'
    common: true
    keywords: [blank, squeeze]
`)
	out, diags := Enhance(doc, dir)
	if len(diags) != 0 {
		t.Fatalf("diagnostics: %v", diags)
	}
	c := mustOption(t, out, "--compact").Enhancement
	if !c.Common || !slices.Equal(c.Keywords, []string{"blank", "squeeze"}) {
		t.Fatalf("--compact = %+v", c)
	}
	if !slices.Equal(out.Examples, []string{"reporter --compact report.txt"}) {
		t.Fatalf("examples = %q", out.Examples)
	}
}

func TestEnhanceWithoutAnyYAML(t *testing.T) {
	isolate(t)
	doc := grepGNU()
	out, diags := enhance(doc, bundledFS(nil), "")
	if len(diags) != 0 || !reflect.DeepEqual(out, doc) {
		t.Fatalf("no YAML must leave the document unenhanced: %v", diags)
	}
	missing, diags := enhance(doc, bundledFS(nil), filepath.Join(t.TempDir(), "absent"))
	if len(diags) != 0 || !reflect.DeepEqual(missing, doc) {
		t.Fatalf("a missing user directory must be silent: %v", diags)
	}
}

func TestEnhanceIsolatesInvalidUserFile(t *testing.T) {
	dir := userDir(t)
	bundled := bundledFS(map[string]string{"grep.yaml": bundledGrep})
	writeUserFile(t, dir, "grep.yaml", "command: grep\nenhancements:\n  - flag: '-v'\n    keywords: [omit\n    example: '"+secret+"'\n")
	writeUserFile(t, dir, "find.yaml", "not: [valid")
	out, diags := enhance(grepGNU(), bundled, dir)
	if len(diags) != 1 {
		t.Fatalf("diagnostics = %v, want exactly one (the other command's file is never read)", diags)
	}
	d := diags[0]
	path := filepath.Join(dir, "grep.yaml")
	if d.Origin != OriginUser || d.Path != path || d.Line == 0 || d.Fallback != FallbackBundled {
		t.Fatalf("diagnostic = %+v", d)
	}
	msg := d.String()
	if !strings.HasPrefix(msg, path+":") || !strings.HasSuffix(msg, "; using bundled enhancements") || strings.Contains(msg, secret) {
		t.Fatalf("diagnostic text = %q", msg)
	}
	if got := mustOption(t, out, "-v").Enhancement.Keywords; !slices.Equal(got, []string{"without", "invert", "not matching"}) {
		t.Fatalf("keywords = %v, want bundled metadata", got)
	}
}

func TestEnhanceRejectsBasenameMismatch(t *testing.T) {
	dir := userDir(t)
	writeUserFile(t, dir, "grep.yaml", "command: find\nenhancements:\n  - flag: '-v'\n    keywords: [mismatched]\n")
	out, diags := enhance(grepGNU(), bundledFS(nil), dir)
	if len(diags) != 1 || diags[0].Field != "command" || diags[0].Line != 1 || diags[0].Fallback != FallbackNone {
		t.Fatalf("diagnostics = %+v", diags)
	}
	if len(mustOption(t, out, "-v").Enhancement.Keywords) != 0 {
		t.Fatal("a mismatched file was applied")
	}
}

func TestEnhanceUnreadableUserFile(t *testing.T) {
	dir := userDir(t)
	if err := os.MkdirAll(filepath.Join(dir, "grep.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, diags := enhance(grepGNU(), bundledFS(map[string]string{"grep.yaml": bundledGrep}), dir)
	if len(diags) != 1 || !strings.HasPrefix(diags[0].Reason, "cannot read file") || diags[0].Fallback != FallbackBundled {
		t.Fatalf("diagnostics = %+v", diags)
	}
}

func TestEnhanceInvalidBundledFileKeepsUserFile(t *testing.T) {
	dir := userDir(t)
	writeUserFile(t, dir, "grep.yaml", "command: grep\nenhancements:\n  - flag: '-v'\n    keywords: [omit]\n")
	bundled := bundledFS(map[string]string{"grep.yaml": "command: grep\nenhancements:\n  - flag: '-v'\n    bogus: 1\n"})
	out, diags := enhance(grepGNU(), bundled, dir)
	if len(diags) != 1 {
		t.Fatalf("diagnostics = %v", diags)
	}
	if d := diags[0]; d.Origin != OriginBundled || d.Path != "internal/catalog/data/grep.yaml" || d.Line != 4 || d.Fallback != FallbackUser {
		t.Fatalf("diagnostic = %+v", d)
	}
	if got := mustOption(t, out, "-v").Enhancement.Keywords; !slices.Equal(got, []string{"omit"}) {
		t.Fatalf("keywords = %v, want the user's", got)
	}
}

func TestEnhanceIgnoresUnusableCommandNames(t *testing.T) {
	isolate(t)
	for _, name := range []string{"", "../grep", `a\b`} {
		doc := domain.Document{Command: name, Options: []domain.Option{option("-v")}}
		out, diags := enhance(doc, bundledFS(map[string]string{"grep.yaml": bundledGrep}), t.TempDir())
		if len(diags) != 0 || !reflect.DeepEqual(out, doc) {
			t.Errorf("%q: got %+v, %v", name, out, diags)
		}
	}
}

func TestDiagnosticString(t *testing.T) {
	cases := []struct {
		d    Diagnostic
		want string
	}{
		{Diagnostic{Path: "/c/grep.yaml", Line: 4, Field: "enhancements[0].common", Reason: "must be true or false", Fallback: FallbackBundled},
			"/c/grep.yaml:4: enhancements[0].common: must be true or false; using bundled enhancements"},
		{Diagnostic{Path: "/c/grep.yaml", Reason: "cannot read file: permission denied", Fallback: FallbackNone},
			"/c/grep.yaml: cannot read file: permission denied; using documented options without enhancements"},
		{Diagnostic{Path: "internal/catalog/data/grep.yaml", Line: 2, Reason: "invalid YAML syntax", Fallback: FallbackUser},
			"internal/catalog/data/grep.yaml:2: invalid YAML syntax; skipping bundled enhancements; user enhancements still apply"},
	}
	for _, tc := range cases {
		if got := tc.d.String(); got != tc.want {
			t.Errorf("got  %q\nwant %q", got, tc.want)
		}
	}
}
