package crannog

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/testfs"
	"github.com/hettiger/crannog/internal/testgit"
)

// runningCrannog prepares the crannog of branch as if it ran: its remote
// exists, and its URL leads to a clone of the repository that stands in
// for the repository in the crannog. It returns the clone.
func (f *fixture) runningCrannog(branch string) (*target, string) {
	f.t.Helper()
	tg := f.existing(branch, defaultSetup(f.t))
	require.NoError(f.t, f.m.addRemote(tg.names))
	parent := f.t.TempDir()
	testgit.Git(f.t, parent, "clone", "-q", "--no-checkout", f.dir, "crannog")
	clone := filepath.Join(parent, "crannog")
	testgit.Git(f.t, clone, "switch", "-q", branch)
	testgit.Git(f.t, f.dir, "config", "url."+clone+".insteadOf", tg.names.URL)
	return tg, clone
}

// agentCommit commits a new file in dir, as the agent would in the crannog.
func agentCommit(t *testing.T, dir, name string) string {
	t.Helper()
	testgit.WriteFile(t, dir, name, name+"\n", 0o644)
	testgit.Git(t, dir, "add", name)
	testgit.Git(t, dir, "commit", "-q", "-m", name)
	return testgit.Git(t, dir, "rev-parse", "HEAD")
}

func TestMergeTheCheckedOutBranch(t *testing.T) {
	f := newFixture(t)
	_, clone := f.runningCrannog("main")
	head := agentCommit(t, clone, "agent")

	require.NoError(t, f.m.Merge(""), f.out.String())
	assert.Equal(t, head, testgit.Git(t, f.dir, "rev-parse", "HEAD"))
	assert.True(t, testfs.Exists(t, testfs.Root(t, f.dir), "agent"))
	assert.Contains(t, f.out.String(), "Fetched from the crannog of main")
	assert.Contains(t, f.out.String(), "✓ Fast-forwarded main ")

	f.out.Reset()
	require.NoError(t, f.m.Merge("main"), f.out.String())
	assert.Contains(t, f.out.String(), "main is up to date with its crannog")
}

// A branch that is not checked out moves; the worktree stays as it is.
func TestMergeABranchThatIsNotCheckedOut(t *testing.T) {
	f := newFixture(t)
	testgit.Git(t, f.dir, "branch", "feature/x")
	_, clone := f.runningCrannog("feature/x")
	head := agentCommit(t, clone, "agent")

	require.NoError(t, f.m.Merge("feature/x"), f.out.String())
	assert.Equal(t, head, testgit.Git(t, f.dir, "rev-parse", "refs/heads/feature/x"))
	assert.Equal(t, "main", testgit.Git(t, f.dir, "branch", "--show-current"))
	assert.False(t, testfs.Exists(t, testfs.Root(t, f.dir), "agent"))
}

// Diverged branches are never merged: the local branch stays.
func TestMergeOnlyFastForwards(t *testing.T) {
	f := newFixture(t)
	_, clone := f.runningCrannog("main")
	agentCommit(t, clone, "agent")
	local := agentCommit(t, f.dir, "local")

	assert.ErrorContains(t, f.m.Merge(""), "cannot fast-forward main")
	assert.Equal(t, local, testgit.Git(t, f.dir, "rev-parse", "HEAD"))
}

func TestMergeRefusals(t *testing.T) {
	t.Run("no crannog", func(t *testing.T) {
		f := newFixture(t)
		assert.ErrorContains(t, f.m.Merge(""), "there is no crannog for main")
	})
	t.Run("not running", func(t *testing.T) {
		f := newFixture(t)
		f.existing("main", defaultSetup(t))
		assert.ErrorContains(t, f.m.Merge(""), "the crannog of main is not running")
	})
	t.Run("not a local branch", func(t *testing.T) {
		f := newFixture(t)
		testgit.Git(t, f.dir, "branch", "gone")
		f.runningCrannog("gone")
		testgit.Git(t, f.dir, "branch", "-q", "-D", "gone")
		assert.ErrorContains(t, f.m.Merge("gone"), "gone is not a local branch")
	})
	t.Run("not in the crannog", func(t *testing.T) {
		f := newFixture(t)
		_, clone := f.runningCrannog("main")
		testgit.Git(t, clone, "switch", "-q", "-c", "renamed")
		testgit.Git(t, clone, "branch", "-q", "-D", "main")
		assert.ErrorContains(t, f.m.Merge(""), "the crannog of main has no branch main")
	})
}

func TestPush(t *testing.T) {
	f := newFixture(t)
	tg, clone := f.runningCrannog("main")
	head := agentCommit(t, clone, "agent")

	// Without an upstream nothing happens, not even the fetch.
	assert.ErrorContains(t, f.m.Push(""), "main has no upstream branch")
	assert.Empty(t, testgit.Git(t, f.dir, "for-each-ref", "refs/remotes/"+tg.names.Remote))

	parent := t.TempDir()
	testgit.Git(t, parent, "init", "--bare", "-q", "upstream.git")
	upstream := filepath.Join(parent, "upstream.git")
	testgit.Git(t, f.dir, "remote", "add", "origin", upstream)
	testgit.Git(t, f.dir, "config", "branch.main.remote", "origin")

	// Nor with an upstream of another name on the same remote.
	testgit.Git(t, f.dir, "config", "branch.main.merge", "refs/heads/trunk")
	assert.ErrorContains(t, f.m.Push(""), "not a branch of the same name")
	assert.Empty(t, testgit.Git(t, f.dir, "for-each-ref", "refs/remotes/"+tg.names.Remote))

	testgit.Git(t, f.dir, "config", "branch.main.merge", "refs/heads/main")

	require.NoError(t, f.m.Push(""), f.out.String())
	assert.Equal(t, head, testgit.Git(t, f.dir, "rev-parse", "HEAD"))
	assert.Equal(t, head, testgit.Git(t, upstream, "rev-parse", "refs/heads/main"))
	assert.Contains(t, f.out.String(), "✓ Pushed main to origin/main")
}
