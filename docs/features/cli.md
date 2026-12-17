# Standalone CLI

`hmm <command>` opens the [picker](picker.md) for one command and prints
what you choose. It can't edit your shell; the [Zsh widget](zsh.md)
does that.

| Invocation | What it does |
| --- | --- |
| `hmm grep` | Finds local documentation and opens the picker or viewer |
| `hmm explain 'grep -in TODO README.md'` | [Explains](explain.md) one quoted command line without running it |
| `hmm --from-stdin reporter` | Reads documentation from stdin instead of looking it up |
| `hmm update` | Replaces hmm with the latest release for this system |
| `hmm --help` | Prints usage without opening the picker or needing a terminal |
| `hmm` | Prints usage. It doesn't look at shell history. |

Extra operands and unknown switches are usage errors. `explain`,
`widget` and `update` are reserved as first arguments: `hmm widget` is
the internal interface for the Zsh widgets, not a request to look up a
command named `widget`. Command names must match `^[A-Za-z0-9_][A-Za-z0-9_.+-]*$`, so
paths and shell fragments are rejected.

`--from-stdin` needs a pipe or redirected file, not an interactive
terminal, and works even when the command isn't installed. Empty input
counts as no documentation.

## Updating

`hmm update` asks GitHub for the latest release. If it is newer than
the running hmm, it downloads the archive for this operating system
and CPU, checks it against the release's `checksums.txt`, and replaces
the running executable, following symlinks to the real file. The new
file is written beside the old one and renamed over it, so an
interrupted update leaves the old hmm working. A missing or wrong
checksum stops the update with nothing installed. When hmm is already
the latest release, or newer, nothing is downloaded. A build from
source, whose version is `dev`, refuses to update. Open a new shell
afterwards so Zsh loads the new widgets. This is the only command that
uses the network, and `HMM_REPO_URL` points it at another repository,
as it does for the install script.

## Output and exit codes

The picker always talks to the controlling terminal, even when stdin
carries documentation or stdout is redirected. Without a controlling
terminal, hmm fails right away instead of waiting for input.

| Outcome | Exit | stdout |
| --- | --- | --- |
| A selection is accepted | 0 | One command prefix and a newline |
| An explanation is closed | 0 | Empty |
| `--help` | 0 | Usage |
| `update`, done or nothing to do | 0 | One line saying which |
| Cancelled or interrupted | 130 | Empty |
| Invalid invocation, no documentation, or a terminal error | 1 | Empty, with a short message on stderr |

Bare `hmm` is a missing argument, so it exits 1. Terminal state is
restored on every exit path. Explain still works without documentation,
showing tokens as unknown. Answering "no" to the `--help` probe means
there's no documentation (exit 1); Esc or Ctrl+C cancels (exit 130).
Help and usage errors don't need a terminal.

Selecting `-v` in `hmm grep` prints exactly `grep -v`: no sample
pattern, no filenames, no UI. Redirect stdout and the file gets the
same line. Cancel, and the file stays empty.
