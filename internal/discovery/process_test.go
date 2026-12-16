package discovery

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRunBoundedCapturesBothStreams(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "tool", "echo out; echo err >&2; exit 3")
	c, err := runBounded(context.Background(), process{path: s.path, args: []string{"a", "b"}}, defaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if string(c.stdout) != "out\n" || string(c.stderr) != "err\n" || c.exitCode != 3 {
		t.Fatalf("capture = %+v", c)
	}
	if c.completeness() != ExitFailed {
		t.Fatalf("completeness = %v, want ExitFailed", c.completeness())
	}
	if got := s.invocations(t); len(got) != 1 || got[0] != "a b" {
		t.Fatalf("invocations = %q", got)
	}
}

func TestRunBoundedTimeout(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "slow", "echo partial; ready; exec sleep 30")
	var elapsed time.Duration
	c, bound := runPastStartup(t, s, 500*time.Millisecond, endsByTimeout, "partial", func(bound time.Duration) capture {
		start := time.Now()
		c, err := runBounded(context.Background(), process{path: s.path}, limits{timeout: bound, maxBytes: 1 << 20})
		elapsed = time.Since(start)
		if err != nil {
			t.Fatal(err)
		}
		return c
	})
	if !c.timedOut || c.completeness() != TimedOut || string(c.stdout) != "partial\n" {
		t.Fatalf("capture = %+v", c)
	}
	// The fixture sleeps far longer than any bound, so a run that waited
	// for it to finish would take this long.
	if elapsed > bound+5*time.Second {
		t.Fatalf("a %v timeout took %v", bound, elapsed)
	}
}

func TestRunBoundedTruncates(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "loud", "i=0; while [ $i -lt 200 ]; do echo 0123456789012345678901234567890123456789; i=$((i+1)); done; echo tail >&2")
	c, err := runBounded(context.Background(), process{path: s.path}, limits{timeout: 2 * time.Second, maxBytes: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if !c.truncated || c.completeness() != Truncated {
		t.Fatalf("capture truncated=%v completeness=%v", c.truncated, c.completeness())
	}
	if n := len(c.stdout) + len(c.stderr); n != 1000 {
		t.Fatalf("kept %d bytes, want exactly the 1000-byte bound", n)
	}
}

func TestRunBoundedStdinIsClosed(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reader", "")
	if _, err := runBounded(context.Background(), process{path: s.path}, defaultLimits()); err != nil {
		t.Fatal(err)
	}
	if data := readFileOrEmpty(t, s.stdin); len(data) != 0 {
		t.Fatalf("target read %q from stdin", data)
	}
}

func TestRunBoundedStartFailure(t *testing.T) {
	isolate(t)
	if _, err := runBounded(context.Background(), process{path: "/nonexistent/tool"}, defaultLimits()); err == nil {
		t.Fatal("expected a start error")
	}
}

func TestRunBoundedCancelled(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "slow", "exec sleep 5")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	if _, err := runBounded(ctx, process{path: s.path}, defaultLimits()); err != context.Canceled {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

// childFixture starts a background child that records its PID in path
// and keeps running past any bound. Unless quiet, the child also holds
// the run's output pipes.
func childFixture(path string, quiet bool) string {
	start := "sleep 30 &"
	if quiet {
		start = "sleep 30 >/dev/null 2>&1 &"
	}
	return start + " echo $! > '" + path + "'\n"
}

// assertChildGone fails unless the child whose PID is recorded in path
// has stopped, allowing a generous moment for the kill to land.
func assertChildGone(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the fixture never recorded its child: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("child PID %q: %v", data, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("child %d outlived the run (kill -0: %v)", pid, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRunBoundedKillsChildrenOnTimeout(t *testing.T) {
	e := isolate(t)
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	s := writeSentinel(t, e.bin, "slow", childFixture(pidFile, false)+"echo partial; ready; exec sleep 30")
	c, _ := runPastStartup(t, s, 500*time.Millisecond, endsByTimeout, "partial", func(bound time.Duration) capture {
		c, err := runBounded(context.Background(), process{path: s.path}, limits{timeout: bound, maxBytes: 1 << 20})
		if err != nil {
			t.Fatal(err)
		}
		return c
	})
	if !c.timedOut || string(c.stdout) != "partial\n" {
		t.Fatalf("capture = %+v", c)
	}
	assertChildGone(t, pidFile)
}

func TestRunBoundedKillsChildrenOnOverflow(t *testing.T) {
	e := isolate(t)
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	s := writeSentinel(t, e.bin, "loud", childFixture(pidFile, false)+"while :; do echo 0123456789012345678901234567890123456789; done")
	c, err := runBounded(context.Background(), process{path: s.path}, limits{timeout: generousBound, maxBytes: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if !c.truncated || len(c.stdout) != 1000 {
		t.Fatalf("truncated=%v kept %d bytes, want the 1000-byte bound", c.truncated, len(c.stdout))
	}
	assertChildGone(t, pidFile)
}

func TestRunBoundedKillsChildrenOnCancel(t *testing.T) {
	e := isolate(t)
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	s := writeSentinel(t, e.bin, "slow", childFixture(pidFile, false)+"ready; exec sleep 30")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	defer close(done)
	go func() {
		// Cancel only once the child exists, however slowly it starts.
		for {
			if _, err := os.Stat(s.ready); err == nil {
				break
			}
			select {
			case <-done:
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
		cancel()
	}()
	if _, err := runBounded(ctx, process{path: s.path}, limits{timeout: generousBound, maxBytes: 1 << 20}); err != context.Canceled {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	assertChildGone(t, pidFile)
}

func TestRunBoundedKillsChildrenAfterExit(t *testing.T) {
	e := isolate(t)
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	s := writeSentinel(t, e.bin, "tool", childFixture(pidFile, true)+"echo done")
	c, err := runBounded(context.Background(), process{path: s.path}, limits{timeout: generousBound, maxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if c.exitCode != 0 || c.timedOut || string(c.stdout) != "done\n" {
		t.Fatalf("capture = %+v", c)
	}
	assertChildGone(t, pidFile)
}

func TestBoundedOutputSharedLimit(t *testing.T) {
	stopped := 0
	o := &boundedOutput{limit: 5, overflow: func() { stopped++ }}
	out, errw := o.stream(&o.stdout), o.stream(&o.stderr)
	for _, w := range []struct {
		s boundedStream
		b string
	}{{out, "abc"}, {errw, "def"}, {out, "ghi"}} {
		if n, err := w.s.Write([]byte(w.b)); n != len(w.b) || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	if !bytes.Equal(o.stdout, []byte("abc")) || !bytes.Equal(o.stderr, []byte("de")) || !o.truncated || stopped != 1 {
		t.Fatalf("stdout %q stderr %q truncated %v stopped %d", o.stdout, o.stderr, o.truncated, stopped)
	}
}
