package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	linectx "hmm/internal/context"
	"hmm/internal/domain"
	"hmm/internal/explain"
	"hmm/internal/picker"
)

// pickerSession is everything the inline picker needs, gathered by the
// entry point. The picker package owns the interaction; this struct is
// the wiring seam between acquisition and the session.
type pickerSession struct {
	command  string
	doc      *domain.Document  // nil when no source was found
	resolved *linectx.Resolved // widget mode; nil in standalone mode
	fuzzy    bool
	probe    *picker.ProbeOffer // standalone only; nil = no offer
	tty      *os.File
	stdout   io.Writer
	stderr   io.Writer
}

// explainSession is everything the read-only explanation view needs.
type explainSession struct {
	mode      explain.Mode
	line      domain.Line
	resolved  linectx.Resolved
	rejection linectx.Rejection
	doc       *domain.Document // nil when no source exists
	tty       *os.File
	stderr    io.Writer
}

// openPicker runs the inline picker session and maps its result onto the
// CLI contract: the accepted text is the only stdout, cancellation
// matches an interrupt, and a session without a source names the
// command and shows the import syntax.
func openPicker(ctx context.Context, s pickerSession) exitStatus {
	session := picker.Session{
		Mode:    picker.ModeStandalone,
		Command: s.command,
		Doc:     s.doc,
		Fuzzy:   s.fuzzy,
		Probe:   s.probe,
		Render:  renderSelection,
		Input:   s.tty,
		Output:  s.tty,
	}
	if s.resolved != nil {
		session.Mode = picker.ModeWidget
		session.Resolved = s.resolved
	}
	result, err := picker.Run(ctx, session)
	if err != nil {
		reportError(s.stderr, err.Error())
		return exitError
	}
	switch result.Outcome {
	case picker.OutcomeAccepted:
		if _, err := fmt.Fprintln(s.stdout, result.Text); err != nil {
			reportError(s.stderr, "cannot write the result")
			return exitError
		}
		return exitOK
	case picker.OutcomeCancelled:
		return exitCancel
	case picker.OutcomeNoSource:
		importHint(s.stderr, s.command)
		return exitError
	default:
		reportError(s.stderr, "the picker session ended unexpectedly")
		return exitError
	}
}

// openExplain runs the read-only explanation session on the controlling
// terminal. Closing normally leaves stdout empty; cancelling matches an
// interrupt.
func openExplain(ctx context.Context, s explainSession) exitStatus {
	outcome, err := explain.Run(ctx, explain.Session{
		Mode:      s.mode,
		Line:      s.line,
		Doc:       s.doc,
		Resolved:  s.resolved,
		Rejection: s.rejection,
		Input:     s.tty,
		Output:    s.tty,
	})
	if err != nil {
		if errors.Is(err, explain.ErrNoTerminal) {
			reportError(s.stderr, "no usable terminal for the explanation view")
			return exitError
		}
		reportError(s.stderr, err.Error())
		return exitError
	}
	switch outcome {
	case explain.OutcomeClosed:
		return exitOK
	case explain.OutcomeCancelled:
		return exitCancel
	default:
		reportError(s.stderr, "the explanation session ended unexpectedly")
		return exitError
	}
}
