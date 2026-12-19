# Local documentation discovery

An installed command with no curated entry is useful the first time you
look it up. What discovery finds is evidence for search; it isn't
permission to insert anything.

## Choosing a source

1. With `--from-stdin`, hmm uses only the supplied text. Empty input is
   never silently replaced with another source.
2. Otherwise it resolves the command and looks up its local manual,
   without running the command. Usable text wins even if it only partly
   parses.
3. If the manual is missing or empty, hmm uses help it read from the
   command's `--help` earlier, as long as the executable hasn't changed.
   Otherwise, if the [setting](configuration.md) allows it and the
   command resolves on `PATH`, the standalone CLI and the widget's
   picker run the command's `--help`: as the picker opens by default
   when every word it passes is a command the parent's help lists,
   otherwise, or with `help_probe = "ask"`, only after you approve it at a prompt
   that shows the exact command, the resolved path then `--help`, and
   defaults to no. When the cache is off, nothing is remembered, and
   the prompt asks to run it once. Without a probe, the standalone CLI
   shows how to import a manual; the widget doesn't, since supplied
   text lasts only one standalone run.
4. With no source at all, hmm names the command and shows how to import
   documentation. YAML never stands in for a missing manual.

A probe runs the resolved path directly, with stdin closed, a
timeout and a cap on output. Help printed to stderr counts as well as
stdout. A timeout or truncation is reported, and incomplete output
never counts as verified syntax.

## Acquisition

- Manuals come from the system `man` utility in non-interactive local
  mode, with paging off and a fixed width. Section 1 is preferred, then
  8. The resolved manual path is part of the cache identity, and
  `MANPATH` is honored. A manual is useful even when the command isn't
  on `PATH`.
- With `help_probe = "ask"`, only a literal `y` or `Y` at the prompt
  runs the probe, and Enter declines. Explain and import mode never
  probe, whatever the setting, though Explain uses help hmm already
  read.
- Each external lookup has a 2-second limit and each source a 2 MiB
  limit. If a lookup times out, is truncated, or exits nonzero with
  readable output, hmm labels the problem and shows the text it got in
  the viewer only. With no usable text, it falls back to the source
  rules above. Partial results are never cached.

## Parsing

Option declarations are recognized at the start of a logical line, not
flags mentioned in prose. hmm handles GNU and BSD layouts, indented
descriptions, single-dash long predicates, and these forms:

```text
  -i, --ignore-case    Ignore case
  -e PATTERN           Use PATTERN
  --output=FILE        Write to FILE
  -I<DIR>              Add a directory
  --color[=WHEN]       Control color
  -mtime n             Test modification time
  --empty={drop,keep,ask}  How to handle empty commits
```

A required argument written once after the last spelling of a group, as
in `-o, --output <file>`, applies to every spelling in the group, and
short spellings take it as a separate word (`-o file`). An optional one
leaves the other spellings unknown, unless the manual states GNU's rule
that arguments to long options apply to short options too. An
explicitly optional argument isn't treated as required. Ambiguous
trailing prose isn't guessed at. Conflicting entries are kept so you
can inspect them, and subcommand sections aren't merged into the root
options.

A required argument written as a list of words in braces, such as
`--empty={drop,keep,ask}` or `--long-section-names {enable,disable}`,
records those words as the option's documented choices, in the order the
manual gives them. Short spellings that share the argument share its
choices. Other layouts, such as a list in prose, record none.

Formatting and terminal control sequences are stripped before display.
The readable source text and excerpt locations are kept. Aliases are
grouped and wrapped descriptions joined, and each option records its
scope, spelling, argument requirement and source. An unknown argument
requirement stays unknown; it never becomes "takes no value". Uncertain
entries are read-only. If no options, arguments or commands parse, the
[viewer](viewer.md) opens directly.

Positional arguments need both a placeholder in the synopsis and a
matching definition. hmm reads `<name>` tags and uppercase names in
argument tables, keeping the synopsis order and the first paragraph
of each definition. A placeholder alone doesn't create a picker row.

A manual's commands section is read as well: the commands it lists,
with their descriptions, are carried with the document. The layouts hmm
reads are the plain `name   description` row, a usage in brackets
between the name and the description, a plugin's name ending in `*`, a
page reference such as `git-log(1)` with its description on the next
line, the document's own command path followed by one command and its
usage (`acme remote init [options]`) with the description on the next
line, and groups under prose headings. A standalone command heading
also counts when the indented usage repeats its full command path and
the next paragraph describes it. Flags listed alongside commands at
the same indentation belong to the parent command.

A word after a command is a subcommand when its own documentation
confirms it: its manual exists, as git-log(1) confirms git log, or its
help names the full command in its usage or NAME line, as
`Usage: docker compose up` confirms compose and up. The parent's list
of commands is only a hint, and it is what the picker shows: where a
subcommand can go, the listed commands appear with their descriptions
next to the command's own options. Otherwise the word stays an operand.
When the command's own documentation shows operands and no place for a
subcommand, as `up [options] [service...]` does, that settles it: no
probe is offered. When the documentation names a command placeholder,
lists commands, shows alternatives in braces, or shows no usage, the
picker may run the command's `--help` probe to settle the word: a
declined or failed probe leaves the word an operand, and a probe whose
help names a shorter chain settles the rest.

## Cache

Parsed manuals are cached on disk, in the location and with the opt-out
described in [configuration](configuration.md). An entry is invalidated
when the executable's identity, the manual's fingerprint, the locale or
the parser version changes. File identities include the resolved path,
size and modification time; when identity can't be established, the
cache is bypassed. Corrupt entries are ignored, and if storage isn't
available hmm carries on without it.

Entries are versioned JSON in private directories, replaced atomically.
Only normalized source data is cached, before YAML is applied, and a
cache hit never re-renders the manual. Documentation from stdin isn't
cached.

Help read by a probe is remembered separately, with its own
schema version, and only when the output was complete; a timeout or
truncation is shown once and forgotten. An entry holds only the
executable's identity, the subcommand words and the parsed help, never
the line you were editing or a search. It's invalidated when the
executable's resolved path, size or modification time, the locale or
the parser version changes, so after an upgrade hmm runs or asks again. Remembered help is
used even when the probe setting is off, since it needs no new run.

As an example, give a dummy `reporter` command a local manual that
contains `--compact    Omit blank lines`. With no YAML, searching
`blank` finds `--compact` and shows where it came from, and `reporter`
never runs. Edit the manual, and the next run sees the change.
