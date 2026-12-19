# Bundled enhancements

hmm embeds YAML that adds search terms, common choices, examples and
value hints. The manual, or documentation passed on stdin, still owns
the list of options. Entries match by command, subcommand scope and
exact documented spelling. YAML can't add a flag the manual lacks,
change argument syntax, or guess the utility's variant from the
operating system, and examples that only work on one variant are left
out unless the variant is known.

```yaml
command: grep
enhancements:
  - flag: '-v'
    common: true
    keywords: [without, invert, 'not matching']
    example: 'grep -v "DEBUG" app.log'
```

That example shows up only when the manual documents `-v`. Remove `-v`
from the manual and both the flag and its example disappear. With no
YAML at all, discovery and basic search still work.

## Schema

Bundled files live in `internal/catalog/data/`, one per command, and
[user overrides](configuration.md) use the same schema. `command`,
`enhancements` and each entry's `flag` are required. Optional entry
fields:

| Field | Type |
| --- | --- |
| `common` | Boolean |
| `keywords` | List of strings |
| `example` | Text |
| `warning` | Text |
| `conflicts` | List of spellings |
| `presets` | List of `value` and `label` pairs |

An option with `presets` offers them instead of the choices the manual
lists for its value.

Some tasks have no flag to hang an example on, such as a `chmod` mode.
For those, an optional top-level `examples` list holds display strings
shown under the usage line when a manual is present.

Unknown keys and duplicate command and flag pairs are rejected. Entries
that match nothing in the manual are skipped. Conflicts apply in both
directions. Known destructive options, such as `find -delete`, carry a
warning, but a missing warning never means an option is safe.

## Covered commands

Each task below has keywords and, where a documented option exists, an
example. Other commands work too; they just don't have bundled extras.

| Command | Tasks |
| --- | --- |
| `grep` | Ignore case, recurse, exclude matches, show line numbers |
| `find` | Filter by name, file type, size, modification time |
| `awk` | Choose a field separator, print a field |
| `sed` | Substitute text, print a line range |
| `curl` | Follow redirects, show headers, write to a file |
| `sort` | Sort numerically, reverse, choose a key |
| `uniq` | Count adjacent repeats, show repeated lines |
| `cut` | Choose a delimiter and fields |
| `xargs` | Read null-delimited input, limit arguments per invocation |
| `tar` | List, create, extract archives |
| `chmod` | Add or remove an execute bit for the owner |
| `du` | Summarize directory usage, show readable sizes |
| `df` | Show readable sizes, inspect a filesystem by path |
| `head` | Show the first N lines or bytes |
| `tail` | Show the last N lines, follow a file |
