package picker

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"hmm/internal/domain"
)

// lifecycleTimeout bounds each wait so a broken lifecycle fails the test
// instead of hanging it. It is far above any expected latency.
const lifecycleTimeout = 10 * time.Second

// scriptedInput is a terminal input the test feeds chunk by chunk. A Read
// blocks until the test sends a chunk or an error, or closes the input.
type scriptedInput struct {
	chunks chan string
	fail   chan error
	closed chan struct{}
}

func newScriptedInput(t *testing.T) *scriptedInput {
	t.Helper()
	in := &scriptedInput{chunks: make(chan string), fail: make(chan error), closed: make(chan struct{})}
	t.Cleanup(func() { close(in.closed) })
	return in
}

func (in *scriptedInput) Read(p []byte) (int, error) {
	select {
	case s := <-in.chunks:
		return copy(p, s), nil
	case err := <-in.fail:
		return 0, err
	case <-in.closed:
		return 0, io.EOF
	}
}

func (in *scriptedInput) send(t *testing.T, s string) {
	t.Helper()
	select {
	case in.chunks <- s:
	case <-time.After(lifecycleTimeout):
		t.Fatalf("the picker never read %q", s)
	}
}

func (in *scriptedInput) breakWith(t *testing.T, err error) {
	t.Helper()
	select {
	case in.fail <- err:
	case <-time.After(lifecycleTimeout):
		t.Fatal("the picker never read after the probe started")
	}
}

// blockingProbe runs until its context is done, then lingers briefly
// before returning, so a Run that does not wait for it returns first.
type blockingProbe struct {
	started   chan struct{}
	cancelled atomic.Bool
	returned  atomic.Bool
}

func (p *blockingProbe) run(ctx context.Context) (domain.Document, error) {
	close(p.started)
	<-ctx.Done()
	p.cancelled.Store(true)
	time.Sleep(50 * time.Millisecond)
	p.returned.Store(true)
	return domain.Document{}, ctx.Err()
}

func (p *blockingProbe) awaitStart(t *testing.T) {
	t.Helper()
	select {
	case <-p.started:
	case <-time.After(lifecycleTimeout):
		t.Fatal("the approved probe never started")
	}
}

type runOutcome struct {
	res Result
	err error
}

// startProbingSession runs a standalone session without documentation on
// scripted input, approves the probe and waits until it is running.
func startProbingSession(t *testing.T, ctx context.Context) (*scriptedInput, *blockingProbe, <-chan runOutcome) {
	t.Helper()
	in := newScriptedInput(t)
	probe := &blockingProbe{started: make(chan struct{})}
	s := Session{
		Mode:    ModeStandalone,
		Command: "reporter",
		Render:  testRender,
		Probe:   &ProbeOffer{Path: "/opt/bin/reporter", Arg: "--help", Run: probe.run},
		Input:   in,
		Output:  io.Discard,
	}
	done := make(chan runOutcome, 1)
	go func() {
		res, err := Run(ctx, s)
		done <- runOutcome{res: res, err: err}
	}()
	in.send(t, "y")
	probe.awaitStart(t)
	return in, probe, done
}

// awaitRun waits for Run to return and checks that the probe saw
// cancellation and had returned by then.
func awaitRun(t *testing.T, probe *blockingProbe, done <-chan runOutcome) runOutcome {
	t.Helper()
	select {
	case out := <-done:
		if !probe.cancelled.Load() {
			t.Fatal("the probe's context was not cancelled")
		}
		if !probe.returned.Load() {
			t.Fatal("Run returned before the probe did")
		}
		return out
	case <-time.After(lifecycleTimeout):
		t.Fatal("Run did not return after the session ended")
		return runOutcome{}
	}
}

func TestEscCancelsAndAwaitsTheProbe(t *testing.T) {
	in, probe, done := startProbingSession(t, t.Context())
	in.send(t, "\x1b")
	out := awaitRun(t, probe, done)
	if out.err != nil || out.res.Outcome != OutcomeCancelled {
		t.Fatalf("Run = %+v, %v", out.res, out.err)
	}
}

func TestCallerCancellationCancelsAndAwaitsTheProbe(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, probe, done := startProbingSession(t, ctx)
	cancel()
	out := awaitRun(t, probe, done)
	if out.err != nil || out.res.Outcome != OutcomeCancelled {
		t.Fatalf("Run = %+v, %v", out.res, out.err)
	}
}

func TestTerminalErrorCancelsAndAwaitsTheProbe(t *testing.T) {
	in, probe, done := startProbingSession(t, t.Context())
	broken := errors.New("terminal went away")
	in.breakWith(t, broken)
	out := awaitRun(t, probe, done)
	if !errors.Is(out.err, broken) {
		t.Fatalf("Run error = %v, want the terminal error", out.err)
	}
}
