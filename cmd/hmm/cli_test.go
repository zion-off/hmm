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

func TestValidCommandNamesReachThePicker(t *testing.T) {
	for _, name := range []string{"grep", "find", "reporter", "_private", "gcc-13", "tar.xz", "a"} {
		// Without a controlling terminal a valid name fails promptly at
		// the terminal check, never at argument validation.
		status, _, stderr := runArgs(t, name)
		if status != exitError {
			t.Fatalf("%s: exit status = %d, want the terminal error", name, status)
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
		status, _, stderr := runArgs(t, name)
		if status != exitError {
			t.Fatalf("%q: exit status = %d, want %d", name, status, exitError)
		}
		if !strings.Contains(stderr, "invalid command name") && !strings.Contains(stderr, "unknown switch") {
			t.Errorf("%q: stderr = %q, want a name or switch rejection", name, stderr)
		}
	}
}

func TestExtraOperandsAreRejected(t *testing.T) {
	status, _, stderr := runArgs(t, "grep", "README.md")
	if status != exitError || !strings.Contains(stderr, "too many operands") {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
}

func TestUnknownSwitchesAreRejected(t *testing.T) {
	status, _, stderr := runArgs(t, "--verbose", "grep")
	if status != exitError || !strings.Contains(stderr, "unknown switch") {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	status, _, stderr = runArgs(t, "--from-stdin", "--again", "grep")
	if status != exitError || !strings.Contains(stderr, "unknown switch") {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
}

func TestFromStdinReachesThePicker(t *testing.T) {
	// Standard input is not a terminal under go test, so the pipe
	// requirement holds and the invocation proceeds to the terminal
	// check, which fails without a controlling terminal.
	status, _, stderr := runArgs(t, "--from-stdin", "reporter")
	if status != exitError || !strings.Contains(stderr, "controlling terminal") {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
}

func TestExplainTakesExactlyOneArgument(t *testing.T) {
	for _, args := range [][]string{{"explain"}, {"explain", "grep -i", "extra"}, {"explain", "   "}} {
		status, _, stderr := runArgs(t, args...)
		if status != exitError || !strings.Contains(stderr, "exactly one") {
			t.Fatalf("%v: status = %d, stderr = %q", args, status, stderr)
		}
	}
	status, _, stderr := runArgs(t, "explain", "grep -in TODO README.md")
	if status != exitError || !strings.Contains(stderr, "controlling terminal") {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
}

func TestWidgetIsAReservedInterface(t *testing.T) {
	// stdin is empty under go test, so the interactive modes reject the
	// buffer protocol before anything else.
	for _, args := range [][]string{{"widget"}, {"widget", "--explain"}} {
		status, _, stderr := runArgs(t, args...)
		if status != exitError || !strings.Contains(stderr, "widget input") {
			t.Fatalf("%v: status = %d, stderr = %q", args, status, stderr)
		}
	}
	status, _, stderr := runArgs(t, "widget", "nonsense")
	if status != exitError || !strings.Contains(stderr, "invalid widget invocation") {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
}
