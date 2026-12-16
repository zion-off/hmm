# hmm: developer overview

Help someone finish the command they're already writing. If they remember
`grep` but not how to exclude matches, they can press `Ctrl+X` then `o`,
type `without`, see what `-v` means, and insert it. They decide when to
run it.

**Status: design only.** Target Go and Bubble Tea on macOS and Linux,
with an opt-in Zsh widget and a standalone CLI.

## How to use these docs

Read the [architecture](architecture.md) for shared contracts and the
[implementation plan](implementation.md) for build order. All ten specs
below are in scope. Milestones are checkpoints, not separate assignments.
Finish with the [acceptance checklist](acceptance.md).

## Support boundaries

| Capability | v0.1 guarantee |
| --- | --- |
| Browse and search | Any command with usable local or supplied documentation |
| Standalone prefix | Unambiguous leading options; `find` predicates require a user-supplied path |
| Edit in Zsh | Simple commands with verified placement, including `grep` and `find` |
| Explain | Generic option/value labels, plus `grep` and `find` operand roles |
| Curated content | All 15 commands in the curation table; no interactive recipes |

No configuration file is required. Users can override settings and add
command enhancements without modifying the binary.

## v0.1 feature index

| Spec | Decisions it owns |
| --- | --- |
| [CLI](features/cli.md) | Invocations, terminal I/O, output and exit codes |
| [Configuration](features/configuration.md) | XDG paths, TOML defaults, user YAML, precedence and diagnostics |
| [Discovery](features/discovery.md) | Local sources, consent, parsing, cache invalidation |
| [Documentation viewer](features/viewer.md) | Source excerpts, raw-text fallback, navigation |
| [Search](features/search.md) | Ranking, synonyms, case sensitivity, empty results |
| [Inline picker](features/picker.md) | Keys, selection state, previews, terminal layout |
| [Command composition](features/composition.md) | Values, quoting, conflicts and placement |
| [Zsh widget](features/zsh.md) | Cursor context, insertion and cancellation |
| [Explain](features/explain.md) | `hmm explain` and read-only inspection of the current Zsh line |
| [Curation](features/curation.md) | Optional YAML, compatibility and priority commands |

## Rules across features

- A command needs no YAML entry to be searchable. Local documentation
  determines available syntax. When unsure, show the source rather than
  inserting a guess.
- Never run a suggestion. Running a target for `--help` requires separate,
  explicit approval. Treat all documentation as untrusted display text.
- Work offline without an account, daemon, telemetry, or AI provider.
  Cache documentation, not shell buffers, queries, or accepted commands.
- Show flags alongside their meanings. Don't hide answers or require a
  quiz. In user testing, ask people to try a similar task unaided later;
  don't monitor their shells to measure learning.

## After v0.1

These notes preserve design decisions, not release requirements. Don't add
commands, bindings, or data collection for them during v0.1.

- [Recipes and finding a command by task](later/recipes.md)
- [Last-error help](later/last-error.md)
- [Personal reference and recall mode](later/recall.md)
- [Additional shells and complex command lines](later/shells.md)
- [Completion data, semantic search and AI enrichment](later/sources.md)
