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

## Documentation

- [Overview](docs/overview.md): goals, scope and the feature list
- [Architecture](docs/architecture.md): packages, data flow and shared types
- [Features](docs/features/): how each part behaves
