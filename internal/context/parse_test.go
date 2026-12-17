package context

import (
	"testing"

	"hmm/internal/domain"
)

func parse(t *testing.T, text string) ([]word, Rejection) {
	t.Helper()
	tree, r := parseLine(text)
	if !r.OK() {
		return nil, r
	}
	return tree.segments[0].words, Rejection{}
}

func TestParseSimpleWords(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		words []word
	}{
		{
			name: "plain",
			text: `grep -i "TODO" ./src`,
			words: []word{
				{text: "grep", span: domain.Span{Start: 0, End: 4}},
				{text: "-i", span: domain.Span{Start: 5, End: 7}},
				{text: "TODO", span: domain.Span{Start: 8, End: 14}, quoted: true},
				{text: "./src", span: domain.Span{Start: 15, End: 20}},
			},
		},
		{
			name: "single quoted value stays one word",
			text: `grep -e 'two words' -- -file`,
			words: []word{
				{text: "grep", span: domain.Span{Start: 0, End: 4}},
				{text: "-e", span: domain.Span{Start: 5, End: 7}},
				{text: "two words", span: domain.Span{Start: 8, End: 19}, quoted: true},
				{text: "--", span: domain.Span{Start: 20, End: 22}},
				{text: "-file", span: domain.Span{Start: 23, End: 28}},
			},
		},
		{
			name: "quoted empty argument is preserved",
			text: `grep '' foo`,
			words: []word{
				{text: "grep", span: domain.Span{Start: 0, End: 4}},
				{text: "", span: domain.Span{Start: 5, End: 7}, quoted: true},
				{text: "foo", span: domain.Span{Start: 8, End: 11}},
			},
		},
		{
			name: "escaped space joins a word",
			text: `grep foo\ bar baz`,
			words: []word{
				{text: "grep", span: domain.Span{Start: 0, End: 4}},
				{text: "foo bar", span: domain.Span{Start: 5, End: 13}},
				{text: "baz", span: domain.Span{Start: 14, End: 17}},
			},
		},
		{
			name: "adjacent quoting concatenates",
			text: `grep 'it''s' x`,
			words: []word{
				{text: "grep", span: domain.Span{Start: 0, End: 4}},
				{text: "its", span: domain.Span{Start: 5, End: 12}, quoted: true},
				{text: "x", span: domain.Span{Start: 13, End: 14}},
			},
		},
		{
			name: "non-ascii spans are byte offsets",
			text: "grep 'туды' x",
			words: []word{
				{text: "grep", span: domain.Span{Start: 0, End: 4}},
				{text: "туды", span: domain.Span{Start: 5, End: 15}, quoted: true},
				{text: "x", span: domain.Span{Start: 16, End: 17}},
			},
		},
		{
			name: "double quote escape decoding",
			text: `grep "a\"b\$c" x`,
			words: []word{
				{text: "grep", span: domain.Span{Start: 0, End: 4}},
				{text: `a"b$c`, span: domain.Span{Start: 5, End: 14}, quoted: true},
				{text: "x", span: domain.Span{Start: 15, End: 16}},
			},
		},
		{
			name: "quoted backslash before plain char stays",
			text: `grep "\q" x`,
			words: []word{
				{text: "grep", span: domain.Span{Start: 0, End: 4}},
				{text: `\q`, span: domain.Span{Start: 5, End: 9}, quoted: true},
				{text: "x", span: domain.Span{Start: 10, End: 11}},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			words, r := parse(t, tc.text)
			if !r.OK() {
				t.Fatalf("parse(%q) rejected: %s", tc.text, r.Message)
			}
			if len(words) != len(tc.words) {
				t.Fatalf("got %d words (%v), want %d", len(words), words, len(tc.words))
			}
			for i, want := range tc.words {
				got := words[i]
				if got.text != want.text || got.span != want.span || got.quoted != want.quoted {
					t.Errorf("word %d = %+v, want %+v", i, got, want)
				}
			}
		})
	}
}

func TestParseRejections(t *testing.T) {
	cases := []struct {
		name string
		text string
		kind RejectionKind
	}{
		{"empty", "", RejectEmpty},
		{"whitespace only", "   ", RejectEmpty},
		{"multiple lines", "grep -i\nx", RejectMultiple},
		{"command list", `grep -i x; echo hi`, RejectMultiple},
		{"and operator", `echo hi && echo bye`, RejectOperator},
		{"pipe both streams", `grep -i x |& wc -l`, RejectOperator},
		{"redirection", `grep -i x > out.txt`, RejectOperator},
		{"comment", `grep -i x # a comment`, RejectComment},
		{"assignment", `VAR=1 grep x`, RejectAssignment},
		{"variable expansion", `grep $HOME x`, RejectExpansion},
		{"command substitution", `grep $(date) x`, RejectExpansion},
		{"expansion in quotes", `grep "$HOME" x`, RejectExpansion},
		{"tilde expansion", `grep ~/x y`, RejectExpansion},
		{"incomplete quoting", `grep -i "x`, RejectParse},
		{"trailing escape", `grep -i x\`, RejectParse},
		{"subshell", `(grep -i x)`, RejectOperator},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, r := parse(t, tc.text)
			if r.Kind != tc.kind {
				t.Fatalf("parse(%q) rejection = %v (%q), want kind %v", tc.text, r.Kind, r.Message, tc.kind)
			}
		})
	}
}

func TestQuotedTildeIsLiteral(t *testing.T) {
	words, r := parse(t, `grep '~/x' y`)
	if !r.OK() {
		t.Fatalf("quoted tilde rejected: %s", r.Message)
	}
	if words[1].text != "~/x" || !words[1].quoted {
		t.Errorf("word 1 = %+v, want quoted ~/x", words[1])
	}
}

func TestExtractCommand(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
		kind RejectionKind
	}{
		{"simple", `grep -i x`, "grep", RejectNone},
		{"find with predicates", `find . -type f -mtime -7`, "find", RejectNone},
		{"wrapper sudo", `sudo grep x`, "", RejectWrapper},
		{"wrapper env", `env grep x`, "", RejectWrapper},
		{"wrapper command", `command grep x`, "", RejectWrapper},
		{"quoted name", `"grep" -i x`, "", RejectNotSimple},
		{"path name", `./foo bar`, "", RejectNotSimple},
		{"shell fragment", `foo;bar x`, "", RejectMultiple},
		{"empty", ``, "", RejectEmpty},
		{"pipeline at the cursor", `grep x | wc`, "grep", RejectNone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, r := ExtractCommand(domain.Line{Text: tc.text})
			if got != tc.want || r.Kind != tc.kind {
				t.Fatalf("ExtractCommand(%q) = %q, %v; want %q, %v", tc.text, got, r.Kind, tc.want, tc.kind)
			}
		})
	}
}

func TestParsePipelineSegments(t *testing.T) {
	tree, r := parseLine(`grep -i x | wc -l`)
	if !r.OK() {
		t.Fatalf("parseLine rejected a pipeline: %s", r.Message)
	}
	if len(tree.segments) != 2 || len(tree.pipes) != 1 {
		t.Fatalf("segments = %d, pipes = %d, want 2 and 1", len(tree.segments), len(tree.pipes))
	}
	if got := tree.segments[0].words[0].text; got != "grep" {
		t.Fatalf("stage 0 command = %q, want grep", got)
	}
	if got := tree.segments[1].words[0].text; got != "wc" {
		t.Fatalf("stage 1 command = %q, want wc", got)
	}
	if pipe := tree.pipes[0]; pipe.Start != 10 || pipe.End != 11 {
		t.Fatalf("pipe span = %v, want [10,11)", pipe)
	}
}

func TestExtractCommandTargetsTheStageAtTheCursor(t *testing.T) {
	cases := []struct {
		name string
		line domain.Line
		want string
	}{
		{"before the first stage's operand", atStage(`grep ▸x | wc -l`), "grep"},
		{"right after the first stage's last word", atStage(`grep x▸ | wc -l`), "grep"},
		{"in the gap after the pipe", atStage(`grep x |▸ wc -l`), "grep"},
		{"at the second stage's first byte", atStage(`grep x | ▸wc -l`), "wc"},
		{"inside the second stage", atStage(`grep x | wc -▸l`), "wc"},
		{"at the end of the line", atStage(`grep x | wc -l▸`), "wc"},
		{"non-ASCII before the cursor", atStage(`grep 'туды' | ▸wc`), "wc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, r := ExtractCommand(tc.line)
			if !r.OK() || got != tc.want {
				t.Fatalf("ExtractCommand(%q) = %q, %v; want %q", tc.line.Text, got, r.Message, tc.want)
			}
		})
	}
}
