package context

import (
	"testing"

	"hmm/internal/domain"
)

// gitRootDoc is git(1) in miniature: -C takes a path, and its commands
// section lists log and commit.
func gitRootDoc() *domain.Document {
	return &domain.Document{
		Command:  "git",
		Synopsis: "git [-C path] command",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-C"}, Spellings: []domain.Spelling{
				{Text: "-C", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
			}},
		},
		Subcommands: []domain.Subcommand{
			{Name: "log", Description: "Show commit logs"},
			{Name: "commit", Description: "Record changes to the repository"},
		},
	}
}

// gitLogDoc is git-log(1) in miniature.
func gitLogDoc() *domain.Document {
	return &domain.Document{
		Command:  "git",
		Synopsis: "git log [--oneline] [revision]",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "--oneline"}, Spellings: []domain.Spelling{
				{Text: "--oneline", Arity: domain.ArityNone},
			}},
			{ID: domain.OptionID{Spelling: "--stat"}, Spellings: []domain.Spelling{
				{Text: "--stat", Arity: domain.ArityNone},
			}},
		},
	}
}

func chainDocs() DocLookup {
	return docsOf(map[string]*domain.Document{
		"git":     gitRootDoc(),
		"git-log": gitLogDoc(),
	})
}

// TestSubcommandChainTargetsTheSubcommandManual: the cursor in
// `git -C src log --oneline` targets git log, reads git-log(1)'s options,
// and keeps -C src with git.
func TestSubcommandChainTargetsTheSubcommandManual(t *testing.T) {
	res := mustResolveDocs(t, atStage(`git -C src log --oneline▸`), chainDocs())
	if res.Command != "git log" || res.Root != "git" {
		t.Fatalf("command = %q root = %q, want git log under git", res.Command, res.Root)
	}
	if len(res.Words) != 1 || res.Words[0] != "log" {
		t.Fatalf("words = %v, want [log]", res.Words)
	}
	if len(res.Existing) != 1 || res.Existing[0].Spelling != "--oneline" || !res.Existing[0].Documented {
		t.Fatalf("existing = %+v, want --oneline from git-log(1)", res.Existing)
	}
	if !res.Editable {
		t.Fatalf("git log line not editable: %s", res.Reason)
	}
	if want := len(`git -C src log --oneline`); res.Boundary != want {
		t.Fatalf("boundary = %d, want %d at the end", res.Boundary, want)
	}
	// The root's -C stays with git: its role never indexes the
	// subcommand's existing flags.
	if r := res.Roles[1]; r.Kind != RoleFlag || r.Present != -1 {
		t.Fatalf("-C role = %+v, want git's own flag", r)
	}
	if r := res.Roles[2]; r.Kind != RoleFlagValue || r.Label != "Value for -C" {
		t.Fatalf("src role = %+v, want -C's value", r)
	}
	if r := res.Roles[4]; r.Kind != RoleFlag || r.Present != 0 {
		t.Fatalf("--oneline role = %+v, want git log's documented flag", r)
	}
}

// TestSubcommandCursorBeforeTheChain: the cursor in git's own words
// still targets git, and the subcommand's words stay out of the edit.
func TestSubcommandCursorBeforeTheChain(t *testing.T) {
	res := mustResolveDocs(t, atStage(`git -C ▸src log --oneline`), chainDocs())
	if res.Command != "git" || len(res.Words) != 0 {
		t.Fatalf("command = %q words = %v, want plain git", res.Command, res.Words)
	}
	if res.Editable {
		t.Fatalf("a cursor inside git's -C value is editable; want refused: %s", res.Reason)
	}
}

// TestUnlistedWordStaysAnOperand: a word the parent's manual does not
// list never starts a chain, and later words stay operands of the root.
func TestUnlistedWordStaysAnOperand(t *testing.T) {
	res := mustResolveDocs(t, atStage(`git -C src frobnicate x▸`), chainDocs())
	if res.Command != "git" || len(res.Words) != 0 {
		t.Fatalf("command = %q words = %v, want plain git", res.Command, res.Words)
	}
	if r := res.Roles[3]; r.Kind != RoleOperand {
		t.Fatalf("frobnicate role = %+v, want an operand", r)
	}
}

// TestChainExtendsPastADocumentlessSubcommand: a listed subcommand with
// no manual of its own extends through the plain word behind it, so the
// probe can resolve the rest of the chain.
func TestChainExtendsPastADocumentlessSubcommand(t *testing.T) {
	docs := docsOf(map[string]*domain.Document{
		"tool": {
			Command:  "tool",
			Synopsis: "tool [OPTIONS] COMMAND",
			Subcommands: []domain.Subcommand{
				{Name: "sub", Description: "Run a subcommand"},
			},
		},
	})
	res := mustResolveDocs(t, atStage(`tool sub inner▸`), docs)
	if res.Command != "tool sub inner" || res.Root != "tool" {
		t.Fatalf("command = %q root = %q, want tool sub inner", res.Command, res.Root)
	}
	if len(res.Words) != 2 || res.Words[0] != "sub" || res.Words[1] != "inner" {
		t.Fatalf("words = %v, want [sub inner]", res.Words)
	}
	if res.Doc != nil {
		t.Fatal("the deepest level has no document")
	}
}

// TestRootWithoutAListedSubcommandNeverExtends: a word after a command
// whose manual lists no subcommands stays an operand, and no chain
// starts from the root.
func TestRootWithoutAListedSubcommandNeverExtends(t *testing.T) {
	res := mustResolveDocs(t, atStage(`reporter --compact file▸`), docsOf(map[string]*domain.Document{
		"reporter": {
			Command:  "reporter",
			Synopsis: "reporter [OPTION]... [FILE]...",
			Options: []domain.Option{
				{ID: domain.OptionID{Spelling: "--compact"}, Spellings: []domain.Spelling{{Text: "--compact", Arity: domain.ArityNone}}},
			},
		},
	}))
	if res.Command != "reporter" || len(res.Words) != 0 {
		t.Fatalf("command = %q words = %v, want plain reporter", res.Command, res.Words)
	}
	if r := res.Roles[2]; r.Kind != RoleOperand {
		t.Fatalf("file role = %+v, want an operand", r)
	}
}
