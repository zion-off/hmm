# Inline picker

The CLI and the widget share one inline Bubble Tea view. Recent output
and the prompt stay visible, because the picker never switches to the
alternate screen.

```text
grep  print lines that match patterns

> without                                         1/1
▌  -v, --invert-match   Invert the sense of matching, to select...

  e.g. grep -v "DEBUG" app.log
on accept: grep -v

tab select • enter accept • shift+→ more • ctrl+d docs • esc cancel
```

The first line names the command and its purpose. While the query is
empty, the search line shows the first line of the command's usage as a
faint placeholder. Every spelling appears next to its meaning, and
known destructive effects are spelled out in text. Examples start with
"e.g." so they never look like the result, and the result line says
what Enter accepts. In the widget it shows the edited line, except while
the [live preview](zsh.md#live-preview) draws the edit on the shell line
itself; then the row stays blank unless the result is blocked.

## Layout

The picker keeps one height for the whole session. The list has a fixed
number of rows, padded when fewer options match; notes about the
current option share two rows below it; the result is one line. The
description column is sized from every option in the document, so it
doesn't move while scrolling or filtering. Moving the highlight,
filtering, entering a value and opening the viewer never shift the
view. On a terminal wider than 100 columns the picker stops at 100, so
long descriptions don't stretch across the screen. On a narrow one,
descriptions shorten before the flag or the input is hidden.

## Look

The look follows fzf's defaults: plain rows, a dark bar under the
current row with a `▌` pointer, a `┃` mark on selected options, matched
words in green, a blue prompt and a dim help line. Descriptions of
other rows and read-only rows are dim. Colors drop under `NO_COLOR`;
bold, dim, underline and the glyphs stay, so nothing depends on color.
No special font is needed.

## Positional arguments

When the manual defines a placeholder such as `<repository>`, its
description appears above the options with an `argument` label.
The initial highlight stays on the first command or option. Search by
name without the brackets or by description, use Shift+→ to expand the
row, or press Ctrl+D to open its definition. Argument rows are read-only:
type the actual value on the command line, not the placeholder.

## A command's commands

When the cursor sits where a subcommand can go, the picker lists the
command's subcommands in documentation order, followed by its own
options. Child options stay in the docs until you open the picker
on that subcommand. Search matches a
subcommand's name and its description, and Enter or Tab on one ends
the session by inserting its name and a space; in the standalone CLI
the result is the command with the subcommand, as in `hmm pop`
choosing `send` printing `pop send`. A command whose help lists
commands but no options opens this list instead of the viewer.

## Keys

| Key | In the option list |
| --- | --- |
| Typing, including spaces | Filters immediately |
| ← / → | Move the cursor in the query; typing inserts at it, Backspace deletes before it |
| ↑ / ↓ | Move the highlight without selecting |
| Shift+→ / Shift+← | Expand or collapse the current row's whole description |
| Tab | Toggles the highlighted option |
| Enter | Accepts the selections, or the highlighted option if nothing is selected |
| Ctrl+D | Toggles the [documentation viewer](viewer.md) |
| Esc / Ctrl+C | Cancels the session with no output or edits |

Shift+→ wraps the current row's description, and any warning, onto the
rows below it, inside the list, so the height doesn't change. The
expansion follows the highlight until Shift+← turns it off. The help
line offers it when the current description is cut short. A warning the
row shows in full isn't repeated below the list.

A new search highlights the first result. Selections, and their order,
survive across searches, and selected items stay visible even when the
filter would hide them. With nothing selected or highlighted, Enter
does nothing. A read-only entry says why it can't be added. The picker
never swaps in a different option.

Navigation stops at the ends of the list. Resizing recomputes the
visible rows without losing state. With nothing selected, the result
shows the highlighted option; once something is selected, it shows
exactly the selections. Fields still waiting for a value look
incomplete, never like an accepted example. Toggling an option off
drops its value, and adding it back puts it at the end.

## Values

When a choice needs a [value](composition.md), the picker collects it
before selecting the option. After a Tab, confirming the value returns
to the list; after Enter, confirming it finishes.

```text
Value for -e  Use PATTERNS as the patterns.
▌  > █type a value
     TODO   to-do markers
     FIXME  fix-me markers
```

The value field is drawn like the search line and edits the same way:
← and → move the cursor, typing inserts, Backspace deletes. Up and Down
move between the field and the labeled presets, or the choices the
manual lists for the option when it has no presets; typing on a preset
starts from its value. Enter confirms. `Ctrl+D` opens the
[documentation viewer](viewer.md) at the option, so what it accepts can
be looked up; `Ctrl+D` again returns to the field with what was typed.
Esc cancels the whole session, not just the field.

For example: select `-i`, search `line numbers`, toggle `-n`, and press
Enter. The CLI prints `grep -i -n`. Do the same but only highlight `-n`
without toggling it, and the result is `grep -i`.
