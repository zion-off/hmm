package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hmm/internal/ptyhelp"
)

// grepRoff and findRoff are hermetic manual fixtures: just enough roff
// for the options the acceptance cases exercise, rendered by the real
// man utility under an isolated MANPATH.
const grepRoff = `.TH GREP 1
.SH NAME
grep \- print lines matching a pattern
.SH SYNOPSIS
.B grep
[\fB\-i\fR] [\fB\-n\fR] [\fB\-v\fR] [\fB\-e\fR \fIPATTERN\fR] [\fIPATTERN\fR] [\fIFILE\fR]...
.SH OPTIONS
.TP
.B \-i
Ignore case distinctions in the pattern and the input data
.TP
.B \-n
Print line numbers with output lines
.TP
.B \-v
Invert the sense of matching
.TP
.B \-e \fIPATTERN\fR
Use PATTERN as the pattern
.TP
.B \-f \fIFILE\fR
Read patterns from FILE
.TP
.B \-\-color\fR[\fI=WHEN\fR]
Control when color is used
`

const findRoff = `.TH FIND 1
.SH NAME
find \- search for files in a directory hierarchy
.SH SYNOPSIS
.B find
\fIpath\fR... [\fIexpression\fR]
.SH OPTIONS
.TP
.B \-name \fIPATTERN\fR
Test the file name against PATTERN
.TP
.B \-type \fITYPE\fR
Test the file type
.TP
.B \-size \fISIZE\fR
Test the file size
.TP
.B \-mtime \fIN\fR
Test the modification time in complete 24-hour periods
.TP
.B \-user \fINAME\fR
Test the file owner
.TP
.B \-delete
Delete the file
`

// realEnv is a zsh -f session with the real hmm binary on PATH and
// hermetic manuals under an isolated MANPATH.
type realEnv struct {
	*session
	bin     string
	manRoot string
}

// startReal builds the real binary and starts zsh -f with it on PATH,
// the system man reachable, and MANPATH pointed at fixtures.
func startReal(t *testing.T, roff map[string]string) *realEnv {
	t.Helper()
	bin := t.TempDir()
	buildHmm(t, bin)
	manRoot := t.TempDir()
	for name, page := range roff {
		dir := filepath.Join(manRoot, "man1")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, name+".1"), page, 0o644)
	}
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	if _, err := exec.LookPath("man"); err != nil {
		t.Skip("the man utility is not installed")
	}
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "setup.zsh"), testSetup, 0o644)
	env := ptyhelp.IsolatedEnv(t, bin, "/usr/bin", "/bin")
	env = append(env, "HMMTEST_DIR="+dir, "MANPATH="+manRoot)
	cmd := exec.Command(zsh, "-f")
	cmd.Env = env
	cmd.Dir = dir
	s := &session{t: t, dir: dir, home: envValue(env, "HOME")}
	s.term = ptyhelp.Start(t, cmd, ptyhelp.Size{Rows: 30, Cols: 100})
	s.exec("source $HMMTEST_DIR/setup.zsh")
	return &realEnv{session: s, bin: bin, manRoot: manRoot}
}

// runInteractive types a command line, hands the session to interact,
// then waits for the trailing marker that proves the command finished.
// @OUT@ in line becomes the test directory, so redirected output lands
// in files the test can read. Keystrokes must be sequenced inside
// interact: wait for the screen to show a state, pause, then send the
// key that acts on it. Never send text and Enter in the same write.
func (e *realEnv) runInteractive(line string, interact func()) {
	e.t.Helper()
	e.seq++
	e.term.Send(strings.ReplaceAll(line, "@OUT@", "$HMMTEST_DIR/") + "; print -r -- HMM''" + itoa(e.seq) + ".\r")
	if interact != nil {
		interact()
	}
	e.term.WaitFor("HMM"+itoa(e.seq)+".", timeout)
}

// screen watches the terminal through the ptyhelp emulator, so waits
// can check what a user would see rather than how the renderer drew it.
type screen struct {
	rows, cols int
	vt         *ptyhelp.VT
	term       *ptyhelp.Terminal
}

func (e *realEnv) newScreen() *screen {
	return &screen{rows: 30, cols: 100, term: e.term}
}

// replay rebuilds the screen from the whole output so far. Replaying in
// full, rather than feeding each chunk as it arrives, keeps an escape
// sequence or character split across chunks from being misread.
func (sc *screen) replay() {
	sc.vt = ptyhelp.NewVT(sc.rows, sc.cols)
	sc.vt.Write(sc.term.Output())
}

// waitScreen blocks until the emulated screen contains text, replaying
// output as it arrives.
func (sc *screen) waitScreen(t *testing.T, text string) {
	t.Helper()
	sc.wait(t, text, true)
}

// waitGone blocks until the emulated screen no longer contains text.
func (sc *screen) waitGone(t *testing.T, text string) {
	t.Helper()
	sc.wait(t, text, false)
}

func (sc *screen) wait(t *testing.T, text string, want bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		sc.replay()
		if strings.Contains(sc.vt.Text(), text) == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for screen text %q (present = %v); screen:\n%s\nunhandled: %v", text, want, sc.vt.Text(), sc.vt.Unknown())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func (e *realEnv) outFile(name string) string {
	e.t.Helper()
	return readFile(e.t, filepath.Join(e.dir, name))
}

// TestRealStandaloneReporterBlank is milestone 1: an uncurated command
// with a local manual, found by search, accepted with nothing but the
// picked flag on stdout.
func TestRealStandaloneReporterBlank(t *testing.T) {
	e := startReal(t, map[string]string{"reporter": readRoff(t, "reporter.1")})
	sc := e.newScreen()
	e.runInteractive("hmm reporter >| @OUT@out 2>| @OUT@err", func() {
		sc.waitScreen(t, "Search:")
		e.term.Send("blank")
		sc.waitScreen(t, "Omit blank lines")
		e.term.Send("\r")
	})
	if got, want := e.outFile("out"), "reporter --compact\n"; got != want {
		t.Fatalf("stdout = %q, want %q\nscreen:\n%s\nstderr:\n%s", got, want, e.term.Output(), e.outFile("err"))
	}
	if err := e.outFile("err"); err != "" {
		t.Fatalf("stderr = %q, want empty", err)
	}
}

// TestRealStandaloneGrepV is the CLI acceptance: selecting -v in
// hmm grep prints only grep -v.
func TestRealStandaloneGrepV(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	sc := e.newScreen()
	e.runInteractive("hmm grep >| @OUT@out 2>| @OUT@err", func() {
		sc.waitScreen(t, "Search:")
		e.term.Send("without")
		sc.waitScreen(t, "Invert the sense")
		e.term.Send("\r")
	})
	if got, want := e.outFile("out"), "grep -v\n"; got != want {
		t.Fatalf("stdout = %q, want %q\nscreen:\n%s", got, want, e.term.Output())
	}
}

// TestRealStandaloneGrepIN is the picker acceptance: select -i, search
// line numbers, toggle -n, Enter; the output is grep -i -n.
func TestRealStandaloneGrepIN(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	bs := strings.Repeat("\x7f", len("ignore case"))
	sc := e.newScreen()
	e.runInteractive("hmm grep >| @OUT@out 2>| @OUT@err", func() {
		sc.waitScreen(t, "Search:")
		e.term.Send("ignore case")
		sc.waitScreen(t, "Search: ignore case")
		e.term.Send("\t")
		sc.waitScreen(t, "[x] -i")
		e.term.Send(bs)
		sc.waitScreen(t, "Read patterns from FILE")
		e.term.Send("line numbers")
		sc.waitScreen(t, "Search: line numbers")
		e.term.Send("\t")
		sc.waitScreen(t, "[x] -n")
		e.term.Send("\r")
	})
	if got, want := e.outFile("out"), "grep -i -n\n"; got != want {
		t.Fatalf("stdout = %q, want %q\nscreen:\n%s", got, want, e.term.Output())
	}
}

// TestRealStandaloneCancel is the CLI acceptance: cancelling leaves the
// redirected file empty and exits 130.
func TestRealStandaloneCancel(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	sc := e.newScreen()
	e.runInteractive("hmm grep >| @OUT@out 2>| @OUT@err; print -r -- RC=$? >| @OUT@rc", func() {
		sc.waitScreen(t, "Search:")
		e.term.Send("\x1b")
	})
	if got := e.outFile("out"); got != "" {
		t.Fatalf("stdout = %q, want empty", got)
	}
	if got, want := e.outFile("rc"), "RC=130\n"; got != want {
		t.Fatalf("exit status = %q, want %q\nscreen:\n%s", got, want, e.term.Output())
	}
}

// TestRealStandaloneFindName is the composition acceptance: find . plus
// -name and *.go yields find . -name '*.go'.
func TestRealStandaloneFindName(t *testing.T) {
	e := startReal(t, map[string]string{"find": findRoff})
	sc := e.newScreen()
	e.runInteractive("hmm find >| @OUT@out 2>| @OUT@err", func() {
		sc.waitScreen(t, "Search:")
		e.term.Send("name")
		sc.waitScreen(t, "Test the file name")
		e.term.Send("\r")
		sc.waitScreen(t, "Starting path for find")
		e.term.Send(".")
		e.term.Send("\r")
		sc.waitScreen(t, "Custom")
		e.term.Send("*.go")
		e.term.Send("\r")
	})
	if got, want := e.outFile("out"), "find . -name '*.go'\n"; got != want {
		t.Fatalf("stdout = %q, want %q\nscreen:\n%s", got, want, e.term.Output())
	}
}

// TestRealWidgetGrepI is zsh.md example 1: grep | + ignore case -> -i.
func TestRealWidgetGrepI(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	e.sourceWidget()
	e.enter("grep ", "")
	before := e.dump()
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "Search:")
	e.term.Send("ignore case")
	sc.waitScreen(t, "Search: ignore case")
	e.term.Send("\r")
	sc.waitScreen(t, "% grep -i")
	e.wantLine(line{left: "grep -i ", right: "", cursor: len("grep -i ")})
	if before.left != "grep " {
		t.Fatalf("line moved unexpectedly: %+v", before)
	}
}

// TestRealWidgetGrepN is zsh.md example 2: grep -i |"TODO" ./src +
// line numbers -> -n, with the right half preserved.
func TestRealWidgetGrepN(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	e.sourceWidget()
	e.enter(`grep -i `, `"TODO" ./src`)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "Search:")
	e.term.Send("line numbers")
	sc.waitScreen(t, "Search: line numbers")
	e.term.Send("\r")
	sc.waitScreen(t, `% grep -i -n "TODO" ./src`)
	e.wantLine(line{left: `grep -i -n `, right: `"TODO" ./src`, cursor: len(`grep -i -n `)})
}

// TestRealWidgetFindMtime is zsh.md example 3: find . -type f | +
// modified -> -mtime -> -7.
func TestRealWidgetFindMtime(t *testing.T) {
	e := startReal(t, map[string]string{"find": findRoff})
	e.sourceWidget()
	e.enter("find . -type f ", "")
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "Search:")
	e.term.Send("modified")
	sc.waitScreen(t, "Search: modified")
	e.term.Send("\r")
	sc.waitScreen(t, "Custom")
	e.term.Send("-7")
	sc.waitScreen(t, "-7")
	e.term.Send("\r")
	sc.waitScreen(t, "% find . -type f -mtime -7")
	e.wantLine(line{left: "find . -type f -mtime -7 ", right: "", cursor: len("find . -type f -mtime -7 ")})
}

// TestRealWidgetCancelPreservesLine cancels the real picker mid-session
// and checks both halves and the cursor survive untouched.
func TestRealWidgetCancelPreservesLine(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	e.sourceWidget()
	e.enter(`grep -i `, `"TODO" ./src`)
	before := e.dump()
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "Search:")
	e.term.Send("\x1b")
	// The prompt line stays on screen while the picker is open, so the
	// picker's own footer going away is what proves the session ended.
	sc.waitGone(t, "Esc cancel")
	e.wantLine(before)
}

func readRoff(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "internal", "discovery", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestRealWidgetPipelineIsRefused is milestone 3's unsupported-syntax
// case: the pick widget on a pipeline reports the limitation and leaves
// both halves and the cursor untouched.
func TestRealWidgetPipelineIsRefused(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	e.sourceWidget()
	e.enter(`grep x | wc`, ``)
	before := e.dump()
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "pipelines and command lists are not supported")
	e.wantLine(before)
}

// TestRealWidgetCtrlC is milestone 3's interruption case: a real Ctrl+C
// during the picker cancels the session and preserves the line.
func TestRealWidgetCtrlC(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	e.sourceWidget()
	e.enter(`grep -i `, `"TODO" ./src`)
	before := e.dump()
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "Search:")
	e.term.Send("\x03")
	sc.waitGone(t, "Esc cancel")
	e.wantLine(before)
}

// TestRealWidgetNonASCIIBothSides is the zsh.md acceptance case: a real
// pick with non-ASCII text before and after the cursor.
func TestRealWidgetNonASCIIBothSides(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	e.sourceWidget()
	e.enter(`grep -i `, `'é' 'ü'`)
	before := e.dump()
	if before.left != `grep -i ` || before.right != `'é' 'ü'` {
		t.Fatalf("setup line = %+v", before)
	}
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "Search:")
	e.term.Send("line numbers")
	sc.waitScreen(t, "Search: line numbers")
	e.term.Send("\r")
	// The preview shows the same text while the picker is open, so the
	// session's footer going away is what proves the insertion landed.
	sc.waitGone(t, "Esc cancel")
	sc.waitScreen(t, `grep -i -n 'é' 'ü'`)
	e.wantLine(line{left: `grep -i -n `, right: `'é' 'ü'`, cursor: len(`grep -i -n `)})
}

// TestRealStandaloneHighlightOnlyAccepts is the second half of the
// picker.md acceptance: highlighting -n without toggling it accepts
// only grep -i.
func TestRealStandaloneHighlightOnlyAccepts(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	sc := e.newScreen()
	bs := strings.Repeat("\x7f", len("ignore case"))
	e.runInteractive("hmm grep >| @OUT@out 2>| @OUT@err", func() {
		sc.waitScreen(t, "Search:")
		e.term.Send("ignore case")
		sc.waitScreen(t, "Search: ignore case")
		e.term.Send("\t")
		sc.waitScreen(t, "[x] -i")
		e.term.Send(bs)
		sc.waitScreen(t, "Read patterns from FILE")
		e.term.Send("line numbers")
		sc.waitScreen(t, "Search: line numbers")
		e.term.Send("\r")
	})
	if got, want := e.outFile("out"), "grep -i\n"; got != want {
		t.Fatalf("stdout = %q, want %q (the highlight alone is not accepted)", got, want)
	}
}

// TestRealNoSourceClosesWithExitOne covers the no-source screen: with
// the probe setting off there is no consent prompt, Enter closes the
// session, stdout stays empty and the exit status is 1.
func TestRealNoSourceClosesWithExitOne(t *testing.T) {
	bin := t.TempDir()
	buildHmm(t, bin)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "setup.zsh"), testSetup, 0o644)
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	env := ptyhelp.IsolatedEnv(t, bin, "/usr/bin", "/bin")
	env = append(env, "HMMTEST_DIR="+dir)
	cmd := exec.Command(zsh, "-f")
	cmd.Env = env
	cmd.Dir = dir
	s := &session{t: t, dir: dir, home: envValue(env, "HOME")}
	s.term = ptyhelp.Start(t, cmd, ptyhelp.Size{Rows: 30, Cols: 100})
	s.exec("source $HMMTEST_DIR/setup.zsh")
	e := &realEnv{session: s, bin: bin}

	sc := e.newScreen()
	e.runInteractive("hmm nosuchcommand >| @OUT@out 2>| @OUT@err; print -r -- RC=$? >| @OUT@rc", func() {
		sc.waitScreen(t, "no documentation was found")
		sc.waitScreen(t, "Import a manual with")
		e.term.Send("\r")
	})
	if got := e.outFile("out"); got != "" {
		t.Fatalf("stdout = %q, want empty", got)
	}
	if got, want := e.outFile("rc"), "RC=1\n"; got != want {
		t.Fatalf("exit status = %q, want %q", got, want)
	}
}

// TestRealProbeConsentGatedBySetting covers the probe wiring: by default
// the no-source screen offers the one-time probe and only y runs the
// target; with the setting off, no offer appears and the target never
// runs.
func TestRealProbeConsentGatedBySetting(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config string
		offer  bool
	}{{
		name:  "default offers the probe",
		offer: true,
	}, {
		name:   "offer_help_probe false suppresses it",
		config: "[discovery]\noffer_help_probe = false\n",
	}} {
		t.Run(tc.name, func(t *testing.T) {
			bin := t.TempDir()
			buildHmm(t, bin)
			// A fake target records invocations and answers --help.
			sentinelLog := filepath.Join(bin, "probed.log")
			script := "#!/bin/sh\nprintf 'ran\\n' >> " + sentinelLog + "\nprintf '  --compact    Omit blank lines\\n'\n"
			writeFile(t, filepath.Join(bin, "slowcmd"), script, 0o755)

			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "setup.zsh"), testSetup, 0o644)
			zsh, err := exec.LookPath("zsh")
			if err != nil {
				t.Skip("zsh is not installed")
			}
			env := ptyhelp.IsolatedEnv(t, bin, "/usr/bin", "/bin")
			env = append(env, "HMMTEST_DIR="+dir)
			if tc.config != "" {
				confDir := filepath.Join(envValue(env, "HOME"), "config", "hmm")
				if err := os.MkdirAll(confDir, 0o755); err != nil {
					t.Fatal(err)
				}
				writeFile(t, filepath.Join(confDir, "config.toml"), tc.config, 0o644)
			}
			cmd := exec.Command(zsh, "-f")
			cmd.Env = env
			cmd.Dir = dir
			s := &session{t: t, dir: dir, home: envValue(env, "HOME")}
			s.term = ptyhelp.Start(t, cmd, ptyhelp.Size{Rows: 30, Cols: 100})
			s.exec("source $HMMTEST_DIR/setup.zsh")
			e := &realEnv{session: s, bin: bin}

			sc := e.newScreen()
			e.runInteractive("hmm slowcmd >| @OUT@out 2>| @OUT@err", func() {
				sc.waitScreen(t, "no documentation was found")
				if tc.offer {
					// The offer line wraps when the resolved path is
					// long, so wait on the wrap-stable tail: [y/N] is
					// one word and never split across rows.
					sc.waitScreen(t, "[y/N]")
					if ran, err := os.ReadFile(sentinelLog); err == nil && len(ran) > 0 {
						t.Fatal("the target ran before consent")
					}
					e.term.Send("y")
					sc.waitScreen(t, "Omit blank lines")
				} else {
					sc.waitGone(t, "[y/N]")
					e.term.Send("y")
					sc.waitScreen(t, "no documentation was found")
				}
				e.term.Send("\x1b")
			})
			ran, err := os.ReadFile(sentinelLog)
			if tc.offer {
				if err != nil || len(ran) == 0 {
					t.Fatal("the approved probe did not run")
				}
			} else if err == nil && len(ran) > 0 {
				t.Fatal("the target ran without the probe offered")
			}
		})
	}
}

// TestRealFromStdinRejectsTerminal covers the pipe requirement: at a
// real prompt, stdin is the terminal and --from-stdin refuses to run.
func TestRealFromStdinRejectsTerminal(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	e.runInteractive("hmm --from-stdin grep >| @OUT@out 2>| @OUT@err; print -r -- RC=$? >| @OUT@rc", nil)
	if got := e.outFile("out"); got != "" {
		t.Fatalf("stdout = %q, want empty", got)
	}
	if !strings.Contains(e.outFile("err"), "needs a pipe") {
		t.Fatalf("stderr = %q, want the pipe requirement", e.outFile("err"))
	}
	if got, want := e.outFile("rc"), "RC=1\n"; got != want {
		t.Fatalf("exit status = %q, want %q", got, want)
	}
}
