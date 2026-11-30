package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"

	"charm.land/fang/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/ui"
)

// --version prints crannog's version; help, completion and man work but
// are not in the command list, and version is no command. Each call of
// fang.Execute adds a man command to rootCmd, which all tests share; a
// second call would add a second one. So this test calls executeWithFang
// once and checks everything after that call.
func TestExecuteWithFang(t *testing.T) {
	var out bytes.Buffer
	resetFlags()
	t.Cleanup(resetFlags)
	rootCmd.SetOut(&out)
	rootCmd.SetArgs([]string{"--version"})
	require.NoError(t, executeWithFang(context.Background()))
	assert.Equal(t, "crannog version "+Version()+"\n", out.String())
	assert.Equal(t, "version", rootCmd.Flags().ShorthandLookup("v").Name)

	for _, name := range []string{"help", "completion", "man"} {
		c, _, err := rootCmd.Find([]string{name})
		if assert.NoError(t, err, name) && assert.Equal(t, name, c.Name()) {
			assert.True(t, c.Hidden, name)
		}
	}
	c, _, err := rootCmd.Find([]string{"version"})
	assert.True(t, err != nil || c == rootCmd, "no version command")
}

// Without a terminal, an error is its bare message; a declined question
// and Ctrl-C during a step are Aborted.
func TestPrintError(t *testing.T) {
	var out bytes.Buffer
	rootCmd.SetErr(&out)
	t.Cleanup(func() { rootCmd.SetErr(nil) })

	printError(&out, fang.Styles{}, errors.New("cannot check out x"))
	printError(&out, fang.Styles{}, fmt.Errorf("checkout: %w", ui.ErrDeclined))
	printError(&out, fang.Styles{}, fmt.Errorf("ending the sessions: %w", ui.ErrInterrupted))
	assert.Equal(t, "cannot check out x\nAborted.\nAborted.\n", out.String())
}

// fang capitalizes the first word of an error only if it is a plain word.
func TestCapitalize(t *testing.T) {
	assert.Equal(t, "Cannot check out x", capitalize("cannot check out x"))
	assert.Equal(t, `"nosuch" is not a local branch`, capitalize(`"nosuch" is not a local branch`))
	assert.Equal(t, "session.command is required", capitalize("session.command is required"))
	assert.Equal(t, "crannog-1 stopped", capitalize("crannog-1 stopped"))
}
