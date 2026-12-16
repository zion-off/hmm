package ptyhelp

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const timeout = 10 * time.Second

func shell(t *testing.T, script string) *exec.Cmd {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh is not installed")
	}
	cmd := exec.Command(sh, "-c", script)
	cmd.Env = IsolatedEnv(t, "/usr/bin", "/bin")
	return cmd
}

func TestSendAndWaitFor(t *testing.T) {
	term := Start(t, shell(t, `stty size; IFS= read -r line; printf 'got:%s:\n' "$line"`), Size{Rows: 24, Cols: 80})
	term.WaitFor("24 80", timeout)
	term.Send("hello é\r")
	term.WaitFor("got:hello é:", timeout)
	if err := term.Wait(timeout); err != nil {
		t.Fatalf("Wait = %v, want nil", err)
	}
}

func TestWaitForAdvancesPastEachMatch(t *testing.T) {
	term := Start(t, shell(t, `echo one; IFS= read -r line; echo one; echo two`), Size{Rows: 24, Cols: 80})
	term.WaitFor("one", timeout)
	term.Send("go\r")
	term.WaitFor("one", timeout)
	term.WaitFor("two", timeout)
	if got := strings.Count(term.Output(), "one"); got != 2 {
		t.Fatalf("output has %d copies of one, want 2:\n%s", got, term.Output())
	}
}

func TestResize(t *testing.T) {
	term := Start(t, shell(t, `IFS= read -r line; stty size`), Size{Rows: 24, Cols: 80})
	term.Resize(Size{Rows: 30, Cols: 50})
	term.Send("\r")
	term.WaitFor("30 50", timeout)
}

func TestWaitReportsExitStatus(t *testing.T) {
	term := Start(t, shell(t, `exit 3`), Size{Rows: 24, Cols: 80})
	var exitErr *exec.ExitError
	if err := term.Wait(timeout); !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Fatalf("Wait = %v, want exit status 3", err)
	}
}

func TestWaitReportsStillRunning(t *testing.T) {
	term := Start(t, shell(t, `IFS= read -r line`), Size{Rows: 24, Cols: 80})
	if err := term.Wait(50 * time.Millisecond); !errors.Is(err, ErrStillRunning) {
		t.Fatalf("Wait = %v, want ErrStillRunning", err)
	}
}

func TestIsolatedEnv(t *testing.T) {
	t.Setenv("HMM_PTYHELP_LEAK", "leaked")
	env := IsolatedEnv(t, "/one", "/two")
	values := map[string]string{}
	for _, entry := range env {
		name, value, ok := strings.Cut(entry, "=")
		if !ok {
			t.Fatalf("malformed entry %q", entry)
		}
		values[name] = value
	}
	if _, ok := values["HMM_PTYHELP_LEAK"]; ok {
		t.Fatal("IsolatedEnv inherited a variable from the test process")
	}
	if want := "/one" + string(os.PathListSeparator) + "/two"; values["PATH"] != want {
		t.Fatalf("PATH = %q, want %q", values["PATH"], want)
	}
	home := values["HOME"]
	for name, want := range map[string]string{
		"XDG_CONFIG_HOME": filepath.Join(home, "config"),
		"XDG_CACHE_HOME":  filepath.Join(home, "cache"),
	} {
		if values[name] != want {
			t.Fatalf("%s = %q, want %q", name, values[name], want)
		}
		if info, err := os.Stat(want); err != nil || !info.IsDir() {
			t.Fatalf("%s is not a directory: %v", name, err)
		}
	}
	if locale := strings.ToUpper(values["LC_ALL"]); !strings.Contains(locale, "UTF-8") && !strings.Contains(locale, "UTF8") {
		t.Fatalf("LC_ALL = %q, want a UTF-8 locale", values["LC_ALL"])
	}
}
