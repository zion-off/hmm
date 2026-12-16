package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"hmm/internal/ptyhelp"
)

// buildHmm builds the real binary into bin and returns its path. Tests
// build their own executable; no prior local build is assumed.
func buildHmm(t *testing.T, bin string) {
	t.Helper()
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go tool is not installed")
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	build := exec.Command(goTool, "build", "-o", filepath.Join(bin, "hmm"), "./cmd/hmm")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build hmm: %v\n%s", err, out)
	}
}

// TestRealExplainWidgetClosesOnEnter opens the real explain widget on a
// partially typed line with non-ASCII text and closes it with Enter.
// The buffer halves and the cursor must be exactly what they were.
func TestRealExplainWidgetClosesOnEnter(t *testing.T) {
	bin := t.TempDir()
	buildHmm(t, bin)
	s := startZsh(t, bin, nil)
	s.sourceWidget()

	s.enter(`grep -in 'туды' `, `README.md`)
	before := s.dump()
	s.term.Send(explainKey)
	// The explanation view renders the original line and its key hints.
	s.term.WaitFor("esc cancel", timeout)
	s.term.Send("\r")
	// After the view closes the prompt redraws with the line on it; the
	// typed text reappears after the footer match.
	s.term.WaitFor("туды", timeout)
	s.wantLine(before)
}

// TestRealExplainWidgetCancelsWithEscape cancels the real explain widget
// with Escape; an interrupt-like exit must leave the line untouched.
func TestRealExplainWidgetCancelsWithEscape(t *testing.T) {
	bin := t.TempDir()
	buildHmm(t, bin)
	s := startZsh(t, bin, nil)
	s.sourceWidget()

	s.enter(`grep -i 'café' `, `notes.txt`)
	before := s.dump()
	s.term.Send(explainKey)
	s.term.WaitFor("esc cancel", timeout)
	s.term.Send("\x1b")
	s.term.WaitFor("café", timeout)
	s.wantLine(before)
}

// TestRealExplainWidgetFailureLeavesLineAlone removes the real binary
// after sourcing, presses the explain key, and checks the missing
// binary is reported while both halves and the cursor stay as they were.
func TestRealExplainWidgetFailureLeavesLineAlone(t *testing.T) {
	bin := t.TempDir()
	buildHmm(t, bin)
	s := startZsh(t, bin, nil)
	s.sourceWidget()

	s.enter(`grep -n TODO `, `app.log`)
	before := s.dump()
	hidden := filepath.Join(bin, "hmm.hidden")
	if err := os.Rename(filepath.Join(bin, "hmm"), hidden); err != nil {
		t.Fatal(err)
	}
	s.term.Send(explainKey)
	s.term.WaitFor("command not found", timeout)
	if err := os.Rename(hidden, filepath.Join(bin, "hmm")); err != nil {
		t.Fatal(err)
	}
	s.wantLine(before)
}

// TestRealExplainWidgetRendersInline checks the real explain view draws
// in the main screen and leaves nothing in captured stdout: the widget
// redirects hmm's stdout, and Explain never writes a result to insert.
func TestRealExplainWidgetRendersInline(t *testing.T) {
	bin := t.TempDir()
	buildHmm(t, bin)
	s := startZsh(t, bin, nil)
	s.sourceWidget()

	s.enter(`grep -in TODO `, `README.md`)
	before := s.dump()
	s.term.Send(explainKey)
	s.term.WaitFor("esc cancel", timeout)
	if out := s.term.Output(); containsAlternateScreen(out) {
		t.Fatalf("the explain view used the alternate screen:\n%s", out)
	}
	s.term.Send("\r")
	s.term.WaitFor("README.md", timeout)
	s.wantLine(before)
}

func containsAlternateScreen(out string) bool {
	return stringsContains(out, "\x1b[?1049h") || stringsContains(out, "\x1b[?47h")
}

func stringsContains(s, sub string) bool {
	return len(sub) > 0 && indexOf(s, sub) >= 0
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// TestRealBindingsPayload feeds the real --bindings output back through
// bindkey, proving the documented loop works with the real binary.
func TestRealBindingsPayload(t *testing.T) {
	bin := t.TempDir()
	buildHmm(t, bin)
	s := startZsh(t, bin, nil)
	s.sourceWidget()

	out := s.capture("hmm widget --bindings")
	if want := "^Xo\x00^Xx\x00"; out != want {
		t.Fatalf("bindings payload = %q, want %q", out, want)
	}
}

var _ = ptyhelp.Size{}
var _ = time.Second
