package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"hmm/internal/domain"

	"golang.org/x/term"
)

// exitStatus is the closed set of exit codes hmm produces. It converts to
// the int os.Exit needs only at the process boundary.
type exitStatus int

const (
	exitOK     exitStatus = 0
	exitError  exitStatus = 1
	exitCancel exitStatus = 130
)

// run validates the invocation and routes it. It is the only writer of
// the final stdout result and the only translator of outcomes to exit
// codes.
func run(args []string, stdout, stderr io.Writer) exitStatus {
	if len(args) == 0 {
		printUsage(stderr)
		return exitError
	}
	switch args[0] {
	case "--help":
		if len(args) > 1 {
			reportError(stderr, "unexpected arguments after --help")
			return exitError
		}
		printUsage(stdout)
		return exitOK
	case "explain":
		return runExplain(args[1:], stdout, stderr)
	case "widget":
		return runWidget(args[1:], stdout, stderr)
	}
	return runPick(args, stdout, stderr)
}

// runPick handles hmm <command> and hmm --from-stdin <command>.
func runPick(args []string, stdout, stderr io.Writer) exitStatus {
	if args[0] == "--from-stdin" {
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
	// The picker arrives with milestone 1; until then a valid invocation
	// has no source this build can offer.
	reportError(stderr, "the option picker is not available in this build")
	return exitError
}

// runExplain handles hmm explain '<command line>'.
func runExplain(args []string, stdout, stderr io.Writer) exitStatus {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		reportError(stderr, "explain takes exactly one quoted command line")
		return exitError
	}
	reportError(stderr, "explain is not available in this build")
	return exitError
}

// runWidget handles the internal interface used by shell/hmm.zsh. It
// is not a request to explore a command named widget.
func runWidget(args []string, stdout, stderr io.Writer) exitStatus {
	switch {
	case len(args) == 1 && args[0] == "--bindings":
		return widgetBindings(stdout, stderr)
	case len(args) == 0 || len(args) == 1 && args[0] == "--explain":
		// The interactive widget modes arrive with the picker and
		// Explain packages; the buffer protocol is enforced here
		// already.
		in, err := readWidgetInput(os.Stdin)
		if err != nil {
			reportError(stderr, err.Error())
			return exitError
		}
		_ = in.line()
		reportError(stderr, "the widget is not available in this build")
		return exitError
	default:
		reportError(stderr, "invalid widget invocation")
		return exitError
	}
}

func reportError(w io.Writer, message string) {
	fmt.Fprintf(w, "hmm: %s\n", message)
}

// printUsage writes the usage text. Explicit help goes to stdout; usage
// errors go to stderr.
func printUsage(w io.Writer) {
	fmt.Fprint(w, `Usage:
  hmm <command>                  Find flags for one command
  hmm --from-stdin <command>     Read supplied documentation from standard input
  hmm explain '<command line>'   Explain one quoted command line
  hmm --help                     Show this help

<command> is a simple program name, not a path or a shell fragment.
`)
}
