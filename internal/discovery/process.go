package discovery

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// limits bound one external lookup or source.
type limits struct {
	timeout  time.Duration
	maxBytes int
}

// The v0.1 bounds for each external lookup and each source.
const (
	lookupTimeout = 2 * time.Second
	sourceBound   = 2 << 20 // 2 MiB
)

// defaultLimits returns the v0.1 bounds.
func defaultLimits() limits {
	return limits{timeout: lookupTimeout, maxBytes: sourceBound}
}

// process describes one direct program invocation. No shell is involved.
type process struct {
	path string
	args []string
	env  []string // nil inherits the current environment
}

// capture is what a bounded run produced.
type capture struct {
	stdout    []byte
	stderr    []byte
	truncated bool // output exceeded the byte bound and was cut
	timedOut  bool // the run exceeded the time bound
	exitCode  int  // 0 on success; nonzero or -1 when killed
}

// completeness classifies a capture. Truncation wins over timeout because
// exceeding the bound stops the process.
func (c capture) completeness() Completeness {
	switch {
	case c.truncated:
		return Truncated
	case c.timedOut:
		return TimedOut
	case c.exitCode != 0:
		return ExitFailed
	}
	return Complete
}

// runFunc runs a process within limits. It returns an error only when the
// process could not be started or the caller's context was cancelled;
// timeouts, truncation and exit status are reported in the capture.
type runFunc func(ctx context.Context, p process, l limits) (capture, error)

// waitDelay bounds how long a run waits for output pipes after the
// process exits or is killed, in case a descendant that left the process
// group still holds them.
const waitDelay = 250 * time.Millisecond

// runBounded is the real runFunc. Stdin is the null device, so the
// target sees end of input immediately and can never read the terminal.
//
// The target leads a process group of its own. A timeout, an output
// overflow or cancellation kills the whole group, and so does the end of
// every run, so no child the target started outlives it. Once every
// member is gone the output pipes reach end of file, so output written
// before the kill is still collected.
func runBounded(ctx context.Context, p process, l limits) (capture, error) {
	runCtx, cancel := context.WithTimeout(ctx, l.timeout)
	defer cancel()

	out := &boundedOutput{limit: l.maxBytes, overflow: cancel}
	cmd := exec.CommandContext(runCtx, p.path, p.args...)
	cmd.Env = p.env
	cmd.Stdin = nil
	cmd.Stdout = out.stream(&out.stdout)
	cmd.Stderr = out.stream(&out.stderr)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killGroup(cmd.Process.Pid) }
	cmd.WaitDelay = waitDelay

	err := cmd.Run()
	if cmd.Process != nil {
		// Children of a target that exited on its own may still run.
		// The result is already decided and an empty group is the
		// expected case, so the outcome of this sweep is not reported.
		_ = killGroup(cmd.Process.Pid)
	}
	c := capture{stdout: out.stdout, stderr: out.stderr, truncated: out.truncated}
	if ctx.Err() != nil {
		return c, ctx.Err()
	}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		c.timedOut = true
	}
	var exitErr *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exitErr):
		c.exitCode = exitErr.ExitCode()
	case c.truncated || c.timedOut || errors.Is(err, exec.ErrWaitDelay):
		c.exitCode = -1
	default:
		return c, err
	}
	return c, nil
}

// killGroup kills every process in the group led by pid. A group with no
// members left is reported as os.ErrProcessDone, as exec.Cmd.Cancel
// expects for a process that already finished.
func killGroup(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}

// boundedOutput collects stdout and stderr under one shared byte limit.
// Past the limit it discards output, records truncation and stops the
// process. Writes never fail, so the copy goroutines never error.
type boundedOutput struct {
	mu        sync.Mutex
	limit     int
	used      int
	stdout    []byte
	stderr    []byte
	truncated bool
	overflow  func()
}

type boundedStream struct {
	o   *boundedOutput
	dst *[]byte
}

func (o *boundedOutput) stream(dst *[]byte) boundedStream {
	return boundedStream{o: o, dst: dst}
}

func (s boundedStream) Write(b []byte) (int, error) {
	o := s.o
	o.mu.Lock()
	defer o.mu.Unlock()
	room := o.limit - o.used
	if room >= len(b) {
		*s.dst = append(*s.dst, b...)
		o.used += len(b)
		return len(b), nil
	}
	if room > 0 {
		*s.dst = append(*s.dst, b[:room]...)
		o.used += room
	}
	if !o.truncated {
		o.truncated = true
		o.overflow()
	}
	return len(b), nil
}
