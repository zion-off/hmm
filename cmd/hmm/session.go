package main

import (
	"io"

	"hmm/internal/context"
	"hmm/internal/domain"
	"os"
)

// pickerSession is everything the inline picker needs, gathered by the
// entry point. The picker package owns the interaction; this struct is
// the wiring seam between acquisition and the session.
type pickerSession struct {
	command    string
	doc        domain.Document
	resolved   *context.Resolved // widget mode; nil in standalone mode
	viewerOnly bool
	fuzzy      bool
	tty        *os.File
	stdout     io.Writer
	stderr     io.Writer
}

// explainSession is everything the read-only explanation view needs.
type explainSession struct {
	line      domain.Line
	resolved  context.Resolved
	rejection context.Rejection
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

// openExplain runs the read-only explanation session. The explain
// package arrives with its chunk; until then a session cannot start.
func openExplain(s explainSession) exitStatus {
	reportError(s.stderr, "explain is not available in this build")
	return exitError
}
