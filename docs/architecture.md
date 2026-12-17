# Architecture

hmm is one Go module, `hmm`, that builds one binary from `cmd/hmm`. It
uses Bubble Tea v2 for the inline interface, `go.yaml.in/yaml/v3` for
YAML, `github.com/pelletier/go-toml/v2` for settings and
`mvdan.cc/sh/v3/syntax` to parse shell lines. Ranking and caching use
only the standard library. Bundled enhancements are embedded in the
binary, and there is no daemon. The only network access is `hmm
update`, which `internal/release` serves when the user runs it.

## Packages

| Package | Responsibility |
| --- | --- |
| `cmd/hmm` | Argument parsing, terminal I/O, exit status, wiring |
| `internal/domain` | Shared value types, with no dependencies |
| `internal/config` | XDG paths and `config.toml`, decoded into typed settings |
| `internal/discovery` | Reading manuals, parsing options, the parsed-manual and approved-help caches |
| `internal/catalog` | Bundled and user YAML, merged onto discovered options |
| `internal/search` | Ranking options for a query |
| `internal/context` | The command, scope and insertion point at the cursor |
| `internal/compose` | Turning selections into tokens and an insertion |
| `internal/picker` | The Bubble Tea model for filtering, selection and value entry |
| `internal/viewer` | The read-only documentation viewer |
| `internal/explain` | Mapping a parsed line to documented meanings |
| `internal/zsh` | Rendering literal arguments as quoted Zsh text |
| `internal/ptyhelp` | A pseudoterminal harness for interactive tests |
| `internal/release` | Finding, verifying and installing a published build for `hmm update`; the only network access |
| `internal/lineview` | Finding the shell line on screen and drawing on it: the picker's live preview and Explain's marks |
| `shell/hmm.zsh` | The ZLE widgets, a thin adapter over the binary |

Core packages never import `cmd/hmm`, the UI, the shell integration or
file-format decoders. Bubble Tea messages, ZLE details, file access and
subprocesses stay at the edges.

## Data flow

1. `cmd/hmm` validates the invocation, owns cancellation and terminal
   cleanup, and routes to help, the picker or Explain. It alone writes
   the final result to stdout and chooses the exit code.
2. Interactive invocations resolve [configuration](features/configuration.md)
   once. Each consumer gets only its own typed settings, not a shared
   config object.
3. A shell line is parsed, never executed. A bare command name skips
   shell parsing. Documentation is acquired once per invocation.
4. Documentation is normalized into one document, bundled then user
   enhancements are applied, and that snapshot is shared by search, the
   viewer, composition and Explain. Typing and moving the cursor never
   cause new I/O or reparse a manual.
5. The picker owns interaction state. The composer computes a proposed
   result without touching the buffer, and preview and acceptance use
   the same rendering function. Explain has no edit path.

## Shared types

`internal/domain` holds a few value types:

- **Document:** the command, source kind and label, sanitized text, an
  optional purpose and synopsis, and the options in order. Excerpts
  point into the sanitized text.
- **Option:** an identity that is stable within one document (its scope
  and first declared spelling), its spellings in order, a description
  and an excerpt. Each spelling has its own arity and join style: none,
  separate, attached or equals. Identities aren't stable across manual
  versions, so nothing persists them. A spelling declared in conflicting
  ways is read-only. Enhancements are kept apart from what the manual
  says.
- **Line:** the original bytes, the cursor, and tokens with their
  literal values and original spans. Offsets are half-open UTF-8 byte
  offsets; the cursor is the byte length of `LBUFFER`. Display widths
  only matter when rendering. The original line is never round-tripped
  through a shell pretty-printer.
- **Selection:** option identities in order, the chosen spellings and
  confirmed values. A standalone result includes the command name. A
  widget result is only the text to insert. Read-only, cancelled and
  failed outcomes insert nothing.

## Where decisions live

Shell syntax is parsed into spans and literal words first. Command
grammar is interpreted once, in `internal/context`, which returns token
roles, which option a value belongs to, and whether insertion is
allowed and why. Explain and composition both consume those facts, and
neither checks command names itself. The `grep` and `find` rules are
pure functions; every other command uses the generic rules.

Command meaning is separate from shell rendering. Composition produces
literal arguments and a placement, and the Zsh renderer owns quoting
and spacing, for standalone prefixes too. In a standalone prefix, a
command name that is a Zsh reserved word, such as `time`, is quoted so
Zsh reads it as a command rather than as syntax. Rendered strings are
never parsed again.

Search ranks references into the document, not copies of options.
Selections are keyed by identity, not by row. The picker turns key
presses into actions, so domain code never sees key names or terminal
messages.

File formats decode into boundary-specific records that are validated
before any domain value is built. The parsed-manual cache and the
approved-help cache each have their own schema version, separate from
settings and YAML. An incompatible cache change bumps the version, and
old entries are rebuilt rather than migrated.

## Where changes go

| Change | Where it goes | What stays the same |
| --- | --- | --- |
| Keywords, examples or presets for another command | One YAML file and fixtures | Go code |
| A new manual layout or input source | Acquisition, parsing and source selection | Search, composition and UI |
| Grammar for a specific command | One rule set, selected in `internal/context` | Discovery, ranking and UI |
| Different ranking | `internal/search` | Documents, selection and output |
| Another shell | An editor adapter, dialect parsing and quoting | Grammar, discovery and ranking |
| A new setting | Config, wiring and the feature that uses it | Unrelated features and the cache |

## Shell subset

hmm accepts one command line of simple commands joined by pipes: a
literal command name, ordinary words, escapes, and balanced single or
double quotes. Quoted empty arguments are kept. It parses only, so
variables, aliases, globs and substitutions are never expanded.

Editing is refused for assignments, comments, multiple lines, command
lists and other operators, redirections, expansions, unsupported Zsh
syntax, unfinished quotes and wrappers such as `env` and `command`. A
pipeline is accepted: the cursor picks the stage, the edit lands in
that stage, and every other stage keeps its exact bytes. `sudo` is
resolved to the command it wraps: the cursor targets that command,
sudo's own options stay with sudo, and sudo never runs. A
subcommand chain resolves level by level: a word is a subcommand when
its own documentation confirms it, its manual or the help a probe
brought, so root options stay with the root and the subcommand's
options come from the subcommand's documentation. A line that parses as POSIX
can still be unsafe to edit in Zsh. The shell adapter declines aliases
and functions instead of treating them as programs.

## Terminal

The UI opens `/dev/tty` separately for input and output, apart from
piped documentation, ZLE input and captured stdout. There is one event
loop with explicit modes, never nested terminal sessions. Input mode,
cursor visibility and the prompt are restored on success, interruption
and error, and an interruption cancels discovery in progress. A raw
shell line is never logged or included in an error. User input is
shown as text, never as terminal control sequences.

## Performance targets

| Step | Target |
| --- | --- |
| Invocation to first usable frame, cache hit | Under 50 ms |
| Invocation to first usable frame, cold discovery | Under 500 ms where possible |
| Key press to updated results | Under 16 ms |
| Acceptance to editable prompt | Under 50 ms |
