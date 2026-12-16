package picker

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"hmm/internal/ptyhelp"
)

// The PTY tests re-run this test binary as a small entry point: it opens
// the controlling terminal the way cmd/hmm does, runs one picker session
// on it, records the outcome in a file, and then reads one line from the
// terminal so the test can check that echo and line editing came back.
const (
	helperEnv = "HMM_PICKER_PTY_HELPER"
	resultEnv = "HMM_PICKER_PTY_RESULT"
	timeout   = 10 * time.Second
)

func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) != "" {
		os.Exit(runHelper())
	}
	os.Exit(m.Run())
}

func runHelper() int {
	in, err := os.OpenFile("/dev/tty", os.O_RDONLY, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open tty input:", err)
		return 2
	}
	out, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open tty output:", err)
		return 2
	}
	fmt.Fprint(out, "recent output\n")
	doc := grepDoc()
	res, err := Run(context.Background(), Session{
		Mode: ModeStandalone, Command: "grep", Doc: &doc, Fuzzy: true,
		Render: testRender, Input: in, Output: out,
	})
	record := ""
	switch {
	case err != nil:
		record = "error:" + err.Error()
	case res.Outcome == OutcomeAccepted:
		record = "accepted:" + res.Text
	case res.Outcome == OutcomeCancelled:
		record = "cancelled"
	case res.Outcome == OutcomeNoSource:
		record = "nosource"
	}
	if err := os.WriteFile(os.Getenv(resultEnv), []byte(record), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "write result:", err)
		return 2
	}
	_ = in.Close()

	// The terminal must be back in its normal mode: typed text echoes and
	// arrives a line at a time.
	again, err := os.OpenFile("/dev/tty", os.O_RDONLY, 0)
	if err != nil {
		return 2
	}
	fmt.Fprint(out, "SHELL> ")
	line, _ := bufio.NewReader(again).ReadString('\n')
	fmt.Fprintf(out, "restored:%s\n", strings.TrimRight(line, "\r\n"))
	return 0
}

type session struct {
	term    *ptyhelp.Terminal
	stdout  string
	result  string
	size    ptyhelp.Size
	resizes []resizeAt
}

// resizeAt records where in the output stream the terminal changed size,
// so the emulated screen applies it at the same point.
type resizeAt struct {
	offset int
	size   ptyhelp.Size
}

func startSession(t *testing.T, size ptyhelp.Size) *session {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s := &session{stdout: filepath.Join(dir, "stdout"), result: filepath.Join(dir, "result"), size: size}
	stdout, err := os.Create(s.stdout)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdout.Close() })
	cmd := exec.Command(exe, "-test.run=^$")
	cmd.Env = append(ptyhelp.IsolatedEnv(t), helperEnv+"=1", resultEnv+"="+s.result, "NO_COLOR=1")
	cmd.Stdout = stdout
	s.term = ptyhelp.Start(t, cmd, size)
	return s
}

func (s *session) resize(size ptyhelp.Size) {
	s.resizes = append(s.resizes, resizeAt{offset: len(s.term.Output()), size: size})
	s.term.Resize(size)
}

// screen replays everything written so far into an emulated terminal.
func (s *session) screen() *ptyhelp.VT {
	out := s.term.Output()
	v := ptyhelp.NewVT(int(s.size.Rows), int(s.size.Cols))
	pos := 0
	for _, r := range s.resizes {
		v.Write(out[pos:r.offset])
		v.Resize(int(r.size.Rows), int(r.size.Cols))
		pos = r.offset
	}
	v.Write(out[pos:])
	return v
}

// waitScreen waits until the emulated screen satisfies ok.
func (s *session) waitScreen(t *testing.T, what string, ok func(*ptyhelp.VT) bool) *ptyhelp.VT {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		v := s.screen()
		if ok(v) {
			return v
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; screen:\n%s\nunhandled controls: %v", what, v.Text(), v.Unknown())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (s *session) waitText(t *testing.T, text string) *ptyhelp.VT {
	t.Helper()
	return s.waitScreen(t, strconv.Quote(text), func(v *ptyhelp.VT) bool { return strings.Contains(v.Text(), text) })
}

// finish checks the recorded outcome, that the terminal echoes a line in
// its restored mode, that the picker left no text behind, and that nothing
// reached process stdout. Unless the terminal shrank, the output printed
// before the session must still be visible.
func (s *session) finish(t *testing.T, want string) {
	t.Helper()
	s.waitText(t, "SHELL>")
	got, err := os.ReadFile(s.result)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("outcome = %q, want %q; screen:\n%s", got, want, s.screen().Text())
	}
	s.term.Send("echo check\r")
	v := s.waitText(t, "restored:echo check")
	if err := s.term.Wait(timeout); err != nil {
		t.Fatalf("helper exit: %v; screen:\n%s", err, v.Text())
	}
	screen := v.Text()
	if len(s.resizes) == 0 {
		mustContain(t, screen, "recent output")
	}
	mustContain(t, screen, "SHELL> echo check") // echoed by the terminal itself
	for _, leftover := range []string{"Search:", "tab select", "Result:", "Custom:"} {
		mustNotContain(t, screen, leftover)
	}
	if len(v.Unknown()) > 0 {
		t.Logf("unhandled controls: %v", v.Unknown())
	}
	stdout, err := os.ReadFile(s.stdout)
	if err != nil {
		t.Fatal(err)
	}
	if len(stdout) != 0 {
		t.Fatalf("process stdout = %q, want nothing", stdout)
	}
}

func TestTerminalAcceptRendersInline(t *testing.T) {
	s := startSession(t, ptyhelp.Size{Rows: 24, Cols: 80})
	v := s.waitText(t, "tab select • enter accept")
	lines := v.Lines()
	if lines[0] != "recent output" || !strings.HasPrefix(lines[1], "grep  print lines") {
		t.Fatalf("the picker must render inline below recent output:\n%s", v.Text())
	}
	s.term.Send("\t")
	s.waitText(t, "▌┃ -i, --ignore-case")
	s.term.Send("line numbers")
	s.waitText(t, "▌  -n, --line-number")
	s.term.Send("\t")
	s.waitText(t, "on accept: grep -i -n")
	s.term.Send("\r")
	s.finish(t, "accepted:grep -i -n")
	out := s.term.Output()
	for _, alt := range []string{"\x1b[?1049h", "\x1b[?47h", "\x1b[?1047h"} {
		if strings.Contains(out, alt) {
			t.Fatalf("the picker switched to the alternate screen (%q)", alt)
		}
	}
	for _, m := range styleSequence.FindAllStringSubmatch(out, -1) {
		if setsColor(m[1]) {
			t.Fatalf("the picker emitted a color under NO_COLOR: %q", m[0])
		}
	}
}

// styleSequence matches SGR sequences, which carry color and emphasis.
var styleSequence = regexp.MustCompile(`\x1b\[([0-9;:]*)m`)

// setsColor reports whether SGR parameters set a foreground or background
// color. NO_COLOR rules out color; emphasis such as bold or faint stays.
func setsColor(params string) bool {
	for _, p := range strings.FieldsFunc(params, func(r rune) bool { return r == ';' || r == ':' }) {
		n, err := strconv.Atoi(p)
		if err != nil {
			continue
		}
		switch {
		case n >= 30 && n <= 38, n >= 40 && n <= 48, n >= 90 && n <= 97, n >= 100 && n <= 107:
			return true
		}
	}
	return false
}

func TestTerminalEscapeCancels(t *testing.T) {
	s := startSession(t, ptyhelp.Size{Rows: 24, Cols: 80})
	s.waitText(t, "tab select")
	s.term.Send("\t")
	s.waitText(t, "▌┃ -i")
	s.term.Send("\x1b")
	s.finish(t, "cancelled")
}

func TestTerminalCtrlCCancelsDuringValueEntry(t *testing.T) {
	s := startSession(t, ptyhelp.Size{Rows: 24, Cols: 80})
	s.waitText(t, "tab select")
	s.term.Send("-e\t")
	s.waitText(t, "▌  >  type a value")
	s.term.Send("partial")
	s.waitText(t, "▌  > partial")
	s.term.Send("\x03")
	s.finish(t, "cancelled")
}

func TestTerminalNarrowResizeKeepsTheFlag(t *testing.T) {
	s := startSession(t, ptyhelp.Size{Rows: 24, Cols: 80})
	s.waitText(t, "tab select")
	s.term.Send("\t")
	s.waitText(t, "▌┃ -i")
	s.resize(ptyhelp.Size{Rows: 12, Cols: 22})
	s.term.Send("without")
	v := s.waitScreen(t, "the -v row at 22 columns", func(v *ptyhelp.VT) bool {
		for _, line := range v.Lines() {
			if strings.HasPrefix(line, "▌  -v") {
				return true
			}
		}
		return false
	})
	mustContain(t, v.Text(), "> without")
	s.term.Send("\t\r")
	s.finish(t, "accepted:grep -i -v")
}
