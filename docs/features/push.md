# push

- **Status:** Implemented
- **Use cases:** [Let a coding agent work autonomously](../use-cases/autonomous-agent.md)
- **Decisions:** [0015](../decisions/0015-git-causeway.md), [0027](../decisions/0027-cli-commands.md), [0030](../decisions/0030-seatbelt.md), [0031](../decisions/0031-process-starts.md)

## Summary

Does what [merge](merge.md) does, then pushes the branch to its upstream.

## Usage

```sh
crannog push [branch]
```

`branch` is handled and completed like in [merge](merge.md).

## Behavior

1. Reads the upstream of `b`: the remote from `branch.<b>.remote` and the
   branch on it from `branch.<b>.merge`. Fails before anything changes if
   either is missing, the remote is not a configured remote (e.g. `.`)
   or the upstream is not a branch. crannog never sets an upstream.
2. Does [merge](merge.md).
3. Pushes: `git push --no-follow-tags --recurse-submodules=no <remote> refs/heads/<b>:<merge>`,
   never with force, whatever branch is checked out and whatever
   `push.default` or `push.followTags` say.

The push uses the user's git configuration, ssh and credential helpers,
in [Seatbelt](seatbelt.md): they can read keys and credentials, but not
store a new host key in `~/.ssh/known_hosts` or new credentials. A first
push to a new host is done with git itself. An upstream that is a local
path outside the places Seatbelt lets crannog write to fails, as does
anything else that has to write outside them, e.g. an ssh control socket
in `~/.ssh`.
