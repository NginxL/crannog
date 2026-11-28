// Package pbcopy runs pbcopy, the macOS program that copies its input to
// the clipboard. It is the one place crannog starts pbcopy (ADR 0031).
package pbcopy

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/hettiger/crannog/internal/hostfs"
)

// program is the path of pbcopy. Tests replace it with a fake.
var program = "/usr/bin/pbcopy"

// Copy puts text on the clipboard. In tests only a fake below the
// temporary directory runs: the real one would replace the user's
// clipboard.
func Copy(text string) error {
	if testing.Testing() {
		ok, err := hostfs.BelowTestTempDir(program)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("tests must run a fake pbcopy in a temporary directory, not %s", program)
		}
	}
	cmd := exec.Command(program)
	cmd.Stdin = strings.NewReader(text)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("cannot copy to the clipboard: %s", msg)
	}
	return nil
}
