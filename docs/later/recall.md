# Personal reference and recall (after v0.1)

`hmm recent` is an opt-in local reference for previously accepted patterns.
Record stable option or recipe IDs on acceptance, never raw shell lines,
queries, filenames, or values. Reconstruct labels from current metadata.
An acceptance means the user chose a suggestion, not that it ran.

Recall mode is a separate opt-in. For a familiar option it can show
"Recursive search" with a reveal action instead of immediately showing
`-r`. Reveal must always be available without answering a question.
Show the real syntax before acceptance. Turning recall off restores the
normal picker even if personal history remains enabled.

With both settings off, two identical searches against the same sources
must behave identically regardless of prior sessions.
