# push

- **Status:** Implemented
- **Use cases:** [Let a coding agent work autonomously](../use-cases/autonomous-agent.md)
- **Decisions:** [0015](../decisions/0015-git-causeway.md), [0027](../decisions/0027-cli-commands.md), [0030](../decisions/0030-seatbelt.md), [0031](../decisions/0031-process-starts.md)

## Summary

Does what [merge](merge.md) does, then pushes the branch under its own
name where `git push` would push it: to its push remote, as in a fork, or
to the remote of its upstream.

## Usage

```sh
crannog push [branch]
```

`branch` is handled and completed like in [merge](merge.md).

## Behavior

1. Finds the remote, like `git push`: `branch.<b>.pushRemote`, else
   `remote.pushDefault`, else the upstream's `branch.<b>.remote`.

   Fails before anything changes without a push remote and without an
   upstream, or if the remote is not a configured remote (e.g. `.`).
   crannog never sets either. Like `git push` by default
   (`push.default=simple`), it also fails if the remote is the
   upstream's and the upstream (`branch.<b>.merge`) is not `b` itself,
   e.g. for a branch created from `origin/main`: the agent's work would
   land on `main`. Push such a branch with git itself.
2. Does [merge](merge.md).
3. Pushes: `git push --no-follow-tags --recurse-submodules=no <remote> refs/heads/<b>:refs/heads/<b>`,
   never with force, whatever branch is checked out and whatever
   `push.default` or `push.followTags` say.

The push uses the user's git configuration, ssh and credential helpers,
in [Seatbelt](seatbelt.md): they can read keys and credentials, but not
store a new host key in `~/.ssh/known_hosts` or new credentials. A first
push to a new host is done with git itself. A remote that is a local
path outside the places Seatbelt lets crannog write to fails, as does
anything else that has to write outside them, e.g. an ssh control socket
in `~/.ssh`.
