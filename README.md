# hmm

remember the flag you need without leaving the command line.

you want to make a `.tar.gz` file but can't remember the flags.
type `tar `, press `Ctrl+X` then `o`, and search for `create`, `gzip`
and `file`. use Tab to select each flag and Enter to confirm.

![Ctrl+X o builds tar -c -z -f archive.tar.gz project/ on the command line](docs/demo/pick.gif)

hmm is a Zsh widget for macOS and Linux, backed by a single Go binary.
it binds two keys:

- `Ctrl+X` then `o` opens the picker for the command at the cursor.
- `Ctrl+X` then `x` explains the current line, read-only.

the same picker works on its own as `hmm grep`, and `hmm explain
'grep -in TODO README.md'` reads a command without running it.

![Ctrl+X x breaks down rsync -avz and explains --progress and --exclude=node_modules](docs/demo/explain.gif)

options come from the manual pages already on your machine, so any
documented command works. bundled YAML adds search terms and examples
for common commands, and you can add your own without rebuilding. hmm
needs no network connection, account or AI provider; only `hmm update`
goes online, when you run it.

## install

```console
curl -fsSL https://raw.githubusercontent.com/zion-off/hmm/main/install.sh | sh
```

the script installs the latest release for your system in
`~/.local/bin` and sets up your shell. In Zsh it adds `~/.local/bin` to
`PATH` and the widgets to `~/.zshrc`; in Bash it adds only the `PATH`
line. `HMM_VERSION=v0.1.0` installs a specific release, and
`HMM_INSTALL_DIR` changes where the binary goes.

to update, run `hmm update`. it replaces hmm with the latest release
for your system after checking its checksum, then asks you to open a
new shell. running the install script again works too.

to set up the widgets yourself, add `eval "$(hmm init zsh)"` to
`~/.zshrc`, or source `shell/hmm.zsh` from a checkout.

## configuration

everything is optional. with no files, hmm behaves as described in
`docs/features/`. settings live in `~/.config/hmm/config.toml`:

```toml
[cache]
enabled = true

[search]
fuzzy = true

[discovery]
help_probe = "auto"

[zsh]
pick_key = '^Xo'
explain_key = '^Xx'
```

the `[zsh]` keys are the widget bindings. an empty key leaves that
widget unbound. changes apply the next time the widgets are loaded.
`hmm widget --bindings` prints the current keys, and plain `bindkey`
after sourcing works too.

to add keywords, examples, presets or warnings for one command's flags,
put them in `~/.config/hmm/enhancements/<command>.yaml`, using the same
schema as `internal/catalog/data/`. they apply on the next run, without
rebuilding.
