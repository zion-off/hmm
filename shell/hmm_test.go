package shell

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"hmm/internal/ptyhelp"
)

const (
	timeout    = 10 * time.Second
	pickKey    = "\x18o" // Ctrl+X o, the default hmm-pick key
	explainKey = "\x18x" // Ctrl+X x, the default hmm-explain key
	dumpKey    = "\x18d" // Ctrl+X d, bound to the test's dump widget
	backward   = "\x02"  // Ctrl+B, backward-char in the emacs keymap
)

// fakeHMM is a stand-in for the hmm binary. It records each call's argv
// and stdin under dir and replies with canned stdout and exit statuses.
type fakeHMM struct {
	t   *testing.T
	dir string
}

// fakeScript identifies the call as bindings, pick or explain, records it
// and replies with the files the test prepared for that mode. A live pick
// counts as a pick unless the test prepared a reply for "live", and a
// live explain counts as an explain unless it prepared one for
// "explainlive".
const fakeScript = `#!/bin/sh
dir=$HMM_FAKE_DIR
case "$#:$1:$2:$3" in
1:widget::) mode=pick ;;
2:widget:--live:) if [ -f "$dir/live.status" ]; then mode=live; else mode=pick; fi ;;
2:widget:--bindings:) mode=bindings ;;
2:widget:--explain:) mode=explain ;;
3:widget:--explain:--live) if [ -f "$dir/explainlive.status" ]; then mode=explainlive; else mode=explain; fi ;;
*) mode=unexpected ;;
esac
printf '%s\n' "$mode" >> "$dir/calls"
for arg in "$@"; do printf '%s\0' "$arg"; done > "$dir/$mode.argv"
if [ "$mode" != bindings ]; then /bin/cat > "$dir/$mode.stdin"; fi
: > "$dir/$mode.started"
if [ -f "$dir/$mode.sleep" ]; then /bin/sleep 10; fi
if [ -f "$dir/$mode.stdout" ]; then /bin/cat "$dir/$mode.stdout"; fi
if [ -f "$dir/$mode.stderr" ]; then /bin/cat "$dir/$mode.stderr" >&2; fi
status=0
if [ -f "$dir/$mode.status" ]; then read -r status < "$dir/$mode.status"; fi
exit "$status"
`

// newFakeHMM installs the fake as hmm in bin.
func newFakeHMM(t *testing.T, bin string) *fakeHMM {
	t.Helper()
	fake := &fakeHMM{t: t, dir: t.TempDir()}
	writeFile(t, filepath.Join(bin, "hmm"), fakeScript, 0o755)
	return fake
}

// reply makes the next calls in mode print stdout and exit with status.
func (f *fakeHMM) reply(mode, stdout string, status int) {
	f.t.Helper()
	writeFile(f.t, filepath.Join(f.dir, mode+".stdout"), stdout, 0o644)
	writeFile(f.t, filepath.Join(f.dir, mode+".status"), strconv.Itoa(status)+"\n", 0o644)
}

// hang makes calls in mode sleep before replying, until interrupted.
func (f *fakeHMM) hang(mode string) {
	f.t.Helper()
	writeFile(f.t, filepath.Join(f.dir, mode+".sleep"), "", 0o644)
}

// calls lists the modes of every call so far, in order.
func (f *fakeHMM) calls() []string {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.dir, "calls"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		f.t.Fatalf("read fake calls: %v", err)
	}
	return strings.Fields(string(data))
}

// recorded returns what the last call in mode received as argv
// (NUL-terminated) and stdin.
func (f *fakeHMM) recorded(mode string) (argv, stdin string) {
	f.t.Helper()
	return readFile(f.t, filepath.Join(f.dir, mode+".argv")), readFile(f.t, filepath.Join(f.dir, mode+".stdin"))
}

// waitStarted waits until a call in mode has recorded its input.
func (f *fakeHMM) waitStarted(mode string) {
	f.t.Helper()
	waitForFile(f.t, filepath.Join(f.dir, mode+".started"), func([]byte) bool { return true })
}

// session is an interactive zsh -f in a pseudoterminal.
type session struct {
	t    *testing.T
	term *ptyhelp.Terminal
	dir  string // test files: setup script, captured output, dumps
	home string
	seq  int
}

// testSetup sets a plain prompt and binds a widget that writes LBUFFER,
// NUL, RBUFFER, NUL, CURSOR, NUL to $HMMTEST_DIR/dump.
const testSetup = `PS1='%# '
_hmmtest_dump() {
  print -rn -- "$LBUFFER"$'\0'"$RBUFFER"$'\0'"$CURSOR"$'\0' >| $HMMTEST_DIR/dump
}
zle -N _hmmtest_dump
bindkey '^Xd' _hmmtest_dump
`

// startZsh starts zsh -f with PATH holding only bin. Install a fake hmm
// in bin first, or leave bin empty to test a missing binary.
func startZsh(t *testing.T, bin string, fake *fakeHMM) *session {
	t.Helper()
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "setup.zsh"), testSetup, 0o644)
	env := ptyhelp.IsolatedEnv(t, bin)
	env = append(env, "HMMTEST_DIR="+dir)
	if fake != nil {
		env = append(env, "HMM_FAKE_DIR="+fake.dir)
	}
	cmd := exec.Command(zsh, "-f")
	cmd.Env = env
	cmd.Dir = dir
	s := &session{t: t, dir: dir, home: envValue(env, "HOME")}
	s.term = ptyhelp.Start(t, cmd, ptyhelp.Size{Rows: 24, Cols: 100})
	s.exec("source $HMMTEST_DIR/setup.zsh")
	return s
}

// exec types line at the prompt, presses Enter and waits for it to finish.
func (s *session) exec(line string) {
	s.t.Helper()
	s.seq++
	// The quotes keep the typed line's echo from matching the marker.
	s.term.Send(fmt.Sprintf("%s; print -r -- HMMTEST''%d.\r", line, s.seq))
	s.term.WaitFor(fmt.Sprintf("HMMTEST%d.", s.seq), timeout)
}

// capture runs line at the prompt and returns its stdout and stderr.
func (s *session) capture(line string) string {
	s.t.Helper()
	s.exec("{ " + line + "; } >| $HMMTEST_DIR/out 2>&1")
	return readFile(s.t, filepath.Join(s.dir, "out"))
}

// sourceWidget sources shell/hmm.zsh from this checkout.
func (s *session) sourceWidget() {
	s.t.Helper()
	script, err := filepath.Abs("hmm.zsh")
	if err != nil {
		s.t.Fatalf("locate hmm.zsh: %v", err)
	}
	if strings.ContainsRune(script, '\'') {
		s.t.Skipf("checkout path %q contains a single quote", script)
	}
	s.exec("source '" + script + "'")
}

// binding returns the widget key is bound to in the main keymap.
func (s *session) binding(key string) string {
	s.t.Helper()
	out := strings.TrimSpace(s.capture("bindkey -M main -- '" + key + "'"))
	fields := strings.Fields(out)
	if len(fields) != 2 || fields[0] != `"`+key+`"` {
		s.t.Fatalf("unexpected bindkey output for %s: %q", key, out)
	}
	return fields[1]
}

// keysFor lists the main keymap bindings that point at widget.
func (s *session) keysFor(widget string) []string {
	s.t.Helper()
	out := s.capture(`print -rl -- ${(M)${(f)"$(bindkey -M main)"}:#* ` + widget + `}`)
	var keys []string
	for _, entry := range strings.Split(strings.TrimRight(out, "\r\n"), "\n") {
		if key, ok := strings.CutSuffix(entry, " "+widget); ok {
			keys = append(keys, key)
		}
	}
	return keys
}

// line is the edit buffer split at the cursor, as ZLE reports it.
type line struct {
	left, right string
	cursor      int // in characters
}

// enter types left then right and moves the cursor back to between them.
func (s *session) enter(left, right string) {
	s.t.Helper()
	s.term.Send(left + right + strings.Repeat(backward, utf8.RuneCountInString(right)))
}

// dump reports the edit buffer and cursor after all keys sent so far.
func (s *session) dump() line {
	s.t.Helper()
	path := filepath.Join(s.dir, "dump")
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.t.Fatalf("remove old dump: %v", err)
	}
	s.term.Send(dumpKey)
	data := waitForFile(s.t, path, func(data []byte) bool { return bytes.Count(data, []byte{0}) == 3 })
	fields := strings.Split(string(data), "\x00")
	cursor, err := strconv.Atoi(fields[2])
	if err != nil {
		s.t.Fatalf("dump cursor %q: %v", fields[2], err)
	}
	return line{left: fields[0], right: fields[1], cursor: cursor}
}

func (s *session) wantLine(want line) {
	s.t.Helper()
	if got := s.dump(); got != want {
		s.t.Fatalf("line = %+v, want %+v\noutput:\n%s", got, want, s.term.Output())
	}
}

// untouched is the line a widget must leave alone: left, right and a
// cursor between them.
func untouched(left, right string) line {
	return line{left: left, right: right, cursor: utf8.RuneCountInString(left)}
}

func waitForFile(t *testing.T, path string, complete func([]byte) bool) []byte {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		data, err := os.ReadFile(path)
		if err == nil && complete(data) {
			return data
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("read %s: %v", path, err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func writeFile(t *testing.T, path, content string, mode fs.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func envValue(env []string, name string) string {
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, name+"="); ok {
			return value
		}
	}
	return ""
}

// withFake starts zsh with the fake hmm first on PATH and the given
// --bindings reply, then sources the widget.
func withFake(t *testing.T, bindings string, status int) (*session, *fakeHMM) {
	t.Helper()
	bin := t.TempDir()
	fake := newFakeHMM(t, bin)
	fake.reply("bindings", bindings, status)
	s := startZsh(t, bin, fake)
	s.sourceWidget()
	return s, fake
}

func TestScriptSyntax(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	if out, err := exec.Command(zsh, "-n", "hmm.zsh").CombinedOutput(); err != nil {
		t.Fatalf("zsh -n hmm.zsh: %v\n%s", err, out)
	}
}

func TestDefaultKeysBound(t *testing.T) {
	s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
	if got := s.binding("^Xo"); got != "hmm-pick" {
		t.Errorf("^Xo = %s, want hmm-pick", got)
	}
	if got := s.binding("^Xx"); got != "hmm-explain" {
		t.Errorf("^Xx = %s, want hmm-explain", got)
	}
	if got := fake.calls(); len(got) != 1 || got[0] != "bindings" {
		t.Errorf("calls = %q, want one bindings call", got)
	}
}

func TestDefaultKeysWithCompinit(t *testing.T) {
	bin := t.TempDir()
	fake := newFakeHMM(t, bin)
	fake.reply("bindings", "^Xo\x00^Xx\x00", 0)
	s := startZsh(t, bin, fake)
	if out := s.capture("autoload -Uz compinit && compinit -D -u && print -r -- loaded"); !strings.Contains(out, "loaded") {
		t.Skipf("compinit is unavailable: %q", out)
	}
	help := s.binding("^Xh")
	s.sourceWidget()
	if got := s.binding("^Xo"); got != "hmm-pick" {
		t.Errorf("^Xo = %s, want hmm-pick", got)
	}
	if got := s.binding("^Xx"); got != "hmm-explain" {
		t.Errorf("^Xx = %s, want hmm-explain", got)
	}
	if got := s.binding("^Xh"); got != help {
		t.Errorf("^Xh = %s after sourcing, want %s", got, help)
	}
}

func TestConfiguredKeys(t *testing.T) {
	s, fake := withFake(t, "^Kp\x00^Ke\x00", 0)
	if got := s.keysFor("hmm-pick"); len(got) != 1 || got[0] != `"^Kp"` {
		t.Errorf("hmm-pick keys = %q, want only ^Kp", got)
	}
	if got := s.keysFor("hmm-explain"); len(got) != 1 || got[0] != `"^Ke"` {
		t.Errorf("hmm-explain keys = %q, want only ^Ke", got)
	}
	fake.reply("pick", "-i \n", 0)
	s.enter("grep ", "")
	s.term.Send("\x0bp")
	s.wantLine(untouched("grep -i ", ""))
}

func TestEmptyKeyLeavesWidgetUnbound(t *testing.T) {
	s, _ := withFake(t, "\x00^Xx\x00", 0)
	if got := s.keysFor("hmm-pick"); len(got) != 0 {
		t.Errorf("hmm-pick keys = %q, want none", got)
	}
	if got := s.keysFor("hmm-explain"); len(got) != 1 || got[0] != `"^Xx"` {
		t.Errorf("hmm-explain keys = %q, want only ^Xx", got)
	}
}

func TestBindingsFallBackToDefaults(t *testing.T) {
	for _, tc := range []struct {
		name     string
		bindings string
		status   int
	}{
		{"failing call", "^Kp\x00^Ke\x00", 1},
		{"one field", "^Kp\x00", 0},
		{"missing final delimiter", "^Kp\x00^Ke", 0},
		{"extra field", "^Kp\x00^Ke\x00^Kq\x00", 0},
		{"newline delimiters", "^Kp\n^Ke\n", 0},
		{"no output", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := withFake(t, tc.bindings, tc.status)
			if got := s.keysFor("hmm-pick"); len(got) != 1 || got[0] != `"^Xo"` {
				t.Errorf("hmm-pick keys = %q, want only ^Xo", got)
			}
			if got := s.keysFor("hmm-explain"); len(got) != 1 || got[0] != `"^Xx"` {
				t.Errorf("hmm-explain keys = %q, want only ^Xx", got)
			}
		})
	}
}

func TestMissingBinary(t *testing.T) {
	s := startZsh(t, t.TempDir(), nil)
	s.sourceWidget()
	if got := s.binding("^Xo"); got != "hmm-pick" {
		t.Errorf("^Xo = %s, want hmm-pick", got)
	}
	if got := s.binding("^Xx"); got != "hmm-explain" {
		t.Errorf("^Xx = %s, want hmm-explain", got)
	}
	for _, key := range []string{pickKey, explainKey} {
		s.enter("grep é ", "'ü'")
		s.term.Send(key)
		s.term.WaitFor("hmm: command not found in PATH", timeout)
		s.wantLine(untouched("grep é ", "'ü'"))
		s.term.Send("\x15") // Ctrl+U clears the line for the next key
	}
}

func TestReSourcingAfterKeyChange(t *testing.T) {
	s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
	// A key the user rebinds no longer points at hmm and must survive.
	s.exec("bindkey '^Xx' beep")
	fake.reply("bindings", "^Kp\x00^Ke\x00", 0)
	s.sourceWidget()
	s.sourceWidget()
	if got := s.keysFor("hmm-pick"); len(got) != 1 || got[0] != `"^Kp"` {
		t.Errorf("hmm-pick keys = %q, want only ^Kp", got)
	}
	if got := s.keysFor("hmm-explain"); len(got) != 1 || got[0] != `"^Ke"` {
		t.Errorf("hmm-explain keys = %q, want only ^Ke", got)
	}
	if got := s.binding("^Xx"); got != "beep" {
		t.Errorf("^Xx = %s, want the user's beep", got)
	}
	fake.reply("bindings", "^Xo\x00\x00", 0)
	s.sourceWidget()
	if got := s.keysFor("hmm-pick"); len(got) != 1 || got[0] != `"^Xo"` {
		t.Errorf("hmm-pick keys = %q, want only ^Xo", got)
	}
	if got := s.keysFor("hmm-explain"); len(got) != 0 {
		t.Errorf("hmm-explain keys = %q, want none", got)
	}
}

func TestPickSendsBothHalves(t *testing.T) {
	s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
	fake.reply("pick", "", 130)
	s.enter("grep -i 日本 ", `"TODO" ./sr ü`)
	s.term.Send(pickKey)
	s.dump()
	argv, stdin := fake.recorded("pick")
	if argv != "widget\x00--live\x00" {
		t.Errorf("argv = %q, want widget --live", argv)
	}
	if want := "grep -i 日本 \x00\"TODO\" ./sr ü\x00"; stdin != want {
		t.Errorf("stdin = %q, want %q", stdin, want)
	}
}

// When the terminal can't report the cursor, the live run exits 75 before
// drawing anything and the widget runs hmm again without the preview.
func TestPickFallsBackWithoutLivePreview(t *testing.T) {
	s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
	fake.reply("live", "", 75)
	fake.reply("pick", "-i \n", 0)
	s.enter("grep ", "")
	s.term.Send(pickKey)
	s.wantLine(untouched("grep -i ", ""))
	if got := fake.calls(); !slices.Equal(got, []string{"bindings", "live", "pick"}) {
		t.Errorf("calls = %q, want bindings, live, then pick", got)
	}
	if argv, _ := fake.recorded("pick"); argv != "widget\x00" {
		t.Errorf("fallback argv = %q, want only widget", argv)
	}
}

func TestPickAppliesResult(t *testing.T) {
	for _, tc := range []struct {
		name        string
		left, right string
		stdout      string
		wantLeft    string
	}{
		{"end of line", "grep ", "", "-i \n", "grep -i "},
		{"before quoted text", "grep -i ", `"TODO" ./src`, "-n \n", "grep -i -n "},
		{"value", "find . -type f ", "", "-mtime -7 \n", "find . -type f -mtime -7 "},
		{"trailing spaces", "grep", " x", " -i   \n", "grep -i   "},
		{"non-ASCII", "grep 'é日本' ", "'ü ñ' ./données", "-i \n", "grep 'é日本' -i "},
		{"before the first operand", "grep x", " y", "1\x1f-i \n", "grep -i x"},
		{"before a non-ASCII operand", "grep é日本", "", "8\x1f-i \n", "grep -i é日本"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
			fake.reply("pick", tc.stdout, 0)
			s.enter(tc.left, tc.right)
			s.term.Send(pickKey)
			s.wantLine(untouched(tc.wantLeft, tc.right))
			if got := fake.calls(); len(got) != 2 || got[1] != "pick" {
				t.Errorf("calls = %q, want bindings then one pick", got)
			}
		})
	}
}

// The step back is a byte count, so a locale that doesn't read UTF-8
// still splits the line between characters.
func TestPickStepsBackInBytesInTheCLocale(t *testing.T) {
	s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
	fake.reply("pick", "8\x1f-i \n", 0)
	// A C-locale terminal can't type non-ASCII text, so the line is
	// pushed into the editor as raw bytes.
	s.exec(`export LC_ALL=C; print -z $'grep \xc3\xa9\xe6\x97\xa5\xe6\x9c\xac'`)
	s.term.Send(pickKey)
	const left = "grep -i é日本"
	s.wantLine(line{left: left, cursor: len(left)}) // the C locale counts bytes
}

func TestPickLeavesLineOnFailure(t *testing.T) {
	const left, right = "grep -i é ", `"TODO" ./日本`
	for _, tc := range []struct {
		name   string
		stdout string
		status int
	}{
		{"cancel", "", 130},
		{"cancel with output", "-n \n", 130},
		{"failure", "-n \n", 1},
		{"empty output", "", 0},
		{"empty insertion", "\n", 0},
		{"multi-line", "-n\n-v \n", 0},
		{"missing final newline", "-n ", 0},
		{"two final newlines", "-n \n\n", 0},
		{"NUL in result", "-n\x00-v \n", 0},
		{"step back past the line", "99\x1f-n \n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
			fake.reply("pick", tc.stdout, tc.status)
			s.enter(left, right)
			s.term.Send(pickKey)
			s.wantLine(untouched(left, right))
			if got := fake.calls(); len(got) != 2 || got[1] != "pick" {
				t.Errorf("calls = %q, want bindings then one pick", got)
			}
		})
	}
}

// hmm prefixes its own messages; the widget shows them once, not as
// "hmm: hmm: ...". The widget captures stderr with mktemp and head, so
// this test puts them on the otherwise empty PATH.
func TestPickShowsHmmErrorsWithOnePrefix(t *testing.T) {
	bin := t.TempDir()
	fake := newFakeHMM(t, bin)
	fake.reply("bindings", "^Xo\x00^Xx\x00", 0)
	for _, tool := range []string{"mktemp", "head", "rm"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Skipf("%s is not installed", tool)
		}
		if err := os.Symlink(path, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	s := startZsh(t, bin, fake)
	s.sourceWidget()
	fake.reply("pick", "", 1)
	writeFile(t, filepath.Join(fake.dir, "pick.stderr"), "hmm: no manual for grep\n", 0o644)
	s.enter("grep ", "")
	s.term.Send(pickKey)
	s.term.WaitFor("no manual for grep", timeout)
	s.wantLine(untouched("grep ", ""))
	if strings.Contains(s.term.Output(), "hmm: hmm:") {
		t.Fatal("the widget repeated hmm's prefix")
	}
}

func TestPickInterrupted(t *testing.T) {
	const left, right = "grep -i é ", `"TODO" ./日本`
	s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
	fake.reply("pick", "-n \n", 0)
	fake.hang("pick")
	s.enter(left, right)
	s.term.Send(pickKey)
	fake.waitStarted("pick")
	s.term.Send("\x03")
	s.wantLine(untouched(left, right))
}

func TestPickEmptyLineShowsHint(t *testing.T) {
	for _, tc := range []struct{ name, left, right string }{
		{"empty", "", ""},
		{"blank", "  ", " "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
			fake.reply("pick", "-i \n", 0)
			s.enter(tc.left, tc.right)
			s.term.Send(pickKey)
			s.term.WaitFor("hmm: type a command first", timeout)
			s.wantLine(untouched(tc.left, tc.right))
			if got := fake.calls(); len(got) != 1 {
				t.Errorf("calls = %q, want only the bindings call", got)
			}
		})
	}
}

func TestPickPersistsNothing(t *testing.T) {
	s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
	fake.reply("pick", "-i \n", 0)
	s.enter("grep ", "secret")
	s.term.Send(pickKey)
	s.dump()
	err := filepath.WalkDir(s.home, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			t.Errorf("widget left a file in HOME: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk HOME: %v", err)
	}
}

func TestExplainNeverInserts(t *testing.T) {
	const left, right = "grep -i 日本 ", `"TODO" ./é`
	for _, tc := range []struct {
		name   string
		stdout string
		status int
	}{
		{"close", "-n \n", 0},
		{"cancel", "-n \n", 130},
		{"failure", "-n \n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
			fake.reply("explain", tc.stdout, tc.status)
			s.enter(left, right)
			s.term.Send(explainKey)
			s.wantLine(untouched(left, right))
			argv, stdin := fake.recorded("explain")
			if argv != "widget\x00--explain\x00--live\x00" {
				t.Errorf("argv = %q, want widget --explain --live", argv)
			}
			if want := left + "\x00" + right + "\x00"; stdin != want {
				t.Errorf("stdin = %q, want %q", stdin, want)
			}
		})
	}
}

// When the marks can't go under the line, the live run exits 75 before
// drawing anything and the widget runs hmm again below the line.
func TestExplainFallsBackWithoutMarks(t *testing.T) {
	const left, right = "grep -i ", "TODO"
	s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
	fake.reply("explainlive", "", 75)
	fake.reply("explain", "", 0)
	s.enter(left, right)
	s.term.Send(explainKey)
	s.wantLine(untouched(left, right))
	if got := fake.calls(); !slices.Equal(got, []string{"bindings", "explainlive", "explain"}) {
		t.Errorf("calls = %q, want bindings, explainlive, then explain", got)
	}
	if argv, _ := fake.recorded("explain"); argv != "widget\x00--explain\x00" {
		t.Errorf("fallback argv = %q, want widget --explain", argv)
	}
}

func TestExplainInterrupted(t *testing.T) {
	const left, right = "grep -i 日本 ", `"TODO" ./é`
	s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
	fake.reply("explain", "-n \n", 0)
	fake.hang("explain")
	s.enter(left, right)
	s.term.Send(explainKey)
	fake.waitStarted("explain")
	s.term.Send("\x03")
	s.wantLine(untouched(left, right))
}

func TestExplainEmptyLineShowsHint(t *testing.T) {
	s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
	s.term.Send(explainKey)
	s.term.WaitFor("hmm: type a command first", timeout)
	s.wantLine(untouched("", ""))
	if got := fake.calls(); len(got) != 1 {
		t.Errorf("calls = %q, want only the bindings call", got)
	}
}

func TestWidgetsDeclineShellDefinedCommands(t *testing.T) {
	const right = "-name '*.go'"
	const function = `find() { command find /etc "$@"; }`
	for _, def := range []struct {
		name, setup, word, kind string
	}{
		{"alias", "alias find='find /etc'", "find", "alias"},
		{"global alias", "alias -g find='find /etc'", "find", "alias"},
		{"function", function, "find", "function"},
		// Quoting stops alias expansion but not a function call.
		{"escaped function", function, `\find`, "function"},
		{"quoted function", function, `f\ind`, "function"},
	} {
		left := def.word + " . "
		for _, widget := range []struct{ name, key string }{
			{"pick", pickKey},
			{"explain", explainKey},
		} {
			t.Run(def.name+"/"+widget.name, func(t *testing.T) {
				s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
				fake.reply("pick", "-type f \n", 0)
				fake.reply("explain", "", 0)
				s.exec(def.setup)
				s.enter(left, right)
				s.term.Send(widget.key)
				s.term.WaitFor("hmm: "+def.word+" is a shell "+def.kind+"; hmm works with external commands", timeout)
				s.wantLine(untouched(left, right))
				if got := fake.calls(); len(got) != 1 || got[0] != "bindings" {
					t.Errorf("calls = %q, want only the bindings call", got)
				}
			})
		}
	}
}

// An escaped command word bypasses an alias, so the line runs the
// external command and the widgets treat it as one.
func TestWidgetsAcceptAnEscapedAliasName(t *testing.T) {
	const left, right = `\find . `, "-name '*.go'"
	s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
	fake.reply("pick", "-type f \n", 0)
	s.exec("alias find='find /etc'")
	s.enter(left, right)
	s.term.Send(pickKey)
	s.wantLine(untouched(left+"-type f ", right))
	if got := fake.calls(); len(got) != 2 || got[1] != "pick" {
		t.Errorf("calls = %q, want bindings, pick", got)
	}
}

func TestWidgetsRunHMMForExternalCommands(t *testing.T) {
	const left, right = "find . ", "-name '*.go'"
	s, fake := withFake(t, "^Xo\x00^Xx\x00", 0)
	fake.reply("pick", "-type f \n", 0)
	fake.reply("explain", "", 0)
	// Definitions for other names leave find an external command.
	s.exec("alias ll='ls -l'; greet() { print hello; }")
	s.enter(left, right)
	s.term.Send(pickKey)
	s.wantLine(untouched(left+"-type f ", right))
	s.term.Send(explainKey)
	s.wantLine(untouched(left+"-type f ", right))
	if got := fake.calls(); len(got) != 3 || got[1] != "pick" || got[2] != "explain" {
		t.Errorf("calls = %q, want bindings, pick, explain", got)
	}
}
