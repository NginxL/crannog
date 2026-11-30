package ui

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// spinnerTerminal returns a Terminal whose spinner reads keys from the
// returned writer and draws nowhere.
func spinnerTerminal(t *testing.T) (Terminal, io.Writer) {
	r, w := io.Pipe()
	t.Cleanup(func() { _ = w.Close() })
	return Terminal{In: r, Out: io.Discard}, w
}

// ctrlC presses Ctrl-C after the spinner started.
func ctrlC(w io.Writer) {
	go func() {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte{3})
	}()
}

// Without Ctrl-C, Wait returns the action's result.
func TestWaitReturnsTheAction(t *testing.T) {
	term, _ := spinnerTerminal(t)
	assert.NoError(t, term.Wait("Creating", func(context.Context) error { return nil }))
	failed := errors.New("failed")
	assert.Equal(t, failed, term.Wait("Creating", func(context.Context) error { return failed }))
}

// Ctrl-C cancels the action's context; Wait returns ErrInterrupted once
// the action ended, also when it finished its work.
func TestWaitCtrlC(t *testing.T) {
	term, keys := spinnerTerminal(t)
	ctrlC(keys)
	assert.ErrorIs(t, term.Wait("Waiting", func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}), ErrInterrupted, "an action that reads its context")

	term, keys = spinnerTerminal(t)
	ctrlC(keys)
	finished := false
	assert.ErrorIs(t, term.Wait("Creating", func(context.Context) error {
		time.Sleep(400 * time.Millisecond)
		finished = true
		return nil
	}), ErrInterrupted, "an action that does not")
	assert.True(t, finished, "the action finished before Wait returned")

	term, keys = spinnerTerminal(t)
	ctrlC(keys)
	failed := errors.New("failed")
	assert.Equal(t, failed, term.Wait("Creating", func(context.Context) error {
		time.Sleep(400 * time.Millisecond)
		return failed
	}), "an action that failed says why")
}
