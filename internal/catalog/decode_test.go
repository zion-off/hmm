package catalog

import (
	"reflect"
	"strings"
	"testing"

	"hmm/internal/domain"
)

func TestDecodeSchema(t *testing.T) {
	l, ferr := decode([]byte(`command: find
examples: ['find . -name "*.go"']
enhancements:
  - flag: '-type'
    common: true
    keywords: [file type, directories]
    example: 'find . -type d'
    warning: 'A warning.'
    conflicts: ['-delete']
    presets:
      - value: 'f'
        label: 'Regular file'
      - value: '10'
        label: 'Quoted numbers are strings'
  - flag: '-delete'
`), "find")
	if ferr != nil {
		t.Fatalf("decode: %+v", ferr)
	}
	want := []entry{
		{
			flag:      "-type",
			line:      4,
			common:    some(true),
			keywords:  some([]string{"file type", "directories"}),
			example:   some("find . -type d"),
			warning:   some("A warning."),
			conflicts: []string{"-delete"},
			presets:   some([]domain.Preset{{Value: "f", Label: "Regular file"}, {Value: "10", Label: "Quoted numbers are strings"}}),
		},
		{flag: "-delete", line: 15},
	}
	if !reflect.DeepEqual(l.entries, want) {
		t.Fatalf("entries =\n%+v\nwant\n%+v", l.entries, want)
	}
	if !reflect.DeepEqual(l.examples, some([]string{`find . -name "*.go"`})) {
		t.Fatalf("examples = %+v", l.examples)
	}
}

func TestDecodeDistinguishesOmittedFromEmpty(t *testing.T) {
	l, ferr := decode([]byte(`command: grep
examples: []
enhancements:
  - flag: '-v'
    keywords: []
    presets: []
    example: ''
    common: false
  - flag: '-i'
`), "grep")
	if ferr != nil {
		t.Fatalf("decode: %+v", ferr)
	}
	set, omitted := l.entries[0], l.entries[1]
	if !set.keywords.set || len(set.keywords.value) != 0 || !set.presets.set || !set.example.set || !set.common.set || set.common.value {
		t.Errorf("explicit empty fields not recorded as set: %+v", set)
	}
	if omitted.keywords.set || omitted.presets.set || omitted.example.set || omitted.common.set || omitted.warning.set {
		t.Errorf("omitted fields recorded as set: %+v", omitted)
	}
	if !l.examples.set || len(l.examples.value) != 0 {
		t.Errorf("empty examples list not recorded as set: %+v", l.examples)
	}
}

func TestDecodeAllowsEmptyEnhancementsWithExamples(t *testing.T) {
	l, ferr := decode([]byte("command: chmod\nexamples: ['chmod u+x run.sh']\nenhancements: []\n"), "chmod")
	if ferr != nil {
		t.Fatalf("decode: %+v", ferr)
	}
	if len(l.entries) != 0 || !l.examples.set {
		t.Fatalf("layer = %+v", l)
	}
}

// secret appears in every rejected file; no diagnostic may repeat it.
const secret = "SECRET-CONTENT"

func TestDecodeRejects(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		line  int
		field string
	}{
		{"empty file", "", 0, ""},
		{"comments only", "# " + secret + "\n", 0, ""},
		{"syntax error", "command: grep\nenhancements:\n  - flag: '-v\n    keywords: [" + secret + "\n", 3, ""},
		{"top level not a mapping", "- " + secret + "\n", 1, ""},
		{"multiple documents", "command: grep\nenhancements: []\n---\ncommand: " + secret + "\n", 3, ""},
		{"missing command", "enhancements: []\n", 1, "command"},
		{"missing enhancements", "command: grep\n", 1, "enhancements"},
		{"null enhancements", "command: grep\nenhancements:\n", 2, "enhancements"},
		{"command mismatch", "command: find\nenhancements: []\n", 1, "command"},
		{"command not a string", "command: 12\nenhancements: []\n", 1, "command"},
		{"unknown top-level key", "command: grep\nenhancements: []\n" + secret + ": true\n", 3, ""},
		{"unknown entry key", "command: grep\nenhancements:\n  - flag: '-v'\n    " + secret + ": x\n", 4, "enhancements[0]"},
		{"recipe key is unknown", "command: grep\nenhancements:\n  - flag: '-v'\n    recipe: x\n", 4, "enhancements[0]"},
		{"unknown preset key", "command: grep\nenhancements:\n  - flag: '-e'\n    presets:\n      - {value: a, label: b, " + secret + ": c}\n", 5, "enhancements[0].presets[0]"},
		{"duplicate key", "command: grep\ncommand: grep\nenhancements: []\n", 2, "command"},
		{"duplicate entry key", "command: grep\nenhancements:\n  - flag: '-v'\n    common: true\n    common: false\n", 5, "enhancements[0].common"},
		{"duplicate flag", "command: grep\nenhancements:\n  - flag: '-v'\n  - flag: '-i'\n  - flag: '-v'\n    keywords: [" + secret + "]\n", 5, "enhancements[2].flag"},
		{"missing flag", "command: grep\nenhancements:\n  - keywords: [" + secret + "]\n", 3, "enhancements[0].flag"},
		{"empty flag", "command: grep\nenhancements:\n  - flag: ''\n", 3, "enhancements[0].flag"},
		{"flag with spaces", "command: grep\nenhancements:\n  - flag: '-v " + secret + "'\n", 3, "enhancements[0].flag"},
		{"entry not a mapping", "command: grep\nenhancements:\n  - '-v'\n", 3, "enhancements[0]"},
		{"enhancements not a list", "command: grep\nenhancements: {flag: '-v'}\n", 2, "enhancements"},
		{"quoted boolean", "command: grep\nenhancements:\n  - flag: '-v'\n    common: 'false'\n", 4, "enhancements[0].common"},
		{"yes is not a boolean", "command: grep\nenhancements:\n  - flag: '-v'\n    common: yes\n", 4, "enhancements[0].common"},
		{"keywords not a list", "command: grep\nenhancements:\n  - flag: '-v'\n    keywords: " + secret + "\n", 4, "enhancements[0].keywords"},
		{"unquoted number keyword", "command: grep\nenhancements:\n  - flag: '-v'\n    keywords: [ok, 42]\n", 4, "enhancements[0].keywords[1]"},
		{"null keyword", "command: grep\nenhancements:\n  - flag: '-v'\n    keywords: [~]\n", 4, "enhancements[0].keywords[0]"},
		{"empty keyword", "command: grep\nenhancements:\n  - flag: '-v'\n    keywords: ['  ']\n", 4, "enhancements[0].keywords[0]"},
		{"control character in example", "command: grep\nenhancements:\n  - flag: '-v'\n    example: \"grep \\e[31m" + secret + "\"\n", 4, "enhancements[0].example"},
		{"line break in warning", "command: grep\nenhancements:\n  - flag: '-v'\n    warning: |\n      " + secret + "\n", 4, "enhancements[0].warning"},
		{"empty warning", "command: grep\nenhancements:\n  - flag: '-v'\n    warning: ''\n", 4, "enhancements[0].warning"},
		{"conflict with itself", "command: grep\nenhancements:\n  - flag: '-v'\n    conflicts: ['-i', '-v']\n", 4, "enhancements[0].conflicts[1]"},
		{"conflict not a spelling", "command: grep\nenhancements:\n  - flag: '-v'\n    conflicts: ['-i -n']\n", 4, "enhancements[0].conflicts[0]"},
		{"preset missing label", "command: grep\nenhancements:\n  - flag: '-e'\n    presets:\n      - value: " + secret + "\n", 5, "enhancements[0].presets[0].label"},
		{"preset empty value", "command: grep\nenhancements:\n  - flag: '-e'\n    presets:\n      - {value: '', label: x}\n", 5, "enhancements[0].presets[0].value"},
		{"preset control value", "command: grep\nenhancements:\n  - flag: '-e'\n    presets:\n      - {value: \"a\\tb\", label: x}\n", 5, "enhancements[0].presets[0].value"},
		{"duplicate preset value", "command: grep\nenhancements:\n  - flag: '-e'\n    presets:\n      - {value: a, label: x}\n      - {value: a, label: y}\n", 6, "enhancements[0].presets[1].value"},
		{"examples not a list", "command: grep\nexamples: " + secret + "\nenhancements: []\n", 2, "examples"},
		{"empty example item", "command: grep\nexamples: ['']\nenhancements: []\n", 2, "examples[0]"},
		{"alias", "command: grep\nenhancements:\n  - flag: &f '-v'\n  - flag: *f\n", 4, "enhancements[1].flag"},
		{"custom tag", "command: grep\nenhancements:\n  - flag: !shell '-v'\n", 3, "enhancements[0].flag"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, ferr := decode([]byte(tc.body), "grep")
			if ferr == nil {
				t.Fatal("decode accepted invalid input")
			}
			if ferr.line != tc.line || ferr.field != tc.field {
				t.Errorf("located at line %d field %q, want line %d field %q (reason %q)", ferr.line, ferr.field, tc.line, tc.field, ferr.reason)
			}
			if ferr.reason == "" {
				t.Error("empty reason")
			}
			d := diagnosticFor(OriginUser, "grep.yaml", ferr)
			if strings.Contains(d.String(), secret) {
				t.Errorf("diagnostic echoes file contents: %s", d)
			}
		})
	}
}
