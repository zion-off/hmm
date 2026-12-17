package explain

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	linectx "hmm/internal/context"
	"hmm/internal/domain"
	"hmm/internal/ptyhelp"
)

// The pseudoterminal tests re-run this test binary as a helper process
// that opens /dev/tty, as the entry point does, and runs one session.
const (
	envHelper = "HMM_EXPLAIN_PTY_HELPER"
	envLine   = "HMM_EXPLAIN_LINE"
	envCursor = "HMM_EXPLAIN_CURSOR"
	envMode   = "HMM_EXPLAIN_MODE"
	envDoc    = "HMM_EXPLAIN_DOC"
	envResult = "HMM_EXPLAIN_RESULT"

	helperWidget = "widget"
	helperNoDoc  = "none"

	// readyPrompt is written by the helper after Run returns; it then
	// reads one line, which only completes if the terminal is back in
	// canonical mode with echo.
	readyPrompt = "READY> "

	ptyTimeout = 10 * time.Second
)

func TestMain(m *testing.M) {
	if os.Getenv(envHelper) == "1" {
		os.Exit(runHelper())
	}
	os.Exit(m.Run())
}

func runHelper() int {
	result, err := os.Create(os.Getenv(envResult))
	if err != nil {
		return 2
	}
	defer result.Close()
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		fmt.Fprintf(result, "error: open tty: %v\n", err)
		return 2
	}
	defer tty.Close()

	text := os.Getenv(envLine)
	cursor, err := strconv.Atoi(os.Getenv(envCursor))
	if err != nil {
		fmt.Fprintf(result, "error: cursor: %v\n", err)
		return 2
	}
	mode := ModeStandalone
	if os.Getenv(envMode) == helperWidget {
		mode = ModeWidget
	}
	doc := grepDoc()
	if os.Getenv(envDoc) == helperNoDoc {
		doc = nil
	}
	line := domain.Line{Text: text, Cursor: cursor}
	res, rej := linectx.Resolve(line, linectx.SingleDoc(doc))
	outcome, err := Run(context.Background(), Session{
		Mode: mode, Line: line, Doc: doc, Resolved: res, Rejection: rej,
		Input: tty, Output: tty,
	})
	switch {
	case err != nil:
		fmt.Fprintf(result, "error: %v\n", err)
	case outcome == OutcomeClosed:
		fmt.Fprintln(result, "closed")
	default:
		fmt.Fprintln(result, "cancelled")
	}
	fmt.Fprint(tty, readyPrompt)
	after, err := bufio.NewReader(tty).ReadString('\n')
	if err != nil {
		fmt.Fprintf(result, "error: read after: %v\n", err)
		return 2
	}
	fmt.Fprintf(result, "read:%s\n", strings.TrimRight(after, "\n"))
	return 0
}

// helperRun describes one helper session.
type helperRun struct {
	line   domain.Line
	widget bool
	noDoc  bool
	size   ptyhelp.Size
}

// started is a running helper with the files it reports through.
type started struct {
	term    *ptyhelp.Terminal
	stdout  string
	result  string
	invoked string
}

func startHelper(t *testing.T, h helperRun) started {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("pseudoterminals are not available")
	}
	dir := t.TempDir()
	s := started{
		stdout:  filepath.Join(dir, "stdout"),
		result:  filepath.Join(dir, "result"),
		invoked: filepath.Join(dir, "invoked"),
	}
	// A sentinel grep on PATH records any invocation of the target.
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho \"$@\" >> '" + s.invoked + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "grep"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	stdout, err := os.Create(s.stdout)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stdout.Close() })

	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(ptyhelp.IsolatedEnv(t, bin),
		envHelper+"=1",
		envLine+"="+h.line.Text,
		envCursor+"="+strconv.Itoa(h.line.Cursor),
		envResult+"="+s.result,
		"NO_COLOR=1",
	)
	if h.widget {
		cmd.Env = append(cmd.Env, envMode+"="+helperWidget)
	}
	if h.noDoc {
		cmd.Env = append(cmd.Env, envDoc+"="+helperNoDoc)
	}
	cmd.Stdout = stdout
	size := h.size
	if size == (ptyhelp.Size{}) {
		size = ptyhelp.Size{Rows: 24, Cols: 80}
	}
	s.term = ptyhelp.Start(t, cmd, size)
	return s
}

// finish answers the post-session prompt, waits for the helper, and
// checks the terminal contract: restored echo and canonical input, no
// alternate screen, nothing on stdout and the target never run. It
// returns the reported outcome.
func (s started) finish(t *testing.T) string {
	t.Helper()
	s.term.WaitFor(readyPrompt, ptyTimeout)
	s.term.Send("after\r")
	s.term.WaitFor("after", ptyTimeout) // echoed by the restored terminal
	if err := s.term.Wait(ptyTimeout); err != nil {
		t.Fatalf("helper: %v\n%s", err, s.term.Output())
	}
	report, err := os.ReadFile(s.result)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(report)), "\n")
	if len(lines) != 2 || lines[1] != "read:after" {
		t.Fatalf("terminal not restored to line input; report:\n%s", report)
	}
	out, err := os.ReadFile(s.stdout)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Fatalf("explain wrote %q to process stdout", out)
	}
	if strings.Contains(s.term.Output(), "\x1b[?1049h") {
		t.Fatal("explain switched to the alternate screen")
	}
	if _, err := os.Stat(s.invoked); !os.IsNotExist(err) {
		t.Fatalf("the target command ran (stat: %v)", err)
	}
	return lines[0]
}

func TestPTYStandaloneClosesInline(t *testing.T) {
	s := startHelper(t, helperRun{line: at("grep -in TODO README.md")})
	s.term.WaitFor("grep -in TODO README.md", ptyTimeout)
	s.term.WaitFor("Search for matching lines", ptyTimeout)
	s.term.WaitFor("enter close", ptyTimeout)
	s.term.Send("\x1b[B") // Down
	s.term.Send("\r")
	if got := s.finish(t); got != "closed" {
		t.Fatalf("outcome %q, want closed", got)
	}
}

func TestPTYWidgetCancelsWithNonASCII(t *testing.T) {
	s := startHelper(t, helperRun{line: at("grep -i 'café' naï|ve.txt"), widget: true})
	s.term.WaitFor("grep -i 'café' naïve.txt", ptyTimeout)
	s.term.WaitFor("naïve.txt", ptyTimeout)
	s.term.WaitFor("File to search", ptyTimeout)
	s.term.Send("\x1b")
	if got := s.finish(t); got != "cancelled" {
		t.Fatalf("outcome %q, want cancelled", got)
	}
	if !strings.Contains(s.term.Output(), "^^^^^^^^^") {
		t.Fatalf("the selected file span is not marked:\n%s", s.term.Output())
	}
}

func TestPTYCtrlCCancels(t *testing.T) {
	s := startHelper(t, helperRun{line: at("grep -e 'two words' -- -file"), widget: true})
	s.term.WaitFor("Value for -e", ptyTimeout)
	s.term.Send("\x03")
	if got := s.finish(t); got != "cancelled" {
		t.Fatalf("outcome %q, want cancelled", got)
	}
}

func TestPTYSourceViewRoundTrip(t *testing.T) {
	s := startHelper(t, helperRun{line: at("grep -in TODO README.md")})
	s.term.WaitFor("ctrl+d source", ptyTimeout)
	s.term.Send("\x1b[B\x1b[B") // -n
	s.term.Send("\x04")
	s.term.WaitFor("grep(1)", ptyTimeout)
	s.term.WaitFor("-n, --line-number", ptyTimeout)
	s.term.Send("\x04")
	s.term.WaitFor("Show line numbers", ptyTimeout)
	s.term.Send("\r")
	if got := s.finish(t); got != "closed" {
		t.Fatalf("outcome %q, want closed", got)
	}
}

func TestPTYNoSourceShowsNoticeAndCloses(t *testing.T) {
	s := startHelper(t, helperRun{line: at("grep -i TODO notes.txt"), noDoc: true})
	s.term.WaitFor("Source unavailable", ptyTimeout)
	s.term.Send("\x04") // disabled: nothing opens
	s.term.Send("\r")
	if got := s.finish(t); got != "closed" {
		t.Fatalf("outcome %q, want closed", got)
	}
	if strings.Contains(s.term.Output(), "grep - ") {
		t.Fatal("a viewer opened without a source")
	}
}

func TestPTYRejectedLineShowsTheLimitation(t *testing.T) {
	line := domain.Line{Text: "grep -i TODO notes.txt; wc -l", Cursor: 5}
	s := startHelper(t, helperRun{line: line, widget: true, noDoc: true})
	s.term.WaitFor("grep -i TODO notes.txt; wc -l", ptyTimeout)
	s.term.WaitFor("Cannot explain this line", ptyTimeout)
	s.term.Send("\r")
	if got := s.finish(t); got != "closed" {
		t.Fatalf("outcome %q, want closed", got)
	}
}

func TestPTYNarrowTerminal(t *testing.T) {
	s := startHelper(t, helperRun{line: at("grep -in TODO README.md"), size: ptyhelp.Size{Rows: 12, Cols: 16}})
	s.term.WaitFor("esc cancel", ptyTimeout)
	s.term.Resize(ptyhelp.Size{Rows: 8, Cols: 12})
	s.term.Send("\x1b[B\r")
	if got := s.finish(t); got != "closed" {
		t.Fatalf("outcome %q, want closed", got)
	}
}
