// Package picker is the inline option picker shared by the standalone CLI
// and the Zsh widget. It owns the transient interaction state: the query,
// the highlight, the ordered selection, value entry and visits to the
// documentation viewer. It renders only to the terminal it is given and
// never writes process stdout; the entry point prints the accepted result.
package picker

import (
	stdctx "context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"

	hmmctx "hmm/internal/context"
	"hmm/internal/domain"
)

// Mode says which entry point opened the session.
type Mode uint8

const (
	// ModeStandalone is hmm <command>: the result is a command prefix.
	ModeStandalone Mode = iota
	// ModeWidget is the hmm-pick widget: the result is the text inserted
	// at the resolved boundary of the shell line.
	ModeWidget
)

// ProbeOffer describes the one-time help probe the entry point is willing
// to run when no documentation was found. The picker shows the exact
// command, Path then Words then Arg, and calls Run at most once, in
// either mode: as the session opens when Preapproved, otherwise only
// after a literal y or Y at a prompt that defaults to no.
type ProbeOffer struct {
	Path string // resolved executable path, shown verbatim
	// Words are the literal subcommand words passed before Arg, such as
	// compose and up; empty for a plain command.
	Words []string
	Arg   string // the argument that ends the probe, such as --help
	// Remembered reports whether an approval will be stored, as the
	// prober decides: false when caching is off or its directory is
	// unavailable, when nothing is stored and the approval is asked
	// for again on the next run.
	Remembered bool
	// Preapproved runs the probe as soon as the session opens, without a
	// prompt, because the user's settings already approved it.
	Preapproved bool
	// Run executes the probe on a goroutine the picker owns. Its context
	// is cancelled on Esc, Ctrl+C, caller cancellation, a terminal error
	// and every other way the session ends, and picker.Run returns only
	// after Run has returned, so the target never outlives the session.
	Run func(ctx stdctx.Context) (domain.Document, error)
}

// commandLine is the probe exactly as it runs: the path, the subcommand
// words and the final argument, separated by spaces.
func (o ProbeOffer) commandLine() string {
	return strings.Join(append(append([]string{o.Path}, o.Words...), o.Arg), " ")
}

// Session is everything one picker session needs. The entry point
// resolves configuration, discovery and the shell line, then hands over
// typed values and the controlling terminal.
type Session struct {
	Mode Mode
	// Command is the target command's name, shown in the session.
	Command string
	// Manual is the name its manual is filed under, such as git-log
	// for git log; empty means it matches Command.
	Manual string
	// Doc is the enhanced document snapshot, or nil when no source was
	// found.
	Doc *domain.Document
	// Resolved is the interpreted shell line. It is required in widget
	// mode and ignored in standalone mode. Lines the context package
	// rejected never reach the picker.
	Resolved *hmmctx.Resolved
	// Fuzzy enables the fuzzy ranking tier (search.fuzzy).
	Fuzzy bool
	// Probe is the optional help probe, run on consent or because it is
	// preapproved; nil when the entry point offers none.
	Probe *ProbeOffer
	// ReResolve, in widget mode, re-interprets the line with the help an
	// approved probe read, so the line can become editable; nil keeps the
	// first interpretation. The entry point owns how documentation maps
	// to the line's commands.
	ReResolve func(domain.Document) *hmmctx.Resolved
	// Render composes and renders a selection for the target shell. It
	// is required: the preview and the accepted result both go through it.
	Render RenderFunc
	// Input and Output are the controlling terminal, opened separately
	// from stdin and stdout.
	Input  io.Reader
	Output io.Writer
	// Line, in widget mode, draws the edited line live in the shell while
	// the picker is open; nil leaves the line alone until acceptance.
	// Its size is the terminal the line was placed for, its Start the
	// boundary the anchor sits at, and its Rows the reservation below
	// the line, which caps the frame.
	Line *LinePreview
}

// LinePreview draws the edited shell line live. Draw returns the terminal
// sequence that shows suffix, the line's text from where an insertion
// lands on, in place. Width and Height are the terminal size the preview was
// placed for; a resize moves the line, so it stops the preview.
type LinePreview struct {
	Draw func(suffix string) string
	// Width and Height are the terminal size the line was placed for;
	// a resize reports a different size and ends the preview.
	Width, Height int
	// Start is the byte offset in the line where the preview draws:
	// the insertion boundary the shell line was reserved for, which a
	// probe's re-resolution may move past without moving the anchor.
	Start int
	// Rows is how many rows below the shell line the reservation made:
	// the frame never outgrows them, whatever document a probe brings.
	Rows int
}

// Height is how many rows the session's first view takes on a terminal
// of the given size. The picker keeps that height for the whole session,
// so the entry point can make room for it before the session starts.
func Height(s Session, width, height int) int {
	m := newModel(s, probeScope{}).resize(width, height)
	if s.Probe != nil {
		// A probe may bring any document once it has run, so the
		// reservation is the most rows the picker can use below the
		// shell line: the line's own rows and its spare row come out
		// of the terminal first. Every document fits: the picker caps
		// its frame at these rows, whatever document the probe brings.
		return max(height-3, 1)
	}
	return strings.Count(m.content(), "\n") + 1
}

// Outcome is how a session ended.
type Outcome uint8

const (
	// OutcomeCancelled means Esc, Ctrl+C or an interrupt ended the
	// session. There is no output and no edit.
	OutcomeCancelled Outcome = iota
	// OutcomeAccepted means the user accepted a selection.
	OutcomeAccepted
	// OutcomeNoSource means the session closed without documentation:
	// the user declined the probe or closed the import hint.
	OutcomeNoSource
)

// Result is the outcome of a session. Selection, Document and Text are
// set only when Outcome is OutcomeAccepted.
type Result struct {
	Outcome Outcome
	// Selection is the accepted selection, in selection order.
	Selection domain.Selection
	// Document is the snapshot Selection refers to. It differs from
	// Session.Doc only when an approved probe supplied the documentation.
	Document domain.Document
	// Resolved, in widget mode, is the interpreted line Text belongs to;
	// nil in standalone mode. It differs from Session.Resolved only when
	// an approved probe supplied the documentation, because the line is
	// then interpreted again with it.
	Resolved *hmmctx.Resolved
	// Text is Session.Render's output for the accepted selection, exactly as
	// previewed: the standalone prefix, or the widget insertion. It has
	// no trailing newline.
	Text string
}

// ErrSession reports a session that cannot start because the entry point
// supplied inconsistent inputs.
var ErrSession = errors.New("picker: invalid session")

// Run shows the picker inline on the session's terminal until the user
// accepts, cancels or closes it. The returned error is a terminal or
// session error; cancellation and interruption are OutcomeCancelled, not
// errors. Cancelling ctx ends the session as cancelled. An approved probe
// is cancelled and awaited before Run returns, whatever ended the session.
func Run(ctx stdctx.Context, s Session) (Result, error) {
	if err := s.validate(); err != nil {
		return Result{}, err
	}
	probeCtx, cancelProbes := stdctx.WithCancel(ctx)
	var probes sync.WaitGroup
	defer func() {
		cancelProbes()
		probes.Wait()
	}()
	p := tea.NewProgram(newModel(s, probeScope{ctx: probeCtx, wg: &probes}),
		tea.WithContext(ctx),
		tea.WithInput(s.Input),
		tea.WithOutput(s.Output),
	)
	final, err := p.Run()
	switch {
	case errors.Is(err, tea.ErrInterrupted), errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil:
		return Result{Outcome: OutcomeCancelled}, nil
	case err != nil:
		return Result{}, fmt.Errorf("picker: %w", err)
	}
	m, ok := final.(model)
	if !ok {
		return Result{}, fmt.Errorf("picker: unexpected final model %T", final)
	}
	return m.result(), nil
}

func (s Session) validate() error {
	switch {
	case s.Input == nil || s.Output == nil:
		return fmt.Errorf("%w: the terminal input and output are required", ErrSession)
	case s.Mode != ModeStandalone && s.Mode != ModeWidget:
		return fmt.Errorf("%w: unknown mode %d", ErrSession, s.Mode)
	case s.Mode == ModeWidget && s.Resolved == nil:
		return fmt.Errorf("%w: widget mode needs the resolved line", ErrSession)
	case s.Command == "":
		return fmt.Errorf("%w: the command name is required", ErrSession)
	case s.Render == nil:
		return fmt.Errorf("%w: a render function is required", ErrSession)
	case s.Probe != nil && s.Probe.Run == nil:
		return fmt.Errorf("%w: a probe offer needs a function to run", ErrSession)
	}
	return nil
}
