package config

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// keyNotations covers every supported form of bindkey notation and its
// edge cases. The expected bytes were read back from Zsh 5.9.
var keyNotations = []struct {
	notation string
	want     string
}{
	{"^Xo", "\x18o"},
	{"^xo", "\x18o"},
	{`\C-xo`, "\x18o"},
	{`\C-Xo`, "\x18o"},
	{`\Cx`, "\x18"},
	{"^@", "\x00"},
	{"^?", "\x7f"},
	{`\C-?`, "\x7f"},
	{"^[", "\x1b"},
	{"^[[A", "\x1b[A"},
	{"^1", "\x11"},
	{"^^", "\x1e"},
	{"^^x", "\x1ex"},
	{`\C-^`, "\x1e"},
	{`^\C-x`, "\x18"},
	{`\C-\C-x`, "\x18"},
	{`\M-x`, "\xf8"},
	{`\Mx`, "\xf8"},
	{`\M-\M-x`, "\xf8"},
	{`\M-\C-x`, "\x98"},
	{`\C-\M-x`, "\x98"},
	{`\M-^?`, "\xff"},
	{`^\M-?`, "\x9f"},
	{`\M-\e`, "\x9b"},
	{`\e`, "\x1b"},
	{`\E`, "\x1b"},
	{`^\e`, "\x1b"},
	{`\a\b\f\n\r\t\v`, "\a\b\f\n\r\t\v"},
	{`\\`, `\`},
	{`^\\`, "\x1c"},
	{`\0`, "\x00"},
	{`\09`, "\x009"},
	{`\177`, "\x7f"},
	{`\1234`, "S4"},
	{`\777`, "\xff"},
	{`\8`, "8"},
	{`\x41`, "A"},
	{`\x7F`, "\x7f"},
	{`\x4`, "\x04"},
	{`\x414`, "A4"},
	{`\x`, "\x00"},
	{`\xg`, "\x00g"},
	{`\x0x`, "\x00x"},
	{`\x-4`, "\xfc"},
	{`\x-41`, "\xfc1"},
	{`\x-f`, "\xf1"},
	{`\x+4`, "\x04"},
	{`\x-`, "\x00"},
	{`\x--`, "\x00-"},
	{`\u-41`, "\x00-41"},
	{`^\x41`, "\x01"},
	{`\M-\x41`, "\xc1"},
	{`\u0041`, "A"},
	{`\U00000041`, "A"},
	{`\u00e9`, "\xc3\xa9"},
	{`\u12345`, "\xe1\x88\xb45"},
	{`\u7fg`, "\x7fg"},
	{`\ux`, "\x00x"},
	{`^\u0041b`, "A\x02"},
	{`\q`, "q"},
	{`\c`, "c"},
	{`\-`, "-"},
	{`a\`, `a\`},
	{"a^", "a^"},
	{"x^", "x^"},
	{`a\C-`, "a"},
	{`\C`, ""},
	{`\M-`, ""},
}

func TestKeySequence(t *testing.T) {
	for _, tc := range keyNotations {
		if got := (Key{tc.notation}).sequence(); got != tc.want {
			t.Errorf("sequence(%s) = %q, want %q", tc.notation, got, tc.want)
		}
	}
}

func TestSameSequence(t *testing.T) {
	same := [][2]string{{"^Xo", `\C-xo`}, {"^xo", "^Xo"}, {"^[", `\e`}, {`\M-x`, `\370`}, {"^?", `\x7f`}}
	for _, p := range same {
		if !(Key{p[0]}).SameSequence(Key{p[1]}) {
			t.Errorf("%s and %s should be the same key", p[0], p[1])
		}
	}
	distinct := [][2]string{{"^Xo", "^Xx"}, {"^Xo", "^X^O"}, {`\M-x`, `\ex`}, {"", ""}, {"^Xo", ""}, {`\C`, ""}}
	for _, p := range distinct {
		if (Key{p[0]}).SameSequence(Key{p[1]}) {
			t.Errorf("%q and %q should not be the same key", p[0], p[1])
		}
	}
}

// TestKeySequenceMatchesZsh binds each notation in a clean zsh, then
// binds the decoded bytes spelled as \xNN escapes in a fresh keymap, and
// checks that bindkey -L lists the same binding for both.
func TestKeySequenceMatchesZsh(t *testing.T) {
	zshPath, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh not installed")
	}
	const script = `
while (( $# )); do
  bindkey -N t; bindkey -M t -- "$1" self-insert; a=$(bindkey -M t -L)
  bindkey -N t; bindkey -M t -- "$2" self-insert; b=$(bindkey -M t -L)
  [[ $a == $b ]] && print -r -- "ok $1" || print -r -- "differ $1: $a vs $b"
  shift 2
done`
	args := []string{"-f", "-c", script, "zsh"}
	checked := 0
	for _, tc := range keyNotations {
		if tc.want == "" {
			continue // bindkey refuses an empty sequence
		}
		var hex strings.Builder
		for i := 0; i < len(tc.want); i++ {
			fmt.Fprintf(&hex, `\x%02x`, tc.want[i])
		}
		args = append(args, tc.notation, hex.String())
		checked++
	}
	cmd := exec.Command(zshPath, args...)
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"HOME=" + t.TempDir(), "PATH=" + t.TempDir(), "LC_ALL=C.UTF-8"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("zsh: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != checked {
		t.Fatalf("zsh checked %d notations, want %d:\n%s", len(lines), checked, out)
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "ok ") {
			t.Error(line)
		}
	}
}
