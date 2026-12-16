package discovery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"hmm/internal/domain"
)

// probeArg is the argument that ends every probe, after the subcommand
// words.
const probeArg = "--help"

// ProbePlan holds the facts a consent prompt shows before a probe: the
// command, the resolved executable, the literal subcommand words and the
// final argument. Planning never runs anything. Plans come only from
// Prober.Plan; the zero value is unusable.
type ProbePlan struct {
	command string
	words   []string
	path    string
}

// Command returns the command name being probed.
func (p ProbePlan) Command() string { return p.command }

// Words returns the literal subcommand words passed before the final
// argument, such as compose and up for docker compose up. It is empty
// for a plain command.
func (p ProbePlan) Words() []string { return slices.Clone(p.words) }

// Path returns the absolute path of the executable a probe would run.
func (p ProbePlan) Path() string { return p.path }

// Arg returns the argument that ends the probe.
func (p ProbePlan) Arg() string { return probeArg }

// args is everything a probe passes to the executable: the subcommand
// words, then --help. Nothing from an edited line is ever included.
func (p ProbePlan) args() []string {
	return append(slices.Clone(p.words), probeArg)
}

// label names the probed help for display, such as docker compose --help.
func (p ProbePlan) label() string {
	return strings.Join(append([]string{p.command}, p.args()...), " ")
}

// Prober plans and runs explicitly approved --help probes. It neither
// asks for consent nor remembers approval; the caller owns the prompt and
// calls Run only after an explicit yes. It never reads or writes the
// manual cache.
type Prober struct {
	run    runFunc
	limits limits
}

// NewProber returns a Prober that resolves targets on PATH and runs them
// directly with the v0.1 bounds.
func NewProber() *Prober {
	return &Prober{run: runBounded, limits: defaultLimits()}
}

// Plan resolves the root command on PATH without executing it. words are
// the literal subcommand words to pass before --help, empty for a plain
// command; each must be a simple word, never an option or an expansion.
// When resolution fails the probe must be skipped; the error is a
// MissingSourceError with ReasonNotOnPath.
func (p *Prober) Plan(command string, words []string) (ProbePlan, error) {
	if err := checkCommand(command); err != nil {
		return ProbePlan{}, err
	}
	for _, w := range words {
		if !domain.ValidCommandName(w) {
			return ProbePlan{}, fmt.Errorf("%w: subcommand word %q", ErrInvalidCommand, w)
		}
	}
	path, err := exec.LookPath(command)
	if err != nil {
		return ProbePlan{}, &MissingSourceError{Command: command, Reason: ReasonNotOnPath, Err: err}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return ProbePlan{}, &MissingSourceError{Command: command, Reason: ReasonNotOnPath, Err: err}
	}
	return ProbePlan{command: command, words: slices.Clone(words), path: abs}, nil
}

// ErrNoPlan reports a Run call with a plan that did not come from Plan.
var ErrNoPlan = errors.New("probe plan was not resolved")

// Run executes the planned probe once: the resolved path with the
// subcommand words and --help, stdin closed, a 2-second timeout and 2 MiB
// of combined stdout and stderr. Complete output is parsed; a timeout,
// truncation or failing exit status with readable output is labeled and
// returned without options. No readable output is a missing source.
func (p *Prober) Run(ctx context.Context, plan ProbePlan) (Acquisition, error) {
	if plan.path == "" {
		return Acquisition{}, ErrNoPlan
	}
	c, err := p.run(ctx, process{path: plan.path, args: plan.args()}, p.limits)
	if err != nil {
		if ctx.Err() != nil {
			return Acquisition{}, err
		}
		return Acquisition{}, &MissingSourceError{Command: plan.command, Reason: ReasonEmptyProbe, Err: err}
	}
	completeness := c.completeness()
	doc, ok := normalize(plan.command, domain.SourceProbe, plan.label(), probeText(c), completeness)
	if !ok {
		return Acquisition{}, &MissingSourceError{Command: plan.command, Reason: ReasonEmptyProbe}
	}
	return Acquisition{Document: doc, Completeness: completeness}, nil
}

// probeText combines help written to stdout and stderr.
func probeText(c capture) []byte {
	out, errOut := bytes.TrimRight(c.stdout, "\n"), bytes.TrimRight(c.stderr, "\n")
	switch {
	case len(out) == 0:
		return errOut
	case len(errOut) == 0:
		return out
	}
	return append(append(append([]byte(nil), out...), '\n'), errOut...)
}
