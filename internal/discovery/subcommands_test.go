package discovery

import (
	"slices"
	"strings"
	"testing"

	"hmm/internal/domain"
)

// declaresSpelling reports whether an option in scope declares the
// exact spelling, under any alias.
func declaresSpelling(t *testing.T, opts []domain.Option, scope, spelling string) bool {
	t.Helper()
	for _, o := range opts {
		if o.ID.Scope == scope {
			if _, ok := o.FindSpelling(spelling); ok {
				return true
			}
		}
	}
	return false
}

// subcommandOf returns the listed entry with that name.
func subcommandOf(t *testing.T, subs []domain.Subcommand, name string) domain.Subcommand {
	t.Helper()
	for _, s := range subs {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("subcommand %q not listed among %v", name, subcommandNames(subs))
	return domain.Subcommand{}
}

func subcommandNames(subs []domain.Subcommand) []string {
	out := make([]string, len(subs))
	for i, s := range subs {
		out[i] = s.Name
	}
	return out
}

// TestParsePopHelpListsCommands reads pop's own help: each line is the
// name, that command's usage in brackets, then the description.
func TestParsePopHelpListsCommands(t *testing.T) {
	_, p := parseFixture(t, "pop-help.txt")
	for _, name := range []string{"send", "ask", "logs", "config", "login", "logout", "update"} {
		if !slices.Contains(subcommandNames(p.subcommands), name) {
			t.Errorf("subcommands %v lack %q", subcommandNames(p.subcommands), name)
		}
	}
	if slices.Contains(subcommandNames(p.subcommands), "--version") {
		t.Errorf("--version is listed as a subcommand: %v", subcommandNames(p.subcommands))
	}
	send := subcommandOf(t, p.subcommands, "send")
	if send.Description != "Send a notification" {
		t.Errorf("send description = %q", send.Description)
	}
}

// TestParsePopSendHelpOptions reads the options of one pop command.
func TestParsePopSendHelpOptions(t *testing.T) {
	_, p := parseFixture(t, "pop-send-help.txt")
	for _, spelling := range []string{"-c", "--channel", "-t", "--title", "-u", "--url", "-q", "--quiet", "--no-push"} {
		if !declaresSpelling(t, p.options, "", spelling) {
			t.Errorf("option %q not parsed", spelling)
		}
	}
	if len(p.options) != 5 {
		t.Errorf("options = %v, want 5", ids(p.options))
	}
}

// TestParseDockerHelpListsCommands reads docker's help tables, where a
// plugin's name ends in * and --context is a global option, not a
// command.
func TestParseDockerHelpListsCommands(t *testing.T) {
	_, p := parseFixture(t, "docker-help.txt")
	for _, name := range []string{"compose", "run", "container"} {
		if !slices.Contains(subcommandNames(p.subcommands), name) {
			t.Errorf("subcommands %v lack %q", subcommandNames(p.subcommands), name)
		}
	}
	if slices.Contains(subcommandNames(p.subcommands), "compose*") {
		t.Errorf("the plugin marker survived: %v", subcommandNames(p.subcommands))
	}
	compose := subcommandOf(t, p.subcommands, "compose")
	if !strings.HasPrefix(compose.Description, "Docker Compose") {
		t.Errorf("compose description = %q", compose.Description)
	}
	if slices.Contains(subcommandNames(p.subcommands), "--context") {
		t.Error("--context is listed as a subcommand")
	}
	if !declaresSpelling(t, p.options, "", "--context") || !declaresSpelling(t, p.options, "", "-c") {
		t.Error("--context is not parsed as an option")
	}
}

// TestParseDockerComposeUpHelpOptions reads the options the compose up
// probe would bring.
func TestParseDockerComposeUpHelpOptions(t *testing.T) {
	_, p := parseFixture(t, "docker-compose-up-help.txt")
	for _, spelling := range []string{"-d", "--detach", "--build", "--force-recreate", "--menu"} {
		if !declaresSpelling(t, p.options, "", spelling) {
			t.Errorf("option %q not parsed", spelling)
		}
	}
}

// TestParseGitManualPageRefs reads git(1)'s commands section, where each
// entry is a page reference with its description indented below.
func TestParseGitManualPageRefs(t *testing.T) {
	_, p := parseFixture(t, "git-commands.txt")
	for _, name := range []string{"add", "log", "commit", "cat-file"} {
		if !slices.Contains(subcommandNames(p.subcommands), name) {
			t.Errorf("subcommands %v lack %q", subcommandNames(p.subcommands), name)
		}
	}
	log := subcommandOf(t, p.subcommands, "log")
	if log.Description != "Show commit logs." {
		t.Errorf("log description = %q", log.Description)
	}
	// Only section-1 pages are subcommands: git(1) also references its
	// interface pages, such as gitrepository-layout(5).
	for _, name := range []string{"layout", "repository-layout"} {
		if slices.Contains(subcommandNames(p.subcommands), name) {
			t.Errorf("subcommands %v list the section-5 page %q", subcommandNames(p.subcommands), name)
		}
	}
}

// TestParseOptionHeadingsMentioningCommands: a heading that names both,
// such as python's COMMAND LINE OPTIONS, still declares options.
func TestParseOptionHeadingsMentioningCommands(t *testing.T) {
	_, p := parseFixture(t, "python-options.txt")
	for _, spelling := range []string{"-B", "-b", "-c", "-d", "-E"} {
		if !declaresSpelling(t, p.options, "", spelling) {
			t.Errorf("%s was lost under the COMMAND LINE OPTIONS heading: %v", spelling, ids(p.options))
		}
	}
}

// TestParseCobraFlagsAfterAvailableCommands: cobra prints Available
// Commands before Flags:, and the flags stay options while the commands
// are listed.
func TestParseCobraFlagsAfterAvailableCommands(t *testing.T) {
	p := parse(sanitize([]byte(`Usage:
  tool [flags]

Available Commands:
  add       Add a thing
  remove    Remove a thing

Flags:
  -b, --build   Build first
  -h, --help    help for tool
`)))
	for _, spelling := range []string{"-b", "--build", "-h", "--help"} {
		if !declaresSpelling(t, p.options, "", spelling) {
			t.Errorf("%s was lost after Available Commands: %v", spelling, ids(p.options))
		}
	}
	for _, name := range []string{"add", "remove"} {
		if !slices.Contains(subcommandNames(p.subcommands), name) {
			t.Errorf("subcommands %v lack %q", subcommandNames(p.subcommands), name)
		}
	}
}

// TestParseFlagRowsInACommandsSection: manuals that list their actions
// as flags in COMMANDS, such as gpg, keep them as options, and the
// section's justified prose lists no subcommands.
func TestParseFlagRowsInACommandsSection(t *testing.T) {
	_, p := parseFixture(t, "gpg-commands.txt")
	for _, spelling := range []string{"-s", "--sign", "--encrypt", "--decrypt", "--version", "--help"} {
		if !declaresSpelling(t, p.options, "", spelling) {
			t.Errorf("%s was lost from COMMANDS: %v", spelling, ids(p.options))
		}
	}
	for _, junk := range []string{"only", "Commands", "sign", "encrypt"} {
		if slices.Contains(subcommandNames(p.subcommands), junk) {
			t.Errorf("prose or a flag row was listed as the subcommand %q: %v", junk, subcommandNames(p.subcommands))
		}
	}
}

// TestParseCommandsWithNextLineDescriptions: an entry whose description
// is on the next line, such as bash's bind, scopes the options nested
// under it without being listed as a subcommand.
func TestParseCommandsWithNextLineDescriptions(t *testing.T) {
	_, p := parseFixture(t, "bash-builtins.txt")
	if slices.Contains(subcommandNames(p.subcommands), "bind") {
		t.Errorf("bind was listed as a subcommand: %v", subcommandNames(p.subcommands))
	}
	for _, spelling := range []string{"-m", "-l", "-p", "-q", "-f"} {
		if !declaresSpelling(t, p.options, "bind", spelling) {
			t.Errorf("bind's %s was not scoped to bind: %v", spelling, ids(p.options))
		}
	}
}

// TestParseGitHelpGroups reads git --help, which groups its commands
// under prose headings; the headings themselves are not commands.
func TestParseGitHelpGroups(t *testing.T) {
	_, p := parseFixture(t, "git-help.txt")
	for _, name := range []string{"clone", "init", "add", "log", "commit", "merge", "rebase", "fetch", "pull", "push"} {
		if !slices.Contains(subcommandNames(p.subcommands), name) {
			t.Errorf("subcommands %v lack %q", subcommandNames(p.subcommands), name)
		}
	}
	if slices.Contains(subcommandNames(p.subcommands), "start") {
		t.Errorf("a group heading became a subcommand: %v", subcommandNames(p.subcommands))
	}
	clone := subcommandOf(t, p.subcommands, "clone")
	if clone.Description != "Clone a repository into a new directory" {
		t.Errorf("clone description = %q", clone.Description)
	}
}

// TestParseCobraUsageForm: a bare Usage: heading, the way cobra help
// prints it, takes its usage form from the indented line below.
func TestParseCobraUsageForm(t *testing.T) {
	_, p := parseFixture(t, "cobra-help.txt")
	if p.synopsis != "kubectl get [(-o|--output=)json|yaml] (TYPE) [flags]" {
		t.Fatalf("synopsis = %q", p.synopsis)
	}
	if !declaresSpelling(t, p.options, "", "-A") || !declaresSpelling(t, p.options, "", "--output") {
		t.Errorf("options = %v, want -A and --output", ids(p.options))
	}
}
