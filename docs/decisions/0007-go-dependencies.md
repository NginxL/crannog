# 0007. Go dependencies

- **Status:** Accepted
- **Date:** 2026-11-01

## Context

The CLI ([ADR 0027](0027-cli-commands.md)) needs atomic file writes, YAML,
terminal detection, prompts, tables and tests. crannog is MIT licensed and
should depend on few, well maintained libraries.

## Decision

Direct dependencies besides Cobra and its `github.com/spf13/pflag`
(BSD-3-Clause; tests reset flags through it) ([ADR 0001](0001-go-and-cobra.md)):

| Module | Used for | License |
| ------ | -------- | ------- |
| `github.com/google/renameio/v2` | Atomic file writes | Apache-2.0 |
| `go.yaml.in/yaml/v3` | `config.yml` | MIT and Apache-2.0 |
| `golang.org/x/term` | Detecting terminals | BSD-3-Clause |
| `charm.land/huh/v2` | Confirmations, approvals, pickers, the spinner | MIT |
| `charm.land/bubbletea/v2` | Telling Ctrl-C in huh's spinner from other errors ([ADR 0034](0034-cli-output.md)) | MIT |
| `github.com/charmbracelet/colorprofile` | Messages in the colors their output can show ([ADR 0034](0034-cli-output.md)) | MIT |
| `charm.land/lipgloss/v2` | Tables and styling | MIT |
| `charm.land/fang/v2` | Styled help and errors, `--version`, `man` ([ADR 0001](0001-go-and-cobra.md)) | MIT |
| `github.com/stretchr/testify` | Tests (`require`, `assert`) | MIT |
| `golang.org/x/crypto/ssh` | Keys of the SSH causeway: generating them in OpenSSH's format, reading them back ([ADR 0032](0032-ssh-causeway.md)) | BSD-3-Clause |

Everything else uses the standard library or the tools crannog already
requires:

- git and `container` are called with `os/exec`, not through libraries,
  each in one file ([ADR 0031](0031-process-starts.md)).
- The approval diff is `git diff --no-index` on the two directories.
- Locks use `syscall.Flock`; the bundled presets use `embed`.
- The CA is generated with `crypto/x509`.
- Fakes for tests are plain interfaces, not generated mocks.

## Alternatives

- **`gopkg.in/yaml.v3`:** archived since April 2025; `go.yaml.in/yaml/v3` is
  its maintained successor with the same API.
- **`text/tabwriter`:** tables look worse than with Lip Gloss.
- **A Go diff library or go-git:** would behave differently from the git the
  user knows.

## Consequences

- All dependencies are permissively licensed and compatible with the MIT
  license. Release binaries must ship their license texts and NOTICE files;
  `make THIRD_PARTY_NOTICES` collects them with `go-licenses`.
- Other Charm modules come in as indirect dependencies,
  and through fang mango and roff for the man page and Charm's palette
  (charmtone, a pseudo-version).
