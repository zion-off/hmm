# Inline picker

Use the same inline Bubble Tea view in the CLI and widget. Leave recent
output and the prompt visible. Never use the alternate screen. Respect
`NO_COLOR`, require no special fonts, and wrap or shorten secondary text
on narrow terminals before obscuring the flag or active input.

```text
grep [options] pattern [file ...]
Search: without

> -v    Exclude matching lines

  Example: grep -v "DEBUG" app.log
  Result:  grep -v

  Tab toggle   Enter accept   Ctrl+D docs   Esc cancel
```

Show the purpose and usage when available. Distinguish examples from
the actual result. In the widget, preview the edited line. Always show
the spelling alongside its meaning and known destructive effects in text.

| Key | In the option list |
| --- | --- |
| Type, including spaces | Filter immediately; Backspace removes a character |
| Up / Down | Move the highlight without selecting |
| Tab | Toggle the highlighted option |
| Enter | Accept selections, or the highlighted option if nothing is selected |
| Ctrl+D | Toggle the [documentation viewer](viewer.md) |
| Esc / Ctrl+C | Cancel the session without output or edits |

Highlight the first result on a new search. Preserve selections and
their order across searches. Show selected items even when filtered out.
If nothing is selected or highlighted, Enter does nothing. Read-only
entries explain why they can't be added. Never silently substitute a
different option.

Clamp navigation at list ends. Recompute visible rows on resize without
losing state. When no options are selected, preview the highlight; once
anything is selected, preview exactly those selections. Show pending
fields as incomplete, never as accepted example values. Toggling off an
option discards its value. Adding it back appends it at the end.

If a choice needs a [value](composition.md), collect it before selecting.
Tab-initiated selection returns to the list after confirmation; Enter-
initiated acceptance finishes after confirmation. Show the active keys.
Start value entry in an empty custom field. Up/Down cycles through the
custom field and labeled presets; typing edits the current value. Enter
confirms. `Ctrl+D` is inactive during value entry. Esc cancels the entire
session, not just the field.

**Acceptance:** select `-i`, search `line numbers`, toggle `-n`, then
press Enter. Standalone output is `grep -i -n`. Repeat but highlight
`-n` without toggling it; only `grep -i` is accepted.
