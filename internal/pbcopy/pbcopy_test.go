package pbcopy

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/testfs"
)

// fakePbcopy makes pbcopy a script that runs script.
func fakePbcopy(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	testfs.WriteFile(t, testfs.Root(t, dir), "pbcopy", "#!/bin/sh\n"+script+"\n", 0o755)
	saved := program
	program = filepath.Join(dir, "pbcopy")
	t.Cleanup(func() { program = saved })
	return dir
}

func TestCopy(t *testing.T) {
	dir := fakePbcopy(t, `cat >"$(dirname "$0")/clipboard"`)
	require.NoError(t, Copy("crannog-1:/work/my app"))
	assert.Equal(t, "crannog-1:/work/my app", testfs.ReadFile(t, testfs.Root(t, dir), "clipboard"), "the text as is, without a newline")

	fakePbcopy(t, `echo "no pasteboard" >&2; exit 1`)
	assert.EqualError(t, Copy("x"), "cannot copy to the clipboard: no pasteboard")
}

// Tests never run a program outside the temporary directory, like the
// real pbcopy.
func TestPbcopyOutsideTheTempDirIsRefused(t *testing.T) {
	saved := program
	program = "/bin/sh"
	t.Cleanup(func() { program = saved })
	assert.ErrorContains(t, Copy("x"), "tests must run a fake pbcopy in a temporary directory, not /bin/sh")
}
