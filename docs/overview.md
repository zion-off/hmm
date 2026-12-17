# Overview

hmm helps you finish the command you're already writing. Say you
remember `grep` but not how to drop matching lines. Press `Ctrl+X`
then `o`, type `without`, read what `-v` does, and insert it. You decide when the
command runs.

It's written in Go with Bubble Tea, runs on macOS and Linux, and has
two front ends: an opt-in Zsh widget and a standalone CLI.

## Principles

- **Any documented command works.** The local manual decides which
  options exist. A command doesn't need a YAML entry to be searchable.
  When hmm can't tell how an option is used, it shows the manual rather
  than guessing.
- **Your line never runs.** hmm never runs a suggestion or the line
  you're editing. For a command with no manual, the picker runs the
  command's `--help` to learn its options, unless you set it to ask
  first or never, and remembers that help until the executable
  changes. Manual text is treated as untrusted and displayed, never
  interpreted.
- **Offline and private.** No account, daemon, telemetry or AI
  provider. Only `hmm update` uses the network, and only when you run
  it. hmm caches parsed manuals and the help it read, but never shell
  lines, search queries or the commands you accept.
- **Answers stay visible.** A flag is always shown next to what it
  means. There's no quiz and no hidden answer.

## Scope

| Capability | Supported |
| --- | --- |
| Browse and search | Any command with local or supplied documentation, and its listed subcommands |
| Standalone prefix | Unambiguous leading options; `find` predicates after a path you give |
| Edit in Zsh | Simple commands, pipeline stages, commands behind `sudo` and documented subcommand chains where placement is certain, including `grep` and `find` |
| Explain | Generic option and value labels, pipeline rows, plus `grep` and `find` operand roles |
| Curated content | The 15 commands in the [curation table](features/curation.md) |

Configuration is optional. You can change settings and add enhancements
for any command without rebuilding.

## Features

| Page | Covers |
| --- | --- |
| [CLI](features/cli.md) | Invocations, terminal I/O, output and exit codes |
| [Configuration](features/configuration.md) | XDG paths, TOML settings, user YAML, precedence and errors |
| [Discovery](features/discovery.md) | Finding and parsing manuals, the `--help` probe, caching |
| [Documentation viewer](features/viewer.md) | Reading the source text from the picker or Explain |
| [Search](features/search.md) | Ranking, synonyms, case and empty results |
| [Inline picker](features/picker.md) | Keys, selection, previews and layout |
| [Command composition](features/composition.md) | Values, quoting, conflicts and placement |
| [Zsh widget](features/zsh.md) | Cursor context, insertion and cancellation |
| [Explain](features/explain.md) | `hmm explain` and read-only inspection of the Zsh line |
| [Curation](features/curation.md) | Bundled YAML and the commands it covers |

