package main

import (
	"context"
	"errors"
	"io"
	"os"

	linectx "hmm/internal/context"
	"hmm/internal/domain"
	"hmm/internal/explain"
)

// pickerSession is everything the inline picker needs, gathered by the
// entry point. The picker package owns the interaction; this struct is
// the wiring seam between acquisition and the session.
type pickerSession struct {
	command    string
	doc        domain.Document
	resolved   *linectx.Resolved // widget mode; nil in standalone mode
	viewerOnly bool              // the source arrived incomplete: browse only
	fuzzy      bool
	tty        *os.File
	stdout     io.Writer
	stderr     io.Writer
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

// openPicker runs the inline picker session and translates its outcome
// into the CLI's exit status and stdout contract. The picker package
// arrives with its chunk; until then a session cannot start.
func openPicker(s pickerSession) exitStatus {
	reportError(s.stderr, "the option picker is not available in this build")
	return exitError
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
