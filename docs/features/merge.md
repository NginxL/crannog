# merge

- **Status:** Implemented
- **Use cases:** [Let a coding agent work autonomously](../use-cases/autonomous-agent.md)
- **Decisions:** [0015](../decisions/0015-git-causeway.md), [0027](../decisions/0027-cli-commands.md), [0030](../decisions/0030-seatbelt.md), [0031](../decisions/0031-process-starts.md)

## Summary

Brings an agent's work home: fast-forwards a branch to the branch of the
same name in its running crannog. [push](push.md) also pushes it upstream.

## Usage

```sh
crannog merge [branch]
```

`branch` defaults to the checked-out branch and must be a local branch
with a running crannog. It completes to the start branches of the
repository's crannogs, running or not.

## Behavior

With `R` the crannog's remote, `crannog-<slug>`, and `b` the branch:

1. Fails if there is no crannog for `b`, `b` is not a local branch, or
   the crannog is not running (it has no remote then).
2. Fetches the crannog's branches, from its URL, without tags and
   submodules, and prunes the ones the crannog no longer has:
   `git fetch --no-tags --no-recurse-submodules --prune crannog::<slug> +refs/heads/*:refs/remotes/R/*`.
   Settings of the remote `R` play no part.
3. Fails if the crannog has no branch `b`.
4. Fast-forwards `b` to `refs/remotes/R/b`, unless `b` already contains
   it (`git merge-base --is-ancestor`), e.g. with commits of the user on
   top:
   - checked out in the current worktree:
     `git merge --ff-only --no-squash --no-autostash refs/remotes/R/b`,
     which also updates the files; the options keep
     `branch.<b>.mergeOptions` and `merge.autoStash` out;
   - otherwise only the branch moves:
     `git fetch --no-tags --no-recurse-submodules . refs/remotes/R/b:refs/heads/b`.
     git refuses if `b` is checked out in another worktree; run
     `crannog merge` there.

   Afterwards `refs/heads/b` must be at `refs/remotes/R/b`.
5. Says whether `b` moved (`✓ Fast-forwarded b abc1234..def5678`) or was
   up to date. git's own output appears in between.

Diverged branches are never merged: git refuses, `b` stays as it was, and
the user resolves it with git. Uncommitted changes in the worktree stay;
if the fast-forward would overwrite them, git refuses as well.

merge neither starts nor stops the crannog and does not repair other
crannogs.
