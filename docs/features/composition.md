# Command composition

Composition turns selections into structured tokens. Quoting for the
target shell happens last, at output. Examples are display text and are
never fed to the composer.

## Options and placement

Flags are added separately, in the order you select them. hmm
recognizes documented aliases of a flag that's already selected or
already on the line, so nothing is duplicated, and it never rewrites
flags you typed. If two choices conflict, hmm says why and leaves the
choice to you rather than quietly dropping one.

Documented argument syntax is kept, including whether a value is
separate or attached. When syntax or placement is uncertain, the option
can be inspected but not inserted.

For `grep`, options go before the first operand. For `find`, predicates
go after the search path, at a valid boundary. hmm never invents a
missing path. The [widget](zsh.md) describes the cursor edits.

## Rules

- **Spelling.** If you typed an exact spelling in the query, hmm uses
  it. Otherwise it uses the first documented short alias, then the
  first documented spelling. Toggling any alias toggles the same
  option. An option already on the line is locked and can't be removed.
  A conflicting addition is blocked with an explanation. Repeatable
  options are single-use.
- **Generic commands.** Standalone, hmm offers leading options whose
  syntax is unambiguous. In the widget it also needs a synopsis that
  shows leading options, and the cursor must sit after the command or
  after complete known options. Past the first operand or `--`, options
  are inserted just before it. Without
  evidence of placement, you can browse but not insert. An option is
  never split from its value. If existing tokens make the scope
  unclear, such as a possible subcommand, hmm won't edit.
- **Values.** No-value flags and required separate, attached and `=`
  values are supported. Options with optional arguments can be inspected
  but not selected. Pick a subcommand before choosing its options. A required value
  can't be empty or contain control characters. Safe ASCII words
  (`[A-Za-z0-9_./,+-]+`) stay unquoted. Anything else is single-quoted,
  and an embedded single quote is written as close quote, escaped
  quote, reopen quote. Only the value is quoted, not the separator.
- **`find`.** Standalone, hmm asks for one starting path before the
  first predicate's value and keeps it for the session. In Zsh the line
  must already have one literal path, and insertion happens at the end
  of the line. A missing path, a path starting with `-`, grouping,
  actions or boolean operators make the line read-only. `-name`,
  `-type`, `-size` and `-mtime` can be combined, joined by the implicit
  AND, with documented values; other predicates are searchable only. A
  `-name` pattern is a literal argument, never a glob to expand.

## Values

Labeled presets are offered when they exist, along with a custom value.
Without presets, the choices the manual lists for the option, as in
`--empty={drop,keep,ask}`, are offered unlabeled. They are suggestions:
any value the option accepts can still be typed. Examples are never
pre-filled. Enter confirms a valid value, and an invalid one is
explained in place. Esc or Ctrl+C cancels the whole session, including
earlier selections. A placeholder such as `<filename>` is never
inserted.

`find -mtime` counts complete 24-hour periods:

| Value | Meaning |
| --- | --- |
| `-7` | Fewer than seven |
| `7` | Exactly seven, before the eighth completes |
| `+7` | More than seven, starting at eight |

Day counts are integers with an optional leading sign. Multiline values
are rejected. Spaces, quotes and glob characters are kept as literal
argument content, never left for the shell to expand.

For example, `find .` with `-name` and `*.go` previews
`find . -name '*.go'`. A name with spaces and a single quote stays one
argument. Cancelling a value prompt leaves no partial edit.
