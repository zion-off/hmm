# v0.1 architecture

Use Go 1.26, a local module named `hmm` (no remote required), and one
`cmd/hmm` executable. Use Bubble Tea v2 for inline UI, `go.yaml.in/yaml/v3`
for bundled and user YAML, `github.com/pelletier/go-toml/v2` for settings,
and `mvdan.cc/sh/v3/syntax` for the supported POSIX
subset. Pin compatible stable releases in `go.mod` and commit `go.sum`
with the implementation. Use the standard library for ranking and caching.
The [plan](implementation.md) names the packages; create them as needed.

## Data flow

1. The entry point validates the invocation, owns cancellation and terminal
   cleanup, and routes to help, picker, or Explain. Only the entry point
   writes the final stdout result and translates outcomes into exit codes.
2. Resolve [configuration](features/configuration.md) once for interactive
   invocations. Pass each consumer only its typed settings, not a global
   config object. Keep XDG lookup and file decoding outside domain logic.
3. For a shell line, resolve syntax without execution. For a command name,
   bypass shell parsing. Acquire documentation once per invocation.
4. Normalize to one document, apply bundled then user enhancements, then share
   that snapshot across search, viewer, composition and Explain. Typing
   and moving the cursor never trigger new I/O or parsing of manuals.
5. The picker owns transient interaction state. The composer computes a
   proposed result without mutating the buffer. Preview and acceptance
   use the same rendering function. Explain has no edit path.

## Shared contracts

Keep shared value types in a small dependency-free `internal/domain`
package. Keep adapter-specific types in the adapter. Use these semantics,
not a universal data container:

- **Document:** command, source kind and label, sanitized text, optional
  purpose and synopsis, ordered options. Excerpts refer to sanitized text.
- **Option:** stable identity within a document (scope and first declared
  spelling), ordered spellings, description and excerpt. Each spelling
  carries its own arity and join style: none, separate, attached, or equals.
  Identity is stable only within the snapshot. Never persist a row index
  or assume the first spelling stays the same across manual versions.
  Conflicting declarations make that spelling read-only. Keep enhancements
  separate from source evidence.
- **Line:** original bytes, cursor, tokens with literal values and original
  spans. Use half-open UTF-8 byte offsets internally. Derive the cursor
  from the byte length of `LBUFFER`; use display widths only in rendering.
  Never round-trip the original line through a shell pretty-printer.
- **Selection:** ordered option identities, chosen spellings and confirmed
  literal values. A standalone result includes the command name. A widget
  result contains only inserted text. Read-only, cancelled and failed
  outcomes carry no insertion.

## Change boundaries

Keep one binary. Organize code so a change has one obvious owner. The
entry point wires adapters to the core; core packages never import the
entry point, UI, shell integration, or file formats. Keep decisions out
of wiring code. Use the following as review scenarios, not instructions
to implement future features.

| Change | Where it belongs | What must stay unchanged |
| --- | --- | --- |
| Add keywords, examples or presets for another command | One YAML file and fixtures | Go code |
| Support a new manual layout or input source | Acquisition, parser and source selection; return a normalized document | Search, composition and UI |
| Add command-specific grammar | One rule set and its selection in `internal/context` | Discovery, ranking and UI |
| Change ranking | `internal/search`, returning ordered option identities | Document contents, picker selection and output |
| Support another shell | Editor adapter, dialect parsing and quoting | Command grammar, discovery and ranking |
| Add a setting | Typed config boundary, wiring and consuming feature | Unrelated feature signatures and persisted manuals |
| Add a task recipe later | Recipe-specific fields and validation feeding structured tokens | Option discovery and shell quoting |

### Keep decisions in one place

- Parse shell syntax into spans and literal words first. Interpret the
  command grammar once in `internal/context`. Return roles, associations
  and insertion eligibility with reasons. Explain and composition consume
  those facts; neither switches on command names. Use the generic rule
  when no specialized rule applies.
- Keep command semantics separate from shell rendering. Composition
  produces literal arguments and placement. The Zsh renderer owns quoting
  and spacing. Use it for standalone prefixes too; there it quotes a
  command name that is a Zsh reserved word, such as `time`, so Zsh reads
  it as a command name rather than as syntax. Don't pass rendered
  strings back into the core for parsing.
- Rank references into the document, not copies of mutable options.
  Keep selections keyed by identity, independent of visible row order.
  The picker translates keystrokes into actions; domain code never
  receives key names or terminal messages.
- Decode file formats into boundary-specific records. Validate before
  constructing domain values. Keep the manual cache schema version
  separate from settings and enrichment formats. Bump the cache version
  for incompatible changes and rebuild rather than migrating derived data.

When a new feature genuinely needs a shared contract change, update the
contract, its consumers and their tests together. Don't add optional
fields to every type or pass untyped metadata through the pipeline to
avoid revisiting a contract.

## Shell subset

Accept one simple command with a literal name, ordinary words, escapes,
and balanced single or double quotes. Preserve quoted empty arguments.
Parse only; do not expand variables, aliases, globs or substitutions.
Reject editing for assignments, comments, multiple lines, operators,
expansions, unsupported Zsh syntax, incomplete quoting, and known wrappers
such as `sudo`, `env` and `command`. A POSIX parse alone is not proof
of safe Zsh placement. Use the shell adapter to decline aliases and
functions rather than resolving them as external programs.

Isolate the `grep` and `find` grammar rules in pure functions shared by
composition and Explain. Never use them to manufacture undocumented options.
For other commands use the conservative [generic rules](features/composition.md).
Do not build a plugin system.

## Terminal lifecycle

Open `/dev/tty` separately for UI input and output. Keep it separate from
piped documentation, ZLE input and captured stdout. Use one event loop
with explicit modes, not nested terminal sessions. Restore input mode,
cursor visibility and prompt on success, interruption and errors. Cancel
in-flight discovery on interruption. Never log a raw line or include it
in a diagnostic. Display user input as text, not terminal controls.
