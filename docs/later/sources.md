# Additional sources and ranking (after v0.1)

## Completion data

Evaluate existing completion specifications for commands with sparse
manuals. Check licenses before redistribution. Read static data only;
never execute completion scripts to extract metadata. Show provenance
and keep conflicts with installed documentation read-only.

## Local semantic search

Evaluate a local ranker on queries that lexical search misses. Compare
relevance, model size and startup time against the [search baseline](../features/search.md).
Exact flag matches still win. Missing model data must leave offline
lexical search working.

## Optional AI enrichment

Require explicit consent before sending documentation to a provider.
Never send shell buffers or history. Restrict proposed terms and examples
to documented options, validate spellings and syntax, and label inferred
content. Cache it separately and invalidate it when the source changes.
Provider failure must not block local search or insertion.
