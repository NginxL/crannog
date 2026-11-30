package ui

import (
	"bytes"
	"context"
	"fmt"
	"image/color"
	"io"
	"os"
	"strings"
	"sync"

	"charm.land/fang/v2"
	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/charmbracelet/colorprofile"
	"golang.org/x/term"
)

// palette holds crannog's colors: fang's default color scheme, so that
// messages, help and errors look alike (ADR 0001), and an orange for
// warnings, which the scheme lacks.
type palette struct {
	text, ok, warn, branch, dim, program, command, code color.Color
}

func newPalette(dark bool) palette {
	ld := lipgloss.LightDark(dark)
	cs := fang.DefaultColorScheme(ld)
	return palette{
		text:    cs.Base,
		ok:      cs.Flag,
		warn:    ld(lipgloss.Color("#B45309"), lipgloss.Color("#FF985A")), // dark: charmtone Tang
		branch:  cs.Title,
		dim:     cs.Comment,
		program: cs.Program,
		command: cs.Command,
		code:    cs.Codeblock,
	}
}

// colors is the palette for the terminal's background. Without a
// terminal to ask, crannog assumes a dark one; its colors are then
// dropped anyway.
var colors = sync.OnceValue(func() palette {
	dark := true
	if IsTerminal(os.Stdin) && IsTerminal(os.Stderr) {
		dark = lipgloss.HasDarkBackground(os.Stdin, os.Stderr)
	}
	return newPalette(dark)
})

func fg(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

// Branch highlights a branch.
func Branch(s string) string { return fg(colors().branch).Bold(true).Render(s) }

// Dim shows what is secondary: paths, names of containers, details.
func Dim(s string) string { return fg(colors().dim).Render(s) }

// Bold emphasizes s, e.g. the name of a secret.
func Bold(s string) string { return lipgloss.NewStyle().Bold(true).Render(s) }

// Command shows a command line to copy as fang shows its usage line: the
// program, the subcommand and the arguments in their colors.
func Command(line string) string {
	c := colors()
	words := strings.SplitN(line, " ", 3)
	styles := []lipgloss.Style{fg(c.program), fg(c.command), fg(c.text)}
	for i, w := range words {
		words[i] = styles[i].Background(c.code).Render(w)
	}
	space := lipgloss.NewStyle().Background(c.code).Render(" ")
	return strings.Join(words, space)
}

// Status shows the status of a crannog with a symbol, so that it reads
// without colors too: running, stopped, or anything else, which needs
// attention.
func Status(s string) string {
	c := colors()
	switch s {
	case "running":
		return fg(c.ok).Render("● " + s)
	case "stopped":
		return fg(c.dim).Render("○ " + s)
	}
	return fg(c.warn).Render("▲ " + s)
}

// None stands for an empty or zero cell of a table.
func None() string { return Dim("–") }

// NewTable returns a borderless table with dimmed headers.
func NewTable(headers ...string) *table.Table {
	return table.New().
		Border(lipgloss.HiddenBorder()).
		BorderTop(false).BorderBottom(false).BorderLeft(false).BorderRight(false).
		BorderHeader(false).
		Headers(headers...).
		StyleFunc(func(row, col int) lipgloss.Style {
			s := lipgloss.NewStyle().PaddingRight(2)
			if row == table.HeaderRow {
				return s.Bold(true).Foreground(colors().dim)
			}
			return s
		})
}

// output is what crannog knows of where its messages go, taken once from
// UI.Out: a step sends them to a buffer meanwhile.
type output struct {
	profile colorprofile.Profile
	// width wraps messages; 0 without a terminal.
	width int
}

func (u *UI) output() output {
	u.outOnce.Do(func() {
		u.out.profile = colorprofile.Detect(u.Out, os.Environ())
		if IsTerminal(u.Out) {
			f := u.Out.(interface{ Fd() uintptr })
			if w, _, err := term.GetSize(int(f.Fd())); err == nil {
				u.out.width = w
			}
		}
	})
	return u.out
}

// print writes s to Out with the colors Out can show.
func (u *UI) print(s string) {
	w := &colorprofile.Writer{Forward: u.Out, Profile: u.output().profile}
	_, _ = io.WriteString(w, s)
}

// line prints a message: mark, then the text in style, wrapped at the
// terminal's width with its further lines indented under the text.
func (u *UI) line(mark string, style lipgloss.Style, text string) {
	indent := ""
	if mark != "" {
		indent = strings.Repeat(" ", lipgloss.Width(mark)+1)
		mark += " "
	}
	if w := u.output().width - len(indent); w > 20 {
		text = lipgloss.Wrap(text, w, "")
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = style.Render(l)
	}
	u.print(mark + strings.Join(lines, "\n"+indent) + "\n")
}

// Info prints a plain message.
func (u *UI) Info(format string, args ...any) {
	u.line("", lipgloss.NewStyle(), fmt.Sprintf(format, args...))
}

// Done prints what crannog did, with a check mark.
func (u *UI) Done(format string, args ...any) {
	u.line(fg(colors().ok).Render("✓"), lipgloss.NewStyle(), fmt.Sprintf(format, args...))
}

// Warn prints a warning: something that may go wrong or is lost.
func (u *UI) Warn(format string, args ...any) {
	u.line(fg(colors().warn).Render("!"), fg(colors().warn), fmt.Sprintf(format, args...))
}

// warnTo prints a warning to w, for the spinner, which has no UI.
func warnTo(w io.Writer, text string) {
	u := &UI{Out: w}
	u.Warn("%s", text)
}

// Running prints what runs now, with a green dot.
func (u *UI) Running(format string, args ...any) {
	u.line(fg(colors().ok).Render("●"), lipgloss.NewStyle(), fmt.Sprintf(format, args...))
}

// Commands prints commands to copy under the message before them, each
// with a label, aligned. A command's further lines go under it.
func (u *UI) Commands(rows ...[2]string) {
	width := 0
	for _, r := range rows {
		width = max(width, lipgloss.Width(r[0]))
	}
	indent := strings.Repeat(" ", 2+width+2)
	for _, r := range rows {
		label := r[0] + strings.Repeat(" ", width+2-lipgloss.Width(r[0]))
		u.print("  " + label + strings.ReplaceAll(r[1], "\n", "\n"+indent) + "\n")
	}
}

// Items prints lines that belong to the message before them, indented.
func (u *UI) Items(items ...string) {
	for _, it := range items {
		u.print("    " + it + "\n")
	}
}

// Header names what a command works on, e.g. a branch and where its setup
// comes from, once, so that the messages after it can leave it out.
func (u *UI) Header(subject, detail string) {
	u.print(Branch(subject) + " " + Dim("· "+detail) + "\n\n")
}

// Step runs action as a step of a command. In a terminal a spinner shows
// running until it ends; Ctrl-C ends the step (see Terminal.Wait). The
// messages printed meanwhile follow the step's line. Without a terminal,
// and in a step, the step prints running before it runs. Either way it
// prints done when the action succeeded.
func (u *UI) Step(running, done string, action func(context.Context) error) error {
	if u.inStep || !u.Interactive() {
		return u.StepWithOutput(running, done, func() error { return action(context.Background()) })
	}
	// Both ask the terminal, which the spinner reads meanwhile.
	colors()
	u.output()
	out := u.Out
	var buf bytes.Buffer
	u.Out, u.inStep = &buf, true
	err := u.Wait(running, action)
	u.Out, u.inStep = out, false
	if err == nil {
		u.Done("%s", done)
	}
	_, _ = io.Copy(out, &buf)
	return err
}

// StepWithOutput runs action, which writes to the terminal itself, e.g.
// the output of building an image: running before it, done after it.
func (u *UI) StepWithOutput(running, done string, action func() error) error {
	u.line(Dim("›"), lipgloss.NewStyle(), running)
	if err := action(); err != nil {
		return err
	}
	u.Done("%s", done)
	return nil
}
