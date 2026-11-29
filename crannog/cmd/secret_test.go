package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Arguments and flags are checked before anything runs.
func TestSecretArgs(t *testing.T) {
	assert.ErrorContains(t, execute(t, "secret", "set"), "accepts between 1 and 2 arg(s)")
	assert.EqualError(t, execute(t, "secret", "set", "x", "feature/x"), "a branch needs --crannog (-c)")
	assert.EqualError(t, execute(t, "secret", "forget", "x", "feature/x", "-r"), "a branch needs --crannog (-c)")
	assert.ErrorContains(t, execute(t, "secret", "set", "x", "-g", "-r"), "if any flags in the group [global repository crannog] are set none of the others can be")
	assert.ErrorContains(t, execute(t, "secret", "forget", "x", "-c", "-a"), "none of the others can be")
	assert.ErrorContains(t, execute(t, "secret", "list", "a", "b"), "accepts at most 1 arg(s)")
}

func TestTrimNewline(t *testing.T) {
	assert.Equal(t, "token", trimNewline("token\n"))
	assert.Equal(t, "token", trimNewline("token\r\n"))
	assert.Equal(t, "token\n", trimNewline("token\n\n"), "one newline only")
	assert.Equal(t, "to\rken", trimNewline("to\rken"))
	assert.Equal(t, "", trimNewline("\n"))
}
