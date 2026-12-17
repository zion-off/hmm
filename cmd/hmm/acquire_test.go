package main

import (
	"io"
	"path/filepath"
	"testing"

	"hmm/internal/config"
	linectx "hmm/internal/context"
	"hmm/internal/domain"
)

func TestLookupInlineManualBeforeRoot(t *testing.T) {
	dir := t.TempDir()
	writeExecutable(t, filepath.Join(dir, "man"), `#!/bin/sh
case "$1" in
  -w) [ "$4" = tool ] || exit 16; echo "$0.1" ;;
  "$0.1") printf 'SYNOPSIS\n  tool command\nCOMMANDS\n  config\n    tool config [URL]\n' ;;
  *) exit 16 ;;
esac
`)
	t.Setenv("PATH", dir)
	lookup := docLookup(t.Context(), config.Settings{}, config.Paths{}, io.Discard)
	doc := lookup("tool", []string{"config"})
	if doc == nil || doc.Synopsis != "tool config [URL]" {
		t.Fatalf("direct section lookup = %+v", doc)
	}
	if lookup("tool-config", nil) != nil {
		t.Fatal("inline section leaked into a different command")
	}
}

// gitManual is git(1)'s own options, for a line whose chain has no
// manual of its own.
func gitManual() *domain.Document {
	return &domain.Document{
		Command:  "git",
		Source:   domain.SourceManual,
		Synopsis: "git [-C path] command",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-C"}, Spellings: []domain.Spelling{
				{Text: "-C", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
		},
	}
}

// TestReResolveWithKeepsTheRootManual: the probe's help answers for the
// chain it names and never shadows the root's manual, so a line with a
// root option stays editable after the approval.
func TestReResolveWithKeepsTheRootManual(t *testing.T) {
	cases := []struct {
		name string
		help domain.Document
		want string // the command the re-interpretation targets
	}{
		{
			name: "help names the probed chain",
			help: domain.Document{
				Command:  "git",
				Source:   domain.SourceProbe,
				Label:    "git foo bar --help",
				Synopsis: "git foo bar [--x]",
				Options: []domain.Option{
					{ID: domain.OptionID{Spelling: "--x"}, Spellings: []domain.Spelling{
						{Text: "--x", Arity: domain.ArityNone},
					}},
				},
			},
			want: "git foo bar",
		},
		{
			name: "help names none of it",
			help: domain.Document{
				Command:  "git",
				Source:   domain.SourceProbe,
				Label:    "git foo bar --help",
				Synopsis: "[--x]",
				Options: []domain.Option{
					{ID: domain.OptionID{Spelling: "--x"}, Spellings: []domain.Spelling{
						{Text: "--x", Arity: domain.ArityNone},
					}},
				},
			},
			want: "git",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lookup := linectx.DocLookup(func(command string, words []string) *domain.Document {
				if command == "git" && len(words) == 0 {
					return gitManual()
				}
				return nil
			})
			line := domain.Line{Text: "git -C src foo bar", Cursor: len("git -C src foo bar")}
			res := reResolveWith(line, "git", []string{"foo", "bar"}, lookup)(c.help)
			if res == nil {
				t.Fatal("the re-interpretation was rejected")
			}
			if res.Command != c.want {
				t.Fatalf("command = %q, want %q", res.Command, c.want)
			}
			if !res.Editable {
				t.Fatalf("the line is read-only: %s; the probe's help shadowed git's manual", res.Reason)
			}
		})
	}
}

// TestProbeOfferRemembersOnlyWhileTheCacheCanStore: the prompt promises
// a remembered approval only when the prober can store one, which is
// its decision: caching on but no resolvable cache directory stores
// nothing, and a usable directory does.
func TestProbeOfferRemembersOnlyWhileTheCacheCanStore(t *testing.T) {
	settings := config.Defaults()
	cases := []struct {
		name string
		home string
		xdg  bool
		want bool
	}{
		{"no cache directory", "relative-home", false, false},
		{"usable directory", "", true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.home != "" {
				t.Setenv("HOME", c.home)
			}
			if c.xdg {
				t.Setenv("XDG_CACHE_HOME", t.TempDir())
			} else {
				t.Setenv("XDG_CACHE_HOME", "")
			}
			offer := probeOffer("true", nil, true, settings, config.ResolvePaths(), io.Discard)
			if offer == nil {
				t.Fatal("no probe offer for a command on PATH")
			}
			if offer.Remembered != c.want {
				t.Fatalf("Remembered = %v, want %v", offer.Remembered, c.want)
			}
		})
	}
}
