package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"

	"hmm/internal/catalog"
	"hmm/internal/config"
	linectx "hmm/internal/context"
	"hmm/internal/discovery"
	"hmm/internal/domain"
	"hmm/internal/picker"
)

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
// discarded file as one warning, including bundled files when no user
// enhancements directory exists.
func enhance(doc domain.Document, paths config.Paths, stderr io.Writer) domain.Document {
	dir, _ := paths.Enhancements.Path()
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

// signalContext gives acquisition a context that interruption cancels,
// so in-flight lookups stop when the user presses Ctrl+C.
func signalContext() (context.Context, func()) {
	return signal.NotifyContext(context.Background(), os.Interrupt)
}

// acquireStandalone resolves documentation for hmm <command>. Supplied
// text is the only source in fromStdin mode; otherwise the manual is
// acquired through the cache. A missing manual falls back to help an
// earlier approved probe left; without it, the manual is reported as
// missing rather than probed here: the picker shows the consent screen,
// and the caller decides whether a probe may be offered at all.
func acquireStandalone(ctx context.Context, command string, fromStdin bool, settings config.Settings, paths config.Paths, stderr io.Writer) (domain.Document, bool, exitStatus) {
	if fromStdin {
		// An interrupt must end the read even when the writer ignores
		// it: closing stdin unblocks the reader.
		readDone := make(chan struct{})
		defer close(readDone)
		go func() {
			select {
			case <-ctx.Done():
				os.Stdin.Close()
			case <-readDone:
			}
		}()
		acq, err := discovery.ReadSupplied(command, os.Stdin)
		if ctx.Err() != nil {
			return domain.Document{}, false, exitCancel
		}
		if err != nil {
			if errors.Is(err, discovery.ErrNoSource) {
				importHint(stderr, command)
				return domain.Document{}, false, exitError
			}
			reportError(stderr, err.Error())
			return domain.Document{}, false, exitError
		}
		printAcquisitionWarnings(stderr, acq.Warnings)
		return acq.Document, false, exitOK
	}

	acq, err := manualsFor(settings, paths).Acquire(ctx, command)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return domain.Document{}, false, exitCancel
		}
		if errors.Is(err, discovery.ErrNoSource) {
			reportLookupFailure(err, stderr)
			if doc, ok := rememberedHelp(command, nil, settings, paths, stderr); ok {
				return doc, false, exitOK
			}
			return domain.Document{}, true, exitOK
		}
		reportError(stderr, err.Error())
		return domain.Document{}, false, exitError
	}
	printAcquisitionWarnings(stderr, acq.Warnings)
	return acq.Document, false, exitOK
}

// manualsFor builds the manual reader with the settings and locations
// one invocation resolved. Both interactive paths share it.
func manualsFor(settings config.Settings, paths config.Paths) *discovery.Manuals {
	cacheDir, _ := paths.Cache.Path()
	return discovery.NewManuals(discovery.ManualSettings{
		CacheDir:     cacheDir,
		CacheEnabled: settings.Cache.Enabled,
	})
}

// reportLookupFailure writes one warning when the man utility could not
// be run at all, so a missing manual is not confused with a missing
// manual page.
func reportLookupFailure(err error, stderr io.Writer) {
	var missing *discovery.MissingSourceError
	if errors.As(err, &missing) && missing.Reason == discovery.ReasonLookupFailed {
		fmt.Fprintf(stderr, "hmm: warning: could not read the manual: %v\n", missing.Err)
	}
}

// probeAvailable reports whether the picker would offer its --help
// probe for the undocumented end of the resolved chain: the setting
// allows it, the target is not a wrapper and the command resolves on
// PATH. It plans the probe to find out and never runs anything.
func probeAvailable(resolved linectx.Resolved, settings config.Settings, paths config.Paths) bool {
	if settings.Discovery.HelpProbe == config.HelpProbeOff || linectx.IsWrapper(resolved.Root) {
		return false
	}
	words := append(slices.Clone(resolved.Words), resolved.Pending...)
	_, err := proberFor(settings, paths).Plan(resolved.Root, words)
	return err == nil
}

// probeOffer builds the --help probe offer for the picker, in the
// standalone CLI and the widget alike: the resolved path, then the
// literal subcommand words, then --help. With help_probe = "auto" an
// offer whose words are all listed commands is preapproved and runs as
// the picker opens; any other word, which may be a file name, still
// asks. A nil result means
// no probe may run: the setting is off, the target is a wrapper such as
// sudo, or the target could not be resolved. The picker cancels and
// awaits the probe before the session returns, which stops the target.
func probeOffer(command string, words []string, wordsListed bool, settings config.Settings, paths config.Paths, stderr io.Writer) *picker.ProbeOffer {
	if settings.Discovery.HelpProbe == config.HelpProbeOff || linectx.IsWrapper(command) {
		return nil
	}
	prober := proberFor(settings, paths)
	plan, err := prober.Plan(command, words)
	if err != nil {
		return nil
	}
	return &picker.ProbeOffer{
		Path:        plan.Path(),
		Words:       plan.Words(),
		Arg:         plan.Arg(),
		Remembered:  prober.Remembers(),
		Preapproved: wordsListed && settings.Discovery.HelpProbe == config.HelpProbeAuto,
		Run: func(ctx context.Context) (domain.Document, error) {
			acq, err := prober.Run(ctx, plan)
			if err != nil {
				return domain.Document{}, err
			}
			printAcquisitionWarnings(stderr, acq.Warnings)
			return enhance(acq.Document, paths, stderr), nil
		},
	}
}

// proberFor builds the help prober with the settings and locations one
// invocation resolved.
func proberFor(settings config.Settings, paths config.Paths) *discovery.Prober {
	cacheDir, _ := paths.Cache.Path()
	return discovery.NewProber(discovery.ProbeSettings{
		CacheDir:     cacheDir,
		CacheEnabled: settings.Cache.Enabled,
	})
}

// rememberedHelp returns the help an earlier approved probe of one
// command, with subcommand words, left, while the executable is
// unchanged. It plans the probe only to identify the executable and
// never runs it, so it applies whatever help_probe says.
func rememberedHelp(command string, words []string, settings config.Settings, paths config.Paths, stderr io.Writer) (domain.Document, bool) {
	prober := proberFor(settings, paths)
	plan, err := prober.Plan(command, words)
	if err != nil {
		// Off PATH there is no executable whose help could have been
		// approved.
		return domain.Document{}, false
	}
	acq, ok := prober.Recall(plan)
	printAcquisitionWarnings(stderr, acq.Warnings)
	return acq.Document, ok
}

// docLookup caches each command path as the walk descends. A missing
// page falls back to the parent's manual section, then remembered help.
// The lookup itself never probes.
func docLookup(ctx context.Context, settings config.Settings, paths config.Paths, stderr io.Writer) linectx.DocLookup {
	manuals := manualsFor(settings, paths)
	cache := make(map[string]*domain.Document)
	var lookup linectx.DocLookup
	lookup = func(command string, words []string) *domain.Document {
		manual := linectx.ManualOf(command, words)
		key := linectx.DisplayOf(command, words)
		if doc, ok := cache[key]; ok {
			return doc
		}
		acq, err := manuals.Acquire(ctx, manual)
		found := err == nil
		if found {
			printAcquisitionWarnings(stderr, acq.Warnings)
		} else if errors.Is(err, discovery.ErrNoSource) {
			reportLookupFailure(err, stderr)
			if n := len(words); n > 0 {
				parent := lookup(command, words[:n-1])
				acq.Document, found = discovery.InlineManual(parent, words[n-1], manual)
			}
			if !found {
				acq.Document, found = rememberedHelp(command, words, settings, paths, stderr)
			}
		}
		if !found {
			cache[key] = nil
			return nil
		}
		doc := enhance(acq.Document, paths, stderr)
		cache[key] = &doc
		return &doc
	}
	return lookup
}

// reResolveWith re-interprets the line when an approved probe brings
// the target's documentation: the probe's help answers the command it
// names, and the manuals the walk already found answer the rest. A
// help that names a shorter chain than the one probed still documents
// that shorter command, and one that names none of it answers for the
// chain that was probed, the way remember stores it. The pin never
// shadows a manual: a chain the walk can document keeps that document.
// A rejected re-interpretation keeps the first one.
func reResolveWith(line domain.Line, root string, words []string, lookup linectx.DocLookup) func(domain.Document) *linectx.Resolved {
	return func(doc domain.Document) *linectx.Resolved {
		named := len(words)
		for n := len(words); n >= 0; n-- {
			if doc.NamesCommand(root, words[:n]) {
				named = n
				break
			}
		}
		res, rejection := linectx.ResolveTarget(line, func(command string, chain []string) *domain.Document {
			if command != root || !slices.Equal(chain, words[:named]) {
				return lookup(command, chain)
			}
			if found := lookup(command, chain); found != nil {
				return found
			}
			return &doc
		})
		if !rejection.OK() {
			return nil
		}
		return &res
	}
}

func printAcquisitionWarnings(stderr io.Writer, warnings []discovery.Warning) {
	for _, w := range warnings {
		fmt.Fprintf(stderr, "hmm: warning: %s\n", w)
	}
}
