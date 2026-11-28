package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Flags of ssh that do not go together fail before anything runs.
func TestCheckSSHFlags(t *testing.T) {
	assert.NoError(t, checkSSHFlags(false, false, []string{"ls"}))
	assert.NoError(t, checkSSHFlags(true, true, nil))
	assert.EqualError(t, checkSSHFlags(true, false, []string{"ls"}), "--host, --path and --hostpath take no command after --")
	assert.EqualError(t, checkSSHFlags(false, true, nil), "--copy needs --host, --path or --hostpath")
	assert.EqualError(t, execute(t, "ssh", "--copy"), "--copy needs --host, --path or --hostpath", "checked before anything runs")
}

// -H, -p and both together, -Hp or --hostpath, print host, path and
// <host>:<path>.
func TestSSHAddress(t *testing.T) {
	assert.Equal(t, "crannog-1", sshAddress("crannog-1", "/work/a", true, false))
	assert.Equal(t, "/work/a", sshAddress("crannog-1", "/work/a", false, true))
	assert.Equal(t, "crannog-1:/work/a", sshAddress("crannog-1", "/work/a", true, true))
}

// -cHp sets --copy, --host and --path; -h stays help.
func TestSSHShorthands(t *testing.T) {
	assert.NoError(t, sshCmd.ParseFlags([]string{"-cHp"}))
	t.Cleanup(func() {
		sshHost, sshPath, sshCopy = false, false, false
		for _, c := range []string{"host", "path", "copy"} {
			sshCmd.Flags().Lookup(c).Changed = false
		}
	})
	assert.True(t, sshCopy)
	assert.True(t, sshHost)
	assert.True(t, sshPath)
	assert.Equal(t, "help", sshCmd.Flags().ShorthandLookup("h").Name)
}
