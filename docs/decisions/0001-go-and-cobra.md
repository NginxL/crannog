# 0001. Go and Cobra for the CLI

- **Status:** Accepted
- **Date:** 2026-10-30

## Context

crannog is a command line application and needs a language and a CLI framework.

## Decision

crannog is written in Go (module `github.com/hettiger/crannog`) and uses
`github.com/spf13/cobra` for commands, flags, help, and shell completion.
Where the code lives is decided in
[ADR 0006](0006-repository-layout.md).

Cobra runs through `charm.land/fang/v2`, which styles the help pages and
errors in the colors of Charm's libraries that crannog already uses for
prompts and tables ([ADR 0007](0007-go-dependencies.md)), and adds
`--version` and a `man` command; crannog uses fang's default color
scheme, light and dark. crannog keeps a few things of its own: a declined
question prints `Aborted.`, an error without a terminal is the bare
message (fang means to do so, but its check never fires), fang
capitalizes only a plain first word of an error, `crannog help <topic>`
for an unknown topic shows fang's help too, and crannog handles Ctrl-C
itself ([ADR 0019](0019-sessions-and-auto-stop.md),
[ADR 0034](0034-cli-output.md)). crannog's own messages use the same
colors ([ADR 0034](0034-cli-output.md)).

## Alternatives

- **Help pages of crannog's own with Lip Gloss:** several hundred lines to
  write and maintain for what fang does.
- **coloredcobra:** colors Cobra's help but keeps its layout.
- **pterm:** a look of its own next to Charm's.
- **fang's `WithNotifySignal`:** only cancels the command's context on a
  signal, which no command reads; a session must not end on Ctrl-C, and
  without a terminal Ctrl-C would no longer end crannog.

## Consequences

- Single static binary, easy distribution.
- Cobra provides `help` and `completion` commands out of the box.
- fang appends a period to an error and capitalizes its first word:
  crannog's error messages end without a period, and crannog lets fang
  capitalize only a plain word, not a branch, path or key.
