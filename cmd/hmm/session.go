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
	"hmm/internal/lineview"
	"hmm/internal/picker"
	"hmm/internal/viewer"
	"hmm/internal/zsh"
)

// pickerSession is everything the inline picker needs, gathered by the
// entry point. The picker package owns the interaction; this struct is
// the wiring seam between acquisition and the session.
type pickerSession struct {
	command  string
	manual   string            // the name the manual is filed under; empty matches command
	doc      *domain.Document  // nil when no source was found
	resolved *linectx.Resolved // widget mode; nil in standalone mode
	fuzzy    bool
	probe    *picker.ProbeOffer // nil = no offer
	// redoc, in widget mode, re-interprets the line with the help an
	// approved probe read; nil keeps the first interpretation.
	redoc  func(domain.Document) *linectx.Resolved
	live   bool // widget only: preview the edited line in place
	tty    *os.File
	stdout io.Writer
	stderr io.Writer
}

// explainSession is everything the read-only explanation view needs.
type explainSession struct {
	mode           explain.Mode
	line           domain.Line
	resolved       linectx.Resolved
	rejection      linectx.Rejection
	doc            *domain.Document // nil when no source exists
	probeAvailable bool             // the notice may point at the picker's probe
	live           bool             // widget only: mark the selected part under the shell line
	tty            *os.File
	stderr         io.Writer
}

// openPicker runs the inline picker session and maps its result onto the
// CLI contract: the accepted text is the only stdout, cancellation
// matches an interrupt, and a session without a source names the
// command and shows the import syntax.
func openPicker(ctx context.Context, s pickerSession) exitStatus {
	manual := s.manual
	if manual == "" {
		manual = s.command
	}
	session := picker.Session{
		Mode:    picker.ModeStandalone,
		Command: s.command,
		Manual:  manual,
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
		session.ReResolve = s.redoc
	}
	// A probe may bring a document, and with it a taller picker, only
	// known once it has run; a session offering one reserves the most
	// rows the picker can use, which fits any document, so the line
	// and its preview stay in place before and after the probe runs.
	if s.live {
		anchor, ok := placeLine(s, session)
		if !ok {
			return exitNoLive
		}
		defer func() {
			if err := anchor.Finish(s.tty); err != nil {
				reportError(s.stderr, err.Error())
			}
		}()
		session.Line = anchor.preview
	}
	result, err := picker.Run(ctx, session)
	if err != nil {
		reportError(s.stderr, err.Error())
		return exitError
	}
	switch result.Outcome {
	case picker.OutcomeAccepted:
		if _, err := fmt.Fprintln(s.stdout, widgetReply(result.Resolved, result.Text)); err != nil {
			reportError(s.stderr, "cannot write the result")
			return exitError
		}
		return exitOK
	case picker.OutcomeCancelled:
		return exitCancel
	case picker.OutcomeNoSource:
		name := s.command
		if s.resolved != nil {
			name = linectx.ManualOf(s.resolved.Root, s.resolved.Words)
		}
		importHint(s.stderr, name)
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
	session := explain.Session{
		Mode:           s.mode,
		Line:           s.line,
		Doc:            s.doc,
		Resolved:       s.resolved,
		Rejection:      s.rejection,
		ProbeAvailable: s.probeAvailable,
		Input:          s.tty,
		Output:         s.tty,
	}
	if s.live {
		under, marks, ok := placeMarks(s, session)
		if !ok {
			return exitNoLive
		}
		defer func() {
			if err := under.Finish(s.tty); err != nil {
				reportError(s.stderr, err.Error())
			}
		}()
		session.Marks = marks
	}
	outcome, err := explain.Run(ctx, session)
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

// placedLine is a live preview placed on screen, with the anchor that
// puts the line back when the session ends.
type placedLine struct {
	lineview.Anchor
	preview *picker.LinePreview
}

// placeLine finds the shell line on screen and makes room for the
// picker below it. When the terminal can't report the cursor, nothing has
// been drawn and the widget is told to run again without the preview.
func placeLine(s pickerSession, session picker.Session) (placedLine, bool) {
	width, height, err := lineview.Size(s.tty)
	if err != nil {
		return placedLine{}, false
	}
	reserve := picker.Height(session, width, height)
	before, after := picker.LineParts(*s.resolved)
	anchor, err := lineview.Reserve(s.tty, before, after, reserve)
	if err != nil {
		return placedLine{}, false
	}
	return placedLine{
		Anchor: anchor,
		preview: &picker.LinePreview{
			Draw:   anchor.Draw,
			Width:  width,
			Height: height,
			Start:  s.resolved.InsertionStart(),
			Rows:   reserve,
		},
	}, true
}

// placeMarks finds the shell line on screen and makes room for the
// explanation below it and the row of marks under it. When the terminal
// can't report the cursor or the line takes more than one row, nothing
// has been drawn and the widget is told to run again without marks.
func placeMarks(s explainSession, session explain.Session) (lineview.Under, *explain.LineMarks, bool) {
	width, height, err := lineview.Size(s.tty)
	if err != nil {
		return lineview.Under{}, nil, false
	}
	left := viewer.DisplayText(s.line.Text[:s.line.Cursor])
	right := viewer.DisplayText(s.line.Text[s.line.Cursor:])
	under, err := lineview.ReserveUnder(s.tty, left, right, explain.Height(session, width, height))
	if err != nil {
		return lineview.Under{}, nil, false
	}
	return under, &explain.LineMarks{Draw: under.Draw, Width: width, Height: height}, true
}

// widgetReply is the widget's stdout line: the text to insert, placed
// by how far left of the cursor it belongs. Standalone sessions have no
// resolved line and print the text as it is.
func widgetReply(res *linectx.Resolved, text string) string {
	if res == nil {
		return text
	}
	return zsh.RenderReply(res.Line.Cursor-res.InsertionStart(), text)
}
