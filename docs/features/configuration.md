# Configuration and user enhancements

All settings are optional. With no files, the CLI and both Zsh widgets
behave exactly as described in the other feature specs. Never create a
configuration file, require an initialization step, or read project-local
settings.

## Paths

| Purpose | Absolute XDG base set | Default |
| --- | --- | --- |
| Settings | `$XDG_CONFIG_HOME/hmm/config.toml` | `~/.config/hmm/config.toml` |
| User enhancements | `$XDG_CONFIG_HOME/hmm/enhancements/<command>.yaml` | `~/.config/hmm/enhancements/<command>.yaml` |
| Parsed manuals | `$XDG_CACHE_HOME/hmm` | `~/.cache/hmm` |

Resolve each base independently on both macOS and Linux. Treat empty or
relative XDG values as unset. If no home directory is available, skip
only the locations that need it. Never fall back to the working directory.

## `config.toml`

These are all supported settings and their defaults:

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

- `cache.enabled = false` skips all cache reads, writes and directory
  creation. Leave existing files untouched.
- `search.fuzzy = false` disables only the last [ranking tier](search.md).
  Exact, direct and synonym matches still work.
- `discovery.offer_help_probe = false` suppresses the standalone `--help`
  prompt. Show import instructions instead. `true` only permits asking;
  it never grants consent. Neither setting enables probes in widgets,
  Explain or import mode.
- `zsh.pick_key` and `zsh.explain_key` set the [widget keys](zsh.md#key-bindings)
  in `bindkey` notation. An empty string leaves that widget unbound.
  Accept only printable ASCII without whitespace, and reject two
  nonempty keys that bind the same sequence after defaults apply, such
  as `^Xo` and `\C-xo`. Changes apply when `hmm.zsh` is next sourced.

Decode once per invocation after argument validation. Help and usage
errors bypass configuration. Use strict typed decoding; omitted keys
inherit defaults and explicit `false` must survive decoding. Reject
unknown keys, duplicate declarations and wrong types. Don't coerce strings
such as `"false"` into booleans.

## User YAML

Load only the requested command's file, even if `config.toml` is absent.
Use the [CLI name rules](cli.md) before constructing a path, including
for names extracted from shell input. Require the file's `command` to
match its basename. Use the same [schema](curation.md) as bundled YAML.

For example, `enhancements/grep.yaml`:

```yaml
command: grep
enhancements:
  - flag: '-v'
    keywords: [omit, skip, without]
    example: 'grep -v "TRACE" app.log'
    common: false
```

1. Start with the discovered document. Apply bundled metadata, then
   user metadata. Match exact documented spellings and resolve aliases
   to the same option. Ignore absent flags. Reject multiple entries for
   the same resolved option within one file.
2. User fields replace the corresponding bundled fields, including whole
   lists. An omitted field inherits; an empty list clears the list.
   Preserve safety information: append distinct user warnings to bundled
   warnings and union conflict sets. User metadata cannot change syntax,
   relax validation or make a read-only entry selectable.
3. Treat examples as display text and validate presets like typed input.
   Never execute, interpolate or source configuration content. Apply
   enhancements after cache lookup, never store them in the manual cache.
   Changes take effect on the next invocation without rebuilding.

## Failure behavior and acceptance

Missing files are silent. Discard an unreadable or invalid file, or one
that is not a regular file, as a unit; check the type before opening so
a FIFO never blocks. Emit one concise warning on stderr with the path,
field or line when available, reason and fallback. Don't echo file
contents. Use default settings for invalid TOML and bundled metadata for
invalid YAML. Continue loading the other file. Preserve normal stdout and
exit status.

- With an isolated home and no settings, verify default behavior and no
  configuration directory creation. Test absolute and relative XDG bases.
- Exercise each boolean independently, including an existing warm cache
  and a missing manual. Verify no setting can authorize a target launch.
- Set each widget key, an empty key and two equal keys. Check the output
  of `hmm widget --bindings` and that invalid keys fall back to defaults.
- Override `grep -v` as above. Confirm `omit` finds it, `common` is false,
  and `-i` is unchanged. Remove the file and verify bundled behavior returns
  on the next cache hit. Repeat with a command that has no bundled entry.
- Test invalid TOML alongside valid YAML and vice versa. Check that a
  malformed file for another command never causes a warning.
