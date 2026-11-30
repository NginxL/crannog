package ui

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Without a terminal, messages keep their symbols and lose their colors.
func TestMessages(t *testing.T) {
	var out bytes.Buffer
	u := &UI{Prompter: &Fake{}, Out: &out}
	u.Header("main", ".crannog/ from preset default")
	u.Done("%s is set", Bold("github-token"))
	u.Warn("Overridden in")
	u.Items("~/code/acme/shop (repository)")
	u.Info("No crannogs here. Start one with %s", Command("crannog checkout"))
	u.Running("%s runs in the background", Branch("main"))
	u.Commands([2]string{"stop", Command("crannog stop main")}, [2]string{"connect", Command("crannog ssh main") + "\n" + Dim("or ssh x")})
	assert.Equal(t, "main · .crannog/ from preset default\n\n"+
		"✓ github-token is set\n"+
		"! Overridden in\n"+
		"    ~/code/acme/shop (repository)\n"+
		"No crannogs here. Start one with crannog checkout\n"+
		"● main runs in the background\n"+
		"  stop     crannog stop main\n"+
		"  connect  crannog ssh main\n"+
		"           or ssh x\n", out.String())
}

// A long message wraps at the terminal's width, its further lines under
// its text.
func TestWrap(t *testing.T) {
	var out bytes.Buffer
	u := &UI{Out: &out}
	u.output()
	u.out.width = 30
	u.Warn("git user.email is not set for this repository")
	assert.Equal(t, "! git user.email is not set\n  for this repository\n", out.String())
}

// Without a terminal, a step prints › before and ✓ after its action, and
// nothing after a failure.
func TestStepWithoutTerminal(t *testing.T) {
	var out bytes.Buffer
	u := &UI{Prompter: &Fake{}, Out: &out}
	assert.NoError(t, u.Step("Creating the crannog", "Created the crannog", func(context.Context) error {
		u.Warn("inside")
		return nil
	}))
	assert.Error(t, u.Step("Starting the crannog", "Started the crannog", func(context.Context) error {
		return errors.New("failed")
	}))
	assert.Equal(t, "› Creating the crannog\n! inside\n✓ Created the crannog\n› Starting the crannog\n", out.String())
}

// In a terminal, the spinner shows a step; what it prints follows its
// line, and a step within it prints like one without a terminal.
func TestStepInATerminal(t *testing.T) {
	var out bytes.Buffer
	f := &Fake{Terminal: true}
	u := &UI{Prompter: f, Out: &out}
	assert.NoError(t, u.Step("Starting the crannog", "Started the crannog", func(context.Context) error {
		u.Done("Gave the proxy its secrets")
		return u.Step("Reloading the proxy", "Reloaded the proxy", func(context.Context) error { return nil })
	}))
	assert.Equal(t, []string{"Starting the crannog"}, f.Waited)
	assert.Equal(t, "✓ Started the crannog\n✓ Gave the proxy its secrets\n› Reloading the proxy\n✓ Reloaded the proxy\n", out.String())
	assert.Same(t, &out, u.Out, "Out is restored")
}

// A step's error comes back unchanged, e.g. ErrInterrupted after Ctrl-C,
// without its done line.
func TestStepError(t *testing.T) {
	var out bytes.Buffer
	u := &UI{Prompter: &Fake{Terminal: true, WaitErr: ErrInterrupted}, Out: &out}
	assert.ErrorIs(t, u.Step("Creating the crannog", "Created the crannog", func(context.Context) error { return nil }), ErrInterrupted)
	assert.Empty(t, out.String())
}

// A table cell shows the status with a symbol.
func TestStatus(t *testing.T) {
	var out bytes.Buffer
	u := &UI{Out: &out}
	u.Info("%s %s %s", Status("running"), Status("stopped"), Status("containers missing"))
	assert.Equal(t, "● running ○ stopped ▲ containers missing\n", out.String())
}

// wrap breaks at spaces only, so that a name with hyphens stays whole,
// and keeps a word longer than the width.
func TestWrapKeepsWords(t *testing.T) {
	assert.Equal(t, "Pulling\ndocker.io/ironsh/iron-proxy:0.61.0\nnow", wrap("Pulling docker.io/ironsh/iron-proxy:0.61.0 now", 25))
	assert.Equal(t, "a b c", wrap("a b c", 0), "no terminal")
}

// Text after a part styled on its own keeps the message's style.
func TestRestyle(t *testing.T) {
	warn := fg(colors().warn)
	s := restyle(warn, "lost in "+Bold("main")+" now")
	prefix := strings.TrimSuffix(warn.Render("x"), "x\x1b[m")
	assert.Contains(t, s, "\x1b[m"+prefix+" now")
}

// A table has its columns two spaces apart and no spaces at the end of a
// line.
func TestTable(t *testing.T) {
	tb := NewTable("BRANCH", "STATUS", "SSH HOST")
	tb.Row("main", "running", "crannog-1")
	tb.Row("feature/x", "stopped", "")
	var out bytes.Buffer
	u := &UI{Out: &out}
	u.Info("%s", tb)
	assert.Equal(t, "BRANCH     STATUS   SSH HOST\nmain       running  crannog-1\nfeature/x  stopped\n", out.String())
}
