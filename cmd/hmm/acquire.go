package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"

	"hmm/internal/catalog"
	"hmm/internal/config"
	"hmm/internal/discovery"
	"hmm/internal/domain"

	"golang.org/x/term"
)

// acquired is one command's documentation, ready for an interactive
// session. viewerOnly marks text that arrived incomplete: it may be
// browsed but never treated as verified syntax.
type acquired struct {
	doc        domain.Document
	viewerOnly bool
}

// loadSettings resolves paths and settings once per interactive
// invocation. A settings problem is one warning; defaults apply.
func loadSettings(stderr io.Writer) (config.Settings, config.Paths) {
	paths := config.ResolvePaths()
	settings, diag := config.Load(paths.Settings)
	if diag != nil {
		fmt.Fprintf(stderr, "hmm: warning: %s\n", diag)
	}
	return settings, paths
}

// enhance applies bundled then user enhancements and reports each
// discarded file as one warning.
func enhance(doc domain.Document, paths config.Paths, stderr io.Writer) domain.Document {
	dir, _ := paths.Enhancements.Path()
	if dir == "" {
		// no enhancements location: bundled metadata only
		doc, _ = catalog.Enhance(doc, "")
		return doc
	}
	out, diags := catalog.Enhance(doc, dir)
	for _, d := range diags {
		fmt.Fprintf(stderr, "hmm: warning: %s\n", d)
	}
	return out
}

// importHint names the command and shows how to import documentation.
func importHint(stderr io.Writer, command string) {
	fmt.Fprintf(stderr, "hmm: no local documentation for %s\n", command)
	fmt.Fprintf(stderr, "hmm: import one with: man %s | hmm --from-stdin %s\n", command, command)
}

// consentResult is the closed set of answers the probe prompt accepts.
type consentResult uint8

const (
	consentDecline consentResult = iota
	consentApprove
	consentCancel
)

// askConsent shows the resolved probe plan and reads one keypress. Only
// a literal y or Y approves; Ctrl+C or Esc cancels; every other key,
// including Enter, declines. The caller decides what a decline means.
func askConsent(tty *os.File, plan discovery.ProbePlan) consentResult {
	fmt.Fprintf(tty, "\r\nhmm: no manual for %s.\r\nRead its built-in help once by running:\r\n\r\n  %s %s\r\n\r\nRun it? [y/N] ",
		plan.Command(), plan.Path(), plan.Arg())
	old, err := term.MakeRaw(int(tty.Fd()))
	if err != nil {
		return consentDecline
	}
	defer term.Restore(int(tty.Fd()), old)
	buf := make([]byte, 1)
	n, err := tty.Read(buf)
	if err != nil || n == 0 {
		return consentDecline
	}
	switch buf[0] {
	case 'y', 'Y':
		fmt.Fprint(tty, "y\r\n")
		return consentApprove
	case 0x03, 0x1b:
		fmt.Fprint(tty, "\r\n")
		return consentCancel
	default:
		fmt.Fprint(tty, "\r\n")
		return consentDecline
	}
}

// signalContext gives acquisition a context that interruption cancels,
// so in-flight lookups stop when the user presses Ctrl+C.
func signalContext() (context.Context, func()) {
	return signal.NotifyContext(context.Background(), os.Interrupt)
}

// acquireStandalone resolves documentation for hmm <command>. In
// fromStdin mode the supplied text is the only source and no probe is
// ever offered. Otherwise the manual is acquired through the cache, and
// a missing manual may lead to the one-time consented probe.
func acquireStandalone(ctx context.Context, command string, fromStdin bool, settings config.Settings, paths config.Paths, tty *os.File, stderr io.Writer) (acquired, exitStatus) {
	if fromStdin {
		acq, err := discovery.ReadSupplied(command, os.Stdin)
		if err != nil {
			if errors.Is(err, discovery.ErrNoSource) {
				reportError(stderr, "no documentation was supplied on standard input")
				return acquired{}, exitError
			}
			reportError(stderr, err.Error())
			return acquired{}, exitError
		}
		printAcquisitionWarnings(stderr, acq.Warnings)
		return acquired{doc: acq.Document, viewerOnly: acq.ViewerOnly()}, exitOK
	}

	cacheDir, _ := paths.Cache.Path()
	manuals := discovery.NewManuals(discovery.ManualSettings{
		CacheDir:     cacheDir,
		CacheEnabled: settings.Cache.Enabled,
	})
	acq, err := manuals.Acquire(ctx, command)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return acquired{}, exitCancel
		}
		var missing *discovery.MissingSourceError
		if errors.As(err, &missing) {
			return probeOrHint(ctx, command, settings, tty, stderr)
		}
		reportError(stderr, err.Error())
		return acquired{}, exitError
	}
	printAcquisitionWarnings(stderr, acq.Warnings)
	return acquired{doc: acq.Document, viewerOnly: acq.ViewerOnly()}, exitOK
}

// probeOrHint offers the consented --help probe when settings allow,
// and otherwise shows the import syntax. A decline means no source.
func probeOrHint(ctx context.Context, command string, settings config.Settings, tty *os.File, stderr io.Writer) (acquired, exitStatus) {
	if settings.Discovery.OfferHelpProbe {
		prober := discovery.NewProber()
		plan, err := prober.Plan(command)
		if err == nil {
			switch askConsent(tty, plan) {
			case consentApprove:
				acq, err := prober.Run(ctx, plan)
				if err == nil {
					printAcquisitionWarnings(stderr, acq.Warnings)
					return acquired{doc: acq.Document, viewerOnly: acq.ViewerOnly()}, exitOK
				}
				if errors.Is(err, context.Canceled) {
					return acquired{}, exitCancel
				}
			case consentCancel:
				return acquired{}, exitCancel
			}
		}
	}
	importHint(stderr, command)
	return acquired{}, exitError
}

// acquireInteractive resolves documentation for widget and Explain
// sessions. Probes are never offered in these modes: a missing manual
// simply leaves the session without a source.
func acquireInteractive(ctx context.Context, command string, settings config.Settings, paths config.Paths, stderr io.Writer) (acquired, bool) {
	cacheDir, _ := paths.Cache.Path()
	manuals := discovery.NewManuals(discovery.ManualSettings{
		CacheDir:     cacheDir,
		CacheEnabled: settings.Cache.Enabled,
	})
	acq, err := manuals.Acquire(ctx, command)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			printAcquisitionWarnings(stderr, nil)
			return acquired{}, false
		}
		if errors.Is(err, discovery.ErrInvalidCommand) {
			return acquired{}, false
		}
		return acquired{}, false
	}
	printAcquisitionWarnings(stderr, acq.Warnings)
	return acquired{doc: acq.Document, viewerOnly: acq.ViewerOnly()}, true
}

func printAcquisitionWarnings(stderr io.Writer, warnings []discovery.Warning) {
	for _, w := range warnings {
		fmt.Fprintf(stderr, "hmm: warning: %s\n", w)
	}
}
