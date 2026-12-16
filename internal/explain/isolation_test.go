package explain

import (
	"bytes"
	"context"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// allowedImports is everything the production code may import. Explain
// never parses shell text, discovers documentation, reads configuration,
// launches processes or touches process stdout, so os, os/exec, syscall,
// the shell parser and the discovery, catalog and config packages are
// all absent.
var allowedImports = map[string]bool{
	"context":                              true,
	"errors":                               true,
	"fmt":                                  true,
	"io":                                   true,
	"strings":                              true,
	"unicode":                              true,
	"unicode/utf8":                         true,
	"charm.land/bubbletea/v2":              true,
	"github.com/clipperhouse/displaywidth": true,
	"hmm/internal/context":                 true,
	"hmm/internal/domain":                  true,
	"hmm/internal/theme":                   true,
	"hmm/internal/viewer":                  true,
}

func TestProductionImportsStayWithinTheAllowedSet(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if !allowedImports[path] {
				t.Errorf("%s imports %q", name, path)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no production files found")
	}
}

// Run never runs the target, even with a sentinel of the same name first
// on PATH. The pseudoterminal tests cover what it draws.
func TestRunNeverInvokesTheTarget(t *testing.T) {
	dir := t.TempDir()
	invoked := filepath.Join(dir, "invoked")
	script := "#!/bin/sh\necho \"$@\" >> '" + invoked + "'\n"
	if err := os.WriteFile(filepath.Join(dir, "grep"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	in, keys := io.Pipe()
	s := session(t, ModeStandalone, at("grep -in TODO README.md"), grepDoc())
	s.Input, s.Output = in, &lockedBuffer{}

	done := make(chan struct{})
	var outcome Outcome
	var runErr error
	go func() {
		defer close(done)
		outcome, runErr = Run(context.Background(), s)
	}()
	if _, err := keys.Write([]byte("\x1b[B\x1b[B\r")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after Enter")
	}
	keys.Close()
	if runErr != nil || outcome != OutcomeClosed {
		t.Fatalf("Run = %v, %v; want closed", outcome, runErr)
	}
	if _, err := os.Stat(invoked); !os.IsNotExist(err) {
		t.Fatalf("the target command ran (stat: %v)", err)
	}
}

func TestRunCancelledByContext(t *testing.T) {
	in, keys := io.Pipe()
	defer keys.Close()
	s := session(t, ModeWidget, at("grep -in TODO README.md"), grepDoc())
	s.Input, s.Output = in, &lockedBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var outcome Outcome
	var runErr error
	go func() {
		defer close(done)
		outcome, runErr = Run(ctx, s)
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after cancellation")
	}
	if runErr != nil || outcome != OutcomeCancelled {
		t.Fatalf("Run = %v, %v; want cancelled", outcome, runErr)
	}
}

func TestRunRejectsAnInconsistentSession(t *testing.T) {
	s := session(t, ModeStandalone, at("grep -in TODO README.md"), grepDoc())
	if _, err := Run(context.Background(), s); err != ErrNoTerminal {
		t.Fatalf("Run without a terminal = %v, want ErrNoTerminal", err)
	}
}

// lockedBuffer is a terminal stand-in the test can read while Run writes.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
