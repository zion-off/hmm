# Option search

Search within the current command's documented options. A multiword query
like `ignore case` is ordinary text, not a request to find another command.
Search never adds options, mutates selections, or triggers a live probe.

## Ranking

1. Exact flag spelling, including leading dashes and case.
2. Direct matches in curated keywords and documented descriptions.
3. Matches via shared intent synonyms, such as `exclude` and `invert`.
4. Fuzzy matches for imperfect spelling, unless [disabled](configuration.md).

Match intent case-insensitively. Within tiers 2 to 4, rank a match backed
by a curated keyword, where the term is a keyword or a whole word within
one, before a match found only in a description; for several terms the
weakest decides, and a whole phrase within a keyword backs every term.
Then, for a multiword query, prefer the whole phrase, then entries
matching all terms. Break equal scores in source order.
Show each option once even when several aliases match. Keep the matched
spelling visible. With a blank query, show curated common options first,
then the rest in source order.

Trim surrounding whitespace and collapse runs of whitespace for matching
only. In tier 2, match a flag spelling by case-sensitive prefix, or
exactly when it differs from the query only in case.
For intent, use case-folded substring matching. Expand whole terms using
shared synonym groups (at minimum `exclude/invert/without`,
`recursive/recurse`, `modified/modification`). For remaining words of
four or more characters allow one insertion, deletion or substitution
against a description or keyword word. Never fuzzy-match a flag spelling.
Require all query terms; the weakest match sets the tier. Prefer a phrase
within its tier. No popularity tracking or network lookup.

No matches means an empty highlight and a visible way to open the source
with `Ctrl+D`. Clearing the query restores the list. Selection behavior
belongs to the [picker](picker.md).

**Acceptance:**

- With no command-specific YAML, `exclude` finds `Invert the sense of matching`.
- When both exist, `-R` matches `-R` in tier 1 and `-r` in tier 2.
- `without` finds a curated `grep -v`; `ignore case` works without a mode switch.
- Repeating a search returns the same order, independent of previous usage.
