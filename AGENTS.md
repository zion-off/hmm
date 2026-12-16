# Working on hmm

Read [the overview](docs/overview.md), [architecture](docs/architecture.md)
and [implementation plan](docs/implementation.md) before coding. For a full
v0.1 build, implement every spec in `docs/features/` in one assignment.
Verify each milestone and continue automatically through milestone 6.
Respect a narrower scope if explicitly requested.

Feature specs own behavior; architecture owns internal contracts; the plan
owns sequencing. Prefer the specific mode's rules over general defaults.
Choose simple idiomatic Go for unspecified internals. When syntax is
uncertain, preserve the input and offer read-only inspection. Stop for
clarification only if a material conflict remains after applying those
rules. Do not scaffold `docs/later/`, installation, or distribution.
Keep docs aligned with approved changes.

## SOLID is a review requirement

Apply these rules to production code and tests. Fix violations before
declaring a milestone complete.

- **Single responsibility:** separate I/O, parsing, ranking, composition,
  and rendering. A parser takes input and returns structured data. It
  must not launch processes, update the cache, or print diagnostics.
- **Open/closed:** adding a command's examples or synonyms must not change
  discovery or ranking code. Put command-specific data in enhancements.
  Isolate genuinely different syntax rules from generic parsing.
- **Liskov substitution:** implementations of the same contract must agree
  on ordering guarantees, unknown values, errors, and cancellation. Run
  shared contract cases against interchangeable implementations. A fake
  must not turn an unavailable source into a successful empty result.
- **Interface segregation:** define small interfaces at the point of use.
  A consumer that reads manuals must not also depend on probing or cache
  writes. Prefer a function for a single operation when it suffices.
- **Dependency inversion:** the core owns its domain types and contracts.
  Wire concrete dependencies at the entry point. Keep Bubble Tea messages,
  ZLE details, filesystem access, and subprocesses out of domain logic.

Use concrete types for pure logic. Do not add a factory, registry, generic
framework, or interface solely to anticipate a second implementation.

Treat [change boundaries](docs/architecture.md#change-boundaries) as a
review requirement. If one new command, source, setting or shell would
require editing unrelated packages, fix the coupling in the current
milestone. Demonstrate this with existing features, not speculative code.

## Make invalid states hard to represent

- Use defined Go types, not aliases, for distinct domain concepts. Use
  typed constants for closed sets such as source kinds, picker actions,
  exit statuses, and argument requirements. Never branch on raw strings,
  magic numbers, or display labels when a domain value exists.
- Give uncertain states explicit meanings. In particular, unknown option
  arity must never default to "takes no argument".
- Keep free-form text as text. Parse external spellings once at the
  boundary. Map known tokens to typed constants and reject or explicitly
  preserve unknowns. Render wire spellings only at the output boundary.

```go
type Arity uint8

const (
    ArityUnknown Arity = iota
    ArityNone
    ArityRequired
    ArityOptional
)
```

Compare `option.Arity == ArityRequired`, not `option.Arity == "required"`
or `option.Arity == 2`. A named string type alone does not prevent Go
from accepting an untyped literal in a comparison.

## Treat conversions as design smells

- Fix mismatched signatures at their source. Don't cast between domain
  types to satisfy a call, convert unvalidated input directly to an enum,
  or use `any` and assertions to bypass the type system.
- Use a parser or validating constructor for external values. Moving a
  blind cast into a helper is not validation. Never use `unsafe` or
  reflection to evade a type mismatch.
- Permit representation conversions only at a boundary that requires
  them, such as bytes to text or a typed exit status to `os.Exit`'s `int`.
  Keep the conversion local, check ranges before narrowing, and test
  failure cases. Prefer matching types end to end.
- When an external API requires dynamic dispatch, such as Bubble Tea's
  message API, use a checked type switch in the adapter. Translate into
  typed actions before calling core logic. No unchecked assertions.

## Before handoff

1. Review the diff for raw domain literals, conversions, assertions,
   duplicate rules, mutable globals, swallowed errors, and speculative
   abstractions. Remove each smell or identify the required external
   boundary and explain why it cannot be avoided.
2. Test the milestone's acceptance cases and failure paths. Use GNU/BSD
   fixtures and malformed input for discovery, golden cases for structured
   parsing, composition and explanations, and PTY tests for interactive
   behavior. Verify cancellation restores the cursor and never runs input.
3. Format changed Go files with `gofmt`. Run `go test ./...`, `go vet ./...`,
   `go build ./cmd/hmm`, and `zsh -n shell/hmm.zsh` as those targets exist.
   Cover macOS and Linux in CI from the first runnable milestone.
4. Report what changed, which acceptance cases passed, and any checks
   that could not run. Do not mark unverified behavior complete.
