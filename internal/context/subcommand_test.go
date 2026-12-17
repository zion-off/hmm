package context

import (
	"slices"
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
	// The root's -C stays with git: its role indexes git's own flags
	// and names git as its owner, while the subcommand's flag indexes
	// the subcommand's and carries none.
	if r := res.Roles[1]; r.Kind != RoleFlag || r.Present != 0 || r.Owner != "git" {
		t.Fatalf("-C role = %+v, want git's own flag owned by git", r)
	}
	if p := res.Roles[1].Flags[res.Roles[1].Present]; p.Spelling != "-C" {
		t.Fatalf("-C's flags hold %q, want -C", p.Spelling)
	}
	if r := res.Roles[2]; r.Kind != RoleFlagValue || r.Label != "Value for -C" || r.Owner != "git" {
		t.Fatalf("src role = %+v, want -C's value owned by git", r)
	}
	if r := res.Roles[4]; r.Kind != RoleFlag || r.Present != 0 || r.Owner != "" {
		t.Fatalf("--oneline role = %+v, want git log's own flag with no owner", r)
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

// TestUndocumentedChainStaysPending: a chain no level documents stays
// with the deepest confirmed level, and its words become the probe's
// candidates.
func TestUndocumentedChainStaysPending(t *testing.T) {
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
	if res.Command != "tool" || res.Root != "tool" || len(res.Words) != 0 {
		t.Fatalf("command = %q words = %v, want plain tool", res.Command, res.Words)
	}
	if len(res.Pending) != 2 || res.Pending[0] != "sub" || res.Pending[1] != "inner" {
		t.Fatalf("pending = %v, want [sub inner]", res.Pending)
	}
	// The pending words stay operands of the confirmed level.
	if r := res.Roles[1]; r.Kind != RoleOperand {
		t.Fatalf("sub role = %+v, want an operand", r)
	}
}

// TestDockerComposeUpStaysPending: docker's manual documents its own
// options but lists no commands, so compose and up stay pending and the
// probe would resolve them.
func TestDockerComposeUpStaysPending(t *testing.T) {
	docs := docsOf(map[string]*domain.Document{
		"docker": {
			Command:  "docker",
			Synopsis: "docker [OPTIONS] COMMAND [ARG...]",
			Options: []domain.Option{
				{ID: domain.OptionID{Spelling: "--context"}, Spellings: []domain.Spelling{
					{Text: "--context", Arity: domain.ArityRequired, Join: domain.JoinSeparate},
				}},
			},
		},
	})
	res := mustResolveDocs(t, atStage(`docker --context x compose up -d▸`), docs)
	if res.Command != "docker" || len(res.Words) != 0 {
		t.Fatalf("command = %q words = %v, want plain docker", res.Command, res.Words)
	}
	if len(res.Pending) != 2 || res.Pending[0] != "compose" || res.Pending[1] != "up" {
		t.Fatalf("pending = %v, want [compose up]", res.Pending)
	}
	// Root options stay with the root, documented.
	if p := res.Existing[0]; p.Spelling != "--context" || !p.Documented || p.ValueText != "x" {
		t.Fatalf("existing = %+v, want docker's --context x", res.Existing)
	}
}

// TestProbedHelpConfirmsTheChain: help that names the full command
// confirms the chain it documents, and the longest named prefix wins.
func TestProbedHelpConfirmsTheChain(t *testing.T) {
	composeUp := &domain.Document{
		Command:  "docker",
		Source:   domain.SourceProbe,
		Synopsis: "docker compose up [OPTIONS] [SERVICE...]",
		Options: []domain.Option{
			{ID: domain.OptionID{Spelling: "-d"}, Spellings: []domain.Spelling{
				{Text: "-d", Arity: domain.ArityNone},
			}},
		},
	}
	docs := docsOf(map[string]*domain.Document{
		"docker": {
			Command:  "docker",
			Synopsis: "docker [OPTIONS] COMMAND [ARG...]",
		},
		"docker-compose-up": composeUp,
	})
	res := mustResolveDocs(t, atStage(`docker compose up -d▸`), docs)
	if res.Command != "docker compose up" || len(res.Words) != 2 {
		t.Fatalf("command = %q words = %v, want docker compose up", res.Command, res.Words)
	}
	if len(res.Pending) != 0 {
		t.Fatalf("pending = %v, want none", res.Pending)
	}
	if len(res.Existing) != 1 || res.Existing[0].Spelling != "-d" || !res.Existing[0].Documented {
		t.Fatalf("existing = %+v, want compose up's -d", res.Existing)
	}
	// A service word behind the confirmed chain is an operand of it:
	// its help shows [SERVICE...] and no place for a subcommand.
	res = mustResolveDocs(t, atStage(`docker compose up -d web▸`), docs)
	if res.Command != "docker compose up" || len(res.Pending) != 0 {
		t.Fatalf("command = %q pending = %v, want docker compose up with nothing pending", res.Command, res.Pending)
	}
	if r := res.Roles[4]; r.Kind != RoleOperand {
		t.Fatalf("web role = %+v, want an operand", r)
	}
}

// TestProbedHelpThatNamesNothingSettlesTheWord: help that does not name
// the full command settles its word as an operand, and nothing is
// offered again.
func TestProbedHelpThatNamesNothingSettlesTheWord(t *testing.T) {
	docs := docsOf(map[string]*domain.Document{
		"reporter": {
			Command:  "reporter",
			Synopsis: "reporter [OPTION]... [FILE]...",
			Options: []domain.Option{
				{ID: domain.OptionID{Spelling: "--compact"}, Spellings: []domain.Spelling{
					{Text: "--compact", Arity: domain.ArityNone},
				}},
			},
		},
		// Help approved for reporter file.txt, which names only
		// reporter: file.txt is not a subcommand.
		"reporter-file.txt": {
			Command:  "reporter",
			Source:   domain.SourceProbe,
			Synopsis: "reporter [OPTION]... [FILE]...",
		},
	})
	res := mustResolveDocs(t, atStage(`reporter file.txt▸`), docs)
	if res.Command != "reporter" || len(res.Pending) != 0 {
		t.Fatalf("command = %q pending = %v, want plain reporter with nothing pending", res.Command, res.Pending)
	}
	if r := res.Roles[1]; r.Kind != RoleOperand {
		t.Fatalf("file.txt role = %+v, want an operand", r)
	}
}

// TestOperandAfterAConfirmedSubcommandIsNotPending: a word behind a
// confirmed subcommand whose manual shows an operand and no place for a
// subcommand is that operand, and nothing is offered to probe.
func TestOperandAfterAConfirmedSubcommandIsNotPending(t *testing.T) {
	res := mustResolveDocs(t, atStage(`git -C src log README▸`), chainDocs())
	if res.Command != "git log" || len(res.Words) != 1 || res.Words[0] != "log" {
		t.Fatalf("command = %q words = %v, want git log", res.Command, res.Words)
	}
	if len(res.Pending) != 0 {
		t.Fatalf("pending = %v, want none", res.Pending)
	}
	if r := res.Roles[4]; r.Kind != RoleOperand {
		t.Fatalf("README role = %+v, want an operand", r)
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

// TestProbeWordsListed: a probe passes only listed commands when nothing
// is pending, or the one pending word is in the target document's list
// of commands; a file name or a second word may be an operand.
func TestProbeWordsListed(t *testing.T) {
	docs := docsOf(map[string]*domain.Document{
		"pop": {
			Command:     "pop",
			Source:      domain.SourceProbe,
			Synopsis:    "pop <command> [options]",
			Subcommands: []domain.Subcommand{{Name: "send", Description: "Send a notification"}},
		},
		"tool-copy": {
			Command: "tool-copy", Source: domain.SourceManual, Synopsis: "tool copy [file [DEST]]",
			Subcommands: []domain.Subcommand{{Name: "file", Inferred: true}},
		},
		"rm":   {Command: "rm", Source: domain.SourceManual, Synopsis: "rm [-f] file ..."},
		"wipe": {Command: "wipe", Source: domain.SourceManual},
	})
	for line, want := range map[string]bool{
		"rm ▸":             true,
		"pop send ▸":       true,
		"tool copy file ▸": false,
		"rm notes.txt ▸":   true,
		"wipe notes.txt ▸": false,
		"pop logs ▸":       false,
		"pop send hi ▸":    false,
		"nodocs build ▸":   false,
	} {
		t.Run(line, func(t *testing.T) {
			res := mustResolveDocs(t, atStage(line), docs)
			if got := res.ProbeWordsListed(); got != want {
				t.Fatalf("ProbeWordsListed() = %v with pending %v, want %v", got, res.Pending, want)
			}
		})
	}
}

// TestOperandAfterADocumentedCommandIsNotPending: a plain word after a
// command whose document shows operands and no subcommand slot is an
// operand, in every shape of synopsis the generated manuals use, so no
// probe is offered. A document that names a command placeholder, lists
// commands, or shows no synopsis keeps the word pending.
func TestOperandAfterADocumentedCommandIsNotPending(t *testing.T) {
	docs := docsOf(map[string]*domain.Document{
		"acme":         {Command: "acme", Synopsis: "acme <command> [options]"},
		"acme-up":      {Command: "acme", Synopsis: "acme up [options] [service...]"},
		"acme-job-run": {Command: "acme", Synopsis: "acme job run [options] <text|->"},
		"ls":           {Command: "ls", Synopsis: "ls [OPTION]... [FILE]..."},
		"bare":         {Command: "bare", Source: domain.SourceManual},
		"argp":         {Command: "argp", Synopsis: "argp [-h] {start,stop} ..."},
		"galaxy":       {Command: "galaxy", Synopsis: "galaxy [-h] <command-name> [options]"},
		"actor":        {Command: "actor", Synopsis: "actor [options] ACTION [target]"},
		"runner":       {Command: "runner", Synopsis: "runner [OPTIONS] IMAGE [COMMAND] [ARG...]"},
		"listing": {Command: "listing", Synopsis: "listing [options] file", Subcommands: []domain.Subcommand{
			{Name: "run", Description: "Run it"},
		}},
	})
	for line, want := range map[string][]string{
		"acme up web ▸":      nil,
		"acme up web -d ▸":   nil,
		"acme job run hi ▸":  nil,
		"ls foo ▸":           nil,
		"acme frobnicate ▸":  {"frobnicate"},
		"bare foo ▸":         {"foo"},
		"argp start ▸":       {"start"},
		"galaxy role ▸":      {"role"},
		"actor run ▸":        {"run"},
		"runner alpine ▸":    {"alpine"},
		"listing other ▸":    {"other"},
		"undocumented foo ▸": {"foo"},
	} {
		t.Run(line, func(t *testing.T) {
			res := mustResolveDocs(t, atStage(line), docs)
			if !slices.Equal(res.Pending, want) {
				t.Fatalf("pending = %v, want %v", res.Pending, want)
			}
		})
	}
}

// TestSubcommandLabelFallsBackToItsOwnPurpose: a confirmed subcommand is
// described by the description its parent lists, or by its own purpose
// when the parent lists none, or by nothing when it has neither.
func TestSubcommandLabelFallsBackToItsOwnPurpose(t *testing.T) {
	docs := docsOf(map[string]*domain.Document{
		"tool":      {Command: "tool", Synopsis: "tool <command>", Subcommands: []domain.Subcommand{{Name: "up", Description: "Start services"}}},
		"tool-up":   {Command: "tool", Purpose: "Start the listed services"},
		"tool-down": {Command: "tool", Purpose: "Stop  the\nservices"},
		"tool-bare": {Command: "tool"},
	})
	for line, want := range map[string]string{
		"tool up ▸":   "Start services",
		"tool down ▸": "Stop the services",
		"tool bare ▸": "",
	} {
		t.Run(line, func(t *testing.T) {
			res := mustResolveDocs(t, atStage(line), docs)
			if got := res.Roles[1]; got.Kind != RoleSubcommand || got.Label != want {
				t.Fatalf("subcommand role = %+v, want label %q", got, want)
			}
		})
	}
}
