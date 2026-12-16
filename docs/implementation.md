# Implementation plan

Start with the [overview](overview.md) and [architecture](architecture.md).
Implement all six milestones in order, keeping each runnable. Set up the
[test matrix](acceptance.md) with the first runnable slice.

## Architecture

- `cmd/hmm`: Go entry point, argument parsing, terminal I/O, exit status.
- `internal/config`: resolve XDG paths and decode optional TOML into
  validated settings with defaults. Return diagnostics to the entry point.
- `internal/discovery`: read local sources, normalize documented options,
  retain source references, and cache parsed results.
- `internal/catalog`: validate bundled and user YAML with one decoder and
  merge them into discovered options in that order.
  Examples are display text. Do not implement recipe types or rendering.
- `internal/search`: rank results independently of discovery and UI so a
  local semantic ranker can be evaluated later.
- `internal/context`: resolve command, subcommand scope, and insertion
  boundary at the cursor. Prefer an existing parser for compatible shell
  syntax. Never split on whitespace or assume Bash parses all Zsh syntax.
  Return read-only context when unsure.
- `internal/compose`: turn selections into tokens and compute an insertion
  for a supported buffer and cursor. Keep this independent of the UI.
- `internal/picker`: Bubble Tea model for filtering, selection, value
  entry, and annotated previews.
- `internal/explain`: map parsed spans to documented meanings for the
  shared read-only explanation view.
- `shell/hmm.zsh`: opt-in ZLE widgets. Bind shortcuts only when sourced,
  using the keys from `hmm widget --bindings`. Document both bindings
  and how to change them.

Keep dependencies minimal. Use Go modules. Build one binary with the
enhancements embedded; the shell integration is a thin adapter. Keep ZLE
details out of the core. No daemon, network calls, or telemetry by default.

## 1. Discover an uncurated command

Specs: [CLI](features/cli.md), [configuration](features/configuration.md),
[discovery](features/discovery.md),
[viewer](features/viewer.md), [picker](features/picker.md).

Build the standalone picker against a fixture for a fictional `reporter`
command with no YAML entry. Use the same discovery path for `grep`.
Start with read-only exploration, literal filtering and source navigation.
Implement TOML settings, XDG resolution, cache and probe controls, and
the terminal I/O contract now; defer accepting options to
milestone 2 and collecting values to milestone 4.

**Done when:** `hmm reporter` finds `--compact` by `blank` with all
enhancements disabled. Test with an isolated manual and a dummy executable
that records invocation; assert it never runs. Cover a changed manual,
missing documentation, and searchable fallback for unparseable text.

## 2. Enrich the standalone picker

Specs: [search](features/search.md), [curation](features/curation.md),
[configuration](features/configuration.md),
[picker](features/picker.md), [CLI](features/cli.md).

Implement `hmm grep` with `-i`, `-n`, `-r`, and `-v` where documented.
Add user overrides, configurable fuzzy ranking and selection for flags
without values. Validate unique
enhancement keys and required fields in tests.

**Done when:** searching `without` finds `-v`, selecting `-i` and `-n`
emits `grep -i -n`, and cancellation produces no stdout or terminal debris.

## 3. Edit an existing Zsh line

Specs: [Zsh widget](features/zsh.md), [composition](features/composition.md).

Add an internal `hmm widget` interface, and `hmm widget --bindings` for
the configured [keys](features/zsh.md#key-bindings). Pass the left and
right parts of the buffer as two NUL-terminated fields on stdin, not
command-line arguments. ZLE provides `LBUFFER` and `RBUFFER`; splitting in Zsh avoids
confusing character offsets with Go byte offsets. Use `/dev/tty` for
interactive input and rendering while stdin and stdout are redirected.

Return only the text to insert, including any necessary spacing, on
stdout. The widget captures it, checks success, appends it to `LBUFFER`,
and redraws the prompt. Leave `RBUFFER` untouched. Never use `eval`,
`accept-line`, or a shell to interpret the result. Don't persist buffers.

Start with `grep` before its first operand. Recognize existing supported
flags and omit duplicates. Reject ambiguous boundaries, pipelines,
redirections, substitutions, and multi-command input. Reject multiline
values and shell-quote custom arguments as literal single tokens.

**Done when:** reproduce both `grep` widget examples in an interactive
`zsh -f` session. Check Escape and Ctrl+C, an unsupported pipeline, and
quoted text to the right of the cursor. Nothing should run on acceptance.

## 4. Add values and command-specific syntax

Specs: [composition](features/composition.md), [picker](features/picker.md),
[Zsh widget](features/zsh.md).

Implement `find` next. Extend the schema for value prompts, labeled
presets, validation, and placement rules. A predicate after a search path
is different from a `grep` flag before a pattern. Keep tokens structured
until the final rendering step. Model conflicts explicitly when needed.

**Done when:** the `find` example works in both the preview and widget.
Tests cover signed time values, a filename pattern containing `*`, spaces
and single quotes in values, and cancellation during value entry.

## 5. Explain a command in the CLI and Zsh

Specs: [Explain](features/explain.md), [CLI](features/cli.md),
[Zsh widget](features/zsh.md), [viewer](features/viewer.md).

Route `hmm explain '<line>'` and internal `hmm widget --explain` through
one parser and read-only view. Reuse the two-field widget input protocol
from milestone 3, but never apply output to the buffer. Retain source spans
when mapping grouped flags and values to rows.

**Done when:** both entry points pass the Explain acceptance cases,
including grouped flags, quoted values and unchanged editor state.

## 6. Expand coverage and verify behavior

Complete the [curation table](features/curation.md) and run the
[acceptance checklist](acceptance.md).
Defer tasks requiring recipes. Only suggest syntax verified
for the target utility. Prefer portable forms; label variant-specific
entries and omit them when the variant is unknown. Don't assume macOS
always uses BSD tools or Linux always uses GNU tools.

Document the local build, widget bindings, supported syntax,
and limitations. Keep the README status accurate as features land.

**Integration checks:** run `go test ./...`, `go vet ./...`, `go build ./cmd/hmm`,
and `zsh -n shell/hmm.zsh`. Check formatting with `gofmt`. Exercise the
widgets in real terminals on macOS and Linux, including a narrow window,
non-ASCII text, and cancellation. Verify the locally built binary works
outside the checkout with no network or external catalog files.

**Performance targets:** measure invocation to first usable frame on a
cache hit (<50 ms) and cold discovery (<500 ms where feasible), keystroke
to updated results (<16 ms), and acceptance to editable prompt (<50 ms).
Record the test machine, command, and cache state with benchmark results.
