package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"hmm/internal/context"
	"hmm/internal/domain"
	"hmm/internal/explain"
	"hmm/internal/picker"
	"hmm/shell"

	"golang.org/x/term"
)

// exitStatus is the closed set of exit codes hmm produces. It converts to
// the int os.Exit needs only at the process boundary.
type exitStatus int

const (
	exitOK     exitStatus = 0
	exitError  exitStatus = 1
	exitCancel exitStatus = 130
	// exitNoLive tells the widget that drawing on the shell line, the
	// picker's live preview or Explain's marks, couldn't be placed before
	// anything was drawn, so it runs again without it.
	exitNoLive exitStatus = 75
)

// run validates the invocation and routes it. It is the only writer of
// the final stdout result and the only translator of outcomes to exit
// codes.
func run(args []string, stdout, stderr io.Writer) exitStatus {
	if len(args) == 0 {
		_ = printUsage(stderr) // nowhere left to report a failed diagnostic
		return exitError
	}
	switch args[0] {
	case "--help":
		if len(args) > 1 {
			reportError(stderr, "unexpected arguments after --help")
			return exitError
		}
		if err := printUsage(stdout); err != nil {
			reportError(stderr, "cannot print the usage text")
			return exitError
		}
		return exitOK
	case "--version":
		if len(args) > 1 {
			reportError(stderr, "unexpected arguments after --version")
			return exitError
		}
		if _, err := fmt.Fprintf(stdout, "hmm %s\n", version); err != nil {
			reportError(stderr, "cannot print the version")
			return exitError
		}
		return exitOK
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "explain":
		return runExplain(args[1:], stdout, stderr)
	case "widget":
		return runWidget(args[1:], stdout, stderr)
	case "update":
		return runUpdate(args[1:], stdout, stderr)
	}
	return runPick(args, stdout, stderr)
}

// runPick handles hmm <command> and hmm --from-stdin <command>.
func runPick(args []string, stdout, stderr io.Writer) exitStatus {
	fromStdin := false
	if args[0] == "--from-stdin" {
		fromStdin = true
		args = args[1:]
		if term.IsTerminal(int(os.Stdin.Fd())) {
			reportError(stderr, "--from-stdin needs a pipe or a redirected file, not a terminal")
			return exitError
		}
	}
	if len(args) == 0 {
		reportError(stderr, "missing command name")
		return exitError
	}
	if strings.HasPrefix(args[0], "-") {
		reportError(stderr, fmt.Sprintf("unknown switch %q", args[0]))
		return exitError
	}
	if !domain.ValidCommandName(args[0]) {
		reportError(stderr, fmt.Sprintf("invalid command name %q", args[0]))
		return exitError
	}
	if len(args) > 1 {
		reportError(stderr, "too many operands; expected one command name")
		return exitError
	}
	command := args[0]

	// Interactive sessions need the controlling terminal even when
	// documentation arrives on stdin or stdout is redirected.
	tty, err := openTTY()
	if err != nil {
		reportError(stderr, err.Error())
		return exitError
	}
	defer tty.Close()

	settings, paths := loadSettings(stderr)
	ctx, stop := signalContext()
	defer stop()

	doc, missing, status := acquireStandalone(ctx, command, fromStdin, settings, paths, stderr)
	if status != exitOK {
		return status
	}
	var enhanced *domain.Document
	if !missing {
		e := enhance(doc, paths, stderr)
		enhanced = &e
	}
	var probe *picker.ProbeOffer
	if missing && !fromStdin {
		probe = probeOffer(command, nil, true, settings, paths, stderr)
	}
	return openPicker(ctx, pickerSession{
		command: command,
		doc:     enhanced,
		fuzzy:   settings.Search.Fuzzy,
		probe:   probe,
		tty:     tty,
		stdout:  stdout,
		stderr:  stderr,
	})
}

// runExplain handles hmm explain '<command line>'.
func runExplain(args []string, stdout, stderr io.Writer) exitStatus {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		reportError(stderr, "explain takes exactly one quoted command line")
		return exitError
	}
	tty, err := openTTY()
	if err != nil {
		reportError(stderr, err.Error())
		return exitError
	}
	defer tty.Close()

	settings, paths := loadSettings(stderr)
	ctx, stop := signalContext()
	defer stop()

	// The walk asks for each command's manual as it meets it; nothing
	// is acquired for a line it refuses.
	line := domain.Line{Text: args[0], Cursor: 0}
	resolved, rejection := context.Resolve(line, docLookup(ctx, settings, paths, stderr))
	return openExplain(ctx, explainSession{
		mode:           explain.ModeStandalone,
		line:           line,
		resolved:       resolved,
		rejection:      rejection,
		doc:            resolved.Doc,
		probeAvailable: probeAvailable(resolved, settings, paths),
		tty:            tty,
		stderr:         stderr,
	})
}

// runInit handles hmm init zsh: it prints the Zsh widgets for
// eval "$(hmm init zsh)" in ~/.zshrc.
func runInit(args []string, stdout, stderr io.Writer) exitStatus {
	if len(args) != 1 || args[0] != "zsh" {
		reportError(stderr, "init takes one shell, and the widgets are for zsh: hmm init zsh")
		return exitError
	}
	if _, err := io.WriteString(stdout, shell.Zsh); err != nil {
		reportError(stderr, "cannot print the widgets")
		return exitError
	}
	return exitOK
}

// runWidget handles the internal interface used by shell/hmm.zsh. It
// is not a request to explore a command named widget.
func runWidget(args []string, stdout, stderr io.Writer) exitStatus {
	switch {
	case len(args) == 1 && args[0] == "--bindings":
		return widgetBindings(stdout, stderr)
	case validWidgetFlags(args):
		explainMode := slices.Contains(args, "--explain")
		live := slices.Contains(args, "--live")
		in, err := readWidgetInput(os.Stdin)
		if err != nil {
			reportError(stderr, err.Error())
			return exitError
		}
		line := in.line()
		tty, err := openTTY()
		if err != nil {
			reportError(stderr, err.Error())
			return exitError
		}
		defer tty.Close()

		settings, paths := loadSettings(stderr)
		ctx, stop := signalContext()
		defer stop()

		lookup := docLookup(ctx, settings, paths, stderr)
		if explainMode {
			// Explain shows the limitation itself for rejected lines;
			// nothing is ever inserted.
			resolved, rejection := context.Resolve(line, lookup)
			return openExplain(ctx, explainSession{
				mode:           explain.ModeWidget,
				line:           line,
				resolved:       resolved,
				rejection:      rejection,
				doc:            resolved.Doc,
				probeAvailable: probeAvailable(resolved, settings, paths),
				live:           live,
				tty:            tty,
				stderr:         stderr,
			})
		}
		resolved, rejection := context.ResolveTarget(line, lookup)
		if !rejection.OK() {
			reportError(stderr, rejection.Message)
			return exitError
		}
		// A widget session without a source shows the hint itself, and
		// one whose chain extends beyond its documentation shows the
		// options it has: both may offer the probe for the
		// undocumented end of the chain.
		var probe *picker.ProbeOffer
		if resolved.Doc == nil || len(resolved.Pending) > 0 {
			probe = probeOffer(resolved.Root, append(slices.Clone(resolved.Words), resolved.Pending...), resolved.ProbeWordsListed(), settings, paths, stderr)
		}
		return openPicker(ctx, pickerSession{
			command:  resolved.Command,
			manual:   context.ManualOf(resolved.Root, resolved.Words),
			doc:      resolved.Doc,
			resolved: &resolved,
			fuzzy:    settings.Search.Fuzzy,
			probe:    probe,
			redoc:    reResolveWith(line, resolved.Root, append(slices.Clone(resolved.Words), resolved.Pending...), lookup),
			live:     live,
			tty:      tty,
			stdout:   stdout,
			stderr:   stderr,
		})
	default:
		reportError(stderr, "invalid widget invocation")
		return exitError
	}
}

// validWidgetFlags accepts the widget's session flags: --explain,
// --live, both, or neither, each at most once.
func validWidgetFlags(args []string) bool {
	seen := map[string]bool{}
	for _, a := range args {
		if a != "--explain" && a != "--live" || seen[a] {
			return false
		}
		seen[a] = true
	}
	return true
}

func reportError(w io.Writer, message string) {
	fmt.Fprintf(w, "hmm: %s\n", message)
}

// printUsage writes the usage text. Explicit help goes to stdout; usage
// errors go to stderr. The write's error reaches the caller.
func printUsage(w io.Writer) error {
	_, err := fmt.Fprint(w, `Usage:
  hmm <command>                  Find flags for one command
  hmm --from-stdin <command>     Read supplied documentation from standard input
  hmm explain '<command line>'   Explain one quoted command line
  hmm init zsh                   Print the Zsh widgets, for eval "$(hmm init zsh)"
  hmm update                     Replace hmm with the latest release
  hmm --help                     Show this help
  hmm --version                  Show the version

<command> is a simple program name, not a path or a shell fragment.
`)
	return err
}
