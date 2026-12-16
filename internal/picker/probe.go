package picker

import (
	stdctx "context"
	"sync"

	tea "charm.land/bubbletea/v2"

	"hmm/internal/domain"
)

// probeScope ties approved probes to the Run call that owns them: ctx is
// cancelled on every way Run returns, and Run waits on wg before
// returning, so a probe never outlives its session.
type probeScope struct {
	ctx stdctx.Context
	wg  *sync.WaitGroup
}

// start runs an approved probe on its own goroutine, registered with the
// scope before it starts. It returns the probe's cancel function and a
// command that only delivers the finished result to the event loop, so
// the probe runs and is awaited even if Bubble Tea never runs the command.
func (s probeScope) start(run func(stdctx.Context) (domain.Document, error)) (stdctx.CancelFunc, tea.Cmd) {
	ctx, cancel := stdctx.WithCancel(s.ctx)
	results := make(chan probeResult, 1)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		doc, err := run(ctx)
		results <- probeResult{doc: doc, err: err}
	}()
	return cancel, func() tea.Msg { return probedMsg{result: <-results} }
}
