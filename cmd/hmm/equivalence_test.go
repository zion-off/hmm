package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"hmm/internal/compose"
	linectx "hmm/internal/context"
	"hmm/internal/discovery"
	"hmm/internal/domain"
	"hmm/internal/search"
	"hmm/internal/zsh"
)

// TestManualAndSuppliedTextYieldTheSameDownstreamResults feeds equivalent
// documentation through the manual pipeline and the supplied-text
// pipeline and checks that, aside from provenance, the same option facts
// produce the same search and composition results.
func TestManualAndSuppliedTextYieldTheSameDownstreamResults(t *testing.T) {
	if runtime.GOOS != "linux" && os.Getenv("HMM_LIVE_MAN") != "1" {
		t.Skip("live man behavior verified on Linux; set HMM_LIVE_MAN=1 elsewhere")
	}
	if _, err := exec.LookPath("man"); err != nil {
		t.Skip("the man utility is not installed")
	}

	root := t.TempDir()
	manDir := filepath.Join(root, "man")
	binDir := filepath.Join(root, "bin")
	for _, d := range []string{filepath.Join(manDir, "man1"), binDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	roff, err := os.ReadFile("../../internal/discovery/testdata/reporter.1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(manDir, "man1", "reporter.1"), roff, 0o644); err != nil {
		t.Fatal(err)
	}
	// A sentinel executable records every invocation; nothing may run it.
	sentinelLog := filepath.Join(root, "sentinel.log")
	sentinel := "#!/bin/sh\nprintf 'ran\\n' >> " + sentinelLog + "\n"
	if err := os.WriteFile(filepath.Join(binDir, "reporter"), []byte(sentinel), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MANPATH", manDir)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	realMan, err := exec.LookPath("man")
	if err != nil {
		t.Skip("the man utility is not installed")
	}
	t.Setenv("PATH", strings.Join([]string{binDir, filepath.Dir(realMan), "/usr/bin", "/bin"}, string(os.PathListSeparator)))

	manuals := discovery.NewManuals(discovery.ManualSettings{CacheEnabled: false})
	manualAcq, err := manuals.Acquire(context.Background(), "reporter")
	if err != nil {
		t.Fatalf("manual acquisition failed: %v", err)
	}
	supplied, err := os.ReadFile("../../internal/discovery/testdata/reporter.txt")
	if err != nil {
		t.Fatal(err)
	}
	suppliedAcq, err := discovery.ReadSupplied("reporter", strings.NewReader(string(supplied)))
	if err != nil {
		t.Fatalf("supplied acquisition failed: %v", err)
	}

	manualDoc, suppliedDoc := manualAcq.Document, suppliedAcq.Document
	if len(manualDoc.Options) == 0 || len(manualDoc.Options) != len(suppliedDoc.Options) {
		t.Fatalf("option counts differ: manual %d, supplied %d", len(manualDoc.Options), len(suppliedDoc.Options))
	}
	for i := range manualDoc.Options {
		mo, so := manualDoc.Options[i], suppliedDoc.Options[i]
		if mo.ID != so.ID || mo.Description != so.Description {
			t.Fatalf("option %d differs: %+v vs %+v", i, mo, so)
		}
		if len(mo.Spellings) != len(so.Spellings) {
			t.Fatalf("option %d spelling counts differ", i)
		}
		for j := range mo.Spellings {
			if !reflect.DeepEqual(mo.Spellings[j], so.Spellings[j]) {
				t.Fatalf("option %d spelling %d differs: %+v vs %+v", i, j, mo.Spellings[j], so.Spellings[j])
			}
		}
	}

	// The same query finds the same option at the same tier in both.
	settings := search.Settings{Fuzzy: true}
	manualRank := search.Rank("blank", manualDoc, settings)
	suppliedRank := search.Rank("blank", suppliedDoc, settings)
	if len(manualRank) == 0 || len(manualRank) != len(suppliedRank) {
		t.Fatalf("rank results differ: manual %d, supplied %d", len(manualRank), len(suppliedRank))
	}
	for i := range manualRank {
		if !reflect.DeepEqual(manualRank[i], suppliedRank[i]) {
			t.Fatalf("rank %d differs: %+v vs %+v", i, manualRank[i], suppliedRank[i])
		}
	}
	first := manualRank[0]
	if first.Option >= len(manualDoc.Options) {
		t.Fatalf("ranked option index %d out of range", first.Option)
	}
	if manualDoc.Options[first.Option].ID.Spelling != "--compact" {
		t.Fatalf("blank found %q, want --compact", manualDoc.Options[first.Option].ID.Spelling)
	}

	// The same selection composes the same result from both documents.
	for _, doc := range []domain.Document{manualDoc, suppliedDoc} {
		var compact domain.OptionID
		for _, opt := range doc.Options {
			if opt.ID.Spelling == "--compact" {
				compact = opt.ID
			}
		}
		ins, err := compose.Standalone(linectx.GrammarFor("reporter"), doc, domain.Selection{
			Command: "reporter",
			Items:   []domain.SelectionItem{{Option: compact, Spelling: "--compact"}},
		})
		if err != nil {
			t.Fatalf("composition failed: %v", err)
		}
		if got := zsh.RenderStandalone("reporter", ins); got != "reporter --compact" {
			t.Fatalf("rendered %q, want reporter --compact", got)
		}
	}

	if ran, err := os.ReadFile(sentinelLog); err == nil && len(ran) > 0 {
		t.Fatal("the sentinel executable ran during acquisition")
	}
}
