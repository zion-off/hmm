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
	// exe fingerprints the executable when the plan was made; identified
	// is false when that failed, which leaves the help unremembered.
	exe        fileIdentity
	identified bool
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

// ProbeSettings are the typed settings help probes consume.
type ProbeSettings struct {
	// CacheDir is the absolute base directory for remembered help, such
	// as $XDG_CACHE_HOME/hmm. Empty or relative means no cache location
	// is available, and approved help is used once without remembering.
	CacheDir string
	// CacheEnabled false skips every read, write and directory creation
	// for remembered help and leaves existing files untouched.
	CacheEnabled bool
}

// Prober plans and runs explicitly approved --help probes, and remembers
// the help an approved probe read until the executable changes. It never
// asks for consent; the caller owns the prompt and calls Run only after
// an explicit yes. It never reads or writes the manual cache.
type Prober struct {
	run    runFunc
	limits limits
	cache  *probeCache // nil when caching is disabled or unavailable
}

// NewProber returns a Prober that resolves targets on PATH, runs them
// directly with the v0.1 bounds and, when enabled and available,
// remembers approved help in the filesystem cache.
func NewProber(s ProbeSettings) *Prober {
	p := &Prober{run: runBounded, limits: defaultLimits()}
	if s.CacheEnabled && filepath.IsAbs(s.CacheDir) {
		p.cache = &probeCache{dir: filepath.Join(s.CacheDir, "probes")}
	}
	return p
}

// Remembers reports whether an approved probe's help will be stored:
// the one place that answers, beside NewProber's construction of the
// cache. False when caching is off or its directory is unavailable,
// when the approval is asked for again on the next run.
func (p *Prober) Remembers() bool {
	return p.cache != nil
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
	plan := ProbePlan{command: command, words: slices.Clone(words), path: abs}
	// An executable that can't be fingerprinted still runs once when
	// approved; its help just isn't remembered.
	if exe, err := fingerprint(abs); err == nil {
		plan.exe, plan.identified = exe, true
	}
	return plan, nil
}

// Recall returns the help an approved probe of the same command and
// subcommand words stored, while the executable, the locale and the
// parser are unchanged. It never runs anything and asks nothing: the
// approval was given when the help was stored. A miss returns false,
// with a warning when an entry could not be read.
func (p *Prober) Recall(plan ProbePlan) (Acquisition, bool) {
	id, ok := p.identity(plan)
	if !ok {
		return Acquisition{}, false
	}
	doc, hit, w := p.cache.load(id)
	var warnings []Warning
	if w != nil {
		warnings = append(warnings, *w)
	}
	if !hit {
		return Acquisition{Warnings: warnings}, false
	}
	return Acquisition{Document: doc, Completeness: Complete, Warnings: warnings}, true
}

// identity is the cache key for a plan's help. It returns false when
// nothing may be remembered: caching is off or the executable couldn't
// be fingerprinted.
func (p *Prober) identity(plan ProbePlan) (probeIdentity, bool) {
	if p.cache == nil || !plan.identified {
		return probeIdentity{}, false
	}
	return probeIdentity{
		Command:       plan.command,
		Words:         append([]string{}, plan.words...),
		Executable:    plan.exe,
		Locale:        locale(),
		ParserVersion: ParserVersion,
	}, true
}

// remember stores complete help from an approved run of plan: under
// the command chain the help itself names, so a probe of a longer
// chain whose help names a shorter one documents that shorter
// command, and under the words that were probed when it names a
// shorter one, so the next run settles them as operands instead of
// offering the same probe again. Help from an executable that changed
// after the plan was shown isn't stored: the approval was for the
// executable the prompt named.
func (p *Prober) remember(plan ProbePlan, doc domain.Document) *Warning {
	id, ok := p.identity(plan)
	if !ok {
		return nil
	}
	if now, err := fingerprint(plan.path); err != nil || now != plan.exe {
		return nil
	}
	named := len(plan.words)
	for n := len(plan.words); n >= 0; n-- {
		if doc.NamesCommand(plan.command, plan.words[:n]) {
			named = n
			break
		}
	}
	stores := [][]string{slices.Clone(plan.words[:named])}
	if named < len(plan.words) {
		stores = append(stores, slices.Clone(plan.words))
	}
	var warning *Warning
	for _, words := range stores {
		id.Words = words
		if w := p.cache.store(id, doc); w != nil && warning == nil {
			warning = w
		}
	}
	return warning
}

// ErrNoPlan reports a Run call with a plan that did not come from Plan.
var ErrNoPlan = errors.New("probe plan was not resolved")

// Run executes the planned probe once: the resolved path with the
// subcommand words and --help, stdin closed, a 2-second timeout and 2 MiB
// of combined stdout and stderr. Complete output is parsed and
// remembered; a timeout, truncation or failing exit status with readable
// output is labeled and returned without options, and never remembered.
// No readable output is a missing source.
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
	acq := Acquisition{Document: doc, Completeness: completeness}
	if completeness == Complete {
		if w := p.remember(plan, doc); w != nil {
			acq.Warnings = append(acq.Warnings, *w)
		}
	}
	return acq, nil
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
