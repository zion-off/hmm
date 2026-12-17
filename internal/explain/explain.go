// Package explain is the shared read-only explanation view behind
// `hmm explain '<line>'` and the internal `hmm widget --explain`. It maps
// an already resolved line to rows that say what each part means, keeps
// the original line visible with the selected part marked, and can open
// the documentation viewer. It never parses shell text, runs anything,
// writes process stdout or produces text to insert: everything it draws
// goes to the terminal the caller supplies.
package explain

import (
	"errors"
	"fmt"
	"io"
	"strings"

	linectx "hmm/internal/context"
	"hmm/internal/domain"
)

// Mode says which entry point opened the view. It only changes the
// initial focus.
type Mode uint8

const (
	// ModeStandalone is `hmm explain '<line>'`: focus starts at the
	// command name.
	ModeStandalone Mode = iota
	// ModeWidget is `hmm widget --explain`: focus starts at the token
	// under the cursor, or the preceding token at a gap or end of line.
	ModeWidget
)

// Outcome is how a session ended. Neither outcome carries text: Explain
// has no edit path.
type Outcome uint8

const (
	// OutcomeClosed means the user closed the explanation normally.
	OutcomeClosed Outcome = iota
	// OutcomeCancelled means the user cancelled or the session was
	// interrupted.
	OutcomeCancelled
)

// Session is one explanation request, prepared by the entry point.
//
// The entry point resolves the line exactly once with context.Resolve
// and passes the result: Resolved when the line was accepted, or the
// Rejection when it was not. Line is the original line, displayed as is;
// its Cursor, a byte offset, sets the widget's initial focus. When the
// line was accepted, Line.Text must equal Resolved.Line.Text. Doc is the
// shared document snapshot, or nil when no source exists. Input and
// Output are the controlling terminal, never process stdout.
type Session struct {
	Mode      Mode
	Line      domain.Line
	Doc       *domain.Document
	Resolved  linectx.Resolved
	Rejection linectx.Rejection
	// ProbeAvailable says the picker would offer its --help probe for
	// the undocumented end of the chain: the setting allows it, the
	// target is not a wrapper and the command resolves on PATH.
	ProbeAvailable bool
	Input          io.Reader
	Output         io.Writer
	// Marks, in widget mode, marks the selected part under the shell
	// line itself instead of repeating the line in the view; nil repeats
	// it.
	Marks *LineMarks
}

// LineMarks marks the selected part under the shell line. Draw returns
// the terminal sequence that writes marks, a row lined up with the
// line's first cell, under the line. Width and Height are the terminal
// size the marks were placed for; a resize moves the line, so it stops
// them.
type LineMarks struct {
	Draw          func(marks string) string
	Width, Height int
}

// Height is how many rows the widget keeps for the view when the marks
// go under the shell line, on a terminal of the given size. The view and
// the source viewer stay within it, so the entry point can make room
// for it before the session starts.
func Height(s Session, width, height int) int {
	s.Marks = &LineMarks{Width: width, Height: height}
	return newModel(s).height
}

// markedViewRows is the least room kept for the view with marks under
// the shell line, so the source viewer has space to read.
const markedViewRows = 10

// lineRows are the rows above the view with marks under the shell line:
// the line and its marks.
const lineRows = 2

func markedHeight(m model, height int) int {
	m.height = max(height-lineRows, 1)
	rows := strings.Count(m.render(), "\n") + 1
	return min(m.height, max(rows, markedViewRows))
}

// Errors reported for a session the entry point assembled inconsistently.
var (
	ErrNoTerminal       = errors.New("explain: no terminal input or output")
	ErrInvalidMode      = errors.New("explain: unknown mode")
	ErrResolvedMismatch = errors.New("explain: resolved line does not match the session line")
)

func (s Session) validate() error {
	if s.Input == nil || s.Output == nil {
		return ErrNoTerminal
	}
	if s.Mode != ModeStandalone && s.Mode != ModeWidget {
		return ErrInvalidMode
	}
	if s.Line.Cursor < 0 || s.Line.Cursor > len(s.Line.Text) {
		return fmt.Errorf("explain: cursor %d outside the line", s.Line.Cursor)
	}
	if !s.Rejection.OK() {
		return nil
	}
	if s.Resolved.Line.Text != s.Line.Text || len(s.Resolved.Roles) != len(s.Resolved.Line.Tokens) {
		return ErrResolvedMismatch
	}
	return nil
}
