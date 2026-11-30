# 0035. Shared directory

- **Status:** Accepted
- **Date:** 2026-11-30

## Context

Agents in several crannogs of one repository sometimes need the same files
that do not belong in the repository, e.g. the user's private notes or
tickets. Each crannog has its own `/work` and `/state`; the agent homes are
shared, but by the crannogs of all repositories
([ADR 0011](0011-agent-home.md)). A mount in `config.yml` needs a host
path that exists for everyone who uses the setup, and there is no
configuration outside the repository
([ADR 0023](0023-repository-configuration.md)).

## Decision

- **One directory per repository:** each repository has a
  [shared directory](../glossary.md#shared-directory),
  `~/.crannog/repositories/<id>/shared`, for its crannogs to share files.
  `CRANNOG_SHARED_DIR` names it for mounts.
- **Created by crannog, then left alone:** crannog creates it when it
  builds or rebuilds a crannog and never reads or writes in it
  ([ADR 0014](0014-host-stays-out-of-guest-writable-directories.md)).
  Destroying a crannog leaves it in place.
- **Mounted by the default preset** writable at `/shared`
  ([ADR 0026](0026-presets.md)). Other setups mount it where they want or
  not at all.
- **The agents' directory:** the managed instructions block
  ([ADR 0029](0029-managed-instructions-block.md)) tells agents that
  `/shared`, if it exists, belongs to them, to share files between the
  crannogs of the repository, and that it is not versioned. The block is
  the same in every crannog, so it cannot depend on the setup. What goes there is up to the
  agents and the user; crannog gives it no structure.

## Alternatives

- **A named volume per repository:** keeps the host out of the agents'
  files, but a volume cannot be mounted by two running crannogs
  ([ADR 0018](0018-volumes-and-repository-path.md)).
- **Mounts the user configures outside the repository:** any host
  directory would work, but it needs a configuration next to
  `.crannog/`, which ADR 0023 rejects.
- **Files in the agent home:** reachable by the crannogs of every
  repository.
- **A private git repository the agents clone and push through the
  proxy:** every crannog has its own copy that drifts apart, and agents
  push past the user.

## Consequences

- Several crannogs of a repository see the same files at once, and
  changes are visible on the host at once.
- The id of a repository follows the path of its git directory
  ([ADR 0021](0021-crannog-state-on-the-host.md)). After the repository is
  moved, its crannogs get a new, empty shared directory; the old one stays
  under the old id.
- A compromised agent can change the files other crannogs of the
  repository read, without the user's review, as with the agent home.
- Files there are written by agents and belong to the user on the host.
  Programs the user runs there on the host act on them: git, including a
  shell prompt that shows the git status, runs hooks and commands of a
  `.git` an agent created; an editor that opens the directory as a project
  reads its settings and tasks; saving or copying follows symlinks an agent
  placed; an agent on the host that reads them follows their instructions.
  Users read the files from inside a crannog, or on the host without
  running anything there.
