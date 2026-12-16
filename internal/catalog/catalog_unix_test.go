//go:build unix

package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestEnhanceRefusesSpecialAndOversizedFiles(t *testing.T) {
	dir := userDir(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A FIFO would block a plain read; it must be refused, not opened
	// for reading.
	if err := syscall.Mkfifo(filepath.Join(dir, "grep.yaml"), 0o644); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	_, diags := enhance(grepGNU(), bundledFS(nil), dir)
	if len(diags) != 1 || diags[0].Reason != "cannot read file: not a regular file" {
		t.Fatalf("FIFO diagnostics = %+v", diags)
	}

	big := "command: find\nenhancements: []\n# " + strings.Repeat("x", maxFileSize) + "\n"
	writeUserFile(t, dir, "find.yaml", big)
	_, diags = enhance(document("find", []string{"-name"}), bundledFS(nil), dir)
	if len(diags) != 1 || diags[0].Reason != "cannot read file: file is larger than 1 MiB" {
		t.Fatalf("oversized diagnostics = %+v", diags)
	}
}
