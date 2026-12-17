package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hmm/internal/ptyhelp"
)

// reporterScript is a sentinel reporter: each run appends its arguments
// to a log, then it prints its help. It sets its own PATH for cat, so the
// session's PATH stays isolated.
const reporterScript = `#!/bin/sh
PATH=/usr/bin:/bin; export PATH
printf '%s\n' "$*" >> '%LOG%'
cat <<'HELP'
Usage: reporter [OPTION]... [FILE]...
Summarize log files.

  --compact    Omit blank lines
HELP
`

// probeFixture is an isolated home where reporter has no manual: a
// stand-in man finds none, and, when it is on PATH, a sentinel reporter
// records every run.
type probeFixture struct {
	env      []string // the isolated environment
	reporter string   // the sentinel's path
	runs     string   // the sentinel's log of argument lines
	config   string   // $XDG_CONFIG_HOME
	cache    string   // $XDG_CACHE_HOME
}

func newProbeFixture(t *testing.T, onPath bool) probeFixture {
	t.Helper()
	// A short directory keeps the probe's path on one line of the
	// prompt; the default temp tree is deep on macOS, where /tmp is not.
	bin, err := os.MkdirTemp("/tmp", "hmm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(bin); err != nil {
			t.Errorf("remove %s: %v", bin, err)
		}
	})
	manDir := t.TempDir()
	writeExecutable(t, filepath.Join(manDir, "man"), "#!/bin/sh\nexit 16\n")
	f := probeFixture{
		env:      ptyhelp.IsolatedEnv(t, bin, manDir),
		reporter: filepath.Join(bin, "reporter"),
		runs:     filepath.Join(t.TempDir(), "runs.log"),
	}
	if onPath {
		writeExecutable(t, f.reporter, strings.ReplaceAll(reporterScript, "%LOG%", f.runs))
	}
	for _, kv := range f.env {
		if v, ok := strings.CutPrefix(kv, "XDG_CONFIG_HOME="); ok {
			f.config = v
		}
		if v, ok := strings.CutPrefix(kv, "XDG_CACHE_HOME="); ok {
			f.cache = v
		}
	}
	// Most of these tests are about consent, so the fixture asks; the
	// tests of the default write their own settings.
	f.settings(t, askSettings)
	return f
}

const askSettings = "[discovery]\nhelp_probe = \"ask\"\n"

func writeExecutable(t *testing.T, path, script string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// settings writes config.toml for the fixture's sessions.
func (f probeFixture) settings(t *testing.T, toml string) {
	t.Helper()
	dir := filepath.Join(f.config, "hmm")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(toml), 0o600); err != nil {
		t.Fatal(err)
	}
}

// invocations returns the argument line of each run of the sentinel.
func (f probeFixture) invocations(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(f.runs)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func (f probeFixture) assertRuns(t *testing.T, want ...string) {
	t.Helper()
	got := f.invocations(t)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("reporter ran with %q, want %q", got, want)
	}
}

// ptySession is one hmm invocation on a pseudoterminal. Its stdin and
// stdout are files, as the widget's are pipes, and the pseudoterminal is
// its controlling terminal.
type ptySession struct {
	term   *ptyhelp.Terminal
	size   ptyhelp.Size
	stdout string
}

const ptyTimeout = 10 * time.Second

// start runs hmm with args, feeding it stdin, in the fixture's
// environment, after the terminal shows prompt as a shell line would.
func (f probeFixture) start(t *testing.T, prompt, stdin string, args ...string) *ptySession {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in, out := filepath.Join(dir, "stdin"), filepath.Join(dir, "stdout")
	if err := os.WriteFile(in, []byte(stdin), 0o600); err != nil {
		t.Fatal(err)
	}
	// A shell owns the terminal and gives hmm files for stdin and stdout.
	cmd := exec.Command("/bin/sh", "-c", `printf '%s' "$3"; "$0" < "$1" > "$2"`, exe, in, out, prompt)
	cmd.Env = append(append([]string(nil), f.env...), detachedEnv+"="+string(encoded))
	s := &ptySession{size: ptyhelp.Size{Rows: 24, Cols: 100}, stdout: out}
	s.term = ptyhelp.Start(t, cmd, s.size)
	return s
}

// widget opens hmm widget on line, shown on the terminal, with the
// cursor at its end.
func (f probeFixture) widget(t *testing.T, line string, flags ...string) *ptySession {
	t.Helper()
	return f.start(t, line, line+"\x00\x00", append([]string{"widget"}, flags...)...)
}

// screen is what the terminal shows now.
func (s *ptySession) screen() string {
	v := ptyhelp.NewVT(int(s.size.Rows), int(s.size.Cols))
	v.Write(s.term.Output())
	return v.Text()
}

// waitText waits until the screen shows text and returns the screen.
func (s *ptySession) waitText(t *testing.T, text string) string {
	t.Helper()
	deadline := time.Now().Add(ptyTimeout)
	for {
		screen := s.screen()
		if strings.Contains(screen, text) {
			return screen
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %q; screen:\n%s", text, screen)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// end waits for hmm to exit and returns its status and stdout.
func (s *ptySession) end(t *testing.T) (exitStatus, string) {
	t.Helper()
	err := s.term.Wait(ptyTimeout)
	status := exitOK
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		status = exitStatus(exitErr.ExitCode())
	case err != nil:
		t.Fatalf("hmm did not finish: %v; screen:\n%s", err, s.screen())
	}
	out, err := os.ReadFile(s.stdout)
	if err != nil {
		t.Fatal(err)
	}
	return status, string(out)
}

func TestWidgetProbeRunsOnlyOnAnExplicitYes(t *testing.T) {
	for name, flags := range map[string][]string{"plain": nil, "live": {"--live"}} {
		t.Run(name, func(t *testing.T) {
			f := newProbeFixture(t, true)
			s := f.widget(t, "reporter ", flags...)
			s.waitText(t, "Run "+f.reporter+" --help to read its help? [y/N]")
			f.assertRuns(t)
			s.term.Send("y")
			s.waitText(t, "--compact")
			s.term.Send("blank")
			s.waitText(t, "> blank")
			s.term.Send("\r")
			status, stdout := s.end(t)
			if status != exitOK || stdout != "--compact \n" {
				t.Fatalf("status %d, stdout %q; want the insertion", status, stdout)
			}
			f.assertRuns(t, "--help")
		})
	}
}

// TestWidgetApprovedProbeIsNotAskedAgain: the approval and the help
// are remembered, so the same line opens straight to the options the
// second time, even when the help names a chain shorter than the one
// probed and the words settle as operands.
func TestWidgetApprovedProbeIsNotAskedAgain(t *testing.T) {
	f := newProbeFixture(t, true)
	s := f.widget(t, "reporter compose ")
	s.waitText(t, "Run "+f.reporter+" compose --help to read its help? [y/N]")
	s.term.Send("y")
	s.waitText(t, "--compact")
	s.term.Send("\x1b")
	if status, _ := s.end(t); status != exitCancel {
		t.Fatalf("the first session ended with status %d, want a cancel", status)
	}
	s2 := f.widget(t, "reporter compose ")
	screen := s2.waitText(t, "--compact")
	if strings.Contains(screen, "[y/N]") {
		t.Fatalf("the second run asked again:\n%s", screen)
	}
	s2.term.Send("\x1b")
	if status, _ := s2.end(t); status != exitCancel {
		t.Fatalf("the second session ended with status %d, want a cancel", status)
	}
	f.assertRuns(t, "compose --help")
}

func TestWidgetProbeDeclines(t *testing.T) {
	for name, key := range map[string]string{"enter": "\r", "n": "n"} {
		t.Run(name, func(t *testing.T) {
			f := newProbeFixture(t, true)
			s := f.widget(t, "reporter ")
			s.waitText(t, "[y/N]")
			s.term.Send(key)
			status, stdout := s.end(t)
			if status != exitError || stdout != "" {
				t.Fatalf("status %d, stdout %q; want no source and no output", status, stdout)
			}
			f.assertRuns(t)
		})
	}
}

func TestWidgetOffersNoProbe(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T) probeFixture{
		"setting off": func(t *testing.T) probeFixture {
			f := newProbeFixture(t, true)
			f.settings(t, "[discovery]\nhelp_probe = \"off\"\n")
			return f
		},
		"not on PATH": func(t *testing.T) probeFixture { return newProbeFixture(t, false) },
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			s := f.widget(t, "reporter ")
			screen := s.waitText(t, "reporter: no documentation was found.")
			if strings.Contains(screen, "[y/N]") {
				t.Fatalf("the widget offered a probe:\n%s", screen)
			}
			if strings.Contains(screen, "--from-stdin") {
				t.Fatalf("the widget suggested an import it can't use:\n%s", screen)
			}
			s.term.Send("y\r")
			if status, stdout := s.end(t); status != exitError || stdout != "" {
				t.Fatalf("status %d, stdout %q", status, stdout)
			}
			f.assertRuns(t)
		})
	}
}

func TestWidgetExplainNeverOffersAProbe(t *testing.T) {
	f := newProbeFixture(t, true)
	s := f.widget(t, "reporter --compact log.txt", "--explain")
	screen := s.waitText(t, "enter close")
	if strings.Contains(screen, "[y/N]") || strings.Contains(screen, "--help") {
		t.Fatalf("Explain offered a probe:\n%s", screen)
	}
	s.term.Send("y\r")
	if status, _ := s.end(t); status != exitOK {
		t.Fatalf("status %d", status)
	}
	f.assertRuns(t)
}

// approveInWidget opens the widget on reporter, approves the probe and
// accepts --compact.
func (f probeFixture) approveInWidget(t *testing.T) {
	t.Helper()
	s := f.widget(t, "reporter ")
	s.waitText(t, "[y/N]")
	s.term.Send("y")
	f.acceptCompact(t, s, "--compact \n")
}

// acceptCompact searches for --compact in an open picker, accepts it and
// checks the result.
func (f probeFixture) acceptCompact(t *testing.T, s *ptySession, want string) {
	t.Helper()
	s.waitText(t, "--compact")
	s.term.Send("blank")
	s.waitText(t, "> blank")
	s.term.Send("\r")
	if status, stdout := s.end(t); status != exitOK || stdout != want {
		t.Fatalf("status %d, stdout %q; want %q", status, stdout, want)
	}
}

// opensWithoutAsking checks that the widget opens the picker on reporter
// straight away, with no prompt.
func (f probeFixture) opensWithoutAsking(t *testing.T) {
	t.Helper()
	s := f.widget(t, "reporter ")
	screen := s.waitText(t, "--compact")
	if strings.Contains(screen, "[y/N]") {
		t.Fatalf("the widget asked again:\n%s", screen)
	}
	f.acceptCompact(t, s, "--compact \n")
}

func TestApprovedHelpIsRememberedUntilTheExecutableChanges(t *testing.T) {
	f := newProbeFixture(t, true)
	f.approveInWidget(t)
	f.opensWithoutAsking(t)
	f.assertRuns(t, "--help")

	// An upgrade changes the executable's size, so the widget asks again.
	f.upgrade(t)
	s := f.widget(t, "reporter ")
	s.waitText(t, "[y/N]")
	s.term.Send("\r")
	if status, _ := s.end(t); status != exitError {
		t.Fatalf("status %d", status)
	}
	f.assertRuns(t, "--help")
}

// upgrade replaces the sentinel with a larger build.
func (f probeFixture) upgrade(t *testing.T) {
	t.Helper()
	data, err := os.ReadFile(f.reporter)
	if err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, f.reporter, string(data)+"# upgraded\n")
}

func TestApprovalIsSharedByTheCLIAndTheWidget(t *testing.T) {
	f := newProbeFixture(t, true)
	s := f.start(t, "", "", "reporter")
	s.waitText(t, "Run "+f.reporter+" --help to read its help? [y/N]")
	s.term.Send("y")
	f.acceptCompact(t, s, "reporter --compact\n")
	f.opensWithoutAsking(t)

	s = f.start(t, "", "", "reporter")
	screen := s.waitText(t, "--compact")
	if strings.Contains(screen, "[y/N]") {
		t.Fatalf("the CLI asked again:\n%s", screen)
	}
	f.acceptCompact(t, s, "reporter --compact\n")
	f.assertRuns(t, "--help")
}

func TestRememberedHelpOutlivesTurningTheProbeOff(t *testing.T) {
	f := newProbeFixture(t, true)
	f.approveInWidget(t)
	f.settings(t, "[discovery]\nhelp_probe = \"off\"\n")
	f.opensWithoutAsking(t)
	f.assertRuns(t, "--help")
}

func TestNothingIsRememberedWithTheCacheOff(t *testing.T) {
	f := newProbeFixture(t, true)
	f.settings(t, "[cache]\nenabled = false\n"+askSettings)
	f.approveInWidget(t)
	s := f.widget(t, "reporter ")
	s.waitText(t, "[y/N]")
	s.term.Send("n")
	if status, _ := s.end(t); status != exitError {
		t.Fatalf("status %d", status)
	}
	f.assertRuns(t, "--help")
	if entries, err := os.ReadDir(f.cache); err != nil || len(entries) != 0 {
		t.Fatalf("cache entries %v (%v), want none", entries, err)
	}
}

func TestExplainUsesRememberedHelpWithoutProbing(t *testing.T) {
	f := newProbeFixture(t, true)
	f.approveInWidget(t)
	s := f.widget(t, "reporter --compact log.txt", "--explain")
	screen := s.waitText(t, "Omit blank lines")
	if strings.Contains(screen, "[y/N]") {
		t.Fatalf("Explain offered a probe:\n%s", screen)
	}
	s.term.Send("\r")
	if status, _ := s.end(t); status != exitOK {
		t.Fatalf("status %d", status)
	}
	f.assertRuns(t, "--help")

	// After an upgrade Explain neither asks nor runs anything.
	f.upgrade(t)
	s = f.widget(t, "reporter --compact log.txt", "--explain")
	screen = s.waitText(t, "enter close")
	if strings.Contains(screen, "[y/N]") || strings.Contains(screen, "Omit blank lines") {
		t.Fatalf("Explain used stale help or offered a probe:\n%s", screen)
	}
	s.term.Send("\r")
	if status, _ := s.end(t); status != exitOK {
		t.Fatalf("status %d", status)
	}
	f.assertRuns(t, "--help")
}

func TestImportModeNeverProbes(t *testing.T) {
	f := newProbeFixture(t, true)
	f.approveInWidget(t)
	s := f.start(t, "", "", "--from-stdin", "reporter")
	if status, stdout := s.end(t); status != exitError || stdout != "" {
		t.Fatalf("status %d, stdout %q; want the import hint", status, stdout)
	}
	if screen := s.screen(); strings.Contains(screen, "[y/N]") || !strings.Contains(screen, "no local documentation for reporter") {
		t.Fatalf("screen:\n%s", screen)
	}
	f.assertRuns(t, "--help")
}

// TestDefaultProbeRunsWithoutAsking: with no settings, help_probe is
// "auto", so the widget and the CLI run --help as they open and show
// the options without a prompt.
func TestDefaultProbeRunsWithoutAsking(t *testing.T) {
	for name, flags := range map[string][]string{"plain": nil, "live": {"--live"}} {
		t.Run("widget "+name, func(t *testing.T) {
			f := newProbeFixture(t, true)
			f.settings(t, "")
			s := f.widget(t, "reporter ", flags...)
			screen := s.waitText(t, "--compact")
			if strings.Contains(screen, "[y/N]") {
				t.Fatalf("the widget asked:\n%s", screen)
			}
			f.acceptCompact(t, s, "--compact \n")
			f.assertRuns(t, "--help")
		})
	}
	t.Run("cli", func(t *testing.T) {
		f := newProbeFixture(t, true)
		f.settings(t, "")
		s := f.start(t, "", "", "reporter")
		screen := s.waitText(t, "--compact")
		if strings.Contains(screen, "[y/N]") {
			t.Fatalf("the CLI asked:\n%s", screen)
		}
		f.acceptCompact(t, s, "reporter --compact\n")
		f.assertRuns(t, "--help")
	})
}

// TestDefaultProbeNeverRunsFromExplain: "auto" approves the picker's
// probe, never one from Explain.
func TestDefaultProbeNeverRunsFromExplain(t *testing.T) {
	f := newProbeFixture(t, true)
	f.settings(t, "")
	s := f.widget(t, "reporter --compact log.txt", "--explain")
	s.waitText(t, "enter close")
	s.term.Send("\r")
	if status, _ := s.end(t); status != exitOK {
		t.Fatalf("status %d", status)
	}
	f.assertRuns(t)
}

// TestDefaultProbeAsksBeforePassingAnUnlistedWord: "auto" never runs
// the target with a word no documentation lists as a command, such as a
// file name a program could act on; it asks instead.
func TestDefaultProbeAsksBeforePassingAnUnlistedWord(t *testing.T) {
	f := newProbeFixture(t, true)
	f.settings(t, "")
	s := f.widget(t, "reporter notes.txt ")
	s.waitText(t, "Run "+f.reporter+" notes.txt --help to read its help? [y/N]")
	f.assertRuns(t)
	s.term.Send("\x1b")
	if status, _ := s.end(t); status != exitCancel {
		t.Fatalf("status %d, want a cancel", status)
	}
	f.assertRuns(t)
}
