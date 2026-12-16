# Recipes and task search (after v0.1)

An option describes a documented flag. A recipe combines arguments,
expressions and options to accomplish a task. Keep them distinct in the
picker so users can tell which is which.

For `hmm awk`, choosing "Print a column" asks for a separator, a positive
column number and a file. With `,`, `2` and `users.csv`, show:

```text
awk -F, '{print $2}' users.csv
```

Explain what each field changes. Build the expression from validated
fields, not arbitrary text substitution. Editing a field updates the
preview. Don't emit anything if a required field is missing.

For users who don't know the command, `hmm "files larger than 100 MiB"`
searches local recipes by task. On compatible systems, suggest
`find . -type f -size +100M` and explain the path, file type and size
threshold. Require confirmation of the path. If compatibility is unknown,
offer documentation rather than a ready-to-insert suggestion.
