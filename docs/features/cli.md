# CLI

- **Status:** Implemented
- **Use cases:** –
- **Decisions:** [0001](../decisions/0001-go-and-cobra.md), [0006](../decisions/0006-repository-layout.md), [0027](../decisions/0027-cli-commands.md), [0034](../decisions/0034-cli-output.md)

## Summary

What every crannog command shares: help, the version, messages, errors,
and the hidden commands `help`, `completion` and `man`.

## Usage

```sh
crannog --help              # or -h; crannog <command> --help for a command
crannog --version           # or -v
crannog completion <shell>  # bash, zsh, fish or powershell
crannog man                 # the man page, in roff
crannog help [command]      # the same as --help
```

## Behavior

- **Help:** styled by fang, in its default color scheme for light and dark
  terminals; without a terminal, without colors. The command list leaves
  out `help`, `completion` and `man`.
- **Version:** `--version` prints `crannog version <version>` to stdout.
  The version is set at build time via
  `-ldflags "-X github.com/hettiger/crannog/crannog/cmd.version=..."`
  (`make build` uses `git describe`). Without it, crannog prints the module
  version Go recorded in the binary, which `go install` sets (a tag or a
  pseudo-version such as `v0.0.0-20261108120000-738f3ce1a2b3`), and `dev`
  for a plain `go build`.
- **Messages** go to stderr, in fang's colors; without a terminal without
  colors, with the same symbols. Long ones wrap at the terminal's width,
  at spaces only.

  ```
  main · .crannog/ from preset default      header: branch, setup source

  › Building image crannog-3f2a91c0         a step with output of its own
  … output of container build …
  ✓ Built image crannog-3f2a91c0
  ✓ Created the crannog                     a step, after the spinner
  ! git user.email is not set …             a warning
  ● main runs in the background             what runs now
    stop     crannog stop main              commands to copy
  ```

  In a terminal a step that takes more than a moment shows a spinner with
  its text while it runs. Ctrl-C ends it: a step that cannot stop at once
  finishes first (`! Stopping after this step; press Ctrl-C again to quit
  now`), then the command ends as on an error, cleans up and prints
  `Aborted.`. A second Ctrl-C ends crannog at once. Spinners and questions
  need crannog in the terminal's foreground.
- **Errors** go to stderr, and crannog exits with 1. In a terminal, fang
  shows an `ERROR` badge above the message, whose first word it
  capitalizes if it is a plain word (not a branch, path or key) and which
  it ends with a period; after a usage error it adds `Try --help for
  usage.` Without a terminal, only the message. A declined
  question prints `Aborted.`. The one error before fang runs, that
  Seatbelt cannot be entered, is always only the message.
- **Completion:** prints a completion script for the shell; what completes
  where is in [ADR 0027](../decisions/0027-cli-commands.md).
- **Man page:** prints a man page of all commands to stdout, e.g.
  `crannog man > /usr/local/share/man/man1/crannog.1`;
  [install.sh](install.md) installs it there.
