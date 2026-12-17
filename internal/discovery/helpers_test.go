package discovery

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// reporterHelp is a sentinel body that prints reporter's help text.
const reporterHelp = `cat <<'HELP'
Usage: reporter [OPTION]... [FILE]...
Summarize log files.

  --compact    Omit blank lines
HELP`

// reporterChainHelp is a sentinel body whose usage names the chain it
// was probed with, the way a subcommand's own help names the full
// command: the words it received, minus --help.
const reporterChainHelp = `out="Usage: reporter"
for a in "$@"; do
  if [ "$a" = "--help" ]; then continue; fi
  out="$out $a"
done
printf '%s [OPTION]...\nSummarize log files.\n\n  --compact    Omit blank lines\n' "$out"`

// testEnv is an isolated home, XDG bases, PATH and MANPATH.
type testEnv struct {
	root     string
	bin      string // the only PATH entry
	man      string // the only MANPATH entry
	cacheDir string // $XDG_CACHE_HOME/hmm
}

func isolate(t *testing.T) testEnv {
	t.Helper()
	root := t.TempDir()
	e := testEnv{
		root:     root,
		bin:      filepath.Join(root, "bin"),
		man:      filepath.Join(root, "man"),
		cacheDir: filepath.Join(root, "cache", "hmm"),
	}
	for _, d := range []string{e.bin, filepath.Join(e.man, "man1"), filepath.Join(root, "home")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("PATH", e.bin)
	t.Setenv("MANPATH", e.man)
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "C.UTF-8")
	t.Setenv("MANOPT", "")
	return e
}

// sentinel is a dummy executable that records every invocation.
type sentinel struct {
	path  string
	log   string
	stdin string
	ready string // created when the body calls ready
}

// writeSentinel installs a dummy executable named name in dir. Each run
// appends its arguments to a log and copies its stdin; body runs after.
// The body may call the shell function ready once it has written its
// output, so a test can tell a fixture that never got that far from one
// whose output went missing.
func writeSentinel(t *testing.T, dir, name, body string) sentinel {
	t.Helper()
	s := sentinel{
		path:  filepath.Join(dir, name),
		log:   filepath.Join(t.TempDir(), name+".log"),
		stdin: filepath.Join(t.TempDir(), name+".stdin"),
		ready: filepath.Join(t.TempDir(), name+".ready"),
	}
	// The script sets its own PATH for cat and sleep; the test's PATH
	// stays isolated to the sentinel directory.
	script := "#!/bin/sh\nPATH=/usr/bin:/bin; export PATH\nready() { : > '" + s.ready + "'; }\nprintf '%s\\n' \"$*\" >> '" + s.log + "'\ncat >> '" + s.stdin + "'\n" + body + "\n"
	if err := os.WriteFile(s.path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return s
}

// invocations returns each recorded argument line.
func (s sentinel) invocations(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(s.log)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// reachedReady reports whether a run of the body called ready.
func (s sentinel) reachedReady(t *testing.T) bool {
	t.Helper()
	_, err := os.Stat(s.ready)
	if errors.Is(err, os.ErrNotExist) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	return true
}

// reset forgets earlier runs: their invocations, stdin and ready marker.
func (s sentinel) reset(t *testing.T) {
	t.Helper()
	for _, path := range []string{s.log, s.stdin, s.ready} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
	}
}

// startupBounds are the time bounds tried in turn for a fixture run. A
// loaded machine can spend a whole short bound starting the shell before
// the body prints anything, so a run that is only slow to start is
// repeated with a longer bound, ending at a generous one.
func startupBounds(first time.Duration) []time.Duration {
	bounds := []time.Duration{first}
	for _, d := range []time.Duration{4 * first, generousBound} {
		if d > bounds[len(bounds)-1] && d <= generousBound {
			bounds = append(bounds, d)
		}
	}
	return bounds
}

// generousBound is the last time bound a slow-starting fixture gets.
const generousBound = 10 * time.Second

// fixtureEnd states how a fixture's run is meant to end.
type fixtureEnd uint8

const (
	endsOnItsOwn  fixtureEnd = iota // exits, fails or overflows; never times out
	endsByTimeout                   // calls ready, then blocks until killed
)

// runPastStartup runs a sentinel fixture through run, which performs one
// bounded run with the given time bound and returns its capture. It
// separates slow fixture startup from output lost during cancellation:
//
//   - a run that reached ready must have returned wantOutput; otherwise
//     the output was lost and the test fails;
//   - a run that timed out before ready, or timed out at all when the
//     fixture ends on its own, only started slowly and is repeated with
//     the next bound from startupBounds, up to the last one.
//
// It returns the capture and bound of the last run. The caller asserts
// on whatever else that run returned.
func runPastStartup(t *testing.T, s sentinel, first time.Duration, end fixtureEnd, wantOutput string, run func(time.Duration) capture) (capture, time.Duration) {
	t.Helper()
	var (
		c     capture
		bound time.Duration
	)
	for _, bound = range startupBounds(first) {
		s.reset(t)
		c = run(bound)
		ready := s.reachedReady(t)
		if ready && !strings.Contains(string(c.stdout)+string(c.stderr), wantOutput) {
			t.Fatalf("fixture reached ready within %v but its output was lost: %+v", bound, c)
		}
		if !c.timedOut || ready && end == endsByTimeout {
			break
		}
		t.Logf("fixture timed out within %v before finishing (ready=%v)", bound, ready)
	}
	return c, bound
}

func (s sentinel) assertNeverRan(t *testing.T) {
	t.Helper()
	if inv := s.invocations(t); len(inv) != 0 {
		t.Fatalf("target executable ran without approval: %q", inv)
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func asMissing(t *testing.T, err error) *MissingSourceError {
	t.Helper()
	if !errors.Is(err, ErrNoSource) {
		t.Fatalf("error = %v, want a missing source", err)
	}
	var m *MissingSourceError
	if !errors.As(err, &m) {
		t.Fatalf("error %v is not a *MissingSourceError", err)
	}
	return m
}

func readFileOrEmpty(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return data
}
