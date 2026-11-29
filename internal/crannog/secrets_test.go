package crannog

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/home"
	"github.com/hettiger/crannog/internal/keychain"
	"github.com/hettiger/crannog/internal/runtime"
	"github.com/hettiger/crannog/internal/secret"
	"github.com/hettiger/crannog/internal/testfs"
)

const otherRepoID = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"

// value returns a value function for SetSecret that records whether it
// was called.
func value(v string, called *bool) func() (string, error) {
	return func() (string, error) {
		*called = true
		return v, nil
	}
}

// set sets a secret through SetSecret.
func (f *fixture) set(name string, kind secret.Kind, branch, v string) {
	f.t.Helper()
	var called bool
	require.NoError(f.t, f.m.SetSecret(name, kind, branch, value(v, &called)), f.out.String())
}

// running starts the containers of a crannog in the fake runtime.
func (f *fixture) running(tg *target) {
	f.rt.containers[tg.names.Proxy].State = runtime.StateRunning
	f.rt.containers[tg.names.Container].State = runtime.StateRunning
}

func (f *fixture) proxySecrets(tg *target) map[string]string {
	return f.rt.secrets[tg.names.Proxy]
}

// A proxy that starts gets the secrets of its crannog, each from the most
// specific level, before the crannog starts.
func TestStartGivesTheProxyItsSecrets(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	tg := f.existing("main", defaultSetup(t))
	f.existing("feature/x", defaultSetup(t))
	f.set("github-token", secret.Global, "", "global-gh")
	f.set("github-token", secret.Repository, "", "repo-gh")
	f.set("npm-token", secret.Global, "", "global-npm")
	f.set("stripe-key", secret.Crannog, "main", "crannog-stripe")
	f.set("other", secret.Crannog, "feature/x", "not for main")
	f.rt.calls = nil

	f.rt.execHook = func(name string, args []string) error {
		if name == tg.names.Proxy && len(args) > 2 && args[2] == pruneSecretsScript {
			assert.Equal(t, runtime.StateStopped, f.rt.containers[tg.names.Container].State, "before the crannog starts")
		}
		return nil
	}
	code, err := f.m.Checkout("", []string{"true"})
	require.NoError(t, err, f.out.String())
	assert.Equal(t, 0, code)
	assert.Equal(t, map[string]string{
		"github-token": "repo-gh",
		"npm-token":    "global-npm",
		"stripe-key":   "crannog-stripe",
	}, f.proxySecrets(tg))
}

// Without crannog's keychain, starting runs nothing for secrets.
func TestStartWithoutKeychain(t *testing.T) {
	f := newFixture(t)
	stubHelper(t)
	tg := f.existing("main", defaultSetup(t))
	_, err := f.m.Checkout("", []string{"true"})
	require.NoError(t, err, f.out.String())
	assert.Nil(t, f.proxySecrets(tg))
	for _, c := range f.rt.calls {
		assert.NotContains(t, c, pruneSecretsScript)
	}
	assert.Equal(t, 0, f.kc.created)
}

func TestSetSecretCreatesTheKeychain(t *testing.T) {
	f := newFixture(t)
	f.set("github-token", secret.Global, "", "v1")
	assert.Equal(t, 1, f.kc.created)
	assert.Contains(t, f.out.String(), "Created crannog's keychain "+f.m.CrannogHome.Abs(home.SecretsKeychain)+"; its password is kept in your login keychain.")
	assert.Contains(t, f.out.String(), "github-token is set globally.")
	assert.Equal(t, "v1", f.kc.items[keychain.Item{Service: "crannog global", Account: "github-token"}])

	f.out.Reset()
	f.set("github-token", secret.Global, "", "v2")
	assert.Equal(t, 1, f.kc.created, "created once")
	assert.NotContains(t, f.out.String(), "Created")
	assert.Equal(t, "v2", f.kc.items[keychain.Item{Service: "crannog global", Account: "github-token"}])
}

// Every check runs before the value is read.
func TestSetSecretChecksBeforeReadingTheValue(t *testing.T) {
	f := newFixture(t)
	var called bool
	assert.ErrorContains(t, f.m.SetSecret("../x", secret.Global, "", value("v", &called)), "cannot name a secret")
	assert.ErrorContains(t, f.m.SetSecret("x", secret.Crannog, "main", value("v", &called)), "there is no crannog for main")
	f.kc.noLogin = true
	assert.ErrorIs(t, f.m.SetSecret("x", secret.Global, "", value("v", &called)), keychain.ErrNoLoginItem)
	assert.False(t, called)

	f.kc.noLogin = false
	assert.EqualError(t, f.m.SetSecret("x", secret.Global, "", value("", &called)), "the value is empty")
	assert.True(t, called)
	assert.Empty(t, f.kc.items)

	m := *f.m
	m.Repo = nil
	m.repoErr = errors.New("not in a git worktree: x")
	assert.EqualError(t, m.SetSecret("x", secret.Repository, "", value("v", &called)), "not in a git worktree: x")
	require.NoError(t, m.SetSecret("x", secret.Global, "", value("v", &called)), "global works outside a repository")
}

func TestSetSecretLevels(t *testing.T) {
	f := newFixture(t)
	f.existing("main", defaultSetup(t))
	repo := f.m.repoDisplay(f.m.Repo.ID)

	f.set("a", secret.Repository, "", "r")
	assert.Contains(t, f.out.String(), "a is set for "+repo+".")
	f.set("a", secret.Crannog, "", "c")
	assert.Contains(t, f.out.String(), "a is set for the crannog of main.")

	tg := f.target("main")
	assert.Equal(t, "r", f.kc.items[keychain.Item{Service: secret.RepositoryLevel(f.m.Repo.ID).Service(), Account: "a"}])
	assert.Equal(t, "c", f.kc.items[keychain.Item{Service: secret.CrannogLevel(f.m.Repo.ID, tg.names.Slug).Service(), Account: "a"}])
	assert.Equal(t, "a ("+repo+", main)", f.kc.labels[keychain.Item{Service: secret.CrannogLevel(f.m.Repo.ID, tg.names.Slug).Service(), Account: "a"}])
	assert.Equal(t, f.m.Repo.CommonDir+"\n", testfs.ReadFile(t, f.m.CrannogHome.Root, filepath.Join(home.RepositoryPath(f.m.Repo.ID), home.PathFile)),
		"the repository's path is recorded, to name it later")
}

// A secret set globally reaches the running proxies that use the global
// level, not those a more specific level overrides, and says where.
func TestSetSecretUpdatesRunningProxies(t *testing.T) {
	f := newFixture(t)
	main := f.existing("main", defaultSetup(t))
	feature := f.existing("feature/x", defaultSetup(t))
	stopped := f.existing("stopped", defaultSetup(t))
	f.set("github-token", secret.Crannog, "main", "main-gh")
	f.running(main)
	f.running(feature)
	f.out.Reset()

	f.set("github-token", secret.Global, "", "global-gh")
	repo := f.m.repoDisplay(f.m.Repo.ID)
	assert.Contains(t, f.out.String(), "Overridden in:\n  "+repo+", main (crannog)\n")
	assert.Contains(t, f.out.String(), "Updated the running proxy:\n  "+repo+", feature/x\n")
	assert.Equal(t, map[string]string{"github-token": "global-gh"}, f.proxySecrets(feature))
	assert.Nil(t, f.proxySecrets(main), "main uses its own level")
	assert.Nil(t, f.proxySecrets(stopped), "a stopped proxy gets its secrets when it starts")
}

func TestForgetSecret(t *testing.T) {
	f := newFixture(t)
	main := f.existing("main", defaultSetup(t))
	f.set("github-token", secret.Global, "", "global-gh")
	f.set("github-token", secret.Repository, "", "repo-gh")
	f.running(main)
	f.out.Reset()
	repo := f.m.repoDisplay(f.m.Repo.ID)

	require.NoError(t, f.m.ForgetSecret("github-token", []secret.Kind{secret.Repository}, ""))
	assert.Contains(t, f.out.String(), "github-token is forgotten for "+repo+".\nThe crannogs of "+repo+" now use the global github-token.\n")
	assert.Equal(t, map[string]string{"github-token": "global-gh"}, f.proxySecrets(main))

	assert.EqualError(t, f.m.ForgetSecret("github-token", []secret.Kind{secret.Repository}, ""), "github-token is not set for "+repo)

	// Everywhere here: global, the repository and the crannog.
	f.set("github-token", secret.Crannog, "", "main-gh")
	f.out.Reset()
	require.NoError(t, f.m.ForgetSecret("github-token", nil, ""))
	assert.Contains(t, f.out.String(), "github-token is forgotten globally and for the crannog of main.")
	assert.Empty(t, f.kc.items)
	assert.Empty(t, f.proxySecrets(main))
	assert.EqualError(t, f.m.ForgetSecret("github-token", nil, ""),
		"github-token is not set globally, for "+repo+" or for the crannog of main")
}

func TestSecretsList(t *testing.T) {
	f := newFixture(t)
	f.existing("main", defaultSetup(t))
	f.existing("feature/x", defaultSetup(t))
	uses, orphaned, err := f.m.Secrets("", false)
	require.NoError(t, err)
	assert.Empty(t, uses, "no keychain, no secrets")
	assert.Empty(t, orphaned)

	f.set("github-token", secret.Global, "", "g")
	f.set("github-token", secret.Repository, "", "r")
	f.set("github-token", secret.Crannog, "", "c")
	f.set("npm-token", secret.Global, "", "n")
	f.set("stripe-key", secret.Repository, "", "s")
	f.set("x-only", secret.Crannog, "feature/x", "x")
	// A repository crannog no longer knows of.
	require.NoError(t, f.kc.Set(secret.RepositoryLevel(otherRepoID).Service(), "lost", "lost", "v"))

	uses, orphaned, err = f.m.Secrets("", false)
	require.NoError(t, err)
	assert.Equal(t, []SecretUse{
		{Name: "github-token", Used: secret.Crannog, Also: []secret.Kind{secret.Repository, secret.Global}},
		{Name: "npm-token", Used: secret.Global},
		{Name: "stripe-key", Used: secret.Repository},
	}, uses)
	assert.Equal(t, []string{"lost"}, orphaned)

	uses, _, err = f.m.Secrets("feature/x", true)
	require.NoError(t, err)
	assert.Equal(t, []SecretUse{
		{Name: "github-token", Used: secret.Repository, Also: []secret.Kind{secret.Global}},
		{Name: "npm-token", Used: secret.Global},
		{Name: "stripe-key", Used: secret.Repository},
		{Name: "x-only", Used: secret.Crannog},
	}, uses)

	_, _, err = f.m.Secrets("nope", true)
	assert.ErrorContains(t, err, "there is no crannog for nope")
}

func TestSecretPlaces(t *testing.T) {
	f := newFixture(t)
	f.existing("main", defaultSetup(t))
	f.set("github-token", secret.Crannog, "main", "c")
	f.set("github-token", secret.Global, "", "g")
	f.set("github-token", secret.Repository, "", "r")
	require.NoError(t, f.kc.Set(secret.RepositoryLevel(otherRepoID).Service(), "github-token", "x", "v"))
	repo := f.m.repoDisplay(f.m.Repo.ID)

	places, err := f.m.SecretPlaces("github-token")
	require.NoError(t, err)
	assert.Equal(t, []SecretPlace{
		{Kind: secret.Global},
		{Kind: secret.Repository, Where: repo},
		{Kind: secret.Repository, Where: "repository fedcba98", Missing: true},
		{Kind: secret.Crannog, Where: repo + ", main"},
	}, places)

	_, err = f.m.SecretPlaces("nope")
	assert.EqualError(t, err, "nope is not set")
}

// destroy deletes the crannog's own secrets, not those of other levels.
func TestDestroyForgetsTheCrannogSecrets(t *testing.T) {
	f := newFixture(t)
	f.existing("main", defaultSetup(t))
	f.existing("feature/x", defaultSetup(t))
	f.set("a", secret.Crannog, "main", "main-a")
	f.set("a", secret.Crannog, "feature/x", "x-a")
	f.set("a", secret.Repository, "", "r")
	f.m.UI.Yes = true

	require.NoError(t, f.m.Destroy("main"), f.out.String())
	assert.Len(t, f.kc.items, 2, "feature/x and the repository keep theirs")
	_, ok := f.kc.items[keychain.Item{Service: secret.CrannogLevel(f.m.Repo.ID, f.target("main").names.Slug).Service(), Account: "a"}]
	assert.False(t, ok)
}

// A proxy an older crannog created has no tmpfs: crannog writes no
// secrets there and says how to rebuild it.
func TestOldProxyWithoutTmpfs(t *testing.T) {
	f := newFixture(t)
	tg := f.existing("main", defaultSetup(t))
	spec := f.rt.specs[tg.names.Proxy]
	spec.Tmpfs = nil
	f.rt.specs[tg.names.Proxy] = spec
	f.running(tg)

	var called bool
	err := f.m.SetSecret("a", secret.Global, "", value("v", &called))
	assert.ErrorContains(t, err, "not every running proxy could be updated")
	assert.ErrorContains(t, err, "the proxy of the crannog of main has no tmpfs for secrets at /etc/iron-proxy/secrets: an older crannog created it; crannog apply main rebuilds it")
	assert.Nil(t, f.proxySecrets(tg))
	assert.Equal(t, "v", f.kc.items[keychain.Item{Service: "crannog global", Account: "a"}], "the secret is set anyway")
}

// Containers created by an older crannog are rebuilt, also with an
// unchanged setup.
func TestOlderContainersAreRebuilt(t *testing.T) {
	f := newFixture(t)
	tg := f.existing("main", defaultSetup(t))
	assert.Equal(t, []string{secretsDirInProxy}, f.rt.specs[tg.names.Proxy].Tmpfs)
	version, err := tg.dir.ContainersVersion()
	require.NoError(t, err)
	assert.Equal(t, containersVersion, version)

	require.NoError(t, tg.dir.WriteContainersVersion(""))
	require.NoError(t, f.m.Apply(""))
	assert.Contains(t, f.out.String(), "The crannog of main was created by an older crannog; it is rebuilt.")
	assert.Contains(t, f.rt.calls, "delete "+tg.names.Container+" "+tg.names.Proxy)
	version, err = tg.dir.ContainersVersion()
	require.NoError(t, err)
	assert.Equal(t, containersVersion, version)
}

// apply gives a running proxy its secrets again.
func TestApplyGivesTheProxyItsSecrets(t *testing.T) {
	f := newFixture(t)
	tg := f.existing("main", defaultSetup(t))
	f.set("a", secret.Global, "", "v")
	f.running(tg)
	// A running session keeps self-repair from stopping the crannog.
	sess, _, err := tg.dir.registerSession("true", false)
	require.NoError(t, err)
	defer sess.Unlock()
	delete(f.rt.secrets, tg.names.Proxy)

	require.NoError(t, f.m.Apply(""))
	assert.Contains(t, f.out.String(), "is up to date")
	assert.Contains(t, f.out.String(), "Gave the proxy of the crannog of main its secrets.")
	assert.Equal(t, map[string]string{"a": "v"}, f.proxySecrets(tg))
}

func TestRepoDisplay(t *testing.T) {
	f := newFixture(t)
	assert.Equal(t, "repository fedcba98", f.m.repoDisplay(otherRepoID))
	assert.False(t, f.m.repoExists(otherRepoID))
	assert.True(t, f.m.repoExists(f.m.Repo.ID))

	r, err := f.m.CrannogHome.OpenDir(home.RepositoryPath(otherRepoID), true)
	require.NoError(t, err)
	defer r.Close()
	testfs.WriteFile(t, r, home.PathFile, filepath.Join(f.m.UserHome, "code", "shop", ".git")+"\n", 0o644)
	assert.Equal(t, filepath.Join("~", "code", "shop"), f.m.repoDisplay(otherRepoID))
	assert.False(t, f.m.repoExists(otherRepoID), "the recorded directory is gone")
}
