package shell

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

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

const dockerStubRoff = `.TH DOCKER 1
.SH NAME
docker - Docker image and container command line interface
.SH SYNOPSIS
.B docker
[OPTIONS] COMMAND [ARG...]
.SH OPTIONS
.TP
.B -c, --context string
Name of the context to use to connect to the endpoint
.SH COMMANDS
Use "docker help" or "docker --help" to get an overview of available commands.
`

const gitRoff = `.TH GIT 1
.SH NAME
git - the stupid content tracker
.SH SYNOPSIS
.B git
[-C path] command
.SH OPTIONS
.TP
.B -C IpathR
Run as if git was started in path instead of the current directory
.SH GIT COMMANDS
We divide Git into high level and low level commands.
.SH "HIGH-LEVEL COMMANDS (PORCELAIN)"
We separate the porcelain commands into the main commands and some
ancillary user utilities.
.SS "Main porcelain commands"
.TP
.B git-add(1)
Add file contents to the index.
.TP
.B git-log(1)
Show commit logs.
.TP
.B git-commit(1)
Record changes to the repository.
`

const gitLogRoff = `.TH GIT-LOG 1
.SH NAME
git-log - Show commit logs
.SH SYNOPSIS
.B git log
[--oneline] [--stat] [revision]
.SH OPTIONS
.TP
.B --oneline
Show commits in a one-line format
.TP
.B --stat
Show the diffstat for the commits as well
`

const sudoRoff = `.TH SUDO 8
.SH NAME
sudo \\- execute a command as another user
.SH SYNOPSIS
.B sudo
[\\fB\\-u\\fR \\fIuser\\fR] \\fIcommand\\fR
.SH OPTIONS
.TP
.B \\-u, \\-\\-user=\\fIuser\\fR
Run the command as the named user
.TP
.B \\-i
Run a login shell as the target user
`

const headRoff = `.TH HEAD 1
.SH NAME
head \- output the first part of files
.SH SYNOPSIS
.B head
[\fB\-n\fR \fINUM\fR] [\fIFILE\fR]...
.SH OPTIONS
.TP
.B \-n, \-\-lines=\fINUM\fR
Print the first NUM lines
`

// realEnv is a zsh -f session with the real hmm binary on PATH and
// hermetic manuals under an isolated MANPATH.
type realEnv struct {
	*session
	bin     string
	manRoot string
}

// The live preview can still be visible during picker teardown. Wait for
// ZLE's next redraw before sending keys that only the shell should read.
// An OSC marker leaves the emulated screen unchanged.
const widgetRedraw = `
_hmmtest_redraw() {
  if [[ $LASTWIDGET == hmm-pick || $LASTWIDGET == hmm-explain ]]; then
    print -rn -- $'\e]0;HMMTEST-REDRAW\a'
  fi
}
zle -N zle-line-pre-redraw _hmmtest_redraw
`

func (e *realEnv) waitWidgetReturn() {
	e.t.Helper()
	e.term.WaitFor("\x1b]0;HMMTEST-REDRAW\a", timeout)
}

func (e *realEnv) wantLine(want line) {
	e.t.Helper()
	e.waitWidgetReturn()
	e.session.wantLine(want)
}

// startReal builds the real binary and starts zsh -f with it on PATH,
// the system man reachable, and MANPATH pointed at fixtures.
func startReal(t *testing.T, roff map[string]string) *realEnv {
	t.Helper()
	return startRealOn(t, roff, ptyhelp.Start)
}

// startRealOn is startReal on a terminal that start creates, such as one
// that never reports the cursor position.
func startRealOn(t *testing.T, roff map[string]string, start func(testing.TB, *exec.Cmd, ptyhelp.Size) *ptyhelp.Terminal) *realEnv {
	t.Helper()
	// The bin directory's name reaches the screen inside probe prompts,
	// so keep it short: the default temp tree is deep on macOS.
	bin, err := os.MkdirTemp("/tmp", "hmmbin")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(bin) })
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
	writeFile(t, filepath.Join(dir, "setup.zsh"), testSetup+widgetRedraw, 0o644)
	env := ptyhelp.IsolatedEnv(t, bin, "/usr/bin", "/bin")
	env = append(env, "HMMTEST_DIR="+dir, "MANPATH="+manRoot)
	cmd := exec.Command(zsh, "-f")
	cmd.Env = env
	cmd.Dir = dir
	s := &session{t: t, dir: dir, home: envValue(env, "HOME")}
	s.term = start(t, cmd, ptyhelp.Size{Rows: 30, Cols: 100})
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

// waitRowUnder blocks until the screen row right after the first row
// ending in line reads marks, ignoring trailing spaces. A line ending in
// a newline must be the whole row.
func (sc *screen) waitRowUnder(t *testing.T, line, marks string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		sc.replay()
		rows := strings.Split(sc.vt.Text(), "\n")
		for i := 0; i+1 < len(rows); i++ {
			row := strings.TrimRight(rows[i], " ")
			if strings.HasSuffix(line, "\n") && row != strings.TrimSuffix(line, "\n") || !strings.HasSuffix(row, strings.TrimSuffix(line, "\n")) {
				continue
			}
			if strings.TrimRight(rows[i+1], " ") == marks {
				return
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %q under %q; screen:\n%s", marks, line, sc.vt.Text())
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
		sc.waitScreen(t, "esc cancel")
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

func TestRealWidgetBareFlagName(t *testing.T) {
	e := startReal(t, map[string]string{"reporter": readRoff(t, "reporter.1")})
	e.sourceWidget()
	e.enter("reporter ", "")
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	e.term.Send("compact")
	sc.waitScreen(t, "> compact")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	const want = "reporter --compact "
	e.wantLine(line{left: want, cursor: len(want)})
}

// TestRealStandaloneGrepV is the CLI acceptance: selecting -v in
// hmm grep prints only grep -v.
func TestRealStandaloneGrepV(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	sc := e.newScreen()
	e.runInteractive("hmm grep >| @OUT@out 2>| @OUT@err", func() {
		sc.waitScreen(t, "esc cancel")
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
		sc.waitScreen(t, "esc cancel")
		e.term.Send("ignore case")
		sc.waitScreen(t, "> ignore case")
		e.term.Send("\t")
		sc.waitScreen(t, "┃ -i")
		e.term.Send(bs)
		sc.waitScreen(t, "Read patterns from FILE")
		e.term.Send("line numbers")
		sc.waitScreen(t, "> line numbers")
		e.term.Send("\t")
		sc.waitScreen(t, "┃ -n")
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
		sc.waitScreen(t, "esc cancel")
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
		sc.waitScreen(t, "esc cancel")
		e.term.Send("name")
		sc.waitScreen(t, "Test the file name")
		e.term.Send("\r")
		sc.waitScreen(t, "Starting path for find")
		e.term.Send(".")
		e.term.Send("\r")
		sc.waitScreen(t, "type a value")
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
	sc.waitScreen(t, "esc cancel")
	e.term.Send("ignore case")
	sc.waitScreen(t, "> ignore case")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	sc.waitScreen(t, "% grep -i")
	e.wantLine(line{left: "grep -i ", right: "", cursor: len("grep -i ")})
	if before.left != "grep " {
		t.Fatalf("line moved unexpectedly: %+v", before)
	}
}

// TestRealWidgetPreviewsTheLineLive checks the edited line shows on the
// prompt while the picker is open, and that Esc puts the line back.
func TestRealWidgetPreviewsTheLineLive(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	e.sourceWidget()
	e.enter(`grep `, `README.md`)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	e.term.Send("line numbers")
	sc.waitScreen(t, "% grep -n README.md")
	if !strings.Contains(sc.vt.Text(), "esc cancel") {
		t.Fatalf("the picker closed before the preview showed:\n%s", sc.vt.Text())
	}
	e.term.Send("\x1b")
	sc.waitGone(t, "esc cancel")
	sc.waitScreen(t, "% grep README.md")
	e.wantLine(line{left: `grep `, right: `README.md`, cursor: len(`grep `)})
}

// TestRealWidgetWorksWithoutCursorReports checks a terminal that never
// reports the cursor still gets the picker, drawn below the line, and
// the insertion.
func TestRealWidgetWorksWithoutCursorReports(t *testing.T) {
	e := startRealOn(t, map[string]string{"grep": grepRoff}, ptyhelp.StartWithoutCursorReports)
	e.sourceWidget()
	e.enter("grep ", "")
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	e.term.Send("ignore case")
	sc.waitScreen(t, "> ignore case")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	e.wantLine(line{left: "grep -i ", right: "", cursor: len("grep -i ")})
}

// TestRealInitZshBindsTheWidgets checks the widgets printed by the
// binary load with eval and bind the default keys.
func TestRealInitZshBindsTheWidgets(t *testing.T) {
	e := startReal(t, nil)
	e.exec(`eval "$(hmm init zsh)"`)
	if got := e.binding("^Xo"); got != "hmm-pick" {
		t.Errorf("^Xo = %s, want hmm-pick", got)
	}
	if got := e.binding("^Xx"); got != "hmm-explain" {
		t.Errorf("^Xx = %s, want hmm-explain", got)
	}
}

// TestRealExplainMarksTheTypedLine checks Explain marks the selected
// part on the row under the line the user typed, moves the marks with
// the selection, and clears them on close.
func TestRealExplainMarksTheTypedLine(t *testing.T) {
	const typed = "grep -in TODO README.md"
	e := startReal(t, map[string]string{"grep": grepRoff})
	e.sourceWidget()
	e.enter("grep -in TODO ", "README.md")
	sc := e.newScreen()
	e.term.Send(explainKey)
	sc.waitScreen(t, "esc cancel")
	sc.waitRowUnder(t, "% "+typed, strings.Repeat(" ", len("% grep -in TODO "))+"^^^^^^^^^")
	if n := strings.Count(sc.vt.Text(), typed); n != 1 {
		t.Fatalf("the line shows %d times, want only the typed one:\n%s", n, sc.vt.Text())
	}
	e.term.Send("\x1b[A")
	sc.waitRowUnder(t, "% "+typed, strings.Repeat(" ", len("% grep -in "))+"^^^^")
	e.term.Send("\x1b")
	sc.waitGone(t, "esc cancel")
	sc.waitGone(t, "^")
	e.wantLine(line{left: "grep -in TODO ", right: "README.md", cursor: len("grep -in TODO ")})
}

// TestRealExplainRepeatsTheLineWithoutCursorReports checks a terminal
// that never reports the cursor still gets the explanation, with the
// line repeated and marked inside it.
func TestRealExplainRepeatsTheLineWithoutCursorReports(t *testing.T) {
	const typed = "grep -in TODO README.md"
	e := startRealOn(t, map[string]string{"grep": grepRoff}, ptyhelp.StartWithoutCursorReports)
	e.sourceWidget()
	e.enter("grep -in TODO ", "README.md")
	sc := e.newScreen()
	e.term.Send(explainKey)
	sc.waitScreen(t, "esc cancel")
	sc.waitRowUnder(t, typed+"\n", strings.Repeat(" ", len("grep -in TODO "))+"^^^^^^^^^")
	e.term.Send("\x1b")
	sc.waitGone(t, "esc cancel")
	e.wantLine(line{left: "grep -in TODO ", right: "README.md", cursor: len("grep -in TODO ")})
}

// TestRealWidgetGrepN is zsh.md example 2: grep -i |"TODO" ./src +
// line numbers -> -n, with the right half preserved.
func TestRealWidgetGrepN(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	e.sourceWidget()
	e.enter(`grep -i `, `"TODO" ./src`)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	e.term.Send("line numbers")
	sc.waitScreen(t, "> line numbers")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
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
	sc.waitScreen(t, "esc cancel")
	e.term.Send("modified")
	sc.waitScreen(t, "> modified")
	e.term.Send("\r")
	sc.waitScreen(t, "type a value")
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
	sc.waitScreen(t, "esc cancel")
	e.term.Send("\x1b")
	// The prompt line stays on screen while the picker is open, so the
	// picker's own footer going away is what proves the session ended.
	sc.waitGone(t, "esc cancel")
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

// TestRealWidgetPipelineEditsTheStageAtTheCursor is the pipeline
// acceptance: the cursor before TODO targets grep, the edit lands in
// that stage, and the other stages keep their exact bytes.
func TestRealWidgetPipelineEditsTheStageAtTheCursor(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	e.sourceWidget()
	e.enter(`grep `, `TODO | head -20`)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	e.term.Send("ignore case")
	sc.waitScreen(t, "> ignore case")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	sc.waitScreen(t, "% grep -i TODO | head -20")
	e.wantLine(line{left: `grep -i `, right: `TODO | head -20`, cursor: len(`grep -i `)})
}

// TestRealWidgetPipelineMiddleStage: the issue's own example, a cursor
// before TODO in the middle of three stages targets grep, and both
// other stages keep their exact bytes.
func TestRealWidgetPipelineMiddleStage(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff, "head": headRoff})
	e.sourceWidget()
	e.enter(`git log --oneline | grep `, `TODO | head -20`)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	e.term.Send("ignore case")
	sc.waitScreen(t, "> ignore case")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	sc.waitScreen(t, "% git log --oneline | grep -i TODO | head -20")
	e.wantLine(line{left: `git log --oneline | grep -i `, right: `TODO | head -20`, cursor: len(`git log --oneline | grep -i `)})
}

// TestRealWidgetSudoWithNonASCII: an edit behind sudo leaves non-ASCII
// text byte for byte unchanged on both sides of the cursor.
func TestRealWidgetSudoWithNonASCII(t *testing.T) {
	e := startReal(t, map[string]string{"sudo": sudoRoff, "grep": grepRoff})
	e.sourceWidget()
	e.enter(`sudo -u déploy grep `, `'туды'`)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	e.term.Send("line numbers")
	sc.waitScreen(t, "> line numbers")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	sc.waitScreen(t, `% sudo -u déploy grep -n 'туды'`)
	e.wantLine(line{left: `sudo -u déploy grep -n `, right: `'туды'`, cursor: utf8.RuneCountInString(`sudo -u déploy grep -n `)})
}

// TestRealWidgetPipelineWithNonASCIIStages: an edit in the first stage
// leaves non-ASCII text in the later stages byte for byte unchanged.
func TestRealWidgetPipelineWithNonASCIIStages(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff})
	e.sourceWidget()
	e.enter(`grep `, `'туды' | head -20`)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	e.term.Send("line numbers")
	sc.waitScreen(t, "> line numbers")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	e.wantLine(line{left: `grep -n `, right: `'туды' | head -20`, cursor: len(`grep -n `)})
}

// TestRealWidgetPipelineEditsTheLastStage: the cursor at the end of a
// pipeline targets the last stage, and the earlier stages keep their
// bytes.
func TestRealWidgetPipelineEditsTheLastStage(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff, "head": headRoff})
	e.sourceWidget()
	e.enter(`grep TODO | head `, ``)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	e.term.Send("first NUM")
	sc.waitScreen(t, "> first NUM")
	e.term.Send("\r")
	sc.waitScreen(t, "type a value")
	e.term.Send("5")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	sc.waitScreen(t, "% grep TODO | head -n 5")
	e.wantLine(line{left: `grep TODO | head -n 5 `, right: ``, cursor: len(`grep TODO | head -n 5 `)})
}

// probeScript writes a stand-in executable into the session's PATH that
// logs its invocations and prints the given help text when its
// arguments match args exactly.
func probeScript(t *testing.T, path, helpPath string, args ...string) {
	t.Helper()
	probeLogPath = filepath.Join(t.TempDir(), "runs.log")
	conditions := "[ \"$#\" -eq " + itoa(len(args)) + " ]"
	for i, a := range args {
		conditions += " && [ \"$" + itoa(i+1) + "\" = '" + a + "' ]"
	}
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> '" + probeLogPath + "'\n" +
		conditions + " && exec cat '" + helpPath + "'\n" +
		"exit 1\n"
	writeFile(t, path, script, 0o755)
}

// probeLogPath is the current test's probe run log.
var probeLogPath string

// probeRuns counts the logged probe invocations so far: one line each,
// whatever the arguments.
func probeRuns(t *testing.T) int {
	t.Helper()
	data, err := os.ReadFile(probeLogPath)
	if errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(strings.Split(strings.TrimRight(string(data), "\n"), "\n"))
}

// TestRealWidgetDockerComposeUpProbesTheChain: docker's manual lists no
// commands, so compose and up stay pending and the default asks before
// passing them; an approval brings compose up's options, and the help
// is remembered.
func TestRealWidgetDockerComposeUpProbesTheChain(t *testing.T) {
	e := startReal(t, map[string]string{"docker": dockerStubRoff})
	help := filepath.Join("..", "internal", "discovery", "testdata", "docker-compose-up-help.txt")
	abs, err := filepath.Abs(help)
	if err != nil {
		t.Fatal(err)
	}
	probeScript(t, filepath.Join(e.bin, "docker"), abs, "compose", "up", "--help")
	e.sourceWidget()
	e.enter(`docker compose up `, ``)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	// The probe on offer keeps the live preview: the shell line stays
	// on screen, like any other open.
	sc.waitScreen(t, "% docker compose up")
	sc.waitScreen(t, "--context")
	sc.waitScreen(t, "[y/N]")
	e.term.Send("y")
	sc.waitScreen(t, "% docker compose up")
	sc.waitScreen(t, "--detach")
	e.term.Send("detach")
	sc.waitScreen(t, "> detach")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	sc.waitScreen(t, "% docker compose up -d")
	e.wantLine(line{left: `docker compose up -d `, right: ``, cursor: len(`docker compose up -d `)})
	if n := probeRuns(t); n != 1 {
		t.Fatalf("the probe ran %d times, want once", n)
	}

	// The help is remembered: the same line opens straight to compose
	// up's options without running it again.
	e.term.Send("\x15") // kill-whole-line
	e.enter(`docker compose up `, ``)
	sc = e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "--detach")
	sc.waitGone(t, "[y/N]")
	e.term.Send("\x1b")
	sc.waitGone(t, "esc cancel")
	e.wantLine(line{left: `docker compose up `, right: ``, cursor: len(`docker compose up `)})
	if n := probeRuns(t); n != 1 {
		t.Fatalf("the probe ran %d times after a second session, want still once", n)
	}
}

// TestRealWidgetProbeKeepsTheLineOnAShortTerminal: on a 19-row
// terminal the probe's document cannot outgrow the rows reserved
// below the shell line; the line and its preview stay on screen.
func TestRealWidgetProbeKeepsTheLineOnAShortTerminal(t *testing.T) {
	e := startRealOn(t, map[string]string{"docker": dockerStubRoff}, func(tb testing.TB, cmd *exec.Cmd, size ptyhelp.Size) *ptyhelp.Terminal {
		return ptyhelp.Start(tb, cmd, ptyhelp.Size{Rows: 19, Cols: 100})
	})
	help := filepath.Join("..", "internal", "discovery", "testdata", "docker-compose-up-help.txt")
	abs, err := filepath.Abs(help)
	if err != nil {
		t.Fatal(err)
	}
	probeScript(t, filepath.Join(e.bin, "docker"), abs, "compose", "up", "--help")
	e.sourceWidget()
	e.enter(`docker compose up `, ``)
	sc := &screen{rows: 19, cols: 100, term: e.term}
	e.term.Send(pickKey)
	sc.waitScreen(t, "[y/N]")
	e.term.Send("y")
	sc.waitScreen(t, "--detach")
	sc.waitScreen(t, "% docker compose up")
	// The live preview projects the highlighted option from the anchor
	// the line was placed for: the subcommand words stay on screen.
	e.term.Send("\x1b[B")
	sc.waitScreen(t, "% docker compose up --abort-on-container-exit")
	e.term.Send("\x1b")
	sc.waitGone(t, "esc cancel")
	if n := probeRuns(t); n != 1 {
		t.Fatalf("the probe ran %d times, want once", n)
	}
}

// TestRealWidgetPopSendProbesOnce: pop has no manual and nothing lists
// send yet, so the default asks before running pop send --help; an
// approval brings its options, and the help is remembered.
func TestRealWidgetPopSendProbesOnce(t *testing.T) {
	e := startReal(t, nil)
	help, err := filepath.Abs(filepath.Join("..", "internal", "discovery", "testdata", "pop-send-help.txt"))
	if err != nil {
		t.Fatal(err)
	}
	probeScript(t, filepath.Join(e.bin, "pop"), help, "send", "--help")
	e.sourceWidget()
	e.enter(`pop send `, ``)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "no documentation was found")
	// The probe on offer keeps the live preview: the shell line stays
	// on screen, like any other open.
	sc.waitScreen(t, "% pop send")
	sc.waitScreen(t, "[y/N]")
	e.term.Send("y")
	sc.waitScreen(t, "% pop send")
	sc.waitScreen(t, "--channel")
	e.term.Send("channel")
	sc.waitScreen(t, "> channel")
	e.term.Send("\r")
	sc.waitScreen(t, "type a value")
	e.term.Send("deploys")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	sc.waitScreen(t, "% pop send -c deploys")
	e.wantLine(line{left: `pop send -c deploys `, right: ``, cursor: len(`pop send -c deploys `)})
	if n := probeRuns(t); n != 1 {
		t.Fatalf("the probe ran %d times, want once", n)
	}

	// The help is remembered: it doesn't run the second time.
	e.term.Send("\x15")
	e.enter(`pop send `, ``)
	sc = e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "--channel")
	sc.waitGone(t, "[y/N]")
	e.term.Send("\x1b")
	sc.waitGone(t, "esc cancel")
	if n := probeRuns(t); n != 1 {
		t.Fatalf("the probe ran %d times after a second session, want still once", n)
	}
}

// TestRealWidgetPopListsItsCommands: pop's help lists its commands, so
// once its --help has run the picker lists them next to nothing else,
// and choosing one inserts its name.
func TestRealWidgetPopListsItsCommands(t *testing.T) {
	e := startReal(t, nil)
	help, err := filepath.Abs(filepath.Join("..", "internal", "discovery", "testdata", "pop-help.txt"))
	if err != nil {
		t.Fatal(err)
	}
	probeScript(t, filepath.Join(e.bin, "pop"), help, "--help")
	e.sourceWidget()
	e.enter(`pop `, ``)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "send")
	sc.waitScreen(t, "Send a notification")
	e.term.Send("notification")
	sc.waitScreen(t, "> notification")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	sc.waitScreen(t, "% pop send")
	e.wantLine(line{left: `pop send `, right: ``, cursor: len(`pop send `)})
	if n := probeRuns(t); n != 1 {
		t.Fatalf("the probe ran %d times, want once", n)
	}
}

// TestRealWidgetListedSubcommandProbesWithoutAsking: once pop's own
// help, which runs without asking, lists send, the default runs pop
// send --help without asking too.
func TestRealWidgetListedSubcommandProbesWithoutAsking(t *testing.T) {
	e := startReal(t, nil)
	root, err := filepath.Abs(filepath.Join("..", "internal", "discovery", "testdata", "pop-help.txt"))
	if err != nil {
		t.Fatal(err)
	}
	send, err := filepath.Abs(filepath.Join("..", "internal", "discovery", "testdata", "pop-send-help.txt"))
	if err != nil {
		t.Fatal(err)
	}
	probeLogPath = filepath.Join(t.TempDir(), "runs.log")
	writeFile(t, filepath.Join(e.bin, "pop"), "#!/bin/sh\n"+
		"printf '%s\\n' \"$*\" >> '"+probeLogPath+"'\n"+
		"[ \"$*\" = '--help' ] && exec cat '"+root+"'\n"+
		"[ \"$*\" = 'send --help' ] && exec cat '"+send+"'\n"+
		"exit 1\n", 0o755)
	e.sourceWidget()
	e.enter(`pop `, ``)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "Send a notification")
	sc.waitGone(t, "[y/N]")
	e.term.Send("\x1b")
	sc.waitGone(t, "esc cancel")
	e.waitWidgetReturn()

	e.term.Send("\x15")
	e.enter(`pop send `, ``)
	sc = e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "--channel")
	sc.waitGone(t, "[y/N]")
	e.term.Send("\x1b")
	sc.waitGone(t, "esc cancel")
	if n := probeRuns(t); n != 2 {
		t.Fatalf("the probes ran %d times, want pop --help then pop send --help", n)
	}
}

// TestRealWidgetSubcommandChainTargetsTheSubcommand: git -C src log
// targets git log, reads git-log(1)'s options, and keeps -C src with git.
func TestRealWidgetSubcommandChainTargetsTheSubcommand(t *testing.T) {
	e := startReal(t, map[string]string{"git": gitRoff, "git-log": gitLogRoff})
	e.sourceWidget()
	e.enter(`git -C src log `, ``)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	e.term.Send("one-line")
	sc.waitScreen(t, "> one-line")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	sc.waitScreen(t, "% git -C src log --oneline")
	e.wantLine(line{left: `git -C src log --oneline `, right: ``, cursor: len(`git -C src log --oneline `)})
}

// TestRealWidgetSubcommandChainKeepsNonASCII: the insertion lands before
// the subcommand's first operand and leaves its bytes unchanged.
func TestRealWidgetSubcommandChainKeepsNonASCII(t *testing.T) {
	e := startReal(t, map[string]string{"git": gitRoff, "git-log": gitLogRoff})
	e.sourceWidget()
	e.enter(`git -C src log `, `'туды'`)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	e.term.Send("diffstat")
	sc.waitScreen(t, "> diffstat")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	sc.waitScreen(t, `% git -C src log --stat 'туды'`)
	e.wantLine(line{left: `git -C src log --stat `, right: `'туды'`, cursor: len(`git -C src log --stat `)})
}

// TestRealWidgetSudoTargetsTheWrappedCommand: the pick widget behind
// sudo edits the wrapped command; sudo's own words keep their bytes.
func TestRealWidgetSudoTargetsTheWrappedCommand(t *testing.T) {
	e := startReal(t, map[string]string{"sudo": sudoRoff, "find": findRoff})
	e.sourceWidget()
	e.enter(`sudo -u deploy find .`, ``)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	e.term.Send("name")
	sc.waitScreen(t, "> name")
	e.term.Send("\r")
	sc.waitScreen(t, "type a value")
	e.term.Send("*.go")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	sc.waitScreen(t, "% sudo -u deploy find . -name '*.go'")
	e.wantLine(line{left: `sudo -u deploy find . -name '*.go' `, right: ``, cursor: len(`sudo -u deploy find . -name '*.go' `)})
}

// TestRealWidgetSudoGrepInsertsInsideTheWrappedCommand: a cursor before
// TODO targets grep behind sudo, and the wrapper's words are untouched.
func TestRealWidgetSudoGrepInsertsInsideTheWrappedCommand(t *testing.T) {
	e := startReal(t, map[string]string{"sudo": sudoRoff, "grep": grepRoff})
	e.sourceWidget()
	e.enter(`sudo -u deploy grep `, `TODO file`)
	sc := e.newScreen()
	e.term.Send(pickKey)
	sc.waitScreen(t, "esc cancel")
	e.term.Send("ignore case")
	sc.waitScreen(t, "> ignore case")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
	sc.waitScreen(t, "% sudo -u deploy grep -i TODO file")
	e.wantLine(line{left: `sudo -u deploy grep -i `, right: `TODO file`, cursor: len(`sudo -u deploy grep -i `)})
}

// TestRealExplainPipeline covers the pipe row: Explain shows the line's
// stages with the pipe separator as its own row, and never edits.
func TestRealExplainPipeline(t *testing.T) {
	e := startReal(t, map[string]string{"grep": grepRoff, "head": headRoff})
	e.sourceWidget()
	e.enter(`grep -i TODO | head -20`, ``)
	sc := e.newScreen()
	e.term.Send(explainKey)
	sc.waitScreen(t, "Pipe to the next command")
	e.term.Send("\x1b")
	sc.waitGone(t, "esc cancel")
	e.wantLine(line{left: `grep -i TODO | head -20`, right: ``, cursor: len(`grep -i TODO | head -20`)})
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
	sc.waitScreen(t, "esc cancel")
	e.term.Send("\x03")
	sc.waitGone(t, "esc cancel")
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
	sc.waitScreen(t, "esc cancel")
	e.term.Send("line numbers")
	sc.waitScreen(t, "> line numbers")
	e.term.Send("\r")
	sc.waitGone(t, "esc cancel")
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
		sc.waitScreen(t, "esc cancel")
		e.term.Send("ignore case")
		sc.waitScreen(t, "> ignore case")
		e.term.Send("\t")
		sc.waitScreen(t, "┃ -i")
		e.term.Send(bs)
		sc.waitScreen(t, "Read patterns from FILE")
		e.term.Send("line numbers")
		sc.waitScreen(t, "> line numbers")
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
// the target's --help runs without a prompt; with help_probe = "ask" the
// no-source screen offers it and only y runs the target; with "off", no
// offer appears and the target never runs.
func TestRealProbeConsentGatedBySetting(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config string
		probe  probeMode
	}{{
		name:  "default runs the probe",
		probe: probeAuto,
	}, {
		name:   "ask offers the probe",
		config: "[discovery]\nhelp_probe = \"ask\"\n",
		probe:  probeAsks,
	}, {
		name:   "off suppresses it",
		config: "[discovery]\nhelp_probe = \"off\"\n",
		probe:  probeNever,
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
				switch tc.probe {
				case probeAuto:
					sc.waitScreen(t, "Omit blank lines")
					sc.waitGone(t, "[y/N]")
				case probeAsks:
					sc.waitScreen(t, "no documentation was found")
					// The offer line wraps when the resolved path is
					// long, so wait on the wrap-stable tail: [y/N] is
					// one word and never split across rows.
					sc.waitScreen(t, "[y/N]")
					if ran, err := os.ReadFile(sentinelLog); err == nil && len(ran) > 0 {
						t.Fatal("the target ran before consent")
					}
					e.term.Send("y")
					sc.waitScreen(t, "Omit blank lines")
				case probeNever:
					sc.waitScreen(t, "no documentation was found")
					sc.waitGone(t, "[y/N]")
					e.term.Send("y")
					sc.waitScreen(t, "no documentation was found")
				}
				e.term.Send("\x1b")
			})
			ran, err := os.ReadFile(sentinelLog)
			if tc.probe != probeNever {
				if err != nil || len(ran) == 0 {
					t.Fatal("the approved probe did not run")
				}
			} else if err == nil && len(ran) > 0 {
				t.Fatal("the target ran without the probe offered")
			}
		})
	}
}

// probeMode is what a help_probe setting makes the picker do.
type probeMode uint8

const (
	probeAuto probeMode = iota
	probeAsks
	probeNever
)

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
