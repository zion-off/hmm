# Documentation viewer

`Ctrl+D` opens the sanitized source at the highlighted option's
excerpt, or at the top if there's no excerpt. At a value prompt, it
opens at the excerpt of the option being filled in. The viewer shows
the command and the source label, and stays inline and read-only.

- Typing searches the source text, ignoring case. It matches literal
  text, not synonyms or regular expressions. Matches are marked in a
  way that also works without color.
- Up and Down move between matching lines, or scroll one line when the
  query is empty. Backspace edits the query. When nothing matches, the
  viewer says `No matches` and keeps showing the source.
- `Ctrl+D` goes back to the picker or Explain view with its query,
  highlight, selections and values as they were, or to the value prompt
  with the text typed so far. Each visit to the viewer starts with an
  empty query. Enter never inserts or accepts text.
- If no options parsed, hmm opens in viewer-only mode, without the
  picker toggle. Enter still accepts nothing, and Esc or Ctrl+C cancels.

So with a manual that's all prose, you can search for a word on a
wrapped line and leave without printing anything. With parsed options,
you can select one, read another's source, come back and accept the
first.
