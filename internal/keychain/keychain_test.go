package keychain

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hettiger/crannog/internal/testfs"
)

// fakeSecurity makes security a script that logs its arguments to args
// and its standard input to stdin in dir. find-generic-password prints the
// file find to stderr and exits with the code in find-code (0 without
// it); dump-keychain prints the file dump; security -i prints the file
// interactive.
func fakeSecurity(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
d=$(dirname "$0")
echo "$*" >> "$d/args"
case "$1" in
-i) cat >> "$d/stdin"; [ -f "$d/interactive" ] && cat "$d/interactive"; exit 0 ;;
find-generic-password) [ -f "$d/find" ] && cat "$d/find" >&2; exit "$(cat "$d/find-code" 2>/dev/null || echo 0)" ;;
delete-generic-password) exit "$(cat "$d/delete-code" 2>/dev/null || echo 0)" ;;
dump-keychain) cat "$d/dump" ;;
esac
exit 0
`
	testfs.WriteFile(t, testfs.Root(t, dir), "security", script, 0o755)
	saved := program
	program = filepath.Join(dir, "security")
	t.Cleanup(func() { program = saved })
	return dir
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	testfs.WriteFile(t, testfs.Root(t, dir), name, content, 0o644)
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	return testfs.ReadFile(t, testfs.Root(t, dir), name)
}

const path = "/Users/me/.crannog/secrets/crannog-secrets.keychain-db"

// Passwords and values go on stdin, never into arguments.
func TestCreateUnlockAndSetUseStdin(t *testing.T) {
	dir := fakeSecurity(t)
	k := Keychain{Path: path}

	require.NoError(t, k.Create("0123abcd"))
	require.NoError(t, k.Unlock("0123abcd"))
	write(t, dir, "find", "keychain: \"x\"\npassword: \"real value\"\n")
	require.NoError(t, k.Set("crannog global", "github-token", "github-token", "real value"))

	assert.Equal(t, `create-keychain -p "0123abcd" "`+path+`"
unlock-keychain -p "0123abcd" "`+path+`"
add-generic-password -U -s "crannog global" -a "github-token" -l "github-token" -X 7265616c2076616c7565 "`+path+`"
`, read(t, dir, "stdin"))
	args := read(t, dir, "args")
	assert.Contains(t, args, "set-keychain-settings "+path+"\n", "no automatic locking")
	assert.NotContains(t, args, "0123abcd")
	assert.NotContains(t, args, "real value")
	assert.NotContains(t, args, "7265616c")
}

func TestSetFailsIfTheValueDoesNotComeBack(t *testing.T) {
	dir := fakeSecurity(t)
	write(t, dir, "find", "password: \"old\"\n")
	assert.ErrorContains(t, Keychain{Path: path}.Set("crannog global", "x", "x", "new"), "does not return the value just set")
}

// Output of a command that prints nothing on success is an error, also
// with exit status 0.
func TestInteractiveOutputIsAnError(t *testing.T) {
	dir := fakeSecurity(t)
	write(t, dir, "interactive", "security> unlock-keychain: The user name or passphrase you entered is not correct.\n")
	assert.EqualError(t, Keychain{Path: path}.Unlock("x"), "security: unlock-keychain: The user name or passphrase you entered is not correct.")
}

func TestQuotingRefusesWhatItCannotCarry(t *testing.T) {
	fakeSecurity(t)
	k := Keychain{Path: path}
	assert.ErrorContains(t, k.Unlock("a\tb"), "cannot be passed to security")
	assert.ErrorContains(t, k.Set("crannog global", "x", "line\nbreak", "v"), "cannot be passed to security")
	_, _, err := k.Get("-x", "y")
	assert.ErrorContains(t, err, "cannot be passed to security")
}

func TestGet(t *testing.T) {
	dir := fakeSecurity(t)
	k := Keychain{Path: path}

	write(t, dir, "find", "keychain: \"x\"\nattributes:\npassword: 0x676C6F6220616C27  \"glob al'\"\n")
	v, ok, err := k.Get("crannog global", "x")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "glob al'", v)
	assert.Contains(t, read(t, dir, "args"), "find-generic-password -s crannog global -a x -g "+path)

	write(t, dir, "find-code", "44")
	_, ok, err = k.Get("crannog global", "missing")
	require.NoError(t, err)
	assert.False(t, ok, "exit code 44 is a missing item")

	write(t, dir, "find-code", "51")
	_, _, err = k.Get("crannog global", "x")
	assert.Error(t, err)
}

func TestLoginPassword(t *testing.T) {
	dir := fakeSecurity(t)
	write(t, dir, "find", "password: \"abc123\"\n")
	pw, err := LoginPassword()
	require.NoError(t, err)
	assert.Equal(t, "abc123", pw)
	assert.Contains(t, read(t, dir, "args"), "find-generic-password -s crannog keychain -a crannog -g\n", "searched in the search list")

	write(t, dir, "find-code", "44")
	_, err = LoginPassword()
	assert.ErrorIs(t, err, ErrNoLoginItem)
}

func TestDelete(t *testing.T) {
	dir := fakeSecurity(t)
	k := Keychain{Path: path}
	require.NoError(t, k.Delete("crannog global", "x"))
	write(t, dir, "delete-code", "44")
	require.NoError(t, k.Delete("crannog global", "x"), "a missing item is no error")
	write(t, dir, "delete-code", "51")
	assert.Error(t, k.Delete("crannog global", "x"))
}

func TestParsePassword(t *testing.T) {
	for out, want := range map[string]string{
		"password: \"plain\"\n":                                  "plain",
		"password: \"with \"quotes\"\"\n":                        `with "quotes"`,
		"password: 0x61C3BC  \"a\\303\\274\"\n":                  "aü",
		"attributes:\n    \"acct\"<blob>=\"x\"\npassword: \"v\"": "v",
		"password: \n": "",
		// A printable value that looks like hex stays text.
		"password: \"0x41\"\n":              "0x41",
		"password: \" padded \"\n":          " padded ",
		"password: 0xC3BC \"\\303\\274\"\n": "ü",
	} {
		got, err := parsePassword(out)
		require.NoError(t, err, out)
		assert.Equal(t, want, got, out)
	}
	_, err := parsePassword("nothing\n")
	assert.Error(t, err)
	_, err = parsePassword("password: 0xZZ  \"\"\n")
	assert.Error(t, err)
	_, err = parsePassword("password: <NULL>\n")
	assert.ErrorContains(t, err, "unknown form")
}

// security -i runs the rest of a line longer than its buffer as a further
// command: crannog never sends one, and the value stays out of the error.
func TestSetRefusesALineSecurityWouldSplit(t *testing.T) {
	dir := fakeSecurity(t)
	k := Keychain{Path: path}
	value := strings.Repeat("v", 2000)
	err := k.Set("crannog global", "x", "x", value)
	require.Error(t, err)
	rest := len(`add-generic-password -U -s "crannog global" -a "x" -l "x" -X  "` + path + `"`)
	assert.EqualError(t, err, fmt.Sprintf("the value is too long for crannog's keychain: security takes at most %d bytes of it here", (lineBuffer-2-rest)/2))
	assert.NotContains(t, err.Error(), "7676")
	_, statErr := testfs.Root(t, dir).Stat("stdin")
	assert.ErrorIs(t, statErr, fs.ErrNotExist, "nothing was sent")

	write(t, dir, "find", "password: \""+value[:1000]+"\"\n")
	require.NoError(t, k.Set("crannog global", "x", "x", value[:1000]))
	assert.Less(t, len(read(t, dir, "stdin")), lineBuffer)
}

// In a quoted word, security -i takes \" and \\ for " and \, and ' as it
// is (checked on macOS 27).
func TestQuotedWordsAreEscaped(t *testing.T) {
	dir := fakeSecurity(t)
	write(t, dir, "find", "password: \"v\"\n")
	require.NoError(t, Keychain{Path: path}.Set("crannog global", "x", `O'Brien "x" \ #ü`, "v"))
	assert.Contains(t, read(t, dir, "stdin"), `-l "O'Brien \"x\" \\ #ü" -X 76`)
	assert.ErrorContains(t, Keychain{Path: path}.Set("crannog global", "x", "a\nb", "v"), "cannot be passed to security")
}

func TestSetReportsWhatSecurityPrints(t *testing.T) {
	dir := fakeSecurity(t)
	write(t, dir, "interactive", "security: SecKeychainItemCreateFromContent: The specified keychain could not be found.\n")
	assert.EqualError(t, Keychain{Path: path}.Set("crannog global", "x", "x", "v"),
		"security: SecKeychainItemCreateFromContent: The specified keychain could not be found.")
}

func TestLoginPasswordMustNotBeEmpty(t *testing.T) {
	dir := fakeSecurity(t)
	write(t, dir, "find", "password: \"\"\n")
	_, err := LoginPassword()
	assert.ErrorContains(t, err, "is empty")
}

func TestItems(t *testing.T) {
	dir := fakeSecurity(t)
	write(t, dir, "dump", strings.Join([]string{
		`keychain: "` + path + `"`,
		`version: 512`,
		`class: "genp"`,
		`attributes:`,
		`    0x00000007 <blob>="github-token (~/code/shop)"`,
		`    "acct"<blob>="github-token"`,
		`    "svce"<blob>="crannog repository abc"`,
		`keychain: "` + path + `"`,
		`class: "genp"`,
		`attributes:`,
		`    "acct"<blob>="npm-token"`,
		`    "svce"<blob>="crannog global"`,
		`keychain: "` + path + `"`,
		`class: 0x00000010`,
		`attributes:`,
		`    "acct"<blob>="not-a-password"`,
		`    "svce"<blob>="crannog global"`,
		`keychain: "` + path + `"`,
		`class: "genp"`,
		`attributes:`,
		`    "acct"<blob>=0x61C3BC  "a\303\274"`,
		`    "svce"<blob>="crannog global"`,
	}, "\n")+"\n")
	items, err := Keychain{Path: path}.Items()
	require.NoError(t, err)
	assert.Equal(t, []Item{
		{Service: "crannog repository abc", Account: "github-token"},
		{Service: "crannog global", Account: "npm-token"},
	}, items)
}

// Tests never run the real security, which would change the user's
// keychains.
func TestSecurityOutsideTheTempDirIsRefused(t *testing.T) {
	saved := program
	program = "/bin/sh"
	t.Cleanup(func() { program = saved })
	_, _, err := Keychain{Path: path}.Get("crannog global", "x")
	assert.ErrorContains(t, err, "tests must run a fake security in a temporary directory, not /bin/sh")
}
