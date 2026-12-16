# Local documentation discovery

An installed command with no curated entry must be useful on first use.
Discovery supplies evidence for search, not blanket permission to insert.

## Source selection

1. With `--from-stdin`, use only the supplied text. Never silently replace
   empty input with another source.
2. Otherwise resolve the command and look up its local manual without
   executing the target. Prefer usable local text even if parsing is partial.
3. If the manual is absent or empty, offer manual import and, in standalone
   mode only when enabled, an explicit one-time `--help` probe. Show the resolved path
   and argument, default to no, and skip the probe if resolution fails.
   Never remember approval. The widget can direct users to the CLI.
4. If no source is available, name the command and show the import syntax.
   Never substitute YAML for missing documentation.

Run an approved probe with direct arguments, a timeout and bounded output.
Consider help written to stderr as well as stdout. Report timeout or
truncation; don't treat incomplete output as verified syntax.

## Acquisition defaults

- Use the system `man` utility in noninteractive local mode, with paging
  disabled and a stable formatting width. Prefer section 1, then 8. Use
  the resolved manual path for cache identity. Honor `MANPATH`. A manual
  is useful even if the target executable isn't on PATH.
- Only a literal `y` or `Y` at the standalone consent prompt runs the
  resolved target, with stdin closed. Enter declines. Never probe in
  Explain, widget or import mode.
- Bound each external lookup to 2 seconds and each source to 2 MiB.
  On timeout, truncation or nonzero exit with readable output, label
  the failure and show the available text in viewer-only mode. With no
  usable text, follow source selection above. Never cache partial results.

## Minimum parser coverage

Recognize option declarations at the start of a logical line, not flags
mentioned in prose. Support GNU and BSD layouts, indented descriptions,
single-dash long predicates, and these forms:

```text
  -i, --ignore-case    Ignore case
  -e PATTERN           Use PATTERN
  --output=FILE        Write to FILE
  -I<DIR>              Add a directory
  --color[=WHEN]       Control color
  -mtime n             Test modification time
```

An explicit optional argument is not a required one. Don't guess the
meaning of ambiguous trailing prose. Preserve conflicting entries for
inspection. Avoid merging unrelated subcommand sections into root options.

## Parsing and caching

Strip formatting and terminal controls before display. Preserve readable
source text and excerpt locations. Group documented aliases, join wrapped
descriptions, and record scope, spelling, argument requirements and
source. Unknown argument requirements stay unknown, never "takes no value".
Keep uncertain entries read-only. If no options parse, open the
[viewer](viewer.md) directly.

Cache parsed manuals on the local filesystem. Invalidate when executable
identity, manual fingerprint, locale, or parser version changes. Ignore
corrupt entries and continue without caching if storage is unavailable.
Don't cache supplied text or live probe output in v0.1.
Follow [configuration](configuration.md) for cache paths and opt-outs.
Use versioned JSON, private directories and atomic replacement. Include
resolved paths, size and modification time in file identities. Bypass
the cache when identity can't be established. Cache only normalized
source data before applying YAML; a cache hit must not re-render the manual.

**Acceptance:** give a dummy `reporter` executable a local manual containing
`--compact    Omit blank lines`. With no YAML, searching `blank` finds
`--compact` and its source. Verify the executable never ran. Change the
manual and verify the next invocation sees the edit. Repeat with no manual
and decline the probe; the executable must still not run.
