# Zsh widget

Sourcing `shell/hmm.zsh` opts into two rebindable ZLE widgets:

- `Ctrl+G` opens the [picker](picker.md) for the command at the cursor.
- `Ctrl+X` then `h` opens [Explain](explain.md) for the entire current
  line, initially focused on the token at the cursor. It never inserts text.

Register `hmm-pick` and `hmm-explain` in the active ZLE keymap when
sourced. Re-sourcing must be idempotent. Users can rebind with `bindkey`
after sourcing. Don't edit startup files. Resolve `hmm` from PATH.

## Edit contract for Ctrl+G

`|` below is the cursor, not a pipe. Spaces next to it are intentional.

```text
Before: grep |
Choose: ignore case -> -i
After:  grep -i |

Before: grep -i |"TODO" ./src
Choose: line numbers -> -n
After:  grep -i -n |"TODO" ./src

Before: find . -type f |
Choose: modified -> -mtime -> -7
After:  find . -type f -mtime -7 |
```

Insert only the new tokens and necessary separators at the cursor.
Preserve quoting and every character to the right. Leave the cursor after
the insertion. Return to an editable prompt; never submit the line.
Add one leading space if the left side ends in a token. Add one trailing
space unless the right side already begins with whitespace. Never trim
existing spaces. With an empty line show a hint and do nothing.

For both widgets, send exactly `LBUFFER`, NUL, `RBUFFER`, NUL on stdin.
Reject missing delimiters, extra fields, and invalid UTF-8. On selection,
stdout is only the insertion plus one final newline. Remove the newline
but preserve trailing spaces. Apply only a successful nonempty single-line
result from `hmm widget`. Ignore all output from `hmm widget --explain`.
Redraw the prompt even on interruption or missing binary.

For v0.1, edit only simple commands at known [placement boundaries](composition.md).
Don't split tokens or quoted strings. Reject pipelines, redirections,
substitutions, wrappers, and multi-command lines. If the command is known
but placement isn't, allow read-only exploration. If the command can't be
resolved, explain why and return without editing.

**Acceptance:** reproduce all three examples in `zsh -f` after sourcing
the widget. Verify cancellation, interruption, malformed input, unsupported
syntax, and a failed binary all preserve both halves of the original line
and the cursor. Include non-ASCII text before and after the cursor.
