package explain

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// Run shows the explanation inline on the session's terminal until the
// user closes or cancels it, then clears what it drew and restores the
// terminal. Cancelling ctx, or an interrupt, ends the session as
// cancelled. A non-nil error means the terminal could not be used or the
// session was inconsistent; the outcome is then OutcomeCancelled. Exit
// statuses belong to the caller.
func Run(ctx context.Context, s Session) (Outcome, error) {
	if err := s.validate(); err != nil {
		return OutcomeCancelled, err
	}
	program := tea.NewProgram(newModel(s),
		tea.WithContext(ctx),
		tea.WithInput(s.Input),
		tea.WithOutput(s.Output),
	)
	final, err := program.Run()
	if err != nil {
		if errors.Is(err, tea.ErrInterrupted) || ctx.Err() != nil {
			return OutcomeCancelled, nil
		}
		return OutcomeCancelled, fmt.Errorf("explain: %w", err)
	}
	m, ok := final.(model)
	if !ok {
		return OutcomeCancelled, fmt.Errorf("explain: unexpected final model %T", final)
	}
	return m.outcome(), nil
}
