# More shells and command contexts (after v0.1)

Add Bash and Fish through thin adapters. Each owns its editor bindings,
cursor representation and shell-specific escaping. Keep discovery and
ranking shared. Require the same cancellation and no-execution guarantees
as the [Zsh widget](../features/zsh.md).

Expand context resolution independently of shell support:

- In `git log --oneline | grep TODO | head -20`, a cursor before `TODO`
  targets `grep`. An edit must leave both neighboring stages unchanged.
- In `sudo find .`, identify `find` without invoking `sudo`.
- In `docker compose up`, use the nested command's documented scope,
  not an unrelated option with the same spelling on the root command.

Enable editing for a context only after its boundaries and argument rules
are tested. Keep ambiguous aliases, functions and incomplete syntax
read-only rather than expanding them by execution.
