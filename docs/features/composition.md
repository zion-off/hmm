# Command composition

Build structured tokens, then quote for the target shell at the output
boundary. Examples are display text, never input to the composer.

## Options and placement

- Keep flags separate in selection order. Recognize documented aliases
  of an already selected or present flag. Avoid duplicates; never rewrite
  existing flags. Explain known conflicts and require the user to resolve
  them rather than silently dropping a choice.
- Preserve documented argument syntax, including separate versus attached
  values. If syntax or placement is uncertain, allow inspection only.
- For `grep`, insert before the first operand. For `find`, add predicates
  after the search path and any supported predicates at a valid boundary.
  Never invent a missing path. The [widget](zsh.md) defines cursor edits.

## Deterministic output rules

- Prefer an exact spelling typed in the query; otherwise use the first
  documented short alias, falling back to the first documented spelling.
  Toggling another alias toggles the same option. An existing option in
  the shell line is locked, not removable. Block a conflicting addition
  with an explanation. Treat repeatable options as single-use in v0.1.
- For generic commands, allow standalone leading options with unambiguous
  syntax. In the widget require a synopsis showing leading options and a
  cursor after the command or complete known options, before any operand
  or `--`. Without evidence of placement, browse only. Never split an
  option from its value. Refuse edits when existing tokens make scope
  unclear, including a possible subcommand.
- Support no-value flags and required separate, attached and `=` values.
  Optional arguments and options scoped to a subcommand are inspectable
  but not selectable in v0.1; the refusal names the subcommand. A
  required custom value must not be empty or contain control characters.
  Keep safe ASCII words (`[A-Za-z0-9_./,+-]+`) unquoted; otherwise use
  single quotes, escaping embedded quotes by closing, emitting an escaped
  quote and reopening. Quote the value, not the option separator.
- For standalone `find`, prompt for one starting path before collecting
  the first predicate's value. Keep that path for the session. In Zsh
  require one existing literal path and insertion at the end of the line.
  A missing path, a path starting with `-`, grouping, actions or boolean
  operators make the edit read-only. Support implicit AND between
  `-name`, `-type`, `-size` and `-mtime` with documented values. Other
  predicates remain searchable. Treat `-name` patterns as literal shell
  arguments, not as globs to expand.

## Values

Show labeled presets when available and allow a custom value. Don't
pre-accept an example. Enter confirms a valid value; explain invalid input
in place. Esc or Ctrl+C cancels the entire session, including earlier
selections. Never insert a placeholder such as `<filename>`.

For `find -mtime`, explain the count of complete 24-hour periods:

| Value | Meaning |
| --- | --- |
| `-7` | Fewer than seven |
| `7` | Exactly seven, before the eighth completes |
| `+7` | More than seven, starting at eight |

Validate signed day counts as integers with an optional leading sign.
Reject multiline values. Preserve spaces, quotes and glob characters as
literal argument content rather than allowing the shell to expand them.

**Acceptance:** `find .` plus `-name` and `*.go` previews
`find . -name '*.go'`. A name containing spaces and a single quote stays
one literal argument. Cancelling a value prompt yields no partial edit.
