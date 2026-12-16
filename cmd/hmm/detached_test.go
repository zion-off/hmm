package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
)

// detachedEnv carries one invocation to a child process that runs run()
// directly. The child is its own session leader with no controlling
// terminal, so tests that reach the terminal check see the environment a
// CI box or a pipe provides, never the developer's real terminal.
const detachedEnv = "HMM_TEST_DETACHED_ARGS"

// TestMain routes the child invocations and otherwise runs the suite.
func TestMain(m *testing.M) {
	if encoded := os.Getenv(detachedEnv); encoded != "" {
		var args []string
		if err := json.Unmarshal([]byte(encoded), &args); err != nil {
			os.Exit(2)
		}
		os.Exit(int(run(args, os.Stdout, os.Stderr)))
	}
	os.Exit(m.Run())
}

// runDetached re-runs one invocation in a session without a controlling
// terminal and stdin tied to the null device. It returns the exit status
// and the captured output.
func runDetached(t *testing.T, args ...string) (exitStatus, string, string) {
	t.Helper()
	encoded, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), detachedEnv+"="+string(encoded))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Stdin = nil // the null device: no terminal input either
	runErr := cmd.Run()
	code := 0
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		code = exitErr.ExitCode()
	} else if runErr != nil {
		t.Fatalf("run the detached child: %v", runErr)
	}
	return exitStatus(code), stdout.String(), stderr.String()
}
