# hmm

Remember the flag you need without leaving the command line.

You're halfway through `find . -type f` and can't remember how to filter
by modification time. Press `Ctrl+X` then `o`, type `modified`, and
choose `-mtime` and the example `-7`. You're back at the prompt with:

```console
$ find . -type f -mtime -7
```

You can keep editing. Only you press Enter to run it.

**Status:** v0.1 is implemented: the standalone CLI, local documentation
discovery with caching, the inline picker and documentation viewer,
search with curated enhancements, the Zsh pick and explain widgets, and
`hmm explain`. Not included yet: installation, packaging and releases.

## Build

Go 1.26 or newer, Zsh, `man` and a UTF-8 locale:

```console
$ go build -o ./hmm ./cmd/hmm
$ zsh -n shell/hmm.zsh   # syntax check for the widget script
```

The binary works standalone and needs no network, account or extra
catalog files: bundled enhancements are embedded, and documentation comes
from the local manual pages.

## The Zsh widgets

Source `shell/hmm.zsh` to opt in. It binds two widgets:

- `Ctrl+X` then `o` opens the picker for the command at the cursor.
- `Ctrl+X` then `x` explains the current line, read-only.

Both keys are configurable in `~/.config/hmm/config.toml`:

```toml
[zsh]
pick_key = '^Xo'
explain_key = '^Xx'
```

An empty key leaves that widget unbound. Changes apply the next time
`hmm.zsh` is sourced; `hmm widget --bindings` reports the current keys,
and plain `bindkey` after sourcing works too.

## Configuration

Everything is optional; with no files, hmm behaves exactly as documented
in `docs/features/`. Settings live at `~/.config/hmm/config.toml`:

```toml
[cache]
enabled = true

[search]
fuzzy = true

[discovery]
offer_help_probe = true
```

User enhancements — extra keywords, examples, presets and warnings for
one command's flags — go in `~/.config/hmm/enhancements/<command>.yaml`
using the same schema as `internal/catalog/data/`. They apply on the next
invocation, without rebuilding.

## Limitations

- The widgets edit simple commands only: no pipelines, substitutions,
  assignments, redirections or wrappers such as `sudo`.
- The widgets decline commands that are shell aliases or functions.
- Command grammar beyond the generic rules is implemented for `grep` and
  `find`; other commands offer leading options when the manual shows
  them.
- Options with optional arguments can be inspected but not inserted.
- Curated content covers the fifteen commands listed in
  `docs/features/curation.md`.

## Implementation handoff

Read [the engineering rules](AGENTS.md) and [the overview](docs/overview.md).
Use the [architecture](docs/architecture.md) for shared contracts.
Build all ten feature specs in [milestone order](docs/implementation.md).
The [acceptance checklist](docs/acceptance.md) defines completion.

The primary experience is an inline Zsh widget on macOS and Linux.
The same Go binary and Bubble Tea picker also work standalone as `hmm grep`.
To inspect a command without running it, use `hmm explain 'grep -in TODO README.md'`
or press `Ctrl+X` then `x` on an editable Zsh line. Both keys are configurable.
Local documentation supplies the options. Bundled YAML adds search terms
and examples. [Optional configuration](docs/features/configuration.md)
lets users tune behavior and override enhancements without rebuilding.
Neither discovery nor search requires a network
connection, an account, or an AI provider.
