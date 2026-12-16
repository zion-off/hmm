package zsh

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestQuote(t *testing.T) {
	cases := []struct {
		name  string
		token string
		want  string
	}{
		{"dot path", ".", "."},
		{"file name", "app.log", "app.log"},
		{"relative path", "src/x.go", "src/x.go"},
		{"short flag", "-name", "-name"},
		{"long flag", "--ignore-case", "--ignore-case"},
		{"signed day count minus", "-7", "-7"},
		{"signed day count plus", "+7", "+7"},
		{"every safe class", "Az09_./,+-", "Az09_./,+-"},
		{"glob star", "*.go", "'*.go'"},
		{"glob question", "file?.txt", "'file?.txt'"},
		{"glob bracket", "[ab].c", "'[ab].c'"},
		{"glob qualifier", "*(.)", "'*(.)'"},
		{"space", "my file", "'my file'"},
		{"tab", "a\tb", "'a\tb'"},
		{"embedded quote", "it's", `'it'\''s'`},
		{"space and quote", "Bob's notes.txt", `'Bob'\''s notes.txt'`},
		{"only a quote", "'", `''\'''`},
		{"leading and trailing quotes", "'x'", `''\''x'\'''`},
		{"double quote", `say "hi"`, `'say "hi"'`},
		{"dollar", "$HOME", "'$HOME'"},
		{"backslash", `a\b`, `'a\b'`},
		{"backtick", "`id`", "'`id`'"},
		{"tilde", "~/x", "'~/x'"},
		{"leading equals", "=ls", "'=ls'"},
		{"hash", "#x", "'#x'"},
		{"semicolon", "a;b", "'a;b'"},
		{"pipe", "a|b", "'a|b'"},
		{"bang", "!x", "'!x'"},
		{"braces", "{a,b}", "'{a,b}'"},
		{"colon", "a:b", "'a:b'"},
		{"non-ascii", "café", "'café'"},
		{"non-ascii only", "日本", "'日本'"},
		{"empty", "", "''"},
		{"equals sign", "a=b", "'a=b'"},
		{"option and value in one word", "--color=auto", "'--color=auto'"},
		{"option and spaced value in one word", "--output=my file", "'--output=my file'"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Quote(tc.token)
			if got != tc.want {
				t.Fatalf("Quote(%q) = %s, want %s", tc.token, got, tc.want)
			}
			back, err := unquoteWord(got)
			if err != nil {
				t.Fatalf("Quote(%q) = %s is not one shell word: %v", tc.token, got, err)
			}
			if back != tc.token {
				t.Fatalf("Quote(%q) = %s reads back as %q", tc.token, got, back)
			}
		})
	}
}

func TestQuotePreservesInvalidUTF8Bytes(t *testing.T) {
	token := "a\xffb"
	if got, want := Quote(token), "'a\xffb'"; got != want {
		t.Fatalf("Quote(%q) = %q, want %q", token, got, want)
	}
}

// TestQuoteRoundTripsThroughZsh asks a clean zsh to print the arguments it
// reads from rendered text and checks they match the literal tokens.
func TestQuoteRoundTripsThroughZsh(t *testing.T) {
	zshPath, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh not installed")
	}
	isolateShellEnv(t)

	tokens := []string{
		".", "-name", "*.go", "Bob's notes.txt", "it's", "'", "", "$HOME",
		"~/x", "=ls", "#x", "{a,b}", "a;b", "`id`", `a\b`, "!x", "café",
		"[ab].c", "*(.)", "a=b", "--output=my file",
		"a\tb", "-7", "+7",
	}
	rendered := make([]string, len(tokens))
	for i, tok := range tokens {
		rendered[i] = Quote(tok)
	}
	script := "print -rN -- " + strings.Join(rendered, " ")

	cmd := exec.Command(zshPath, "-f", "-c", script)
	cmd.Dir = t.TempDir()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("zsh -f -c %q: %v", script, err)
	}
	got := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if len(got) != len(tokens) {
		t.Fatalf("zsh read %d arguments, want %d: %q", len(got), len(tokens), got)
	}
	for i := range tokens {
		if got[i] != tokens[i] {
			t.Errorf("argument %d: zsh read %q from %s, want %q", i, got[i], rendered[i], tokens[i])
		}
	}
}

// isolateShellEnv points HOME, ZDOTDIR, XDG bases, PATH and MANPATH at
// empty temporary directories so a spawned shell reads nothing personal.
func isolateShellEnv(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, key := range []string{
		"HOME", "ZDOTDIR", "XDG_CONFIG_HOME", "XDG_CACHE_HOME",
		"XDG_DATA_HOME", "XDG_STATE_HOME", "PATH", "MANPATH",
	} {
		t.Setenv(key, dir)
	}
}

// unquoteWord decodes the subset of Zsh syntax Quote emits: bare safe
// bytes, single-quoted runs and \' escapes. It fails on anything that
// would not read back as exactly one literal word, such as a bare space.
func unquoteWord(s string) (string, error) {
	if s == "" {
		return "", errors.New("empty text is no word at all")
	}
	var b bytes.Buffer
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == '\'':
			end := strings.IndexByte(s[i+1:], '\'')
			if end < 0 {
				return "", errors.New("unterminated single quote")
			}
			b.WriteString(s[i+1 : i+1+end])
			i += end + 2
		case c == '\\':
			if i+1 >= len(s) || s[i+1] != '\'' {
				return "", errors.New("backslash outside quotes escapes something other than a quote")
			}
			b.WriteByte('\'')
			i += 2
		case isSafeByte(c):
			b.WriteByte(c)
			i++
		default:
			return "", errors.New("bare byte " + strings.TrimSpace(string(c)) + " outside quotes")
		}
	}
	return b.String(), nil
}
