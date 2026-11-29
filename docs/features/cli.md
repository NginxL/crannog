# CLI

- **Status:** Implemented
- **Use cases:** –
- **Decisions:** [0001](../decisions/0001-go-and-cobra.md), [0006](../decisions/0006-repository-layout.md), [0027](../decisions/0027-cli-commands.md)

## Summary

What every crannog command shares: help, the version, errors, and the
hidden commands `help`, `completion` and `man`.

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
- **Errors** go to stderr, and crannog exits with 1. In a terminal, fang
  shows an `ERROR` badge above the message, whose first word it
  capitalizes and which it ends with a period; after a usage error it adds
  `Try --help for usage.` Without a terminal, only the message. A declined
  question prints `Aborted.`.
- **Completion:** prints a completion script for the shell; what completes
  where is in [ADR 0027](../decisions/0027-cli-commands.md).
- **Man page:** prints a man page of all commands to stdout, e.g.
  `crannog man > /usr/local/share/man/man1/crannog.1`. Nothing installs it.
