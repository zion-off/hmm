# Explain a command

Explain lets you read a command someone else wrote without running it.
Both ways in open the same inline, read-only view:

- `hmm explain 'grep -in TODO README.md'` takes one non-empty argument
  holding the whole command line. Quote it so your shell doesn't expand
  it first. A missing, blank or extra argument is a usage error.
- In Zsh, `Ctrl+X` then `x` explains the line you haven't submitted. No
  extra quoting is needed. On an empty line it shows a hint and returns.
  It never falls back to history.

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

The original line stays visible, with the selected row's span
highlighted and marked with `^` beneath it. In the widget the marks go
on the row under the line you typed, and the view doesn't repeat the
line. When that can't work, the view repeats the line with the marks
under the copy: the terminal doesn't report the cursor, the line takes
more than one row, or the terminal is resized while the view is open.
Standalone, the command name is selected first. In the
widget, the token under the cursor is selected, or the one before it if
the cursor is in a gap or at the end of the line. A grouped token
starts at its first explanation, so with the cursor inside `README.md`,
the file row is selected.

The view is at most 100 columns wide, like the
[picker](picker.md), and fills narrower terminals. A label too long for
its column is cut with "...", and the key hints offer `shift+→ more`.
Shift+→ shows the selected row's whole label, wrapped under its column,
and it stays expanded as you move until Shift+← collapses it.

Up and Down move between rows. `Ctrl+D` opens the [viewer](viewer.md) at
the selected row's excerpt, when there is one, and closing it returns to
the same row. Enter closes the explanation; Esc or Ctrl+C cancels.
Neither prints a command or changes the shell line, cursor or history.

## What it can and can't tell

- Explain uses the same shell-aware parser, [local sources](discovery.md)
  and documented spellings as the picker. It never runs `--help`,
  expands anything, opens operand files or runs the input, though it
  uses `--help` output the picker read.
- It handles simple commands, pipelines, quoted arguments, documented
  option values, and `--` where the command supports it. Grouped short flags
  are split only when the command supports grouping and the parse is
  unambiguous. A value is shown with its option, not as an operand.
- A positional operand gets its documented name and description when
  the compatible usage forms agree on its role. If one value could
  fill two different slots, Explain leaves the label generic.
- Operands are labeled only when their role is known. Unknown tokens
  and missing documentation are marked as such, and the input is shown
  even when nothing can be explained. When a subcommand chain reaches
  past its documentation, Explain names the undocumented end, and
  points at the picker's probe when the picker can offer one. For
  command lists, substitutions or unfinished quotes, Explain states
  the limitation instead of guessing.

## Rows

The command, each option, each value, `--`, each operand and each pipe
separator get their own row, and a word confirmed as a subcommand gets
its own row described as its parent's manual lists it, or by its own
purpose when the parent lists none. A value's label
names its option. Once an unknown flag makes later roles uncertain, the
remaining words are labeled unclassified.

Whole spellings are matched before a group is tried. A group such as
`curl -fsSL` is split the way getopt reads it: each
letter after the dash is a documented one-letter option, and the first
member that takes a value ends the group. The rest of the word is that
value, so `-fsSLoout.html` gives `-o` the value `out.html`. When the
member is the last letter, as in `-fsSLo out.html`, a required value is
the next word. A group stays whole when a member is undocumented,
read-only or of unknown arity. It also stays whole for a command whose
manual documents single-dash word options such as `find -name` or
`gcc -Wall`, since those commands read the word as one option.

For `grep`, the first operand is the pattern unless `-e` or `-f` already
gave one, and later operands are files. So `grep -e 'two words' --
-file` keeps the quoted pattern together and treats `-file` as a file,
not a group of flags. For `find`, Explain labels the starting path and
the [supported predicates](composition.md). Other commands get generic
operand labels. An undocumented flag stays visible, marked unknown.

With no documentation, the view shows the original line and a notice,
`Ctrl+D` is disabled, and Enter still closes it.
