# push

- **Status:** Implemented
- **Use cases:** [Let a coding agent work autonomously](../use-cases/autonomous-agent.md)
- **Decisions:** [0015](../decisions/0015-git-causeway.md), [0027](../decisions/0027-cli-commands.md), [0030](../decisions/0030-seatbelt.md), [0031](../decisions/0031-process-starts.md)

## Summary

Does what [merge](merge.md) does, then pushes the branch where `git push`
would push it: to its push remote, as in a fork, or to its upstream.

## Usage

```sh
crannog push [branch]
```

`branch` is handled and completed like in [merge](merge.md).

## Behavior

1. Finds the destination, like `git push`:
   - the remote: `branch.<b>.pushRemote`, else `remote.pushDefault`, else
     the upstream's `branch.<b>.remote`;
   - the branch on it: the upstream's `branch.<b>.merge` if the remote is
     the upstream's, else `refs/heads/<b>`, e.g. in a fork.

   Fails before anything changes without a push remote and without an
   upstream, if the remote is not a configured remote (e.g. `.`) or the
   upstream is not a branch. crannog never sets either.
2. Does [merge](merge.md).
3. Pushes: `git push --no-follow-tags --recurse-submodules=no <remote> refs/heads/<b>:<branch on it>`,
   never with force, whatever branch is checked out and whatever
   `push.default` or `push.followTags` say.

The push uses the user's git configuration, ssh and credential helpers,
in [Seatbelt](seatbelt.md): they can read keys and credentials, but not
store a new host key in `~/.ssh/known_hosts` or new credentials. A first
push to a new host is done with git itself. A remote that is a local
path outside the places Seatbelt lets crannog write to fails, as does
anything else that has to write outside them, e.g. an ssh control socket
in `~/.ssh`.
