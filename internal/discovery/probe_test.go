package discovery

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hmm/internal/domain"
)

func TestProbePlanNeverRuns(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterHelp)
	plan, err := NewProber(ProbeSettings{}).Plan("reporter", nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Path() != s.path || plan.Arg() != "--help" || plan.Command() != "reporter" {
		t.Fatalf("plan = %q %q %q", plan.Command(), plan.Path(), plan.Arg())
	}
	s.assertNeverRan(t)
}

func TestMissingManualDeclinedProbeLeavesTargetUntouched(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterHelp)
	m := newManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true}, &fakeMan{})
	_, err := m.Acquire(context.Background(), "reporter")
	if r := asMissing(t, err).Reason; r != ReasonNoManual {
		t.Fatalf("reason = %v, want ReasonNoManual", r)
	}
	// The caller shows the plan, the user declines, and nothing runs.
	if _, err := NewProber(ProbeSettings{}).Plan("reporter", nil); err != nil {
		t.Fatal(err)
	}
	s.assertNeverRan(t)
}

// runProbe runs an approved probe of s through runPastStartup, starting
// from the prober's own limits, and returns the last run's result.
func runProbe(t *testing.T, s sentinel, p *Prober, end fixtureEnd) (Acquisition, error) {
	t.Helper()
	return runProbeWords(t, s, p, end, nil)
}

// runProbeWords is runProbe for a probe of the subcommand named by words.
func runProbeWords(t *testing.T, s sentinel, p *Prober, end fixtureEnd, words []string) (Acquisition, error) {
	t.Helper()
	plan, err := p.Plan(filepath.Base(s.path), words)
	if err != nil {
		t.Fatal(err)
	}
	var last capture
	p.run = func(ctx context.Context, proc process, l limits) (capture, error) {
		c, err := runBounded(ctx, proc, l)
		last = c
		return c, err
	}
	var (
		acq    Acquisition
		runErr error
	)
	runPastStartup(t, s, p.limits.timeout, end, "Usage: reporter", func(bound time.Duration) capture {
		p.limits.timeout = bound
		acq, runErr = p.Run(context.Background(), plan)
		return last
	})
	return acq, runErr
}

func TestApprovedProbeRunsOnceWithHelpAndClosedStdin(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterHelp+"\nready")
	acq, err := runProbe(t, s, NewProber(ProbeSettings{}), endsOnItsOwn)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.invocations(t); len(got) != 1 || got[0] != "--help" {
		t.Fatalf("invocations = %q, want exactly one --help", got)
	}
	if data := readFileOrEmpty(t, s.stdin); len(data) != 0 {
		t.Fatalf("probe stdin was not closed; target read %q", data)
	}
	doc := acq.Document
	if doc.Source != domain.SourceProbe || doc.Label != "reporter --help" || acq.Completeness != Complete {
		t.Fatalf("provenance %v %q %v", doc.Source, doc.Label, acq.Completeness)
	}
	if o := findOption(t, doc.Options, "", "--compact"); o.Description != "Omit blank lines" {
		t.Fatalf("--compact description = %q", o.Description)
	}
	if doc.Synopsis != "reporter [OPTION]... [FILE]..." || doc.Purpose != "Summarize log files." {
		t.Fatalf("synopsis %q purpose %q", doc.Synopsis, doc.Purpose)
	}
}

func TestProbePassesSubcommandWordsBeforeHelp(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterHelp+"\nready")
	words := []string{"compose", "up"}
	plan, err := NewProber(ProbeSettings{}).Plan("reporter", words)
	if err != nil {
		t.Fatal(err)
	}
	words[0] = "changed" // the plan keeps its own copy
	if got := plan.Words(); len(got) != 2 || got[0] != "compose" || got[1] != "up" || plan.Path() != s.path {
		t.Fatalf("plan = %q %q", plan.Path(), got)
	}
	s.assertNeverRan(t)
	acq, err := runProbeWords(t, s, NewProber(ProbeSettings{}), endsOnItsOwn, []string{"compose", "up"})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.invocations(t); len(got) != 1 || got[0] != "compose up --help" {
		t.Fatalf("invocations = %q, want exactly one compose up --help", got)
	}
	if acq.Document.Label != "reporter compose up --help" || acq.Document.Command != "reporter" {
		t.Fatalf("label %q command %q", acq.Document.Label, acq.Document.Command)
	}
}

func TestProbePlanRejectsWordsThatAreNotLiteralNames(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterHelp)
	for _, word := range []string{"", "-v", "--all", "$SUB", "a b", "*", "../up", "up;"} {
		if _, err := NewProber(ProbeSettings{}).Plan("reporter", []string{"compose", word}); !errors.Is(err, ErrInvalidCommand) {
			t.Errorf("Plan with word %q err = %v, want ErrInvalidCommand", word, err)
		}
	}
	s.assertNeverRan(t)
}

func TestProbeReadsHelpOnStderr(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterHelp+" >&2\nready")
	acq, err := runProbe(t, s, NewProber(ProbeSettings{}), endsOnItsOwn)
	if err != nil {
		t.Fatal(err)
	}
	findOption(t, acq.Document.Options, "", "--compact")
}

func TestProbeIncompleteOutputIsLabeledAndUnparsed(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		limits limits
		end    fixtureEnd
		want   Completeness
		suffix string
	}{
		{"timeout", reporterHelp + "\nready\nexec sleep 30", limits{timeout: 500 * time.Millisecond, maxBytes: 1 << 20}, endsByTimeout, TimedOut, "(timed out; incomplete)"},
		{"truncation", reporterHelp + "\nready\n" + reporterHelp, limits{timeout: 2 * time.Second, maxBytes: 90}, endsOnItsOwn, Truncated, "(truncated at 2 MiB)"},
		{"failing exit", reporterHelp + "\nready\nexit 2", defaultLimits(), endsOnItsOwn, ExitFailed, "(exited with an error)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := isolate(t)
			s := writeSentinel(t, e.bin, "reporter", tc.body)
			p := NewProber(ProbeSettings{})
			p.limits = tc.limits
			acq, err := runProbe(t, s, p, tc.end)
			if err != nil {
				t.Fatal(err)
			}
			if acq.Completeness != tc.want || !strings.HasSuffix(acq.Document.Label, tc.suffix) {
				t.Fatalf("completeness %v label %q", acq.Completeness, acq.Document.Label)
			}
			if !acq.ViewerOnly() || !strings.Contains(acq.Document.Text, "Usage: reporter") {
				t.Fatalf("incomplete output must be readable but unparsed: %+v", acq.Document)
			}
			if got := s.invocations(t); len(got) != 1 {
				t.Fatalf("invocations = %q", got)
			}
		})
	}
}

func TestProbeWithoutOutputIsMissing(t *testing.T) {
	e := isolate(t)
	writeSentinel(t, e.bin, "reporter", "exit 1")
	p := NewProber(ProbeSettings{})
	plan, err := p.Plan("reporter", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.Run(context.Background(), plan)
	if r := asMissing(t, err).Reason; r != ReasonEmptyProbe {
		t.Fatalf("reason = %v", r)
	}
}

func TestProbePlanFailsOffPath(t *testing.T) {
	isolate(t)
	_, err := NewProber(ProbeSettings{}).Plan("reporter", nil)
	if r := asMissing(t, err).Reason; r != ReasonNotOnPath {
		t.Fatalf("reason = %v", r)
	}
}

func TestProbeRejectsPathsAndUnplannedRuns(t *testing.T) {
	e := isolate(t)
	s := writeSentinel(t, e.bin, "reporter", reporterHelp)
	for _, name := range []string{s.path, "./reporter", "-reporter", ""} {
		if _, err := NewProber(ProbeSettings{}).Plan(name, nil); !errors.Is(err, ErrInvalidCommand) {
			t.Errorf("Plan(%q) err = %v, want ErrInvalidCommand", name, err)
		}
	}
	if _, err := NewProber(ProbeSettings{}).Run(context.Background(), ProbePlan{}); !errors.Is(err, ErrNoPlan) {
		t.Errorf("Run(zero plan) err = %v", err)
	}
	s.assertNeverRan(t)
}
