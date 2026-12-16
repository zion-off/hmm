# Inline picker

The CLI and the widget share one inline Bubble Tea view. Recent output
and the prompt stay visible, because the picker never switches to the
alternate screen. It respects `NO_COLOR` and needs no special fonts. On
a narrow terminal, secondary text wraps or shortens before the flag or
the active input is hidden.

```text
grep [options] pattern [file ...]
Search: without

> -v    Exclude matching lines

  Example: grep -v "DEBUG" app.log
  Result:  grep -v

  Tab toggle   Enter accept   Ctrl+D docs   Esc cancel
```

The command's purpose and usage appear when known. Examples are
visibly different from the actual result, and in the widget the preview
shows the edited line. Every spelling appears next to its meaning, and
known destructive effects are spelled out in text.

| Key | In the option list |
| --- | --- |
| Typing, including spaces | Filters immediately; Backspace removes a character |
| Up / Down | Moves the highlight without selecting |
| Tab | Toggles the highlighted option |
| Enter | Accepts the selections, or the highlighted option if nothing is selected |
| Ctrl+D | Toggles the [documentation viewer](viewer.md) |
| Esc / Ctrl+C | Cancels the session with no output or edits |

A new search highlights the first result. Selections, and their order,
survive across searches, and selected items stay visible even when the
filter would hide them. With nothing selected or highlighted, Enter
does nothing. A read-only entry says why it can't be added. The picker
never swaps in a different option.

Navigation stops at the ends of the list. Resizing recomputes the
visible rows without losing state. With nothing selected, the preview
shows the highlighted option; once something is selected, it shows
exactly the selections. Fields still waiting for a value look
incomplete, never like an accepted example. Toggling an option off
drops its value, and adding it back puts it at the end.

## Values

When a choice needs a [value](composition.md), the picker collects it
before selecting the option. After a Tab, confirming the value returns
to the list; after Enter, confirming it finishes. The active keys are
always shown. Value entry starts in an empty custom field. Up and Down
cycle through the custom field and the labeled presets, and typing
edits the current value. Enter confirms. `Ctrl+D` does nothing here,
and Esc cancels the whole session, not just the field.

For example: select `-i`, search `line numbers`, toggle `-n`, and press
Enter. The CLI prints `grep -i -n`. Do the same but only highlight `-n`
without toggling it, and the result is `grep -i`.
