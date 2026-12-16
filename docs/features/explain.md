# Explain a command (v0.1)

Read a command someone else wrote without running it. Both entry points
open the same inline, read-only view:

- `hmm explain 'grep -in TODO README.md'` takes one nonempty argument
  containing the whole command line. Quote it so the calling shell doesn't
  expand it first. Missing, blank or extra arguments are usage errors.
- In Zsh, press `Ctrl+X` then `x` (by default) to explain the current
  unsubmitted line. No extra quoting is needed. On an empty line, show
  a hint and return; never fall back to history.

```text
grep -in TODO README.md

> grep       Search for matching lines
  -i         Ignore case
  -n         Show line numbers
  TODO       Pattern to search for
  README.md  File to search

  Up/Down inspect   Ctrl+D source   Enter close   Esc cancel
```

## Interaction

Keep the original line visible. Highlight the source span corresponding
to the selected row. Start at the command name in standalone mode. In the
widget, focus the token under the cursor, or the preceding token at a gap
or end of line. For a grouped token, start at its first explanation.

Up and Down move between rows. `Ctrl+D` toggles the [viewer](viewer.md)
at the selected excerpt when available. Returning restores the selected
row. Enter closes the explanation successfully; Esc or Ctrl+C cancels.
Neither path emits a command or changes the shell line, cursor or history.

## Interpretation limits

- Use the same shell-aware parser, [local sources](discovery.md) and
  documented spellings as the picker. Don't run `--help` in this view.
  Never evaluate expansions, open operand files, or execute the input.
- Support simple commands, quoted arguments, documented flag values and
  `--` where supported. Split grouped short flags only when the command
  supports grouping and the parse is unambiguous. Associate option values
  with their option instead of labeling them as positional operands.
- Label operands only when their roles are known. Mark unknown tokens
  and unavailable documentation explicitly. Preserve the input even
  when nothing can be explained. For unsupported pipelines, substitutions
  or unfinished quotes, show the limitation rather than guessing.
- Last-error diagnosis and suggested corrections are [separate](../later/last-error.md).

## Required labels

Show separate rows for the command, options, values, `--` and operands.
Link each value to its option in the label. Match whole spellings before
attempting grouped flags. In v0.1 split groups for `grep` only, and only
when all members are documented no-value flags. Keep ambiguous groups
intact. When an unknown flag makes later roles uncertain, label the
remaining words as unclassified rather than guessing.

For `grep`, the first operand is the pattern unless `-e` or `-f` already
supplies it; subsequent operands are files. For `find`, label the starting
path and the [supported predicates](composition.md). For other commands
use generic operand labels. If no source exists, show the original line
and an unavailable-source notice, disable `Ctrl+D` and allow normal close.

## Acceptance

1. The example above yields the same rows in both entry points. With the
   cursor inside `README.md`, the widget initially selects the file row.
2. `grep -e 'two words' -- -file` keeps the quoted pattern together and
   treats `-file` as an operand, not a group of flags.
3. An undocumented flag stays visible and unlabeled except as unknown.
   A dummy target that records invocations must remain untouched.
4. Open and close the widget on a partially typed line with non-ASCII
   text. Check success, cancel and failure paths for identical buffer
   contents and cursor position.
