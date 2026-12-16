package catalog

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"hmm/internal/domain"
)

// isolate points HOME, the XDG bases and PATH at empty temporary
// locations so no test can read the developer's configuration, manuals or
// executables.
func isolate(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("PATH", filepath.Join(root, "bin"))
	t.Setenv("MANPATH", filepath.Join(root, "man"))
}

// option builds a root-scope option whose spellings take no value.
func option(spellings ...string) domain.Option {
	o := domain.Option{ID: domain.OptionID{Spelling: spellings[0]}}
	for _, s := range spellings {
		o.Spellings = append(o.Spellings, domain.Spelling{Text: s, Arity: domain.ArityNone})
	}
	o.Description = "describes " + spellings[0]
	return o
}

// document builds a fixture document from groups of alias spellings.
func document(command string, groups ...[]string) domain.Document {
	doc := domain.Document{Command: command, Source: domain.SourceManual, Label: command + "(1)"}
	for _, g := range groups {
		doc.Options = append(doc.Options, option(g...))
	}
	return doc
}

// grepGNU and grepBSD mirror how each grep manual groups the spellings
// the catalog relies on. BSD lists -R before its alias -r.
func grepGNU() domain.Document {
	return document("grep",
		[]string{"-E", "--extended-regexp"},
		[]string{"-F", "--fixed-strings"},
		[]string{"-e", "--regexp"},
		[]string{"-i", "--ignore-case"},
		[]string{"-v", "--invert-match"},
		[]string{"-w", "--word-regexp"},
		[]string{"-c", "--count"},
		[]string{"-l", "--files-with-matches"},
		[]string{"-o", "--only-matching"},
		[]string{"-n", "--line-number"},
		[]string{"-r", "--recursive"},
		[]string{"-R", "--dereference-recursive"},
	)
}

func grepBSD() domain.Document {
	return document("grep",
		[]string{"-c", "--count"},
		[]string{"-E", "--extended-regexp"},
		[]string{"-e", "--regexp"},
		[]string{"-F", "--fixed-strings"},
		[]string{"-i", "--ignore-case"},
		[]string{"-l", "--files-with-matches"},
		[]string{"-n", "--line-number"},
		[]string{"-o", "--only-matching"},
		[]string{"-R", "-r", "--recursive"},
		[]string{"-v", "--invert-match"},
		[]string{"-w", "--word-regexp"},
	)
}

// variantFixtures lists, per curated command, documents shaped like the
// GNU and BSD manuals (curl has one implementation everywhere). Each
// contains only spellings those manuals really document.
func variantFixtures() map[string]map[string]domain.Document {
	same := func(command string, groups ...[]string) map[string]domain.Document {
		d := document(command, groups...)
		return map[string]domain.Document{"gnu": d, "bsd": d}
	}
	return map[string]map[string]domain.Document{
		"grep": {"gnu": grepGNU(), "bsd": grepBSD()},
		"find": same("find",
			[]string{"-maxdepth"}, []string{"-name"}, []string{"-iname"}, []string{"-type"},
			[]string{"-size"}, []string{"-mtime"}, []string{"-newer"}, []string{"-print0"},
			[]string{"-exec"}, []string{"-delete"}),
		"awk": {
			"gnu": document("awk", []string{"-f", "--file"}, []string{"-F", "--field-separator"}, []string{"-v", "--assign"}),
			"bsd": document("awk", []string{"-F"}, []string{"-v"}, []string{"-f"}, []string{"-d"}, []string{"-safe"}),
		},
		"sed": {
			"gnu": document("sed", []string{"-n", "--quiet", "--silent"}, []string{"-e", "--expression"},
				[]string{"-f", "--file"}, []string{"-i", "--in-place"}, []string{"-E", "-r", "--regexp-extended"}),
			"bsd": document("sed", []string{"-E"}, []string{"-a"}, []string{"-e"}, []string{"-f"},
				[]string{"-I"}, []string{"-i"}, []string{"-l"}, []string{"-n"}),
		},
		"curl": same("curl",
			[]string{"-I", "--head"}, []string{"-i", "--include"}, []string{"-L", "--location"},
			[]string{"-O", "--remote-name"}, []string{"-o", "--output"}, []string{"-s", "--silent"}),
		"sort": {
			"gnu": document("sort", []string{"-n", "--numeric-sort"}, []string{"-r", "--reverse"},
				[]string{"-k", "--key"}, []string{"-t", "--field-separator"}, []string{"-u", "--unique"}),
			"bsd": document("sort", []string{"-k", "--key"}, []string{"-n", "--numeric-sort"},
				[]string{"-r", "--reverse"}, []string{"-t", "--field-separator"}, []string{"-u", "--unique"}),
		},
		"uniq": {
			"gnu": document("uniq", []string{"-c", "--count"}, []string{"-d", "--repeated"},
				[]string{"-i", "--ignore-case"}, []string{"-u", "--unique"}),
			"bsd": document("uniq", []string{"-c", "--count"}, []string{"-d", "--repeated"},
				[]string{"-i", "--ignore-case"}, []string{"-u", "--unique"}),
		},
		"cut": {
			"gnu": document("cut", []string{"-b", "--bytes"}, []string{"-c", "--characters"},
				[]string{"-d", "--delimiter"}, []string{"-f", "--fields"}, []string{"-s", "--only-delimited"}),
			"bsd": document("cut", []string{"-b"}, []string{"-c"}, []string{"-d"}, []string{"-f"}, []string{"-n"}, []string{"-s"}),
		},
		"xargs": {
			"gnu": document("xargs", []string{"-0", "--null"}, []string{"-I"}, []string{"-n", "--max-args"},
				[]string{"-P", "--max-procs"}, []string{"-t", "--verbose"}),
			"bsd": document("xargs", []string{"-0"}, []string{"-I"}, []string{"-n"}, []string{"-P"}, []string{"-t"}),
		},
		"tar": {
			"gnu": document("tar", []string{"-c", "--create"}, []string{"-t", "--list"}, []string{"-x", "--extract", "--get"},
				[]string{"-C", "--directory"}, []string{"-f", "--file"}, []string{"-v", "--verbose"}, []string{"-z", "--gzip"}),
			"bsd": document("tar", []string{"-c"}, []string{"-t"}, []string{"-x"}, []string{"-C"}, []string{"-f"},
				[]string{"-v"}, []string{"-z"}),
		},
		"chmod": {
			"gnu": document("chmod", []string{"-c", "--changes"}, []string{"-R", "--recursive"}, []string{"-v", "--verbose"}),
			"bsd": document("chmod", []string{"-f"}, []string{"-H"}, []string{"-R"}, []string{"-v"}),
		},
		"du": {
			"gnu": document("du", []string{"-a", "--all"}, []string{"-c", "--total"}, []string{"-d", "--max-depth"},
				[]string{"-h", "--human-readable"}, []string{"-s", "--summarize"}),
			"bsd": document("du", []string{"-a"}, []string{"-c"}, []string{"-d"}, []string{"-h"}, []string{"-s"}),
		},
		"df": {
			"gnu": document("df", []string{"-h", "--human-readable"}, []string{"-i", "--inodes"}, []string{"-k"}, []string{"-T", "--print-type"}),
			"bsd": document("df", []string{"-h"}, []string{"-i"}, []string{"-k"}, []string{"-T"}),
		},
		"head": {
			"gnu": document("head", []string{"-c", "--bytes"}, []string{"-n", "--lines"}),
			"bsd": document("head", []string{"-c"}, []string{"-n"}),
		},
		"tail": {
			"gnu": document("tail", []string{"-c", "--bytes"}, []string{"-f", "--follow"}, []string{"-F"}, []string{"-n", "--lines"}),
			"bsd": document("tail", []string{"-F"}, []string{"-f"}, []string{"-c"}, []string{"-n"}),
		},
	}
}

// findOption returns the option declaring spelling, if any.
func findOption(doc domain.Document, spelling string) (domain.Option, bool) {
	for _, o := range doc.Options {
		if _, ok := o.FindSpelling(spelling); ok {
			return o, true
		}
	}
	return domain.Option{}, false
}

func mustOption(t *testing.T, doc domain.Document, spelling string) domain.Option {
	t.Helper()
	o, ok := findOption(doc, spelling)
	if !ok {
		t.Fatalf("document has no option %s", spelling)
	}
	return o
}

// bundledFS builds a stand-in for the embedded data directory.
func bundledFS(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, body := range files {
		fsys["data/"+name] = &fstest.MapFile{Data: []byte(body)}
	}
	return fsys
}

// writeUserFile writes one user enhancement file into dir.
func writeUserFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
