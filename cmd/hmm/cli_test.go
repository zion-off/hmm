package main

import (
	"bytes"
	"strings"
	"testing"
)

func runArgs(t *testing.T, args ...string) (exitStatus, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	status := run(args, &stdout, &stderr)
	return status, stdout.String(), stderr.String()
}

func TestBareInvocationIsAUsageError(t *testing.T) {
	status, stdout, stderr := runArgs(t)
	if status != exitError {
		t.Fatalf("exit status = %d, want %d", status, exitError)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if stderr == "" {
		t.Error("stderr is empty; want the usage text")
	}
	if !strings.Contains(stderr, "Usage:") {
		t.Errorf("stderr = %q, want usage text", stderr)
	}
}

func TestHelpGoesToStdout(t *testing.T) {
	status, stdout, stderr := runArgs(t, "--help")
	if status != exitOK {
		t.Fatalf("exit status = %d, want %d", status, exitOK)
	}
	if !strings.Contains(stdout, "Usage:") {
		t.Errorf("stdout = %q, want usage text", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	status, _, stderr = runArgs(t, "--help", "extra")
	if status != exitError {
		t.Fatalf("exit status = %d, want %d", status, exitError)
	}
}

func TestVersionGoesToStdout(t *testing.T) {
	status, stdout, stderr := runArgs(t, "--version")
	if status != exitOK || stdout != "hmm "+version+"\n" || stderr != "" {
		t.Fatalf("--version = %d, %q, %q; want hmm %s on stdout", status, stdout, stderr, version)
	}
	if status, _, _ = runArgs(t, "--version", "extra"); status != exitError {
		t.Fatalf("exit status with an extra argument = %d, want %d", status, exitError)
	}
}

func TestInitPrintsTheZshWidgets(t *testing.T) {
	status, stdout, stderr := runArgs(t, "init", "zsh")
	if status != exitOK || !strings.Contains(stdout, "zle -N hmm-pick") || stderr != "" {
		t.Fatalf("init zsh = %d, stderr %q; want the widgets on stdout", status, stderr)
	}
	for _, args := range [][]string{{"init"}, {"init", "bash"}, {"init", "zsh", "extra"}} {
		status, stdout, stderr := runArgs(t, args...)
		if status != exitError || stdout != "" || !strings.Contains(stderr, "hmm init zsh") {
			t.Errorf("%q = %d, %q, %q; want a usage error naming hmm init zsh", args, status, stdout, stderr)
		}
	}
}

func TestValidCommandNamesReachThePicker(t *testing.T) {
	for _, name := range []string{"grep", "find", "reporter", "_private", "gcc-13", "tar.xz", "a"} {
		// A valid name fails promptly at the terminal check, never at
		// argument validation. The detached child has no controlling
		// terminal, exactly like a pipe or CI, so this also holds on a
		// developer's terminal.
		status, stdout, stderr := runDetached(t, name)
		if status != exitError {
			t.Fatalf("%s: exit status = %d, want the terminal error", name, status)
		}
		if stdout != "" {
			t.Errorf("%s: stdout = %q, want empty", name, stdout)
		}
		if !strings.Contains(stderr, "controlling terminal") {
			t.Errorf("%s: stderr = %q, want the terminal error", name, stderr)
		}
		for _, rejected := range []string{"invalid command name", "unknown switch", "too many operands"} {
			if strings.Contains(stderr, rejected) {
				t.Errorf("%s: stderr = %q, unexpectedly mentions %q", name, stderr, rejected)
			}
		}
	}
}

func TestInvalidCommandNamesAreRejected(t *testing.T) {
	for _, name := range []string{"", "-v", "./grep", "/bin/grep", "grep;", "x|y", "a b"} {
		status, stdout, stderr := runArgs(t, name)
		if status != exitError {
			t.Fatalf("%q: exit status = %d, want %d", name, status, exitError)
		}
		if stdout != "" {
			t.Errorf("%q: stdout = %q, want empty", name, stdout)
		}
		if !strings.Contains(stderr, "invalid command name") && !strings.Contains(stderr, "unknown switch") {
			t.Errorf("%q: stderr = %q, want a name or switch rejection", name, stderr)
		}
	}
}

func TestExtraOperandsAreRejected(t *testing.T) {
	status, stdout, stderr := runArgs(t, "grep", "README.md")
	if status != exitError || !strings.Contains(stderr, "too many operands") {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
}

func TestUnknownSwitchesAreRejected(t *testing.T) {
	status, stdout, stderr := runArgs(t, "--verbose", "grep")
	if status != exitError || !strings.Contains(stderr, "unknown switch") {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	status, stdout, stderr = runArgs(t, "--from-stdin", "--again", "grep")
	if status != exitError || !strings.Contains(stderr, "unknown switch") {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
}

func TestFromStdinReachesThePicker(t *testing.T) {
	// The detached child's stdin is the null device, so the pipe
	// requirement holds and the invocation proceeds to the terminal
	// check, which fails without a controlling terminal.
	status, stdout, stderr := runDetached(t, "--from-stdin", "reporter")
	if status != exitError || !strings.Contains(stderr, "controlling terminal") {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
}

func TestExplainTakesExactlyOneArgument(t *testing.T) {
	for _, args := range [][]string{{"explain"}, {"explain", "grep -i", "extra"}, {"explain", "   "}} {
		status, stdout, stderr := runArgs(t, args...)
		if status != exitError || !strings.Contains(stderr, "exactly one") {
			t.Fatalf("%v: status = %d, stderr = %q", args, status, stderr)
		}
		if stdout != "" {
			t.Fatalf("%v: stdout = %q, want empty", args, stdout)
		}
	}
	status, stdout, stderr := runDetached(t, "explain", "grep -in TODO README.md")
	if status != exitError || !strings.Contains(stderr, "controlling terminal") {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
}

func TestWidgetIsAReservedInterface(t *testing.T) {
	// The detached child's stdin is the null device, so the interactive
	// modes reject the empty buffer protocol before anything else.
	for _, args := range [][]string{{"widget"}, {"widget", "--explain"}} {
		status, stdout, stderr := runDetached(t, args...)
		if status != exitError || !strings.Contains(stderr, "widget input is empty") {
			t.Fatalf("%v: status = %d, stderr = %q", args, status, stderr)
		}
		if stdout != "" {
			t.Fatalf("%v: stdout = %q, want empty", args, stdout)
		}
	}
	status, stdout, stderr := runArgs(t, "widget", "nonsense")
	if status != exitError || !strings.Contains(stderr, "invalid widget invocation") {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
}
