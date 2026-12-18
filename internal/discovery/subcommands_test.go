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

func TestInlineManualSectionsSurviveCache(t *testing.T) {
	const page = `SYNOPSIS
       pop command [option...]
OPTIONS
       -v, --version  Print version
COMMANDS
   send
       pop send [-q]

       Send a notification.

       -q, --quiet  Stay quiet
   config
       pop config [url [URL]]

       Show or set the server URL.  config url prints it.
   other
       pop different [ARG]
EXAMPLES
       pop send hello`
	root, ok := normalize("pop", domain.SourceManual, "pop(1)", []byte(page), Complete)
	if !ok {
		t.Fatal("manual not read")
	}
	root, err := encodeDocument(root).decode("pop", domain.SourceManual)
	if err != nil {
		t.Fatal(err)
	}
	if got := subcommandNames(root.Subcommands); !slices.Equal(got, []string{"send", "config"}) {
		t.Fatalf("listed commands = %v", got)
	}
	config, ok := InlineManual(&root, "config", "pop-config")
	if !ok || config.Synopsis != "pop config [url [URL]]" || len(config.Options) != 0 ||
		!slices.Equal(subcommandNames(config.Subcommands), []string{"url"}) || strings.Contains(config.Text, "other") {
		t.Fatalf("config section = %+v", config)
	}
	send, ok := InlineManual(&root, "send", "pop-send")
	if !ok || len(send.Options) != 1 || !declaresSpelling(t, send.Options, "", "-q") {
		t.Fatalf("send section = %+v", send)
	}
	span := send.Options[0].Excerpt
	if !strings.Contains(send.Text[span.Start:span.End], "--quiet") || !declaresSpelling(t, root.Options, "send", "-q") {
		t.Fatal("section lost its excerpt or changed the root scope")
	}
}

func TestOptionalVerbNeedsLiteralEvidence(t *testing.T) {
	p := parse("Usage: pop config [url [URL]]\n\n\"url\" shows the server URL.")
	if got := subcommandNames(p.subcommands); !slices.Equal(got, []string{"url"}) {
		t.Fatalf("config help lists %v", got)
	}
	if p := parse("Usage: tool copy [file [DEST]]\n\nCopy a file."); len(p.subcommands) != 0 {
		t.Fatalf("operand listed as command: %v", p.subcommands)
	}
}

func TestInferredOperandStaysUnconfirmedInCache(t *testing.T) {
	const help = "Usage: tool copy [file [DEST]]\n\nTo copy file to DEST, specify both."
	doc, ok := normalize("tool", domain.SourceProbe, "tool copy --help", []byte(help), Complete)
	if !ok {
		t.Fatal("help not read")
	}
	cached, err := encodeDocument(doc).decode("tool", domain.SourceProbe)
	if err != nil {
		t.Fatal(err)
	}
	if sub := subcommandOf(t, cached.Subcommands, "file"); !sub.Inferred {
		t.Fatal("an ambiguous operand became an explicit command")
	}
}

func TestSummaryKeepsOrderAndWrappedSectionUsage(t *testing.T) {
	const page = `SYNOPSIS
    tool COMMAND
COMMANDS
  config  Configure the tool
  send    Send a message

   send
     tool send
         [-q]

     Send a message quietly.

     -q  Stay quiet
  config
    tool config [url
                [URL]]

    Use config url to print the URL.`
	root, ok := normalize("tool", domain.SourceManual, "tool(1)", []byte(page), Complete)
	if !ok {
		t.Fatal("manual not read")
	}
	if got := subcommandNames(root.Subcommands); !slices.Equal(got, []string{"config", "send"}) {
		t.Fatalf("command order = %v", got)
	}
	send, ok := InlineManual(&root, "send", "tool-send")
	if !ok || send.Synopsis != "tool send [-q]" || !declaresSpelling(t, send.Options, "", "-q") {
		t.Fatalf("send section = %+v", send)
	}
	config, ok := InlineManual(&root, "config", "tool-config")
	if !ok || config.Purpose != "Configure the tool" || config.Synopsis != "tool config [url [URL]]" {
		t.Fatalf("config section = %+v", config)
	}
	if sub := subcommandOf(t, config.Subcommands, "url"); !sub.Inferred {
		t.Fatal("wrapped usage was treated as an explicit command list")
	}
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

// TestParseCommandsListedByFullPath: a manual that lists each command as
// its full path with a usage, and the description on the line below,
// lists the word after the page's own command path. A deeper path is a
// subcommand of another entry and is not listed.
func TestParseCommandsListedByFullPath(t *testing.T) {
	_, p := parseFixture(t, "manual-command-paths.txt")
	want := map[string]string{
		"init":   "Set up one environment: check a token and save it",
		"config": "Find, check and remove saved environments",
		"whoami": "Show which user, instance and environment the token belongs to",
		"chat":   "Talk to the service and manage the machine a thread uses",
	}
	if got := subcommandNames(p.subcommands); len(got) != len(want) {
		t.Fatalf("subcommands = %v, want %d entries", got, len(want))
	}
	for name, desc := range want {
		if got := subcommandOf(t, p.subcommands, name).Description; got != desc {
			t.Errorf("%s description = %q, want %q", name, got, desc)
		}
	}
	if !declaresSpelling(t, p.options, "", "--help") {
		t.Errorf("-h/--help was lost: %v", ids(p.options))
	}
}

// parseManual parses inline manual text the way a rendered page reads.
func parseManual(text string) parsed {
	return parse(sanitize([]byte(text)))
}

const pathManualHead = `NAME
       acme - tool

SYNOPSIS
       acme <command> [options]

COMMANDS
`

func TestCommandHeadingsWithIndentedUsage(t *testing.T) {
	p := parseManual(pathManualHead + `   export
       acme export [--format TYPE]
       [FILE...]

       Write  the selected records
       to a file.

       --format TYPE
              Choose a format.

   status
       acme status

       Show progress.

   notes
       Other details.

   examples
       acme status

       Show an example.
`)
	if got := subcommandNames(p.subcommands); !slices.Equal(got, []string{"export", "status"}) {
		t.Fatalf("subcommands = %v, want [export status]", got)
	}
	if got := subcommandOf(t, p.subcommands, "export").Description; got != "Write the selected records to a file." {
		t.Errorf("description = %q", got)
	}
	if !declaresSpelling(t, p.options, "export", "--format") {
		t.Errorf("nested option lost its scope: %v", ids(p.options))
	}
}

func TestRootFlagsAfterNamedEntries(t *testing.T) {
	p := parseManual(`OPTIONS
       help   Show usage.

       --version
              Print the release number.

COMMANDS
       list       List entries
       --verbose  Print details
`)
	for _, flag := range []string{"--version", "--verbose"} {
		if !declaresSpelling(t, p.options, "", flag) {
			t.Errorf("missing root flag %s: %v", flag, ids(p.options))
		}
	}
}

// TestParseCommandsByFullPathKeepsNestedOptionScopes: text indented
// under an entry, such as an example that starts with the command path,
// does not move the entries' indentation, so the options nested under
// each entry stay scoped to it.
func TestParseCommandsByFullPathKeepsNestedOptionScopes(t *testing.T) {
	p := parseManual(pathManualHead + `       acme init [options]
              Set up one environment

              acme init --force
                     Overwrites

              --token=T
                     The token to save

       acme logs [options]
              Print the log

              --follow
                     Keep printing
`)
	if got := subcommandNames(p.subcommands); !slices.Equal(got, []string{"init", "logs"}) {
		t.Fatalf("subcommands = %v, want [init logs]", got)
	}
	if !declaresSpelling(t, p.options, "init", "--token") || !declaresSpelling(t, p.options, "logs", "--follow") {
		t.Errorf("nested options lost their scope: %v", ids(p.options))
	}
}

// TestParseCommandsByFullPathDeeperEntryIsNotAScope: an entry spelling a
// deeper path is not listed, and options nested under it are not scoped
// to the program.
func TestParseCommandsByFullPathDeeperEntryIsNotAScope(t *testing.T) {
	p := parseManual(pathManualHead + `       acme chat
              Talk to the service

       acme chat send [options] <text|->
              Send a message

              --thread=ID
                     The thread to use
`)
	if got := subcommandNames(p.subcommands); !slices.Equal(got, []string{"chat"}) {
		t.Fatalf("subcommands = %v, want [chat]", got)
	}
	if declaresSpelling(t, p.options, "acme", "--thread") {
		t.Errorf("--thread was scoped to the program: %v", ids(p.options))
	}
}

// TestParseCommandsByFullPathNeedsADescription: an entry whose next line
// is an option, or whose description is on its own line and wraps, is
// never listed with the wrong text.
func TestParseCommandsByFullPathNeedsADescription(t *testing.T) {
	p := parseManual(pathManualHead + `       acme rm [options]
              --force
                     Skip the check

       acme init  Create a repository
                  and set it up
`)
	if got := subcommandNames(p.subcommands); len(got) != 0 {
		t.Fatalf("subcommands = %v, want none", got)
	}
}

func TestRootAliasesAfterNonFlagTag(t *testing.T) {
	p := parse(`OPTIONS
       -h, --help
              Print usage.

       help   Same as --help.

       -v, --version
              Print the version.`)
	if len(p.options) != 2 || !declaresSpelling(t, p.options, "", "--version") {
		t.Fatalf("root options = %v", ids(p.options))
	}
}

func TestSharedOptionsRequireMatchingValueSyntax(t *testing.T) {
	const page = `SYNOPSIS
    tool COMMAND
COMMANDS
  send
    tool send [-q] [--output=FILE] [--input FILE]

    -q  Quiet.
    --output=FILE  Write to a file.
    --input FILE  Read a file.
  copy
    tool copy [-q] [--output=FILE] [--input=FILE]

    -q works as for send. --output and --input work as for send.
  show
    tool show [--output FILE]

    --output works as for send.`
	root, ok := normalize("tool", domain.SourceManual, "tool(1)", []byte(page), Complete)
	if !ok {
		t.Fatal("manual not read")
	}
	child, ok := InlineManual(&root, "copy", "tool-copy")
	if !ok || len(child.Options) != 2 || !declaresSpelling(t, child.Options, "", "-q") ||
		!declaresSpelling(t, child.Options, "", "--output") {
		t.Fatalf("copy options = %v, want -q and --output", ids(child.Options))
	}
	show, ok := InlineManual(&root, "show", "tool-show")
	if !ok || len(show.Options) != 0 {
		t.Fatalf("show inherited incompatible syntax: %v", ids(show.Options))
	}
}

func TestInlineManualSharedOptions(t *testing.T) {
	const page = `SYNOPSIS
       pop command [option...]
COMMANDS
   send
       pop send [-c CHANNEL] [-t TITLE] [-u URL] [-q] [--no-push]

       Send a message.

       -c, --channel CHANNEL  The channel.
       -t, --title TITLE  The title.
       -u, --url URL  The link.
       -q, --quiet  Stay quiet.
       --no-push  Store only.
   ask
       pop ask [-c CHANNEL] [-t TITLE] [-u URL] [-i
       LABEL]
       [--json] [MESSAGE...]

       Send a question and wait
       for the answer.  -c, -t and -u work as for send, and the answer is printed.

       -i, --input LABEL  Label for input.
       --json  Print JSON.
   other
       pop other [-c] [-t TITLE] [-u URL] [-q]

       -c, -t and --no-push work as for send.

       -t, --topic TITLE  Topic instead of title.`
	root, ok := normalize("pop", domain.SourceManual, "pop(1)", []byte(page), Complete)
	if !ok {
		t.Fatal("manual not read")
	}
	ask, ok := InlineManual(&root, "ask", "pop-ask")
	if !ok || ask.Purpose != "Send a question and wait for the answer." ||
		ask.Synopsis != "pop ask [-c CHANNEL] [-t TITLE] [-u URL] [-i LABEL] [--json] [MESSAGE...]" {
		t.Fatalf("ask section = %+v", ask)
	}
	if len(ask.Options) != 5 {
		t.Fatalf("ask options = %v", ids(ask.Options))
	}
	for i, name := range []string{"--channel", "--title", "--url", "--input", "--json"} {
		opt := ask.Options[i]
		if _, ok := opt.FindSpelling(name); !ok || opt.ID.Scope != "" ||
			!strings.Contains(ask.Text[opt.Excerpt.Start:opt.Excerpt.End], name) {
			t.Errorf("expected %s with local excerpt, got %+v", name, opt)
		}
	}
	other, ok := InlineManual(&root, "other", "pop-other")
	if !ok || len(other.Options) != 1 || !declaresSpelling(t, other.Options, "", "--topic") {
		t.Fatalf("imported conflicting or undocumented options: %v", ids(other.Options))
	}
}
