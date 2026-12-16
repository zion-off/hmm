package catalog

import (
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"
)

// curatedCommands is the required v0.1 coverage table.
var curatedCommands = []string{
	"grep", "find", "awk", "sed", "curl", "sort", "uniq", "cut",
	"xargs", "tar", "chmod", "du", "df", "head", "tail",
}

func bundledLayer(t *testing.T, command string) layer {
	t.Helper()
	l, found, d := load(bundledFiles, path.Join(bundledDir, command+".yaml"), bundledSourcePath+"/"+command+".yaml", OriginBundled, command)
	if d != nil {
		t.Fatalf("bundled %s: %s", command, d)
	}
	if !found {
		t.Fatalf("no bundled file for %s", command)
	}
	return l
}

func TestBundledFilesAreValid(t *testing.T) {
	names, err := fs.Glob(bundledFiles, bundledDir+"/*")
	if err != nil {
		t.Fatal(err)
	}
	var commands []string
	for _, name := range names {
		base := path.Base(name)
		command, ok := strings.CutSuffix(base, ".yaml")
		if !ok {
			t.Errorf("%s: bundled files must be named <command>.yaml", name)
			continue
		}
		commands = append(commands, command)
		l := bundledLayer(t, command)
		for _, ex := range l.examples.value {
			if !strings.Contains(ex, command) {
				t.Errorf("%s: top-level example %q does not use the command", name, ex)
			}
		}
		for _, e := range l.entries {
			if !e.keywords.set || len(e.keywords.value) == 0 || !e.example.set || !strings.Contains(e.example.value, command) {
				t.Errorf("%s %s: every bundled entry needs keywords and an example using the command", name, e.flag)
			}
		}
	}
	for _, c := range curatedCommands {
		if !slices.Contains(commands, c) {
			t.Errorf("missing bundled file for %s", c)
		}
	}
}

// TestBundledEntriesArePortable checks every bundled entry against GNU-
// and BSD-shaped fixtures: each must match a documented option in both.
func TestBundledEntriesArePortable(t *testing.T) {
	isolate(t)
	fixtures := variantFixtures()
	for _, command := range curatedCommands {
		l := bundledLayer(t, command)
		variants, ok := fixtures[command]
		if !ok {
			t.Fatalf("no fixtures for %s", command)
		}
		for variant, doc := range variants {
			out, diags := Enhance(doc, "")
			if len(diags) != 0 {
				t.Errorf("%s/%s: diagnostics %v", command, variant, diags)
			}
			for _, e := range l.entries {
				o, ok := findOption(out, e.flag)
				if !ok {
					t.Errorf("%s/%s: bundled %s is not documented by this variant", command, variant, e.flag)
					continue
				}
				if o.Enhancement.Example != e.example.value {
					t.Errorf("%s/%s: %s example = %q", command, variant, e.flag, o.Enhancement.Example)
				}
			}
		}
	}
}

// TestCurationTableCoverage checks each task row of the curation spec:
// a keyword and display example on the documented option, or a top-level
// example for operand-only tasks.
func TestCurationTableCoverage(t *testing.T) {
	isolate(t)
	type task struct {
		command, name, flag, keyword, example string
	}
	tasks := []task{
		{"grep", "ignore case", "-i", "ignore case", ""},
		{"grep", "recurse", "-r", "recurse", ""},
		{"grep", "exclude matches", "-v", "exclude", ""},
		{"grep", "exclude matches (spec keyword)", "-v", "without", ""},
		{"grep", "show line numbers", "-n", "line numbers", ""},
		{"find", "filter by name", "-name", "name", ""},
		{"find", "file type", "-type", "file type", ""},
		{"find", "size", "-size", "size", ""},
		{"find", "modification time", "-mtime", "modified", ""},
		{"awk", "choose a field separator", "-F", "field separator", ""},
		{"awk", "print a field", "", "", "awk '{print $2}' file.txt"},
		{"sed", "substitute text", "", "", "sed 's/old/new/' file.txt"},
		{"sed", "print a line range", "-n", "line range", ""},
		{"curl", "follow redirects", "-L", "follow redirects", ""},
		{"curl", "show headers", "-i", "show headers", ""},
		{"curl", "write to a file", "-o", "write to file", ""},
		{"sort", "sort numerically", "-n", "numeric", ""},
		{"sort", "reverse", "-r", "reverse", ""},
		{"sort", "choose a key", "-k", "key", ""},
		{"uniq", "count adjacent repeats", "-c", "adjacent repeats", ""},
		{"uniq", "show repeated lines", "-d", "repeated", ""},
		{"cut", "choose a delimiter", "-d", "delimiter", ""},
		{"cut", "choose fields", "-f", "fields", ""},
		{"xargs", "read null-delimited input", "-0", "null delimited", ""},
		{"xargs", "limit arguments per invocation", "-n", "limit arguments", ""},
		{"tar", "list", "-t", "list", ""},
		{"tar", "create", "-c", "create", ""},
		{"tar", "extract", "-x", "extract", ""},
		{"chmod", "add the owner execute bit", "", "", "chmod u+x script.sh"},
		{"chmod", "remove the owner execute bit", "", "", "chmod u-x script.sh"},
		{"du", "summarize directory usage", "-s", "summarize", ""},
		{"du", "show readable sizes", "-h", "human readable", ""},
		{"df", "show readable sizes", "-h", "human readable", ""},
		{"df", "inspect a filesystem by path", "", "", "df -h ."},
		{"head", "first N lines", "-n", "first lines", ""},
		{"head", "first N bytes", "-c", "first bytes", ""},
		{"tail", "last N lines", "-n", "last lines", ""},
		{"tail", "follow a file", "-f", "follow", ""},
	}
	fixtures := variantFixtures()
	for _, tc := range tasks {
		for variant, doc := range fixtures[tc.command] {
			out, _ := Enhance(doc, "")
			label := tc.command + "/" + variant + ": " + tc.name
			if tc.flag == "" {
				if !slices.Contains(out.Examples, tc.example) {
					t.Errorf("%s: examples %q lack %q", label, out.Examples, tc.example)
				}
				continue
			}
			o, ok := findOption(out, tc.flag)
			if !ok {
				t.Errorf("%s: fixture lacks %s", label, tc.flag)
				continue
			}
			if !slices.Contains(o.Enhancement.Keywords, tc.keyword) {
				t.Errorf("%s: %s keywords %q lack %q", label, tc.flag, o.Enhancement.Keywords, tc.keyword)
			}
			if !strings.Contains(o.Enhancement.Example, tc.command) {
				t.Errorf("%s: %s example %q", label, tc.flag, o.Enhancement.Example)
			}
		}
	}
}

func TestBundledDestructiveOptionsWarn(t *testing.T) {
	isolate(t)
	for _, c := range []struct{ command, flag string }{
		{"find", "-delete"}, {"sed", "-i"}, {"tar", "-x"}, {"curl", "-o"},
	} {
		out, _ := Enhance(variantFixtures()[c.command]["gnu"], "")
		if len(mustOption(t, out, c.flag).Enhancement.Warnings) == 0 {
			t.Errorf("%s %s has no warning", c.command, c.flag)
		}
	}
}

func TestBundledTarModesConflict(t *testing.T) {
	isolate(t)
	out, _ := Enhance(variantFixtures()["tar"]["bsd"], "")
	want := map[string][]string{"-c": {"-t", "-x"}, "-t": {"-c", "-x"}, "-x": {"-c", "-t"}}
	for flag, conflicts := range want {
		if got := mustOption(t, out, flag).Enhancement.Conflicts; !slices.Equal(got, conflicts) {
			t.Errorf("%s conflicts = %v, want %v", flag, got, conflicts)
		}
	}
}
