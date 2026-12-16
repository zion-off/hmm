# Optional command enhancements

Embed YAML to add search terms, common choices, examples and value hints.
The local manual or supplied documentation owns the actual option list.
Match by command, subcommand scope and exact documented spelling. Do not
add missing flags, override argument syntax, or infer a utility variant
from the operating system. Omit examples requiring an unverified variant.

```yaml
command: grep
enhancements:
  - flag: '-v'
    common: true
    keywords: [without, invert, 'not matching']
    example: 'grep -v "DEBUG" app.log'
```

**Acceptance:** the example appears when the manual documents `-v`.
Remove `-v` from the fixture and verify neither the flag nor its example
appears. Removing all YAML must leave discovery and basic search usable.

Store bundled files under `internal/catalog/data/`, one per command.
Use the same schema for [user overrides](configuration.md). Require
`command`, `enhancements` and each entry's `flag`. Optional fields:
`common` (boolean), `keywords` (strings), `example` and `warning` (text),
`conflicts` (spellings), and `presets` (pairs of `value` and `label`
strings). Reject unknown keys and duplicate command/flag pairs in tests.
Skip unmatched entries at runtime. Conflicts apply in both directions.
Warn for known destructive options, including documented `find -delete`;
never infer safety from a missing warning.

## Required v0.1 coverage

Start with `grep` and `find`. Cover each task below with keywords and a
display example on a documented option where available. For operand-only
tasks such as `chmod` modes, use an optional top-level `examples` list of
display strings, shown under usage when a manual is present. Never invent
a flag to attach an example. Test each row against compatible fixtures.
These commands are not an allowlist. Interactive [recipes](../later/recipes.md)
remain deferred.

| Command | First tasks to support |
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
