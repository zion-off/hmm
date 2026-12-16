# Explain the last failure (after v0.1)

Unlike [Explain](../features/explain.md), this feature needs context from
a command that has already run.

Reserve bare `hmm` for a future opt-in shell integration. For `grep -r`
with a missing pattern, describe the required operand and offer a field
for it. Return the proposed correction to the prompt for editing.

A new process cannot read the previous process's stderr automatically.
Distinguish a likely diagnosis based on syntax from an observed error.
Without opted-in context, show usage. Don't capture terminal output
continuously, persist command lines, or rerun the failed command.
