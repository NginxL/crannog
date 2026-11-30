# 0034. CLI output

- **Status:** Accepted
- **Date:** 2026-11-30

## Context

crannog's messages were plain lines (`Creating the crannog`,
`Warning: …`), which made the important parts slow to find and looked
dated next to the help and errors styled by fang
([ADR 0001](0001-go-and-cobra.md)).

## Decision

- **Building blocks:** every message goes through a building block of
  `internal/ui`; no call site sets colors. They are a step, done (`✓`),
  running (`●`), a warning (`!`, instead of `Warning:`), a plain message, a
  header naming the branch and the setup's source once, commands to copy
  (styled like fang's usage line), items under a message, and for tables
  branches, dimmed details and a crannog's status with a symbol
  (`● running`, `○ stopped`, `▲` anything else).
- **Colors:** fang's default color scheme, light or dark after the
  terminal's background; an orange for warnings, which it lacks. Without
  a terminal, no colors; the symbols stay.
- **Steps:** a step's text is progressive while it runs and past when
  done (`Creating the crannog`, then `✓ Created the crannog`), as Docker
  Compose and gh do. In a terminal huh's spinner shows it, the one
  spinner crannog uses; messages printed meanwhile follow the step's
  line. Building an image and pulling the proxy image show the output of
  `container` instead: `› Building image …`, its output, `✓ Built image
  …`. Without a terminal every step prints `›` before and `✓` after.
- **Ctrl-C during a step:** the spinner reads the keyboard, so Ctrl-C
  cancels the step's context; a step that does not read it finishes
  first, and crannog says so. Then the command ends as on an error, with
  its cleanup, and prints `Aborted.`. A second Ctrl-C, after the spinner
  gave the terminal back, ends crannog at once.
- **Header:** where a command names its branch once at the top
  (`checkout`, `apply`), its messages leave out "of <branch>"; where
  several crannogs are affected, e.g. self-repair, they keep it.

## Alternatives

- **A spinner of crannog's own** that leaves the keyboard alone, so that
  Ctrl-C keeps ending crannog at once: a second implementation next to
  huh's.
- **Hiding the output of image builds behind a spinner:** a build can run
  for minutes without any sign of progress, and a hanging one would not
  show where.
- **Words instead of symbols without a terminal** (`Warning:`): the
  symbols read well in logs too.

## Consequences

- A first Ctrl-C no longer leaves half-created containers: the step
  finishes and the usual cleanup runs.
- Keys typed during a step are not shown, as during any wait before.
- Error messages and messages end without a period
  ([ADR 0001](0001-go-and-cobra.md)).
