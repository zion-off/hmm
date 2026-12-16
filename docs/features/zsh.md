# Zsh widget

Sourcing `shell/hmm.zsh` opts into two ZLE widgets:

- `hmm-pick`, on `Ctrl+X` then `o` by default, opens the
  [picker](picker.md) for the command at the cursor.
- `hmm-explain`, on `Ctrl+X` then `x` by default, opens
  [Explain](explain.md) for the entire current line, initially focused
  on the token at the cursor. It never inserts text.

Register both widgets in the active ZLE keymap when sourced. Don't edit
startup files. Resolve `hmm` from PATH.

## Key bindings

Default keys must not collide with stock Zsh keymaps, `compinit`, or
widely used plugins, because hmm is installed into shells it doesn't
control. `Ctrl+G` (`send-break` in `emacs`, navi's widget) and `Ctrl+X`
then `h` (`compinit`'s `_complete_help`) fail that test.

Users choose keys in [configuration](configuration.md). When sourced,
`hmm.zsh` runs `hmm widget --bindings` once. It prints the pick key,
NUL, the explain key, NUL on stdout, applying defaults when unset. Pass
each value to `bindkey` as one quoted argument, never through `eval`.
An empty value leaves that widget unbound. If `hmm` is missing or the
call fails, bind the defaults so the widgets can report the problem.

Re-sourcing is idempotent: unbind keys still pointing at hmm's widgets,
then bind the current ones. Users can also rebind with `bindkey` after
sourcing. Document the defaults and both ways to change them.

## Edit contract for hmm-pick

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
resolved, explain why and return without editing. Both widgets decline,
with a message, a line whose command word is a Zsh alias, global alias
or function, because hmm can't know what it runs. Quoting or escaping
the word, as in `\grep`, bypasses an alias but not a function.

**Acceptance:** reproduce all three examples in `zsh -f` after sourcing
the widget. Verify cancellation, interruption, malformed input, unsupported
syntax, and a failed binary all preserve both halves of the original line
and the cursor. Include non-ASCII text before and after the cursor.
Verify the default keys with `compinit` loaded, configured and empty
keys, and re-sourcing after a key change. Verify both widgets decline an
alias, a global alias, a function and an escaped function name without
editing, and accept an escaped alias name.
