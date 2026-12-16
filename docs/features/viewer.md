# Documentation viewer

`Ctrl+D` opens the sanitized source at the highlighted option's excerpt,
or the beginning if no excerpt is known. Show the command and source
label. Keep the viewer inline and read-only.

- Type to search the source text case-insensitively. Match literal text,
  not option synonyms or regular expressions. Highlight matches with a
  marker that also works without color.
- Up and Down move between matching lines, or scroll one line when the
  query is empty. Backspace edits the query. Show `No matches` rather
  than hiding the source when nothing matches.
- `Ctrl+D` returns to the invoking picker or Explain view with its original
  query, highlight, selections and values intact. Start each viewer visit
  with an empty query. Enter never inserts or accepts text.
- If nothing parsed, start in viewer-only mode. Omit the picker toggle.
  Enter never accepts source text. Esc or Ctrl+C cancels the session.

**Acceptance:** with a manual containing only prose, search for a word
on a wrapped line and exit without producing stdout. With parsed options,
select one, inspect another's source, return and accept the first.
