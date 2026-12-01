package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Flags of open that do not go together, and invalid ports, fail before
// anything runs.
func TestOpenFlags(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"open", "--zed", "--insecure"}, "[insecure zed] were all set"},
		{[]string{"open", "--zed", "--port", "8080"}, "[port zed] were all set"},
		{[]string{"open", "--mysql", "--postgres"}, "[mysql postgres] were all set"},
		{[]string{"open", "--mysql", "--insecure"}, "[insecure mysql] were all set"},
		{[]string{"open", "--postgres", "--zed"}, "[postgres zed] were all set"},
		{[]string{"open", "--mysql", "--port=0"}, "--port must be between 1 and 65535, not 0"},
		{[]string{"open", "--port=0"}, "--port must be between 1 and 65535, not 0"},
		{[]string{"open", "--port", "65536"}, "--port must be between 1 and 65535, not 65536"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			assert.ErrorContains(t, execute(t, tt.args...), tt.want)
		})
	}
}

// -cz sets --copy and --zed; -cip 8080 sets --copy, --insecure and
// --port.
func TestOpenShorthands(t *testing.T) {
	t.Cleanup(func() {
		openZed, openCopy, openInsecure, openPort = false, false, false, 0
		for _, c := range []string{"zed", "copy", "insecure", "port"} {
			openCmd.Flags().Lookup(c).Changed = false
		}
	})
	assert.NoError(t, openCmd.ParseFlags([]string{"-cz"}))
	assert.True(t, openCopy)
	assert.True(t, openZed)

	openZed, openCopy = false, false
	assert.NoError(t, openCmd.ParseFlags([]string{"-cip", "8080"}))
	assert.True(t, openCopy)
	assert.True(t, openInsecure)
	assert.Equal(t, 8080, openPort)
}
