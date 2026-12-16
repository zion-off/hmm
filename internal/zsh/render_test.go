package zsh

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"hmm/internal/domain"
)

var (
	lit = domain.LiteralArg
	opt = domain.OptionArg
)

func insertion(args ...domain.Arg) domain.Insertion {
	return domain.Insertion{Args: args}
}

// flag is an option spelling that takes no value.
func flag(spelling string) domain.Arg {
	return opt(spelling, domain.JoinSeparate, "")
}

// split builds a line from the text left and right of the cursor, the way
// the widget receives LBUFFER and RBUFFER.
func split(left, right string) domain.Line {
	return domain.Line{Text: left + right, Cursor: len(left)}
}

func TestRenderStandalone(t *testing.T) {
	cases := []struct {
		name    string
		command string
		ins     domain.Insertion
		want    string
	}{
		{"find name glob", "find", insertion(lit("."), opt("-name", domain.JoinSeparate, "*.go")), "find . -name '*.go'"},
		{"grep flags", "grep", insertion(flag("-i"), flag("-n")), "grep -i -n"},
		{"grep invert", "grep", insertion(flag("-v")), "grep -v"},
		{"find mtime", "find", insertion(lit("."), opt("-mtime", domain.JoinSeparate, "-7")), "find . -mtime -7"},
		{"value with space and quote", "find", insertion(lit("."), opt("-name", domain.JoinSeparate, "Bob's notes.txt")), `find . -name 'Bob'\''s notes.txt'`},
		{"equals value", "grep", insertion(opt("--include", domain.JoinEquals, "*.go")), "grep --include='*.go'"},
		{"attached value", "cc", insertion(opt("-I", domain.JoinAttached, "my dir")), "cc -I'my dir'"},
		{"empty insertion", "grep", insertion(), "grep"},
		{"dotted command", "python3.12", insertion(flag("-V")), "python3.12 -V"},
		{"reserved word command", "time", insertion(flag("--verbose")), "'time' --verbose"},
		{"reserved word command alone", "repeat", insertion(), "'repeat'"},
		{"command starting with a reserved word", "timeout", insertion(lit("5")), "timeout 5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RenderStandalone(tc.command, tc.ins)
			if got != tc.want {
				t.Fatalf("RenderStandalone(%q, %+v) = %q, want %q", tc.command, tc.ins.Args, got, tc.want)
			}
			if strings.HasSuffix(got, "\n") {
				t.Fatalf("RenderStandalone(%q, %+v) ends in a newline", tc.command, tc.ins.Args)
			}
		})
	}
}

func TestRenderInsertionEditContract(t *testing.T) {
	cases := []struct {
		name        string
		left, right string
		ins         domain.Insertion
		want        string // inserted text
		after       string // whole line after the edit
	}{
		{
			name: "grep then ignore case",
			left: "grep ", right: "",
			ins:  insertion(flag("-i")),
			want: "-i ", after: "grep -i ",
		},
		{
			name: "grep -i then line numbers before quoted operand",
			left: "grep -i ", right: `"TODO" ./src`,
			ins:  insertion(flag("-n")),
			want: "-n ", after: `grep -i -n "TODO" ./src`,
		},
		{
			name: "find then mtime value",
			left: "find . -type f ", right: "",
			ins:  insertion(opt("-mtime", domain.JoinSeparate, "-7")),
			want: "-mtime -7 ", after: "find . -type f -mtime -7 ",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RenderInsertion(split(tc.left, tc.right), tc.ins)
			if got != tc.want {
				t.Fatalf("RenderInsertion = %q, want %q", got, tc.want)
			}
			if line := tc.left + got + tc.right; line != tc.after {
				t.Fatalf("edited line = %q, want %q", line, tc.after)
			}
		})
	}
}

func TestRenderInsertionSpacing(t *testing.T) {
	cases := []struct {
		name        string
		left, right string
		ins         domain.Insertion
		want        string
	}{
		{"left ends in token, right empty", "grep", "", insertion(flag("-i")), " -i "},
		{"left ends in space, right empty", "grep ", "", insertion(flag("-i")), "-i "},
		{"left ends in tab", "grep\t", "", insertion(flag("-i")), "-i "},
		{"left ends in quoted word", `grep -e "a b"`, "", insertion(flag("-i")), " -i "},
		{"left ends in quoted empty word", "grep -e ''", "", insertion(flag("-i")), " -i "},
		{"right begins with space", "grep", " TODO", insertion(flag("-i")), " -i"},
		{"right begins with tab", "grep", "\tTODO", insertion(flag("-i")), " -i"},
		{"right begins with token", "grep ", "TODO", insertion(flag("-i")), "-i "},
		{"right begins with quote", "grep ", "'TODO'", insertion(flag("-i")), "-i "},
		{"spaces on both sides", "grep ", " TODO", insertion(flag("-i")), "-i"},
		{"several tokens", "find .", "", insertion(opt("-name", domain.JoinSeparate, "*.go")), " -name '*.go' "},
		{"quoted value with space and quote", "find . ", "", insertion(opt("-name", domain.JoinSeparate, "Bob's notes.txt")), `-name 'Bob'\''s notes.txt' `},
		{"empty line", "", "", insertion(flag("-i")), "-i "},
		{"non-ascii on both sides", "grep -e café ", "日本.txt", insertion(flag("-n")), "-n "},
		{"non-ascii ends left", "grep -e café", " 日本.txt", insertion(flag("-n")), " -n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RenderInsertion(split(tc.left, tc.right), tc.ins)
			if got != tc.want {
				t.Fatalf("RenderInsertion(%q|%q, %+v) = %q, want %q", tc.left, tc.right, tc.ins.Args, got, tc.want)
			}
		})
	}
}

func TestRenderInsertionNeverTrimsExistingSpaces(t *testing.T) {
	left, right := "grep   ", "   TODO  "
	got := RenderInsertion(split(left, right), insertion(flag("-i")))
	if got != "-i" {
		t.Fatalf("RenderInsertion = %q, want %q", got, "-i")
	}
	if line, want := left+got+right, "grep   -i   TODO  "; line != want {
		t.Fatalf("edited line = %q, want %q", line, want)
	}
}

func TestRenderInsertionEmpty(t *testing.T) {
	lines := []domain.Line{
		split("", ""),
		split("grep", ""),
		split("grep ", "TODO"),
		split("grep", " TODO"),
	}
	for _, line := range lines {
		for _, ins := range []domain.Insertion{{}, {Args: []domain.Arg{}}} {
			if got := RenderInsertion(line, ins); got != "" {
				t.Errorf("RenderInsertion(%q at %d, %+v) = %q, want empty", line.Text, line.Cursor, ins.Args, got)
			}
		}
	}
}

func TestRenderInsertionLeftEndsInEscapedBlank(t *testing.T) {
	// grep foo\<space>| : the last byte is a space, but it belongs to the
	// word "foo ", so the insertion still needs its own separator.
	left := `grep foo\ `
	line := domain.Line{
		Text:   left,
		Cursor: len(left),
		Tokens: []domain.Token{
			{Text: "grep", Span: domain.Span{Start: 0, End: 4}},
			{Text: "foo ", Span: domain.Span{Start: 5, End: len(left)}},
		},
	}
	if got, want := RenderInsertion(line, insertion(flag("-i"))), " -i "; got != want {
		t.Fatalf("RenderInsertion = %q, want %q", got, want)
	}
}

func TestRenderInsertionClampsCursor(t *testing.T) {
	cases := []struct {
		name string
		line domain.Line
		want string
	}{
		{"past the end", domain.Line{Text: "grep", Cursor: 99}, " -i "},
		{"before the start", domain.Line{Text: " grep", Cursor: -3}, "-i"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RenderInsertion(tc.line, insertion(flag("-i"))); got != tc.want {
				t.Fatalf("RenderInsertion = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestRenderedLinesRoundTripThroughZsh checks that a clean zsh reads each
// rendered value back as one literal argument, both for a standalone
// prefix and for a widget edit.
func TestRenderedLinesRoundTripThroughZsh(t *testing.T) {
	zshPath, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh not installed")
	}
	isolateShellEnv(t)

	name := "Bob's *notes* 日本.txt"
	standalone := RenderStandalone("find", insertion(lit("."), opt("-name", domain.JoinSeparate, name)))
	left, right := "find . ", ""
	edited := left + RenderInsertion(split(left, right), insertion(opt("-name", domain.JoinSeparate, name))) + right

	want := []string{"find", ".", "-name", name}
	for _, line := range []string{standalone, edited} {
		got := zshArgv(t, zshPath, line)
		if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
			t.Errorf("zsh read %q from %q, want %q", got, line, want)
		}
	}
}

func TestRenderArg(t *testing.T) {
	cases := []struct {
		name string
		arg  domain.Arg
		want string
		argv []string // the arguments zsh must read back
	}{
		{"safe literal", lit("src/x.go"), "src/x.go", []string{"src/x.go"}},
		{"glob literal", lit("*.go"), "'*.go'", []string{"*.go"}},
		{"empty literal", lit(""), "''", []string{""}},
		{"flag", flag("-i"), "-i", []string{"-i"}},
		{"flag with equals join and no value", opt("--color", domain.JoinEquals, ""), "--color", []string{"--color"}},
		{"separate safe value", opt("-mtime", domain.JoinSeparate, "-7"), "-mtime -7", []string{"-mtime", "-7"}},
		{"separate glob value", opt("-name", domain.JoinSeparate, "*.go"), "-name '*.go'", []string{"-name", "*.go"}},
		{"separate value with quote", opt("-name", domain.JoinSeparate, "it's"), `-name 'it'\''s'`, []string{"-name", "it's"}},
		{"attached safe value", opt("-I", domain.JoinAttached, "include"), "-Iinclude", []string{"-Iinclude"}},
		{"attached spaced value", opt("-I", domain.JoinAttached, "my dir"), "-I'my dir'", []string{"-Imy dir"}},
		{"attached value with quote", opt("-I", domain.JoinAttached, "Bob's"), `-I'Bob'\''s'`, []string{"-IBob's"}},
		{"equals safe value", opt("--color", domain.JoinEquals, "auto"), "--color=auto", []string{"--color=auto"}},
		{"equals spaced value", opt("--output", domain.JoinEquals, "my file"), "--output='my file'", []string{"--output=my file"}},
		{"equals glob value", opt("--include", domain.JoinEquals, "*.go"), "--include='*.go'", []string{"--include=*.go"}},
		{"equals value containing equals", opt("--define", domain.JoinEquals, "a=b"), "--define='a=b'", []string{"--define=a=b"}},
		{"equals non-ascii value", opt("--label", domain.JoinEquals, "café"), "--label='café'", []string{"--label=café"}},
		{"glob-like spelling", flag("-?"), "'-?'", []string{"-?"}},
		{"word wins over spelling", domain.Arg{Word: "x y", Spelling: "-n", Value: "1"}, "'x y'", []string{"x y"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := renderArg(tc.arg); got != tc.want {
				t.Fatalf("renderArg(%+v) = %s, want %s", tc.arg, got, tc.want)
			}
		})
	}

	zshPath, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh not installed; skipping read-back")
	}
	isolateShellEnv(t)
	for _, tc := range cases {
		t.Run("zsh reads "+tc.name, func(t *testing.T) {
			got := zshArgv(t, zshPath, tc.want)
			if strings.Join(got, "\x00") != strings.Join(tc.argv, "\x00") {
				t.Fatalf("zsh read %q from %s, want %q", got, tc.want, tc.argv)
			}
		})
	}
}

func TestRenderArgRejectsUndeclaredJoin(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("renderArg accepted an undeclared join")
		}
	}()
	renderArg(opt("-x", domain.JoinEquals+1, "v"))
}

// zshArgv runs a clean zsh on "print -rN -- <words>" and returns the
// arguments it read.
func zshArgv(t *testing.T, zshPath, words string) []string {
	t.Helper()
	cmd := exec.Command(zshPath, "-f", "-c", "print -rN -- "+words)
	cmd.Dir = t.TempDir()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("zsh -f -c on %q: %v", words, err)
	}
	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
}

// TestReservedWordsMatchZsh checks that every Zsh reserved word that is a
// valid command name renders quoted in command position.
func TestReservedWordsMatchZsh(t *testing.T) {
	zshPath, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh not installed")
	}
	isolateShellEnv(t)
	cmd := exec.Command(zshPath, "-f", "-c", "print -rl -- ${(k)reswords}")
	cmd.Dir = t.TempDir()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("zsh -f -c reswords: %v", err)
	}
	checked := 0
	for _, word := range strings.Fields(string(out)) {
		if !domain.ValidCommandName(word) {
			continue
		}
		checked++
		if !isReservedWord(word) {
			t.Errorf("zsh reserved word %q is not in isReservedWord", word)
		}
		if got, want := RenderStandalone(word, insertion()), "'"+word+"'"; got != want {
			t.Errorf("RenderStandalone(%q) = %q, want %q", word, got, want)
		}
	}
	if checked == 0 {
		t.Fatalf("zsh listed no reserved command names: %q", out)
	}
}

// TestStandaloneReservedWordRunsTheProgram runs a rendered prefix whose
// command name is a Zsh reserved word and checks that Zsh executed the
// program of that name from PATH, not its own syntax.
func TestStandaloneReservedWordRunsTheProgram(t *testing.T) {
	zshPath, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh not installed")
	}
	isolateShellEnv(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	record := filepath.Join(t.TempDir(), "argv")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + record + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "time"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	line := RenderStandalone("time", insertion(flag("--verbose")))
	cmd := exec.Command(zshPath, "-f", "-c", line)
	cmd.Dir = t.TempDir()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("zsh -f -c %q: %v\n%s", line, err, out)
	}
	got, err := os.ReadFile(record)
	if err != nil {
		t.Fatalf("zsh -f -c %q did not run the time program: %v", line, err)
	}
	if string(got) != "--verbose\n" {
		t.Fatalf("time program received %q, want --verbose", got)
	}
}
