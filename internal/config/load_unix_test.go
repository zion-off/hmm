//go:build unix

package config

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestFIFOSettingsAreRefusedWithoutBlocking(t *testing.T) {
	home := isolate(t)
	path := filepath.Join(home, ".config", "hmm", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o644); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	type result struct {
		s    Settings
		diag *Diagnostic
	}
	file := ResolvePaths().Settings
	done := make(chan result, 1)
	go func() {
		s, diag := Load(file)
		done <- result{s, diag}
	}()
	select {
	case r := <-done:
		if r.s != Defaults() || r.diag == nil || r.diag.Path != path || r.diag.Reason != "cannot read: not a regular file" || r.diag.Fallback != fallbackDefaults {
			t.Fatalf("settings = %+v, diagnostic = %+v", r.s, r.diag)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Load blocked on a FIFO at the settings path")
	}
}
