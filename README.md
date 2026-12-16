# hmm

Remember the flag you need without leaving the command line.

You're halfway through `find . -type f` and can't remember how to filter
by modification time. Press `Ctrl+X` then `o`, type `modified`, and
choose `-mtime` and the example `-7`. You're back at the prompt with:

```console
$ find . -type f -mtime -7
```

You can keep editing. Only you press Enter to run it.

**Status:** Design only. The examples describe the intended behavior.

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
