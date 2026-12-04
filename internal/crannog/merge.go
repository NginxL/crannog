package crannog

import (
	"fmt"

	"github.com/hettiger/crannog/internal/git"
	"github.com/hettiger/crannog/internal/ui"
)

// Merge fetches the branches of the running crannog of a start branch and
// fast-forwards the local start branch to the crannog's branch of the
// same name (crannog merge). It never creates a merge commit.
func (m *Manager) Merge(branchArg string) error {
	t, err := m.mergeTarget(branchArg)
	if err != nil {
		return err
	}
	return m.merge(t)
}

// Push merges like Merge, then pushes the start branch where git push
// would push it: under its own name to its push remote or the remote of its
// upstream (crannog push). A branch without either, or whose upstream on
// that remote has another name, fails before anything changes.
func (m *Manager) Push(branchArg string) error {
	t, err := m.mergeTarget(branchArg)
	if err != nil {
		return err
	}
	remote, err := git.PushRemote(m.Repo.Dir, t.branch)
	if err != nil {
		return err
	}
	if err := m.merge(t); err != nil {
		return err
	}
	destination := remote + "/" + t.branch
	return m.UI.StepWithOutput("Pushing "+ui.Branch(t.branch)+" to "+destination, "Pushed "+ui.Branch(t.branch)+" to "+destination, func() error {
		return git.PushBranch(m.Repo.Dir, t.branch, m.UI.Out)
	})
}

// mergeTarget returns the crannog of a start branch that is a local branch
// and whose crannog runs: only then is there a remote to fetch.
func (m *Manager) mergeTarget(branchArg string) (*target, error) {
	t, err := m.crannogOf(branchArg)
	if err != nil {
		return nil, err
	}
	ok, err := git.HasBranch(m.Repo.Dir, t.branch)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s is not a local branch", t.branch)
	}
	url, err := m.remoteURL(t.names.Remote)
	if err != nil {
		return nil, err
	}
	if url != t.names.URL {
		return nil, errNotRunning(t.branch, "")
	}
	return t, nil
}

// merge fetches from the crannog and fast-forwards the start branch to the
// crannog's branch of the same name.
func (m *Manager) merge(t *target) error {
	dir, remote, b := m.Repo.Dir, t.names.Remote, t.branch
	if err := m.UI.StepWithOutput("Fetching from the crannog of "+ui.Branch(b), "Fetched from the crannog of "+ui.Branch(b), func() error {
		return git.FetchFromCrannog(dir, remote, t.names.URL, m.UI.Out)
	}); err != nil {
		return err
	}
	ok, err := git.HasRemoteBranch(dir, remote, b)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("the crannog of %s has no branch %s", b, b)
	}
	before, err := git.BranchCommit(dir, b)
	if err != nil {
		return err
	}
	if err := git.FastForward(dir, remote, b, m.UI.Out); err != nil {
		return fmt.Errorf("cannot fast-forward %s to %s/%s: %w", b, remote, b, err)
	}
	after, err := git.BranchCommit(dir, b)
	if err != nil {
		return err
	}
	if before == after {
		m.UI.Info("%s is up to date with its crannog", ui.Branch(b))
		return nil
	}
	m.UI.Done("Fast-forwarded %s %s", ui.Branch(b), ui.Dim(before+".."+after))
	return nil
}
