# v0.1 acceptance checklist

Run the examples and acceptance cases in every [feature spec](overview.md).
The following checks cover behavior across features. Do not mark a feature
complete just because its package builds.

## Automated checks

Run Go 1.26 on Linux and macOS in CI. Provide Zsh, a UTF-8 locale and a
pseudoterminal. Run from the repository root:

```sh
test -z "$(gofmt -l cmd internal)"
go vet ./...
go test ./...
go build -o ./hmm ./cmd/hmm
zsh -n shell/hmm.zsh
```

Tests must build their own temporary executable where needed; don't depend
on a prior local build. Isolate HOME, both XDG bases, PATH and manuals. Use no
network at runtime, and no user shell startup files. Keep a live smoke
test separate from deterministic fixture assertions.

| Milestone | Evidence required |
| --- | --- |
| 1 | GNU/BSD-style and malformed fixtures, uncurated `reporter`, source navigation, TOML defaults and errors, XDG paths, cache invalidation, probe consent and cancellation |
| 2 | User YAML overrides on warm cache, invalid-file isolation, fuzzy opt-out, stable ranking, alias handling, filtered multi-selection, exact stdout and exit statuses with and without a TTY |
| 3 | Real `zsh -f` PTY: send actual keys, inspect both buffer halves and cursor after mid-line insertion, cancellation and failure |
| 4 | Golden token and rendered results for `find`, custom values, duplicates, conflicts and read-only boundaries |
| 5 | Same explanation rows via CLI and widget, grouped flags, Unicode spans, unknown syntax, no editor mutation |
| 6 | All curation rows covered, all specs exercised, clean build and offline smoke check outside checkout |

Use a sentinel executable to catch unintended target execution. Only the
explicitly approved probe may invoke it, exactly once with `--help`.
Check that cache files contain no shell lines, queries or imported text.
Run the UI with `NO_COLOR`, resize a narrow PTY and verify that closing it
restores normal echo and leaves no picker text in captured stdout.

## Change-boundary checks

Use current v0.1 cases to verify the [architecture](architecture.md#change-boundaries):

- Add a fixture-only command with user YAML. Verify discovery, ranking
  and an accepted prefix without registering a command in Go.
- Feed equivalent manual and imported text through the same downstream
  tests. Aside from provenance, matching option facts should yield the
  same search and composition results.
- Run `grep` and `find` grammar cases through both Explain and widget
  composition. A token identified as a required value by Explain must
  never be treated as a free insertion boundary before that value.
- Review `go list -deps ./internal/{domain,context,search,compose,explain}`
  in Bash or Zsh. Check that
  pure domain packages do not pull in UI or configuration decoders.
  Don't implement a second shell or mock future features for this review.

## Handoff

Record test commands, OS coverage, and measured timings against the
[performance targets](implementation.md). Timings are targets, not flaky
wall-clock assertions in CI. Report gaps, including CI jobs not yet run.
Update README with the local build, configuration examples, limitations and
key rebinding. No packaging, distribution or release work.
