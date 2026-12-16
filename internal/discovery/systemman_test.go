package discovery

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// recordingRun is a fake runFunc returning canned captures in order.
type recordingRun struct {
	calls   []process
	results []capture
	err     error
}

func (r *recordingRun) run(ctx context.Context, p process, l limits) (capture, error) {
	r.calls = append(r.calls, p)
	if l != defaultLimits() {
		return capture{}, errors.New("unexpected limits")
	}
	if r.err != nil {
		return capture{}, r.err
	}
	c := r.results[0]
	r.results = r.results[1:]
	return c, nil
}

func fakeSystemMan(r *recordingRun, environ []string) systemMan {
	return systemMan{
		run:      r.run,
		limits:   defaultLimits(),
		lookPath: func(string) (string, error) { return "/usr/bin/man", nil },
		environ:  func() []string { return environ },
	}
}

func TestSystemManLocate(t *testing.T) {
	r := &recordingRun{results: []capture{{stdout: []byte("/m/man1/reporter.1\n/m/man8/reporter.8\n")}}}
	env := []string{"MANPATH=/m", "LANG=C.UTF-8", "MANOPT=--html", "MANPAGER=less", "PAGER=more", "MANWIDTH=200", "MAN_KEEP_FORMATTING=1"}
	path, err := fakeSystemMan(r, env).locate(context.Background(), "reporter")
	if err != nil || path != "/m/man1/reporter.1" {
		t.Fatalf("locate = %q, %v", path, err)
	}
	call := r.calls[0]
	if call.path != "/usr/bin/man" || !slices.Equal(call.args, []string{"-w", "-S", "1:8", "reporter"}) {
		t.Fatalf("invocation = %q %q", call.path, call.args)
	}
	for _, want := range []string{"MANPATH=/m", "LANG=C.UTF-8", "MANPAGER=cat", "PAGER=cat", "MANWIDTH=80", "GROFF_NO_SGR=1"} {
		if !slices.Contains(call.env, want) {
			t.Errorf("env lacks %s: %q", want, call.env)
		}
	}
	for _, unwanted := range []string{"MANOPT=--html", "MANPAGER=less", "PAGER=more", "MANWIDTH=200", "MAN_KEEP_FORMATTING=1"} {
		if slices.Contains(call.env, unwanted) {
			t.Errorf("env kept %s", unwanted)
		}
	}
}

func TestSystemManLocateFailures(t *testing.T) {
	cases := []struct {
		name    string
		c       capture
		missing bool
	}{
		{"no entry", capture{exitCode: 16}, true},
		{"empty output", capture{}, true},
		{"timeout", capture{timedOut: true, exitCode: -1}, false},
		{"truncated", capture{truncated: true, exitCode: -1}, false},
	}
	for _, tc := range cases {
		r := &recordingRun{results: []capture{tc.c}}
		_, err := fakeSystemMan(r, nil).locate(context.Background(), "reporter")
		if errors.Is(err, errNoManual) != tc.missing || err == nil {
			t.Errorf("%s: err = %v, missing want %v", tc.name, err, tc.missing)
		}
	}
	unavailable := systemMan{lookPath: func(string) (string, error) { return "", exec.ErrNotFound }, environ: os.Environ}
	if _, err := unavailable.locate(context.Background(), "reporter"); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("missing man utility: err = %v", err)
	}
}

func TestSystemManRender(t *testing.T) {
	r := &recordingRun{results: []capture{{stdout: []byte("text")}}}
	c, err := fakeSystemMan(r, nil).render(context.Background(), "/m/man1/reporter.1")
	if err != nil || string(c.stdout) != "text" {
		t.Fatalf("render = %+v, %v", c, err)
	}
	if !slices.Equal(r.calls[0].args, []string{"/m/man1/reporter.1"}) {
		t.Fatalf("render args = %q", r.calls[0].args)
	}
}

// TestLiveSystemMan is a smoke test against the installed man utility,
// kept apart from the fixture assertions. It runs on Linux by default and
// elsewhere when HMM_LIVE_MAN=1.
func TestLiveSystemMan(t *testing.T) {
	if runtime.GOOS != "linux" && os.Getenv("HMM_LIVE_MAN") != "1" {
		t.Skip("live man smoke test runs on Linux or with HMM_LIVE_MAN=1")
	}
	realMan, err := exec.LookPath("man")
	if err != nil {
		t.Skip("man utility not installed")
	}
	e := isolate(t)
	// man needs its formatter helpers; the sentinel directory comes first.
	t.Setenv("PATH", strings.Join([]string{e.bin, filepath.Dir(realMan), "/usr/bin", "/bin"}, string(os.PathListSeparator)))
	s := writeSentinel(t, e.bin, "reporter", reporterHelp)
	manual := filepath.Join(e.man, "man1", "reporter.1")
	writeFile(t, manual, readFixture(t, "reporter.1"))

	m := NewManuals(ManualSettings{CacheDir: e.cacheDir, CacheEnabled: true})
	acq, err := m.Acquire(context.Background(), "reporter")
	if err != nil {
		t.Fatal(err)
	}
	if acq.Document.Label != "reporter(1)" {
		t.Errorf("label = %q", acq.Document.Label)
	}
	o := findOption(t, acq.Document.Options, "", "--compact")
	if o.Description != "Omit blank lines" {
		t.Errorf("description = %q", o.Description)
	}
	checkSpellings(t, findOption(t, acq.Document.Options, "", "--output"), want{"--output", req, eq, selectable})

	// A manual in section 8 only is found too, and an absent one is missing.
	if err := os.MkdirAll(filepath.Join(e.man, "man8"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(e.man, "man8", "reporterd.8"), readFixture(t, "reporter.1"))
	if acq, err := m.Acquire(context.Background(), "reporterd"); err != nil || acq.Document.Label != "reporterd(8)" {
		t.Errorf("section 8: %v %q", err, acq.Document.Label)
	}
	if _, err := m.Acquire(context.Background(), "nosuchcommandhere"); !errors.Is(err, ErrNoSource) {
		t.Errorf("absent manual: err = %v", err)
	}
	s.assertNeverRan(t)
}
