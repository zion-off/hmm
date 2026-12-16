# hmm

Remember the flag you need without leaving the command line.

You're halfway through `find . -type f` and can't remember how to filter
by modification time. Press `Ctrl+X` then `o`, type `modified`, and
choose `-mtime` and the example `-7`. You're back at the prompt with:

```console
$ find . -type f -mtime -7
```

You can keep editing. Nothing runs until you press Enter.

hmm is a Zsh widget for macOS and Linux, backed by a single Go binary.
The same picker works on its own as `hmm grep`. To read a command
without running it, use `hmm explain 'grep -in TODO README.md'`, or
press `Ctrl+X` then `x` on the Zsh line you're editing. Both keys can
be changed.

Options come from the manual pages already on your machine, so any
documented command works. Bundled YAML adds search terms and examples
for common commands, and you can add your own without rebuilding. hmm
needs no network connection, account or AI provider.

## Install

```console
$ curl -fsSL https://raw.githubusercontent.com/zion-off/hmm/main/install.sh | sh
```

The script installs the latest release for your system in
`~/.local/bin` and sets up your shell. In Zsh it adds `~/.local/bin` to
`PATH` and the widgets to `~/.zshrc`; in Bash it adds only the `PATH`
line. Run it again to update. `HMM_VERSION=v0.1.0` installs a specific
release, and `HMM_INSTALL_DIR` changes where the binary goes.

## Build

You need Go 1.26 or newer, Zsh, `man` and a UTF-8 locale.

```console
$ go build -o ./hmm ./cmd/hmm
```

The binary works on its own. Bundled enhancements are embedded, and
documentation comes from the local manual pages, so it needs no network
or extra files. To run the checks:

```console
$ gofmt -l cmd internal
$ go vet ./...
$ go test ./...
$ zsh -n shell/hmm.zsh
```

## Zsh widgets

The install script sets these up. Otherwise, add
`eval "$(hmm init zsh)"` to `~/.zshrc`, or source `shell/hmm.zsh` from
a checkout. Either way it binds two widgets:

- `Ctrl+X` then `o` opens the picker for the command at the cursor.
- `Ctrl+X` then `x` explains the current line, read-only.

Both keys can be changed in `~/.config/hmm/config.toml`:

```toml
[zsh]
pick_key = '^Xo'
explain_key = '^Xx'
```

An empty key leaves that widget unbound. Changes apply the next time
the widgets are loaded. `hmm widget --bindings` prints the current keys,
and plain `bindkey` after sourcing works too.

## Configuration

Everything is optional. With no files, hmm behaves as described in
`docs/features/`. Settings live in `~/.config/hmm/config.toml`:

```toml
[cache]
enabled = true

[search]
fuzzy = true

[discovery]
offer_help_probe = true
```

To add keywords, examples, presets or warnings for one command's flags,
put them in `~/.config/hmm/enhancements/<command>.yaml`, using the same
schema as `internal/catalog/data/`. They apply on the next run, without
rebuilding.

## Limitations

- The widgets edit simple commands only: no pipelines, substitutions,
  assignments, redirections or wrappers such as `sudo`.
- The widgets decline commands that are shell aliases or functions.
- Only `grep` and `find` have command-specific grammar. Other commands
  offer leading options when the manual shows them.
- Options with optional arguments can be inspected but not inserted.
- Bundled enhancements cover the 15 commands listed in
  `docs/features/curation.md`.

## Documentation

- [Overview](docs/overview.md): goals, scope and the feature list
- [Architecture](docs/architecture.md): packages, data flow and shared types
- [Features](docs/features/): how each part behaves
