// Package discovery acquires a command's local documentation and
// normalizes it into one domain.Document.
//
// Three concrete entry points cover the v0.1 sources, each depending only
// on what it needs:
//
//   - Manuals resolves and renders the local manual through the system man
//     utility, without executing the target, and caches parsed results.
//   - ReadSupplied normalizes text supplied with the invocation.
//   - Prober runs an explicitly approved, bounded --help probe and
//     remembers the help it read until the executable changes.
//
// Diagnostics are returned as values; this package never prints.
package discovery

import (
	"errors"
	"fmt"

	"hmm/internal/domain"
)

// Completeness states whether acquired text is the whole source. Only
// complete text is parsed for options; incomplete text is shown in the
// viewer and never treated as verified syntax or cached.
type Completeness uint8

const (
	// Complete means the source was read in full.
	Complete Completeness = iota
	// TimedOut means the external lookup exceeded its time bound.
	TimedOut
	// Truncated means the source exceeded its size bound.
	Truncated
	// ExitFailed means the external process exited unsuccessfully but
	// produced readable output.
	ExitFailed
)

// Acquisition is the result of acquiring one source: the normalized
// document every consumer shares, whether the source was complete, and
// non-fatal warnings for the entry point to report or ignore.
type Acquisition struct {
	Document     domain.Document
	Completeness Completeness
	Warnings     []Warning
}

// ViewerOnly reports whether the document has no parsed options, so the
// caller should open the viewer directly.
func (a Acquisition) ViewerOnly() bool {
	return len(a.Document.Options) == 0
}

// WarningKind is the closed set of non-fatal acquisition problems.
type WarningKind uint8

const (
	// WarningCacheUnreadable means a cache entry could not be read or
	// decoded and was ignored.
	WarningCacheUnreadable WarningKind = iota
	// WarningCacheUnwritable means parsed documentation could not be
	// stored.
	WarningCacheUnwritable
)

// Warning is a non-fatal problem. Acquisition succeeded regardless.
type Warning struct {
	Kind WarningKind
	Path string // the cache file or directory involved
	Err  error
}

func (w Warning) String() string {
	switch w.Kind {
	case WarningCacheUnreadable:
		return fmt.Sprintf("ignored unreadable cache entry %s: %v", w.Path, w.Err)
	case WarningCacheUnwritable:
		return fmt.Sprintf("could not cache parsed documentation at %s: %v", w.Path, w.Err)
	}
	return fmt.Sprintf("cache problem at %s: %v", w.Path, w.Err)
}

// ErrNoSource matches every MissingSourceError with errors.Is.
var ErrNoSource = errors.New("no documentation source")

// Reason is the closed set of reasons no source was available.
type Reason uint8

const (
	// ReasonNoManual means man found no section 1 or 8 manual.
	ReasonNoManual Reason = iota + 1
	// ReasonEmptyManual means the manual rendered to no readable text.
	ReasonEmptyManual
	// ReasonLookupFailed means the man utility could not be run or did
	// not finish in time; Err holds the cause.
	ReasonLookupFailed
	// ReasonEmptyInput means supplied text was empty.
	ReasonEmptyInput
	// ReasonNotOnPath means the target could not be resolved for a probe.
	ReasonNotOnPath
	// ReasonEmptyProbe means an approved probe produced no readable text.
	ReasonEmptyProbe
)

// MissingSourceError reports that no usable documentation was found for
// a command. It never carries documentation text or shell input.
type MissingSourceError struct {
	Command string
	Reason  Reason
	Err     error // underlying cause, when there is one
}

func (e *MissingSourceError) Error() string {
	var msg string
	switch e.Reason {
	case ReasonNoManual:
		msg = "no local manual in section 1 or 8"
	case ReasonEmptyManual:
		msg = "the local manual is empty"
	case ReasonLookupFailed:
		msg = "manual lookup failed"
	case ReasonEmptyInput:
		msg = "supplied documentation is empty"
	case ReasonNotOnPath:
		msg = "command not found on PATH"
	case ReasonEmptyProbe:
		msg = "--help produced no output"
	default:
		msg = "no documentation source"
	}
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Command, msg, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Command, msg)
}

// Unwrap exposes the underlying cause.
func (e *MissingSourceError) Unwrap() error { return e.Err }

// Is makes errors.Is(err, ErrNoSource) true for every missing source.
func (e *MissingSourceError) Is(target error) bool { return target == ErrNoSource }

// ErrInvalidCommand reports a command name that could address a file
// rather than a program. The CLI validates names first; discovery refuses
// such names again because it hands them to man and to PATH lookup.
var ErrInvalidCommand = errors.New("invalid command name")

// checkCommand applies the shared command-name rule: a simple program
// name, never a path, an option or a shell fragment.
func checkCommand(command string) error {
	if !domain.ValidCommandName(command) {
		return fmt.Errorf("%w: %q", ErrInvalidCommand, command)
	}
	return nil
}
