# Standalone CLI

`hmm <command>` opens the [picker](picker.md) for one command name.
It never edits the parent shell. The [Zsh widget](zsh.md) is the path
for inserting text directly at the prompt.

| Invocation | Behavior |
| --- | --- |
| `hmm grep` | Discover local documentation and open the picker or viewer |
| `hmm explain 'grep -in TODO README.md'` | [Explain](explain.md) one quoted command line without executing it |
| `hmm --from-stdin reporter` | Read supplied documentation to EOF instead of discovering it |
| `hmm --help` | Print usage without opening the picker or requiring a terminal |
| `hmm` | Show usage; don't inspect shell history |

For v0.1, reject extra operands and unknown switches with a usage error.
`hmm widget` is an internal interface, not a request to explore `widget`.
Reserve `explain` and `widget` in first position. Accept command names
matching `^[A-Za-z0-9_][A-Za-z0-9_.+-]*$`, not paths or shell fragments.
`--from-stdin` needs a pipe or redirected file, not interactive stdin.
It works without an installed executable. Empty input is a missing source.

## Output contract

Use the controlling terminal for interactive input and display, even
when stdin supplies documentation or stdout is redirected. Without a
controlling terminal, fail promptly before reading interactive input.

| Outcome | Exit | stdout |
| --- | --- | --- |
| Accept a picker selection | 0 | One command prefix followed by a newline |
| Close an explanation normally | 0 | Empty |
| Explicit help | 0 | Usage text |
| Cancel or interrupt | 130 | Empty |
| Invalid invocation, missing picker docs, or terminal error | 1 | Empty; short diagnostic on stderr |

Bare `hmm` counts as missing a required argument in v0.1. Restore terminal
state on every exit path. Explain can show unknowns without documentation.
An explicit "no" to a probe means no source (1); Esc or Ctrl+C cancels
(130). Help and usage errors do not require a terminal.

**Acceptance:** selecting `-v` in `hmm grep` prints only `grep -v`, not
the sample pattern, filenames, or UI. Redirecting stdout captures the
same line. Cancelling leaves the redirected file empty.
