# AGENTS.md

Follow SOLID and avoid code smells in production code and tests. Fix a
violation in the change that introduces it.

## SOLID

- **Single responsibility.** Keep I/O, parsing, ranking, composition and
  rendering apart. A parser takes input and returns data; it doesn't
  start processes, write the cache or print.
- **Open/closed.** Adding data for a command, such as keywords or
  examples, goes in YAML and doesn't touch Go. A new kind of behavior
  goes in its own rule set instead of growing a switch.
- **Liskov substitution.** Implementations of the same contract agree on
  ordering, unknown values, errors and cancellation. A fake doesn't turn
  an unavailable source into an empty success.
- **Interface segregation.** Define small interfaces where they're used.
  Prefer a plain function when there's only one operation.
- **Dependency inversion.** Core packages own their types and never
  import `cmd/hmm`, the UI, the shell integration or file decoders.
  Concrete dependencies are wired in `cmd/hmm`.

## Code smells to avoid

- Raw strings, magic numbers or display labels where a domain type
  exists. Use defined types and typed constants for closed sets, and
  give unknown states an explicit value.
- Casts between domain types, `any`, unchecked type assertions,
  reflection or `unsafe` to get around a type mismatch. Fix the
  signature instead. Parse external input once, at the boundary.
- Duplicated rules. Each decision lives in one place.
- Mutable globals and swallowed errors.
- Speculative abstractions: interfaces, factories, registries or
  options added for a second implementation that doesn't exist.
- A change that needs edits in unrelated packages. Fix the coupling
  rather than spreading the change.
