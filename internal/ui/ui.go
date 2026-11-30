// Package ui talks with the user: it asks questions (confirmations,
// setup approvals, pickers (ADR 0027), the values of secrets) and prints
// crannog's messages through a few building blocks, so that every
// command looks alike (ADR 0034).
package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/huh/v2/spinner"
	"charm.land/lipgloss/v2"
	"golang.org/x/term"
)

// ErrDeclined is returned when the user answers no.
var ErrDeclined = errors.New("declined")

// ErrInterrupted is returned when the user pressed Ctrl-C during a step.
var ErrInterrupted = errors.New("interrupted")

// Prompter asks yes/no questions and lets the user pick.
type Prompter interface {
	// Interactive reports whether crannog may ask questions: stdin and
	// stdout are terminals.
	Interactive() bool
	Ask(question string) (bool, error)
	Pick(title string, options []string) (string, error)
	// Wait shows title while action runs. Ctrl-C cancels the action's
	// context and is ErrInterrupted once the action ended.
	Wait(title string, action func(context.Context) error) error
}

// UI asks questions and prints messages.
type UI struct {
	Prompter
	// Out receives crannog's messages; stdout stays the session's.
	Out io.Writer
	// Yes answers confirmations with yes (--yes).
	Yes bool

	outOnce sync.Once
	out     output
	inStep  bool
}

// AskConfirmation asks a confirmation. --yes answers it; without a
// terminal and without --yes it is an error.
func (u *UI) AskConfirmation(question string) error {
	if u.Yes {
		return nil
	}
	if !u.Interactive() {
		return fmt.Errorf("confirmation needed (%s); pass --yes or run in a terminal", question)
	}
	ok, err := u.Ask(question)
	if err != nil {
		return err
	}
	if !ok {
		return ErrDeclined
	}
	return nil
}

// AskSetupApproval asks for a setup approval. --yes never answers it;
// without a terminal it is an error.
func (u *UI) AskSetupApproval(question string) error {
	if !u.Interactive() {
		return errors.New("the setup needs your approval; run crannog in a terminal (--yes does not approve setups)")
	}
	ok, err := u.Ask(question)
	if err != nil {
		return err
	}
	if !ok {
		return ErrDeclined
	}
	return nil
}

// PickOne lets the user pick one of options; without a terminal it is an
// error naming what is missing.
func (u *UI) PickOne(title, missing string, options []string) (string, error) {
	if !u.Interactive() {
		return "", fmt.Errorf("%s is missing (no terminal to pick one)", missing)
	}
	return u.Pick(title, options)
}

// maxSecretInput bounds what AskSecret reads from a pipe.
const maxSecretInput = 1 << 20

// AskSecret asks for the value of the secret name without showing it.
// From a pipe, it reads the value from stdin, without one trailing
// newline.
func (u *UI) AskSecret(name string) (string, error) {
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		fmt.Fprintf(u.Out, "Value of %s: ", name)
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(u.Out)
		if errors.Is(err, io.EOF) {
			// Ctrl-D on an empty line: no value.
			return "", nil
		}
		return string(b), err
	}
	b, err := io.ReadAll(io.LimitReader(os.Stdin, maxSecretInput+1))
	if err != nil {
		return "", err
	}
	if len(b) > maxSecretInput {
		return "", errors.New("the value on stdin is too large")
	}
	return trimNewline(string(b)), nil
}

// trimNewline removes one trailing newline, \n or \r\n.
func trimNewline(s string) string {
	if t, ok := strings.CutSuffix(s, "\n"); ok {
		return strings.TrimSuffix(t, "\r")
	}
	return s
}

// Terminal asks questions on the terminal with huh.
type Terminal struct {
	// In and Out replace stdin and stdout for the spinner, in tests.
	In  io.Reader
	Out io.Writer
}

// Interactive reports whether stdin and stdout are terminals and crannog
// runs in the terminal's foreground: a job in the background that reads
// from or sets up the terminal is stopped.
func (Terminal) Interactive() bool {
	return IsTerminal(os.Stdin) && IsTerminal(os.Stdout) && foreground(os.Stdin)
}

// foreground reports whether crannog's process group is the foreground
// process group of the terminal f.
func foreground(f *os.File) bool {
	var pgrp int32
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(syscall.TIOCGPGRP), uintptr(unsafe.Pointer(&pgrp)))
	return errno == 0 && int(pgrp) == syscall.Getpgrp()
}

// IsTerminal reports whether f, a reader or writer, is a terminal.
func IsTerminal(f any) bool {
	fd, ok := f.(interface{ Fd() uintptr })
	return ok && term.IsTerminal(int(fd.Fd()))
}

func (Terminal) Ask(question string) (bool, error) {
	var ok bool
	err := huh.NewConfirm().Title(question).Affirmative("Yes").Negative("No").Value(&ok).Run()
	if errors.Is(err, huh.ErrUserAborted) {
		return false, ErrDeclined
	}
	return ok, err
}

func (Terminal) Pick(title string, options []string) (string, error) {
	var v string
	err := huh.NewSelect[string]().Title(title).Options(huh.NewOptions(options...)...).Value(&v).Run()
	if errors.Is(err, huh.ErrUserAborted) {
		return "", ErrDeclined
	}
	return v, err
}

// spinnerTheme gives the spinner crannog's colors, for the background
// crannog already knows: huh's guess before its own answer would draw the
// first frame in the colors of a light one.
var spinnerTheme = spinner.ThemeFunc(func(bool) *spinner.Styles {
	return &spinner.Styles{
		Spinner: lipgloss.NewStyle().Foreground(colors().branch),
		Title:   lipgloss.NewStyle(),
	}
})

const (
	// stopHintDelay is how long Wait lets the action react to Ctrl-C
	// before it says that it waits for the action.
	stopHintDelay = 200 * time.Millisecond
	// spinnerDelay is how long an action runs before the spinner shows,
	// and spinnerMin how long the spinner shows at least. The spinner
	// asks the terminal questions when it starts; answers that arrive
	// after it gave the terminal back would show up as text.
	spinnerDelay = 150 * time.Millisecond
	spinnerMin   = 300 * time.Millisecond
)

// Wait shows a spinner while action runs, unless it is done at once. The
// spinner reads the keyboard,
// so Ctrl-C ends it instead of crannog: the action's context is canceled,
// and Wait returns ErrInterrupted once the action ended. A signal that
// ends the spinner, e.g. SIGTERM, does the same. A second Ctrl-C, with the
// terminal given back, ends crannog at once.
func (t Terminal) Wait(title string, action func(context.Context) error) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var actionErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		actionErr = action(ctx)
	}()
	select {
	case <-done:
		return actionErr
	case <-time.After(spinnerDelay):
	}
	title = restyle(lipgloss.NewStyle().Foreground(colors().text), spinnerTitle(title, t.out()))
	s := spinner.New().Type(spinner.MiniDot).WithTheme(spinnerTheme).Title(" " + title).
		ActionWithErr(func(context.Context) error {
			shown := time.Now()
			<-done
			time.Sleep(spinnerMin - time.Since(shown))
			return nil
		})
	if t.In != nil {
		s = s.WithInput(t.In)
	}
	if t.Out != nil {
		s = s.WithOutput(t.Out)
	}
	err := s.Run()
	ctrlC := errors.Is(err, tea.ErrInterrupted)
	select {
	case <-done:
		// Ctrl-C as the action ended still ends the command.
		if !ctrlC {
			return actionErr
		}
	default:
		if err != nil && !ctrlC {
			// The spinner failed; the action stops before Wait returns.
			cancel()
			<-done
			return err
		}
		// Ctrl-C or a signal ended the spinner first.
		cancel()
		select {
		case <-done:
		case <-time.After(stopHintDelay):
			if ctrlC {
				warnTo(os.Stderr, "Stopping after this step; press Ctrl-C again to quit now")
			}
			<-done
		}
	}
	// An action that failed on its own says why; one that stopped because
	// of the interruption, or finished, was interrupted.
	if actionErr != nil && !errors.Is(actionErr, context.Canceled) {
		return actionErr
	}
	return ErrInterrupted
}

// out is where the spinner draws.
func (t Terminal) out() io.Writer {
	if t.Out != nil {
		return t.Out
	}
	return os.Stdout
}

// spinnerTitle wraps title at the width of the terminal out, its further
// lines under its first: the spinner cuts off what is too wide.
func spinnerTitle(title string, out io.Writer) string {
	f, ok := out.(interface{ Fd() uintptr })
	if !ok || !IsTerminal(out) {
		return title
	}
	w, _, err := term.GetSize(int(f.Fd()))
	if err != nil || w < 22 {
		return title
	}
	return strings.ReplaceAll(wrap(title, w-2), "\n", "\n  ")
}
