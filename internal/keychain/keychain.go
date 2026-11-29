// Package keychain runs security, the macOS program that manages
// keychains, for crannog's keychain of secrets (ADR 0033). It is the one
// place crannog starts security (ADR 0031).
//
// Passwords and secret values never become arguments of a process: they
// go on the standard input of security -i. Values are read with -g, which
// tells text from hex; -w prints values that are not printable as bare
// hex, which cannot be told from a value that is hex itself.
package keychain

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/hettiger/crannog/internal/hostfs"
)

// program is the path of security. Tests replace it with a fake.
var program = "/usr/bin/security"

// The item in the login keychain that holds the password of crannog's
// keychain. install.sh adds it: Seatbelt leaves the login keychain
// read-only for crannog (ADR 0030).
const (
	LoginService = "crannog keychain"
	LoginAccount = "crannog"
)

// ErrNoLoginItem says that the login keychain lacks the item with the
// password of crannog's keychain.
var ErrNoLoginItem = errors.New(`your login keychain has no item "` + LoginService + `" with the password of crannog's keychain; run install.sh again: curl -fsSL https://raw.githubusercontent.com/hettiger/crannog/main/install.sh | bash`)

// lineBuffer is the size of the buffer security -i reads a command line
// into, with its newline. It runs the rest of a longer line as a further
// command, so crannog never sends one.
const lineBuffer = 4096

// errLineTooLong says that a command line does not fit into lineBuffer.
var errLineTooLong = fmt.Errorf("the command for security is longer than %d bytes", lineBuffer-2)

// exitNotFound is the exit code of security for a missing item
// (errSecItemNotFound).
const exitNotFound = 44

// Item is an item of a keychain: a generic password by service and
// account.
type Item struct {
	Service string
	Account string
}

// Keychain is a keychain file outside the user's search list.
type Keychain struct {
	// Path is the absolute path of the keychain file.
	Path string
}

// LoginPassword returns the password of crannog's keychain from the
// login keychain.
func LoginPassword() (string, error) {
	pw, ok, err := find("", LoginService, LoginAccount)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrNoLoginItem
	}
	if pw == "" {
		return "", fmt.Errorf("the item %q in your login keychain is empty", LoginService)
	}
	return pw, nil
}

// Create creates the keychain with password and turns off its automatic
// locking, after a timeout and on sleep. It is unlocked afterwards. In
// Seatbelt, security cannot add it to the search list, and crannog does
// not want it there.
func (k Keychain) Create(password string) error {
	cmd, err := command("create-keychain", "-p", quoted(password), quoted(k.Path))
	if err != nil {
		return err
	}
	// Its output is not checked: whether the keychain exists shows the
	// next command, which fails without it.
	if _, err := interactive(cmd); err != nil {
		return err
	}
	if _, _, err := run("set-keychain-settings", k.Path); err != nil {
		return fmt.Errorf("creating crannog's keychain %s: %w", k.Path, err)
	}
	return nil
}

// Unlock unlocks the keychain with password.
func (k Keychain) Unlock(password string) error {
	cmd, err := command("unlock-keychain", "-p", quoted(password), quoted(k.Path))
	if err != nil {
		return err
	}
	return quiet(interactive(cmd))
}

// Set adds the item, or replaces the value of an existing one. The value
// goes as hex on the command line of security -i, which bounds it to
// about 1.9 KB, less the length of the other words.
func (k Keychain) Set(service, account, label, value string) error {
	line := func(hexValue string) (string, error) {
		return command("add-generic-password", "-U", "-s", quoted(service), "-a", quoted(account),
			"-l", quoted(label), "-X", hexValue, quoted(k.Path))
	}
	cmd, err := line(hex.EncodeToString([]byte(value)))
	if errors.Is(err, errLineTooLong) {
		rest, err := line("")
		if err != nil {
			return err
		}
		return fmt.Errorf("the value is too long for crannog's keychain: security takes at most %d bytes of it here", max(0, (lineBuffer-2-len(rest))/2))
	}
	if err != nil {
		return err
	}
	if err := quiet(interactive(cmd)); err != nil {
		return err
	}
	got, ok, err := k.Get(service, account)
	if err != nil {
		return err
	}
	if !ok || got != value {
		return fmt.Errorf("the keychain does not return the value just set for %s %s", service, account)
	}
	return nil
}

// Get returns the value of an item and whether it exists.
func (k Keychain) Get(service, account string) (string, bool, error) {
	return find(k.Path, service, account)
}

// Delete deletes an item; a missing one is no error.
func (k Keychain) Delete(service, account string) error {
	if err := arguments(service, account); err != nil {
		return err
	}
	_, code, err := run("delete-generic-password", "-s", service, "-a", account, k.Path)
	if code == exitNotFound {
		return nil
	}
	return err
}

// Items lists the generic passwords of the keychain, without their
// values.
func (k Keychain) Items() ([]Item, error) {
	out, _, err := run("dump-keychain", k.Path)
	if err != nil {
		return nil, err
	}
	return parseDump(out), nil
}

// find runs find-generic-password with -g in the keychain at path, or in
// the search list for an empty path.
func find(path, service, account string) (string, bool, error) {
	if err := arguments(service, account); err != nil {
		return "", false, err
	}
	args := []string{"find-generic-password", "-s", service, "-a", account, "-g"}
	if path != "" {
		args = append(args, path)
	}
	p, err := check()
	if err != nil {
		return "", false, err
	}
	var stderr bytes.Buffer
	cmd := exec.Command(p, args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if exitCode(err) == exitNotFound {
			return "", false, nil
		}
		return "", false, failure(args[0], stderr.String(), err)
	}
	v, err := parsePassword(stderr.String())
	return v, err == nil, err
}

// run runs security with args and returns its standard output and exit
// code.
func run(args ...string) ([]byte, int, error) {
	p, err := check()
	if err != nil {
		return nil, 0, err
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(p, args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, exitCode(err), failure(args[0], stderr.String(), err)
	}
	return stdout.Bytes(), 0, nil
}

// interactive runs one command line with security -i, given on its
// standard input, and returns what security printed. A command that fails
// says so in its output; security -i exits with its status.
func interactive(line string) (string, error) {
	p, err := check()
	if err != nil {
		return "", err
	}
	cmd := exec.Command(p, "-i")
	cmd.Stdin = strings.NewReader(line + "\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", failure(strings.Fields(line)[0], string(out), err)
	}
	return strings.TrimSpace(strings.ReplaceAll(string(out), "security> ", "")), nil
}

// quiet turns the output of a command of security -i that prints nothing
// on success into an error.
func quiet(out string, err error) error {
	if err != nil {
		return err
	}
	if out != "" {
		return errors.New("security: " + strings.TrimPrefix(out, "security: "))
	}
	return nil
}

func check() (string, error) {
	if testing.Testing() {
		ok, err := hostfs.BelowTestTempDir(program)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", fmt.Errorf("tests must run a fake security in a temporary directory, not %s", program)
		}
	}
	return program, nil
}

func exitCode(err error) int {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return 0
}

func failure(op, output string, err error) error {
	msg := strings.TrimSpace(output)
	if msg == "" {
		msg = err.Error()
	}
	return fmt.Errorf("security %s: %s", op, msg)
}

// token is a word of a command line of security -i.
type token struct {
	s      string
	quoted bool
}

func quoted(s string) token { return token{s: s, quoted: true} }

// command builds a command line for security -i, which must fit into
// lineBuffer. In a quoted word, security -i takes \" and \\ for " and \
// and everything else as it is, ' too; only a control character cannot
// be carried, a newline would end the line.
func command(words ...any) (string, error) {
	var parts []string
	for _, w := range words {
		switch w := w.(type) {
		case string:
			parts = append(parts, w)
		case token:
			if strings.ContainsFunc(w.s, Unquotable) {
				return "", fmt.Errorf("%q contains a character that cannot be passed to security", w.s)
			}
			parts = append(parts, `"`+escaper.Replace(w.s)+`"`)
		}
	}
	line := strings.Join(parts, " ")
	if len(line)+len("\n") >= lineBuffer {
		return "", errLineTooLong
	}
	return line, nil
}

var escaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

// Unquotable reports whether a quoted word of security -i cannot carry r:
// a control character.
func Unquotable(r rune) bool { return r < 0x20 || r == 0x7f }

// arguments fails for a service or account that would be read as an
// option (ADR 0031) or is empty.
func arguments(values ...string) error {
	for _, v := range values {
		if v == "" || strings.HasPrefix(v, "-") {
			return fmt.Errorf("%q cannot be passed to security", v)
		}
	}
	return nil
}

// parsePassword reads the value from the output of -g: password: "<text>"
// for a printable value, password: 0x<hex>  "<text>" otherwise.
func parsePassword(output string) (string, error) {
	for _, line := range strings.Split(output, "\n") {
		v, ok := strings.CutPrefix(line, "password:")
		if !ok {
			continue
		}
		v = strings.TrimPrefix(v, " ")
		if v == "" {
			return "", nil
		}
		if h, ok := strings.CutPrefix(v, "0x"); ok {
			h, _, _ = strings.Cut(h, " ")
			b, err := hex.DecodeString(h)
			if err != nil {
				return "", fmt.Errorf("security printed a value that is not hex: %w", err)
			}
			return string(b), nil
		}
		if len(v) >= 2 && strings.HasPrefix(v, `"`) && strings.HasSuffix(v, `"`) {
			return v[1 : len(v)-1], nil
		}
		return "", errors.New("security printed a value in an unknown form")
	}
	return "", errors.New("security printed no value")
}

// parseDump reads the generic passwords from the output of dump-keychain.
// Items whose service or account is not printed as text are left out:
// crannog writes only printable ones.
func parseDump(out []byte) []Item {
	var items []Item
	var cur Item
	genp := false
	flush := func() {
		if genp && cur.Service != "" && cur.Account != "" {
			items = append(items, cur)
		}
		cur, genp = Item{}, false
	}
	for _, line := range strings.Split(string(out), "\n") {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "keychain: "):
			flush()
		case t == `class: "genp"`:
			genp = true
		case strings.HasPrefix(t, `"svce"<blob>=`):
			cur.Service, _ = textValue(strings.TrimPrefix(t, `"svce"<blob>=`))
		case strings.HasPrefix(t, `"acct"<blob>=`):
			cur.Account, _ = textValue(strings.TrimPrefix(t, `"acct"<blob>=`))
		}
	}
	flush()
	return items
}

// textValue returns the text of an attribute printed as "<text>".
func textValue(v string) (string, bool) {
	if len(v) >= 2 && strings.HasPrefix(v, `"`) && strings.HasSuffix(v, `"`) {
		return v[1 : len(v)-1], true
	}
	return "", false
}
