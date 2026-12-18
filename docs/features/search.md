# Option search

Search looks through the current command's documented options. A
multiword query like `ignore case` is plain text, not a request for a
different command. Searching never adds options, changes selections or
runs a probe.

## Ranking

1. Exact flag spelling, including leading dashes and case.
2. Direct matches in flag spellings, curated keywords and documented descriptions.
3. Matches through shared synonyms, such as `exclude` and `invert`.
4. Fuzzy matches for misspellings, unless [turned off](configuration.md).

Intent matching ignores case. Within tiers 2 to 4, a match backed by a
flag spelling or curated keyword comes before one found only in a
description. A keyword backs a term when it matches the whole keyword
or a whole word within it. With
several terms the weakest decides, and a whole phrase inside a keyword
backs every term. After that, a multiword query prefers the whole
phrase, then entries that match every term. Ties keep source order.
Each option appears once even when several aliases match, and the
matching spelling stays visible. An empty query lists curated common
options first, then the rest in source order.

For matching only, surrounding whitespace is trimmed and runs of
whitespace collapse. In tier 2, a flag spelling matches by
case-sensitive prefix, or exactly when it differs from the query only
in case. You can omit the leading dashes of multi-letter flags:
`shortstat` and `shorts` both find `--shortstat`. If the term already
matches the description or a keyword, the default alias stays visible.
Intent uses case-folded substring matching. Whole terms
expand through shared synonym groups, including `exclude/invert/without`,
`recursive/recurse` and `modified/modification`. Any remaining word of
four or more characters may differ by one insertion, deletion or
substitution from a word in a description or keyword. Flag spellings
are never fuzzy-matched. Every term must match, and the weakest match
decides the tier, with phrases preferred within a tier. Ranking doesn't
track popularity or use the network, so the same search always returns
the same order.

With no matches, nothing is highlighted and `Ctrl+D` to open the source
stays visible. Clearing the query brings the list back. Selection is
covered by the [picker](picker.md).

Some examples:

- With no YAML for the command, `exclude` finds `Invert the sense of
  matching`.
- When both exist, `-R` matches `-R` in tier 1 and `-r` in tier 2.
- `without` finds a curated `grep -v`, and `ignore case` works without
  switching modes.
