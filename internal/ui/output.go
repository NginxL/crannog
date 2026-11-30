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

// colors is the palette for the terminal's background. crannog asks the
// terminal only when it may use it (Terminal.Interactive) and stderr goes
// there too: otherwise a pager reading the terminal, or the stopped job in
// the background, would get the answer. Without asking, it assumes a dark
// background, as fang does.
var colors = sync.OnceValue(func() palette {
	dark := true
	if (Terminal{}).Interactive() && IsTerminal(os.Stderr) {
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

// Table is a table without borders: dimmed headers, columns two spaces
// apart, no spaces at the end of a line.
type Table struct {
	rows [][]string
}

// NewTable returns a table with the given headers.
func NewTable(headers ...string) *Table {
	style := lipgloss.NewStyle().Bold(true).Foreground(colors().dim)
	h := make([]string, len(headers))
	for i, s := range headers {
		h[i] = style.Render(s)
	}
	return &Table{rows: [][]string{h}}
}

// Row adds a row; its cells may be styled.
func (t *Table) Row(cells ...string) {
	t.rows = append(t.rows, cells)
}

// String renders the table.
func (t *Table) String() string {
	var widths []int
	for _, r := range t.rows {
		for i, c := range r {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], lipgloss.Width(c))
		}
	}
	lines := make([]string, len(t.rows))
	for n, r := range t.rows {
		var b strings.Builder
		for i, c := range r {
			if i == len(r)-1 {
				b.WriteString(c)
				break
			}
			b.WriteString(c + strings.Repeat(" ", widths[i]-lipgloss.Width(c)+2))
		}
		lines[n] = strings.TrimRight(b.String(), " ")
	}
	return strings.Join(lines, "\n")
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
	lines := strings.Split(wrap(text, u.output().width-len(indent)), "\n")
	for i, l := range lines {
		lines[i] = restyle(style, l)
	}
	u.print(mark + strings.Join(lines, "\n"+indent) + "\n")
}

// wrap breaks text at spaces so that its lines fit width. A word longer
// than that stays whole, so that names and references can be copied in
// one piece. A width of 20 or less, e.g. 0 without a terminal, leaves the
// text as it is.
func wrap(text string, width int) string {
	if width <= 20 {
		return text
	}
	paras := strings.Split(text, "\n")
	for p, para := range paras {
		var lines []string
		line, started := "", false
		for _, w := range strings.Split(para, " ") {
			switch {
			case !started:
				line, started = w, true
			case lipgloss.Width(line)+1+lipgloss.Width(w) > width && strings.TrimSpace(line) != "":
				lines = append(lines, line)
				line = w
			default:
				line += " " + w
			}
		}
		paras[p] = strings.Join(append(lines, line), "\n")
	}
	return strings.Join(paras, "\n")
}

// restyle renders s in style, also after the parts of s that are styled
// on their own: their reset would end style too.
func restyle(style lipgloss.Style, s string) string {
	r := style.Render("x")
	i := strings.Index(r, "x")
	prefix, suffix := r[:i], r[i+1:]
	if prefix == "" {
		return s
	}
	return prefix + strings.ReplaceAll(s, "\x1b[m", "\x1b[m"+prefix) + suffix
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
		cmd := wrap(r[1], u.output().width-len(indent))
		u.print("  " + label + strings.ReplaceAll(cmd, "\n", "\n"+indent) + "\n")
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
