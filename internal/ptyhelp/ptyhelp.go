// Package ptyhelp runs a program in a pseudoterminal so tests can send it
// literal keystrokes and inspect what it writes, as a user's terminal
// would. It knows nothing about any particular program.
package ptyhelp

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
)

// Size is a terminal size in character cells.
type Size struct {
	Rows uint16
	Cols uint16
}

// Terminal is a program running on the slave side of a pseudoterminal.
// Its methods must be called from the test goroutine.
type Terminal struct {
	t      testing.TB
	cmd    *exec.Cmd
	master *os.File

	mu           sync.Mutex
	output       bytes.Buffer
	mark         int  // offset just past the last WaitFor match
	size         Size // kept for replaying output to answer cursor position queries
	reportCursor bool

	changed    chan struct{} // signalled after each read
	readerDone chan struct{}
	exited     chan struct{}
	waitErr    error // set before exited is closed
}

// Start runs cmd with a new pseudoterminal of the given size as its
// controlling terminal and its stdin, stdout and stderr. The terminal is
// closed and the program killed when the test ends.
func Start(t testing.TB, cmd *exec.Cmd, size Size) *Terminal {
	t.Helper()
	return start(t, cmd, size, true)
}

// StartWithoutCursorReports is Start for a terminal that never answers
// cursor position queries, like some terminals and multiplexers.
func StartWithoutCursorReports(t testing.TB, cmd *exec.Cmd, size Size) *Terminal {
	t.Helper()
	return start(t, cmd, size, false)
}

func start(t testing.TB, cmd *exec.Cmd, size Size, reportCursor bool) *Terminal {
	t.Helper()
	master, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: size.Rows, Cols: size.Cols})
	if err != nil {
		t.Fatalf("start %s in a pseudoterminal: %v", cmd.Path, err)
	}
	term := &Terminal{
		t:          t,
		cmd:        cmd,
		master:     master,
		changed:    make(chan struct{}, 1),
		readerDone: make(chan struct{}),
		exited:     make(chan struct{}),
		size:       size,

		reportCursor: reportCursor,
	}
	go term.read()
	go func() {
		term.waitErr = cmd.Wait()
		close(term.exited)
	}()
	t.Cleanup(term.close)
	return term
}

func (term *Terminal) read() {
	defer close(term.readerDone)
	buf := make([]byte, 4096)
	for {
		n, err := term.master.Read(buf)
		if n > 0 {
			term.mu.Lock()
			start := term.output.Len()
			term.output.Write(buf[:n])
			replies := term.cursorReports(start)
			term.mu.Unlock()
			term.answer(replies)
			term.answerQueries(buf[:n])
			select {
			case term.changed <- struct{}{}:
			default:
			}
		}
		if err != nil {
			// EIO (Linux) or EOF once the slave side is gone, or a
			// closed master: either way nothing more will arrive.
			return
		}
	}
}

// answerQueries replies to terminal capability queries the way a real
// terminal does, so programs that wait for a response (Bubble Tea asks
// for primary device attributes at shutdown) finish promptly instead of
// waiting out their timeout. Only the primary device attribute request
// is answered; queries this pseudo-terminal has no opinion on get no
// reply, matching terminals that lack the feature.
func (term *Terminal) answerQueries(out []byte) {
	if !bytes.Contains(out, []byte("\x1b[c")) {
		return
	}
	// A VT220-class terminal without sixel support.
	if _, err := term.master.Write([]byte("\x1b[?62;22c")); err != nil {
		// A closed master fails the next read anyway.
		_ = err
	}
}

var cursorQuery = []byte("\x1b[6n")

// cursorReports returns a cursor position report for each cursor
// position query in the output from start on. Each position comes from
// replaying everything written up to its query, so an escape sequence
// split across reads is never misread. The caller holds mu.
func (term *Terminal) cursorReports(start int) []string {
	if !term.reportCursor {
		return nil
	}
	out := term.output.Bytes()
	var replies []string
	for from := max(start-len(cursorQuery)+1, 0); ; {
		i := bytes.Index(out[from:], cursorQuery)
		if i < 0 {
			return replies
		}
		end := from + i
		screen := NewVT(int(term.size.Rows), int(term.size.Cols))
		screen.Write(string(out[:end]))
		replies = append(replies, fmt.Sprintf("\x1b[%d;%dR", screen.row+1, screen.col+1))
		from = end + len(cursorQuery)
	}
}

func (term *Terminal) answer(replies []string) {
	for _, r := range replies {
		if _, err := term.master.Write([]byte(r)); err != nil {
			return
		}
	}
}

// Send writes keys to the terminal exactly as given, as if typed. Use
// control characters for control keys, for example "\x18o" for Ctrl+X o
// and "\x03" for Ctrl+C.
func (term *Terminal) Send(keys string) {
	term.t.Helper()
	if _, err := term.master.Write([]byte(keys)); err != nil {
		term.t.Fatalf("send %q to the terminal: %v", keys, err)
	}
}

// WaitFor waits until text appears in the output written since the end
// of the previous match, then moves the match position past it. It fails
// the test if text does not appear within timeout.
func (term *Terminal) WaitFor(text string, timeout time.Duration) {
	term.t.Helper()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		term.mu.Lock()
		unread := term.output.Bytes()[term.mark:]
		if i := bytes.Index(unread, []byte(text)); i >= 0 {
			term.mark += i + len(text)
			term.mu.Unlock()
			return
		}
		term.mu.Unlock()
		select {
		case <-term.changed:
		case <-term.readerDone:
			if !term.contains(text) {
				term.t.Fatalf("terminal closed before %q appeared; output:\n%s", text, term.Output())
			}
		case <-deadline.C:
			term.t.Fatalf("timed out after %v waiting for %q; output:\n%s", timeout, text, term.Output())
		}
	}
}

func (term *Terminal) contains(text string) bool {
	term.mu.Lock()
	defer term.mu.Unlock()
	return bytes.Contains(term.output.Bytes()[term.mark:], []byte(text))
}

// Output returns everything the program has written so far, including
// terminal control sequences.
func (term *Terminal) Output() string {
	term.mu.Lock()
	defer term.mu.Unlock()
	return term.output.String()
}

// Resize changes the terminal size, which delivers SIGWINCH to the
// program's foreground process group.
func (term *Terminal) Resize(size Size) {
	term.t.Helper()
	if err := pty.Setsize(term.master, &pty.Winsize{Rows: size.Rows, Cols: size.Cols}); err != nil {
		term.t.Fatalf("resize the terminal to %dx%d: %v", size.Rows, size.Cols, err)
	}
	term.mu.Lock()
	term.size = size
	term.mu.Unlock()
}

// ErrStillRunning reports that the program did not exit in time.
var ErrStillRunning = errors.New("program still running")

// Wait waits up to timeout for the program to exit and returns the
// result of exec.Cmd.Wait, or ErrStillRunning. After the exit it also
// waits, within the same timeout, for the reader to drain what the
// program wrote, so Output and screens read afterwards see all of it.
func (term *Terminal) Wait(timeout time.Duration) error {
	deadline := time.After(timeout)
	select {
	case <-term.exited:
	case <-deadline:
		return ErrStillRunning
	}
	select {
	case <-term.readerDone:
	case <-deadline:
		// A child that keeps the terminal open holds the reader; the
		// program itself has exited, so its result still stands.
	}
	return term.waitErr
}

func (term *Terminal) close() {
	select {
	case <-term.exited:
	default:
		if err := term.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			term.t.Errorf("kill %s: %v", term.cmd.Path, err)
		}
	}
	// Closing the master hangs up the terminal, which also ends any
	// children still attached to it.
	if err := term.master.Close(); err != nil {
		term.t.Errorf("close the pseudoterminal: %v", err)
	}
	select {
	case <-term.readerDone:
	case <-time.After(10 * time.Second):
		term.t.Errorf("output of %s was still open after the terminal closed", term.cmd.Path)
	}
	select {
	case <-term.exited:
	case <-time.After(10 * time.Second):
		term.t.Errorf("%s did not exit after the terminal closed", term.cmd.Path)
	}
}

// IsolatedEnv returns a minimal environment for a program under test:
// HOME and both XDG bases in a fresh temporary directory, PATH made of
// exactly pathDirs, TERM set to xterm and a UTF-8 locale. Nothing else
// is inherited from the test process.
func IsolatedEnv(t testing.TB, pathDirs ...string) []string {
	t.Helper()
	home := t.TempDir()
	for _, dir := range []string{"config", "cache"} {
		if err := os.Mkdir(filepath.Join(home, dir), 0o700); err != nil {
			t.Fatalf("create isolated XDG base: %v", err)
		}
	}
	locale := utf8Locale()
	return []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, "config"),
		"XDG_CACHE_HOME=" + filepath.Join(home, "cache"),
		"PATH=" + strings.Join(pathDirs, string(os.PathListSeparator)),
		"TERM=xterm",
		"LANG=" + locale,
		"LC_ALL=" + locale,
	}
}

// utf8Locale keeps the caller's locale when it is already UTF-8 and
// otherwise picks one that exists on the platform.
func utf8Locale() string {
	for _, name := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		value := os.Getenv(name)
		if value == "" {
			continue
		}
		upper := strings.ToUpper(value)
		if strings.HasSuffix(upper, ".UTF-8") || strings.HasSuffix(upper, ".UTF8") {
			return value
		}
		break
	}
	if runtime.GOOS == "darwin" {
		return "en_US.UTF-8"
	}
	return "C.UTF-8"
}
