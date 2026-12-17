# Zsh widget

`eval "$(hmm init zsh)"` in `~/.zshrc`, which the [install script](../../README.md#install)
adds, or sourcing `shell/hmm.zsh` adds two ZLE widgets to the active keymap:

- `Ctrl+X` then `o` runs `hmm-pick`, which opens the [picker](picker.md)
  for the command at the cursor.
- `Ctrl+X` then `x` runs `hmm-explain`, which opens [Explain](explain.md)
  for the whole line, starting at the token under the cursor. It never
  inserts text.

hmm never edits your startup files, and the widgets find `hmm` on
`PATH`.

## Key bindings

hmm is sourced into shells it doesn't control, so its default keys
avoid ones that stock Zsh, `compinit` or popular plugins already use.
`Ctrl+G` is `send-break` in the `emacs` keymap and navi's widget, and
`compinit` binds `Ctrl+X` then `h` to `_complete_help`.

The keys are [configurable](configuration.md). When sourced, `hmm.zsh`
runs `hmm widget --bindings` once, which prints the pick key, NUL, the
explain key, NUL, with defaults filled in. Each key is passed to
`bindkey` as a single quoted argument, never through `eval`. An empty
key leaves that widget unbound. If `hmm` is missing or the call fails,
the defaults are bound so the widgets can report the problem.

Sourcing the file again unbinds any keys still pointing at hmm's
widgets and binds the current ones. You can also rebind either widget
with `bindkey` after sourcing.

## Editing with hmm-pick

`|` marks the cursor below, not a pipe. The spaces around it matter.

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

The widget inserts only the new tokens and the separators they need, at
the cursor, or just before the first operand when the cursor is past it,
since options go there. Quoting and everything to the right of the cursor are left
exactly as they were, and the cursor ends up after the insertion, or
stays on the same text when the insertion lands before it. You
get an editable prompt back; the line is never submitted. A leading
space is added if the text to the left ends in a token, and a trailing
space unless the text to the right already starts with whitespace.
Existing spaces are never trimmed. On an empty line, the widget shows a
hint and does nothing.

## Live preview

While the picker is open, the line you're editing shows what Enter
would produce: the text before the insertion point, the insertion, then
the text after it. The insertion point is the cursor, or just before the
first operand when the cursor is past it. It follows the picker's result line, so it
shows the highlighted option until something is selected, then exactly
the selections. The shell's buffer doesn't change until you accept;
Esc puts the original text back.

hmm asks the terminal where the cursor is, keeps the rest of the line
and one spare row for the preview, and draws the picker below them. If
the terminal doesn't report the cursor, hmm exits with status 75 before
drawing anything and the widget runs it again without the preview, so
the picker opens below the line as usual. The same happens when the text
between the insertion point and the cursor wraps from the row above. A preview that doesn't fit
its rows ends with "…". Resizing the terminal while the picker is open
puts the original text back and stops the preview, because the line
moves on screen.

[Explain](explain.md) draws on the line the same way: it marks the
selected part on the row under the line, and exits 75 when the
terminal doesn't report the cursor or the line takes more than one row.

## Commands without a manual

When the command has no manual and is on `PATH`, the picker runs the
command's `--help` to read its options, and says `Running
/usr/local/bin/reporter --help ...` while it does. It runs it without
asking only when every word it passes is a command the parent's help
lists, as `pop` lists `send`; a word that may be an operand, such as
`notes.txt` in `rm notes.txt`, gets the prompt below. Only the resolved
path, the literal candidate words and `--help` are passed; options
and operands never are, and a word that is not a simple name is never
a candidate. Once the help is read, the picker opens on it and the
line can be edited as usual. The help is remembered until the
executable changes, so next time the picker opens straight away; with
`cache.enabled = false` nothing is stored.

With `help_probe = "ask"` in the [settings](configuration.md), the
picker asks first:

```text
Run /usr/local/bin/reporter --help to read its help? [y/N]
The approval is remembered until the executable changes.
```

The prompt shows the exact command it will run and defaults to no.
Only `y` or `Y` runs it; Enter or `n` declines. The second line
appears only while caching is on; with `cache.enabled = false` the
prompt asks to run it once. With `"off"`, nothing runs and the picker
says no documentation was found.

A picker that may probe reserves the most rows it can use below the
line, so the line and its live preview stay in place before and after
the probe runs. `hmm-explain` never runs the probe, but uses help hmm
already read.

## Protocol

Both widgets send exactly `LBUFFER`, NUL, `RBUFFER`, NUL to
`hmm widget` on stdin. `hmm-pick` runs `hmm widget --live` first and
falls back to `hmm widget` when it exits 75. `hmm-explain` does the
same with `hmm widget --explain --live` and `hmm widget --explain`.
Missing delimiters, extra fields and invalid UTF-8 are rejected. On a selection, stdout is the insertion plus one
final newline; the widget strips the newline and keeps any trailing
spaces. When the cursor is past the first operand, the insertion belongs
before it, so it is preceded by the number of bytes between that
point and the cursor, then a `0x1f` byte; the widget places it there and
the cursor stays on the same text. It applies only a successful, non-empty, single-line result.
Output from `hmm widget --explain` is always ignored. The prompt is
redrawn even after an interruption or when `hmm` is missing.

## What it edits

The widget edits simple commands at known [placement
boundaries](composition.md), one stage of a pipeline, and one command of
a documented subcommand chain: the cursor picks the stage or the
command, the edit lands in it, and every other part keeps its exact
bytes. It never splits a token or a quoted string, and refuses command
lists, redirections, substitutions, wrappers other than sudo and other
compound forms. A line behind sudo edits the command it wraps: `sudo -u
deploy grep` targets grep, and sudo's own options stay as typed. A
subcommand chain resolves level by level: `git -C src log` targets git
log and reads git-log(1)'s options, while `-C src` stays with git. A
word is a subcommand when its own documentation confirms it; a chain
no level documents yet stays with the deepest confirmed command, and
the picker runs the chain's `--help` probe beside the options it
already has, or with `help_probe = "ask"` offers to, naming the exact
command and defaulting to no. The help is remembered until the
executable changes.

With the cursor where a subcommand can go, as in `pop ` or
`docker --context x `, the picker lists the command's subcommands
with their descriptions, next to its own options. Search finds them by
name or description, and choosing one inserts its name and a space, so
the next press targets it. When the documentation lists no commands,
the picker shows what it shows today. If it knows the command but not
where an option would go, you can still explore read-only. If it can't
resolve the command, it says why and leaves the line alone.

Both widgets also decline, with a message, a line whose command word
is a Zsh alias, global alias or function, because hmm can't know what
it runs. Quoting or escaping the word, as in `\grep`, bypasses an
alias but not a function.

Cancelling, an interruption, malformed input, unsupported syntax and a
failing binary all leave both halves of the line and the cursor
unchanged, including around non-ASCII text.
