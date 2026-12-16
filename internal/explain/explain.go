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
	Input     io.Reader
	Output    io.Writer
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
