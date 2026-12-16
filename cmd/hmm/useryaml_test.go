package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"hmm/internal/domain"
	"hmm/internal/picker"
	"hmm/internal/search"
)

// TestUserYAMLFlowsThroughToAnAcceptedPrefix is the change-boundary
// check from the acceptance list: a fixture-only command with a user
// enhancement file flows through discovery, ranking and composition to
// an accepted prefix, with no command registered in Go. The keyword is
// one the manual does not contain, so only the YAML can supply it.
func TestUserYAMLFlowsThroughToAnAcceptedPrefix(t *testing.T) {
	if runtime.GOOS != "linux" && os.Getenv("HMM_LIVE_MAN") != "1" {
		t.Skip("live man behavior verified on Linux; set HMM_LIVE_MAN=1 elsewhere")
	}
	realMan, err := exec.LookPath("man")
	if err != nil {
		t.Skip("the man utility is not installed")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	manRoot := t.TempDir()
	binDir := t.TempDir()
	t.Setenv("MANPATH", manRoot)
	t.Setenv("PATH", strings.Join([]string{binDir, filepath.Dir(realMan), "/usr/bin", "/bin"}, string(os.PathListSeparator)))

	roff, err := os.ReadFile("../../internal/discovery/testdata/reporter.1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(manRoot, "man1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(manRoot, "man1", "reporter.1"), roff, 0o644); err != nil {
		t.Fatal(err)
	}
	// A sentinel executable records every invocation; nothing may run it.
	sentinelLog := filepath.Join(binDir, "sentinel.log")
	sentinel := "#!/bin/sh\nprintf 'ran\\n' >> " + sentinelLog + "\n"
	if err := os.WriteFile(filepath.Join(binDir, "reporter"), []byte(sentinel), 0o755); err != nil {
		t.Fatal(err)
	}

	// The user enhancement adds a keyword the manual never uses.
	enhanceDir := filepath.Join(home, ".config", "hmm", "enhancements")
	if err := os.MkdirAll(enhanceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := "command: reporter\nenhancements:\n  - flag: '--compact'\n    keywords: [squeeze]\n    example: 'reporter --compact report.txt'\n"
	if err := os.WriteFile(filepath.Join(enhanceDir, "reporter.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	settings, paths := loadSettings(os.Stderr)
	doc, missing, status := acquireStandalone(context.Background(), "reporter", false, settings, paths, os.Stderr)
	if status != exitOK || missing {
		t.Fatalf("acquisition failed: status %d, missing %v", status, missing)
	}
	enhanced := enhance(doc, paths, os.Stderr)

	ranked := search.Rank("squeeze", enhanced, search.Settings{Fuzzy: true})
	if len(ranked) == 0 {
		t.Fatal("the user keyword found nothing; the enhancement did not flow through")
	}
	first := ranked[0]
	if got := enhanced.Options[first.Option].ID; got != (domain.OptionID{Spelling: "--compact"}) {
		t.Fatalf("squeeze found %v, want --compact", got)
	}

	sel := domain.Selection{
		Command: "reporter",
		Items:   []domain.SelectionItem{{Option: enhanced.Options[first.Option].ID, Spelling: "--compact"}},
	}
	text, err := renderSelection(picker.ModeStandalone, enhanced, nil, sel)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if text != "reporter --compact" {
		t.Fatalf("accepted prefix = %q, want reporter --compact", text)
	}
	if ran, err := os.ReadFile(sentinelLog); err == nil && len(ran) > 0 {
		t.Fatal("the sentinel executable ran during acquisition")
	}
	if _, err := os.Stat(sentinelLog); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}
