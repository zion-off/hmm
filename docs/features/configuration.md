# Configuration and user enhancements

Every setting is optional. With no files, hmm behaves as the other
pages describe. It never creates a configuration file, needs no setup
step, and ignores project-local settings.

## Paths

| Purpose | With an absolute XDG base | Default |
| --- | --- | --- |
| Settings | `$XDG_CONFIG_HOME/hmm/config.toml` | `~/.config/hmm/config.toml` |
| User enhancements | `$XDG_CONFIG_HOME/hmm/enhancements/<command>.yaml` | `~/.config/hmm/enhancements/<command>.yaml` |
| Parsed manuals and approved help | `$XDG_CACHE_HOME/hmm` | `~/.cache/hmm` |

Each base is resolved on its own, on macOS and Linux alike. An empty or
relative XDG value counts as unset. Without a home directory, hmm skips
only the locations that need one; it never falls back to the working
directory.

## `config.toml`

These are all the settings, with their defaults:

```toml
[cache]
enabled = true

[search]
fuzzy = true

[discovery]
offer_help_probe = true

[zsh]
pick_key = '^Xo'
explain_key = '^Xx'
```

- `cache.enabled = false` skips every cache read, write and directory
  creation, so `--help` approvals aren't remembered either. Existing
  cache files are left alone.
- `search.fuzzy = false` turns off only the last [ranking tier](search.md).
  Exact, direct and synonym matches still work.
- `discovery.offer_help_probe = false` stops the standalone CLI and the
  widget's picker from offering or running `--help`; they show import
  instructions instead. Help you approved earlier is still read until
  the executable changes. `true` only allows hmm to ask, and never
  counts as consent. An approval is remembered until the executable's
  resolved path, size or modification time changes, then hmm asks
  again. No setting enables the probe in Explain or import mode.
- `zsh.pick_key` and `zsh.explain_key` set the [widget keys](zsh.md#key-bindings)
  in `bindkey` notation. An empty string leaves that widget unbound.
  Keys must be printable ASCII without whitespace. Two non-empty keys
  can't bind the same sequence once defaults apply, so `^Xo` and `\C-xo`
  conflict. Changes apply the next time `hmm.zsh` is sourced.

The file is decoded once per invocation, after the arguments are
validated, so help and usage errors never read it. Decoding is strict
and typed. An omitted key keeps its default, and an explicit `false`
stays `false`. Unknown keys, duplicate keys and wrong types are errors,
and a string such as `"false"` is not a boolean.

## User YAML

hmm loads only the file for the command at hand, whether or not
`config.toml` exists. The command name passes the [CLI name rules](cli.md)
before it becomes part of a path, including a name taken from a shell
line. The file's `command` must match its file name, and the schema is
the same as the [bundled YAML](curation.md).

For example, `enhancements/grep.yaml`:

```yaml
command: grep
enhancements:
  - flag: '-v'
    keywords: [omit, skip, without]
    example: 'grep -v "TRACE" app.log'
    common: false
```

Here, `omit` finds `-v`, `-v` is no longer listed as common, and
`-i` keeps its bundled metadata. Delete the file and the bundled
behavior returns on the next run, even with a warm cache. A command
with no bundled entry works the same way.

How the layers combine:

1. hmm starts from the documented options, applies bundled metadata,
   then user metadata. Entries match exact documented spellings, and
   aliases resolve to the same option. Entries for flags the manual
   doesn't list are ignored. Two entries for the same option in one
   file are an error.
2. A user field replaces the bundled field, lists included. An omitted
   field is inherited, and an empty list clears it. Safety information
   only grows: user warnings are added to bundled ones, and conflict
   sets are merged. User metadata can't change syntax, loosen
   validation or make a read-only entry selectable.
3. Examples are display text, and presets are validated like typed
   input. Nothing in a configuration file is executed, interpolated or
   sourced. Enhancements are applied after the cache lookup and never
   stored in the cache, so edits show up on the next run without a
   rebuild.

## Errors

A missing file is silent. An unreadable or invalid file, or one that
isn't a regular file, is discarded as a whole, with one short warning
on stderr giving the path, the field or line when known, the reason,
and the fallback. File contents are never echoed. The file type is
checked before opening, so a FIFO can't make hmm hang. Invalid TOML falls back to default settings, invalid YAML to
bundled metadata, and the other file still loads. stdout and the exit
status are unaffected. A broken file for one command never causes a
warning when you look up another.
